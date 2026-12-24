package usr

import (
	"strings"
	"unicode/utf8"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/log"
	"github.com/natholdallas/natools4go/fext"
	"github.com/natholdallas/natools4go/orms"
	"gorm.io/gorm"

	"tarot/internal/db"
	"tarot/internal/srv/internal"
)

const (
	maxGroupName     = 60
	maxGroupMembers  = 500
	maxGroupInvitees = maxGroupMembers - 1
	maxGroupAnnounce = 1000
	maxGroupTag      = 20
)

type GroupCreateIn struct {
	Name      string `json:"name" validate:"required,max=60"`
	MemberIDs []uint `json:"memberIds"`
} //	@name	UsrGroupCreateIn

type GroupUpdateIn struct {
	Name   string `json:"name" validate:"required,max=60"`
	Avatar string `json:"avatar"`
} //	@name	UsrGroupUpdateIn

type GroupSettingsIn struct {
	MuteAll     bool `json:"muteAll"`
	RecallAdmin bool `json:"recallAdmin"`
	EditAdmin   bool `json:"editAdmin"`
} //	@name	UsrGroupSettingsIn

type GroupAnnouncementIn struct {
	Announcement string `json:"announcement" validate:"max=1000"`
} //	@name	UsrGroupAnnouncementIn

type GroupMembersIn struct {
	UserIDs []uint `json:"userIds" validate:"required"`
} //	@name	UsrGroupMembersIn

type GroupRoleIn struct {
	Role string `json:"role" validate:"required,oneof=admin member"`
} //	@name	UsrGroupRoleIn

type GroupTagIn struct {
	Tag string `json:"tag"`
} //	@name	UsrGroupTagIn

type GroupOwnerIn struct {
	UserID uint `json:"userId" validate:"required,gt=0"`
} //	@name	UsrGroupOwnerIn

type GroupJoinIn struct {
	Code string `json:"code" validate:"required"`
} //	@name	UsrGroupJoinIn

type InviteCodeOut struct {
	InviteCode string `json:"inviteCode"`
} //	@name	UsrInviteCodeOut

// loadGroupTx loads a group conversation or reports 404.
func loadGroupTx(tx *gorm.DB, convID uint) (db.Conversation, error) {
	conv, err := orms.First[db.Conversation](tx, "id = ? AND type = ?", convID, "group")
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return conv, &fext.Fail{Code: internal.RecordNotFound, Status: fiber.StatusNotFound}
		}
		return conv, &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	return conv, nil
}

// requireGroupMember loads a group and the viewer's membership.
func requireGroupMember(tx *gorm.DB, convID, viewer uint) (db.Conversation, db.ConversationMember, error) {
	conv, err := loadGroupTx(tx, convID)
	if err != nil {
		return conv, db.ConversationMember{}, err
	}
	m, err := membership(tx, convID, viewer)
	if err != nil {
		return conv, m, err
	}
	return conv, m, nil
}

// requireGroupOwner loads a group, checks membership and that the viewer owns it.
func requireGroupOwner(tx *gorm.DB, convID, viewer uint) (db.Conversation, db.ConversationMember, error) {
	conv, m, err := requireGroupMember(tx, convID, viewer)
	if err != nil {
		return conv, m, err
	}
	if conv.OwnerID != viewer || m.Role != "owner" {
		return conv, m, &fext.Fail{Code: internal.GroupOwnerRequired, Status: fiber.StatusForbidden, Message: "group owner required"}
	}
	return conv, m, nil
}

// requireGroupOperator loads a group and checks the viewer is owner or admin.
func requireGroupOperator(tx *gorm.DB, convID, viewer uint) (db.Conversation, db.ConversationMember, error) {
	conv, m, err := requireGroupMember(tx, convID, viewer)
	if err != nil {
		return conv, m, err
	}
	if m.Role != "owner" && m.Role != "admin" {
		return conv, m, &fext.Fail{Code: internal.GroupOwnerRequired, Status: fiber.StatusForbidden, Message: "group owner or admin required"}
	}
	return conv, m, nil
}

// CreateGroup godoc
//
//	@Summary		Create a group
//	@Description	Create a group with the viewer as owner and up to 499 current friends as members. Returns the group detail.
//	@Tags			usrGroup
//	@ID				usrCreateGroup
//	@Accept			json
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			body	body		GroupCreateIn	true	"Group"
//	@Success		200		{object}	ConversationDetail
//	@Failure		400		{object}	Fail
//	@Failure		401		{object}	Fail
//	@Failure		403		{object}	Fail
//	@Failure		500		{object}	Fail
//	@Router			/usr/api/v1/chat/group [post]
func CreateGroup(c fiber.Ctx) error {
	viewer, claimErr := internal.ClaimsID(&jwt, c)
	if claimErr != nil {
		return claimErr
	}
	d, bodyErr := fext.BodyVarser[GroupCreateIn](c)
	if bodyErr != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: bodyErr.Error()}
	}
	name := strings.TrimSpace(d.Name)
	if n := utf8.RuneCountInString(name); n < 1 || n > maxGroupName {
		return &fext.Fail{Code: internal.InvalidData, Message: "group name must be 1-60 characters"}
	}
	seen := map[uint]struct{}{viewer: {}}
	candidates := make([]uint, 0, len(d.MemberIDs))
	for _, id := range d.MemberIDs {
		if id == 0 {
			return &fext.Fail{Code: internal.InvalidData, Message: "invalid member id"}
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		candidates = append(candidates, id)
	}
	if len(candidates) > maxGroupInvitees {
		return &fext.Fail{Code: internal.InvalidData, Message: "too many members"}
	}
	var convID uint
	if err := orms.Transaction(db.Tx, func(tx *gorm.DB) error {
		for _, id := range candidates {
			if !areFriends(tx, viewer, id) {
				return &fext.Fail{Code: internal.FriendsRequired, Status: fiber.StatusForbidden, Message: "members must be current friends"}
			}
		}
		code, cerr := freshInviteCode(tx)
		if cerr != nil {
			return cerr
		}
		conv := db.Conversation{
			Type:       "group",
			Name:       name,
			OwnerID:    viewer,
			InviteCode: &code,
		}
		if err := orms.Create(tx, &conv); err != nil {
			return &fext.Fail{Code: internal.CreateFailed, System: err}
		}
		owner := db.ConversationMember{ConversationID: conv.ID, UserID: viewer, Role: "owner"}
		if err := orms.Create(tx, &owner); err != nil {
			return &fext.Fail{Code: internal.CreateFailed, System: err}
		}
		for _, id := range candidates {
			m := db.ConversationMember{ConversationID: conv.ID, UserID: id, Role: "member"}
			if err := orms.Create(tx, &m); err != nil {
				return &fext.Fail{Code: internal.CreateFailed, System: err}
			}
		}
		convID = conv.ID
		return nil
	}); err != nil {
		return err
	}
	memberIDs, merr := conversationMemberIDs(db.Tx, convID)
	if merr != nil {
		return &fext.Fail{Code: internal.OperationFailed, System: merr}
	}
	notifyConversationChanged(convID, memberIDs)
	detail, err := loadConversationDetail(db.Tx, viewer, convID)
	if err != nil {
		return err
	}
	return c.JSON(detail)
}

// UpdateGroup godoc
//
//	@Summary		Update a group
//	@Description	Change the name or avatar of a group. Owner only; the avatar must be a public media URL uploaded by the caller. Use the announcement endpoint for the announcement.
//	@Tags			usrGroup
//	@ID				usrUpdateGroup
//	@Accept			json
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			id		path	int				true	"Group conversation ID"
//	@Param			body	body	GroupUpdateIn	true	"Group"
//	@Success		200
//	@Failure		400	{object}	Fail
//	@Failure		401	{object}	Fail
//	@Failure		403	{object}	Fail
//	@Failure		404	{object}	Fail
//	@Failure		500	{object}	Fail
//	@Router			/usr/api/v1/chat/group/{id} [put]
func UpdateGroup(c fiber.Ctx) error {
	viewer, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	id, err := internal.ParseID(c)
	if err != nil {
		return err
	}
	d, err := fext.BodyVarser[GroupUpdateIn](c)
	if err != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: err.Error()}
	}
	name := strings.TrimSpace(d.Name)
	if n := utf8.RuneCountInString(name); n < 1 || n > maxGroupName {
		return &fext.Fail{Code: internal.InvalidData, Message: "group name must be 1-60 characters"}
	}
	avatar := strings.TrimSpace(d.Avatar)
	var memberIDs []uint
	if err := orms.Transaction(db.Tx, func(tx *gorm.DB) error {
		if _, _, oerr := requireGroupOwner(tx, id, viewer); oerr != nil {
			return oerr
		}
		if avatar != "" && !orms.Exists[db.Media](tx.Where("user_id = ? AND url = ?", viewer, avatar)) {
			return &fext.Fail{Code: internal.InvalidData, Message: "avatar must be one of your uploaded media URLs"}
		}
		if err := orms.UpdatesByID[db.Conversation](tx, id, map[string]any{
			"name":   name,
			"avatar": avatar,
		}); err != nil {
			return &fext.Fail{Code: internal.UpdateFailed, System: err}
		}
		ids, merr := conversationMemberIDs(tx, id)
		if merr != nil {
			return &fext.Fail{Code: internal.OperationFailed, System: merr}
		}
		memberIDs = ids
		return nil
	}); err != nil {
		return err
	}
	notifyConversationChanged(id, memberIDs)
	return nil
}

// UpdateGroupAnnouncement godoc
//
//	@Summary		Update a group announcement
//	@Description	Owner or admin sets the group announcement, trimmed and limited to 1000 runes. Members receive conversation.changed.
//	@Tags			usrGroup
//	@ID				usrUpdateGroupAnnouncement
//	@Accept			json
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			id		path	int					true	"Group conversation ID"
//	@Param			body	body	GroupAnnouncementIn	true	"Announcement"
//	@Success		200
//	@Failure		400	{object}	Fail
//	@Failure		401	{object}	Fail
//	@Failure		403	{object}	Fail
//	@Failure		404	{object}	Fail
//	@Failure		500	{object}	Fail
//	@Router			/usr/api/v1/chat/group/{id}/announcement [put]
func UpdateGroupAnnouncement(c fiber.Ctx) error {
	viewer, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	id, err := internal.ParseID(c)
	if err != nil {
		return err
	}
	d, err := fext.BodyVarser[GroupAnnouncementIn](c)
	if err != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: err.Error()}
	}
	announcement := strings.TrimSpace(d.Announcement)
	if utf8.RuneCountInString(announcement) > maxGroupAnnounce {
		return &fext.Fail{Code: internal.InvalidData, Message: "announcement too long"}
	}
	var memberIDs []uint
	if err := orms.Transaction(db.Tx, func(tx *gorm.DB) error {
		if _, _, oerr := requireGroupOperator(tx, id, viewer); oerr != nil {
			return oerr
		}
		if err := orms.UpdatesByID[db.Conversation](tx, id, map[string]any{"announcement": announcement}); err != nil {
			return &fext.Fail{Code: internal.UpdateFailed, System: err}
		}
		ids, merr := conversationMemberIDs(tx, id)
		if merr != nil {
			return &fext.Fail{Code: internal.OperationFailed, System: merr}
		}
		memberIDs = ids
		return nil
	}); err != nil {
		return err
	}
	notifyConversationChanged(id, memberIDs)
	return nil
}

// UpdateGroupSettings godoc
//
//	@Summary		Update group management settings
//	@Description	Owner only. Toggle muting all plain members, restrict message recall to the owner and admins, or restrict message editing to the owner and admins. Members receive conversation.changed.
//	@Tags			usrGroup
//	@ID				usrUpdateGroupSettings
//	@Accept			json
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			id		path	int				true	"Group conversation ID"
//	@Param			body	body	GroupSettingsIn	true	"Group settings"
//	@Success		200
//	@Failure		400	{object}	Fail
//	@Failure		401	{object}	Fail
//	@Failure		403	{object}	Fail
//	@Failure		404	{object}	Fail
//	@Failure		500	{object}	Fail
//	@Router			/usr/api/v1/chat/group/{id}/settings [put]
func UpdateGroupSettings(c fiber.Ctx) error {
	viewer, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	id, err := internal.ParseID(c)
	if err != nil {
		return err
	}
	d, err := fext.BodyVarser[GroupSettingsIn](c)
	if err != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: err.Error()}
	}
	var memberIDs []uint
	if err := orms.Transaction(db.Tx, func(tx *gorm.DB) error {
		if _, _, oerr := requireGroupOwner(tx, id, viewer); oerr != nil {
			return oerr
		}
		if err := orms.UpdatesByID[db.Conversation](tx, id, map[string]any{
			"mute_all":     d.MuteAll,
			"recall_admin": d.RecallAdmin,
			"edit_admin":   d.EditAdmin,
		}); err != nil {
			return &fext.Fail{Code: internal.UpdateFailed, System: err}
		}
		ids, merr := conversationMemberIDs(tx, id)
		if merr != nil {
			return &fext.Fail{Code: internal.OperationFailed, System: merr}
		}
		memberIDs = ids
		return nil
	}); err != nil {
		return err
	}
	notifyConversationChanged(id, memberIDs)
	return nil
}

// AddGroupMembers godoc
//
//	@Summary		Add group members
//	@Description	Owner or admin adds current friends to the group. Already-present users are ignored; the group can hold at most 500 members.
//	@Tags			usrGroup
//	@ID				usrAddGroupMembers
//	@Accept			json
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			id		path	int				true	"Group conversation ID"
//	@Param			body	body	GroupMembersIn	true	"Members"
//	@Success		200
//	@Failure		400	{object}	Fail
//	@Failure		401	{object}	Fail
//	@Failure		403	{object}	Fail
//	@Failure		404	{object}	Fail
//	@Failure		409	{object}	Fail
//	@Failure		500	{object}	Fail
//	@Router			/usr/api/v1/chat/group/{id}/member [post]
func AddGroupMembers(c fiber.Ctx) error {
	viewer, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	id, err := internal.ParseID(c)
	if err != nil {
		return err
	}
	d, err := fext.BodyVarser[GroupMembersIn](c)
	if err != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: err.Error()}
	}
	requested, ok := dedupeUintIDs(d.UserIDs)
	if !ok {
		return &fext.Fail{Code: internal.InvalidData, Message: "invalid userIds"}
	}
	var added []uint
	if err := orms.Transaction(db.Tx, func(tx *gorm.DB) error {
		if _, _, oerr := requireGroupOperator(tx, id, viewer); oerr != nil {
			return oerr
		}
		current, merr := conversationMemberIDs(tx, id)
		if merr != nil {
			return &fext.Fail{Code: internal.OperationFailed, System: merr}
		}
		existing := make(map[uint]struct{}, len(current))
		for _, uid := range current {
			existing[uid] = struct{}{}
		}
		targets := make([]uint, 0, len(requested))
		for _, uid := range requested {
			if _, ok := existing[uid]; ok {
				continue
			}
			if !orms.Exists[db.User](tx.Where("id = ?", uid)) {
				return &fext.Fail{Code: internal.RecordNotFound, Status: fiber.StatusNotFound}
			}
			if !areFriends(tx, viewer, uid) {
				return &fext.Fail{Code: internal.FriendsRequired, Status: fiber.StatusForbidden, Message: "targets must be your friends"}
			}
			targets = append(targets, uid)
		}
		if len(current)+len(targets) > maxGroupMembers {
			return &fext.Fail{Code: internal.InvalidData, Status: fiber.StatusConflict, Message: "group is full"}
		}
		for _, uid := range targets {
			m := db.ConversationMember{ConversationID: id, UserID: uid, Role: "member"}
			if err := orms.Create(tx, &m); err != nil {
				return &fext.Fail{Code: internal.CreateFailed, System: err}
			}
			added = append(added, uid)
		}
		return nil
	}); err != nil {
		return err
	}
	notifyConversationChanged(id, added)
	return nil
}

// RemoveGroupMember godoc
//
//	@Summary		Remove a group member
//	@Description	Owner or admin removes a member. Admins may only remove plain members and cannot remove the owner or other admins; the owner cannot remove themselves here.
//	@Tags			usrGroup
//	@ID				usrRemoveGroupMember
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			id		path	int	true	"Group conversation ID"
//	@Param			userId	path	int	true	"Member user ID"
//	@Success		200
//	@Failure		400	{object}	Fail
//	@Failure		401	{object}	Fail
//	@Failure		403	{object}	Fail
//	@Failure		404	{object}	Fail
//	@Failure		409	{object}	Fail
//	@Failure		500	{object}	Fail
//	@Router			/usr/api/v1/chat/group/{id}/member/{userId} [delete]
func RemoveGroupMember(c fiber.Ctx) error {
	viewer, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	id, err := internal.ParseID(c)
	if err != nil {
		return err
	}
	targetID, err := internal.ParseID(c, "userId")
	if err != nil {
		return err
	}
	if err := orms.Transaction(db.Tx, func(tx *gorm.DB) error {
		_, operator, oerr := requireGroupOperator(tx, id, viewer)
		if oerr != nil {
			return oerr
		}
		target, terr := orms.First[db.ConversationMember](tx, "conversation_id = ? AND user_id = ?", id, targetID)
		if terr != nil {
			if terr == gorm.ErrRecordNotFound {
				return &fext.Fail{Code: internal.RecordNotFound, Status: fiber.StatusNotFound}
			}
			return &fext.Fail{Code: internal.OperationFailed, System: terr}
		}
		if operator.Role == "admin" && target.Role != "member" {
			return &fext.Fail{Code: internal.GroupOwnerRequired, Status: fiber.StatusForbidden, Message: "admins can only remove plain members"}
		}
		if target.UserID == viewer {
			return &fext.Fail{Code: internal.InvalidData, Status: fiber.StatusConflict, Message: "owner cannot remove themselves here"}
		}
		if target.Role == "owner" {
			return &fext.Fail{Code: internal.GroupOwnerRequired, Status: fiber.StatusForbidden, Message: "the owner cannot be removed"}
		}
		if err := tx.Where("conversation_id = ? AND user_id = ?", id, targetID).Delete(&db.ConversationMember{}).Error; err != nil {
			return &fext.Fail{Code: internal.RemoveFailed, System: err}
		}
		return nil
	}); err != nil {
		return err
	}
	notifyConversationRemoved(id, []uint{targetID})
	remaining, _ := conversationMemberIDs(db.Tx, id)
	notifyConversationChanged(id, remaining)
	return nil
}

// SetGroupMemberRole godoc
//
//	@Summary		Change a group member's role
//	@Description	Owner only. Promote a member to admin or demote an admin to member. The owner's own role cannot be changed here.
//	@Tags			usrGroup
//	@ID				usrSetGroupMemberRole
//	@Accept			json
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			id		path	int			true	"Group conversation ID"
//	@Param			userId	path	int			true	"Member user ID"
//	@Param			body	body	GroupRoleIn	true	"Role"
//	@Success		200
//	@Failure		400	{object}	Fail
//	@Failure		401	{object}	Fail
//	@Failure		403	{object}	Fail
//	@Failure		404	{object}	Fail
//	@Failure		409	{object}	Fail
//	@Failure		500	{object}	Fail
//	@Router			/usr/api/v1/chat/group/{id}/member/{userId}/role [put]
func SetGroupMemberRole(c fiber.Ctx) error {
	viewer, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	id, err := internal.ParseID(c)
	if err != nil {
		return err
	}
	targetID, err := internal.ParseID(c, "userId")
	if err != nil {
		return err
	}
	d, err := fext.BodyVarser[GroupRoleIn](c)
	if err != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: err.Error()}
	}
	if d.Role != "admin" && d.Role != "member" {
		return &fext.Fail{Code: internal.InvalidData, Message: "role must be admin or member"}
	}
	var memberIDs []uint
	if err := orms.Transaction(db.Tx, func(tx *gorm.DB) error {
		conv, _, oerr := requireGroupOwner(tx, id, viewer)
		if oerr != nil {
			return oerr
		}
		if targetID == conv.OwnerID {
			return &fext.Fail{Code: internal.InvalidData, Status: fiber.StatusConflict, Message: "cannot change the owner's role"}
		}
		if !orms.Exists[db.ConversationMember](tx.Where("conversation_id = ? AND user_id = ?", id, targetID)) {
			return &fext.Fail{Code: internal.RecordNotFound, Status: fiber.StatusNotFound}
		}
		if err := tx.Model(&db.ConversationMember{}).
			Where("conversation_id = ? AND user_id = ?", id, targetID).
			Updates(map[string]any{"role": d.Role, "tag": ""}).Error; err != nil {
			return &fext.Fail{Code: internal.UpdateFailed, System: err}
		}
		ids, merr := conversationMemberIDs(tx, id)
		if merr != nil {
			return &fext.Fail{Code: internal.OperationFailed, System: merr}
		}
		memberIDs = ids
		return nil
	}); err != nil {
		return err
	}
	notifyConversationChanged(id, memberIDs)
	return nil
}

// SetGroupMemberTag godoc
//
//	@Summary		Set a group member's tag
//	@Description	Owner or admin sets a short custom tag on a plain member (admins and the owner carry role tags). Trimmed to at most 20 runes; empty clears the tag.
//	@Tags			usrGroup
//	@ID				usrSetGroupMemberTag
//	@Accept			json
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			id		path	int			true	"Group conversation ID"
//	@Param			userId	path	int			true	"Member user ID"
//	@Param			body	body	GroupTagIn	true	"Tag"
//	@Success		200
//	@Failure		400	{object}	Fail
//	@Failure		401	{object}	Fail
//	@Failure		403	{object}	Fail
//	@Failure		404	{object}	Fail
//	@Failure		409	{object}	Fail
//	@Failure		500	{object}	Fail
//	@Router			/usr/api/v1/chat/group/{id}/member/{userId}/tag [put]
func SetGroupMemberTag(c fiber.Ctx) error {
	viewer, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	id, err := internal.ParseID(c)
	if err != nil {
		return err
	}
	targetID, err := internal.ParseID(c, "userId")
	if err != nil {
		return err
	}
	d, err := fext.BodyVarser[GroupTagIn](c)
	if err != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: err.Error()}
	}
	tag := strings.TrimSpace(d.Tag)
	if utf8.RuneCountInString(tag) > maxGroupTag {
		return &fext.Fail{Code: internal.InvalidData, Message: "tag must be at most 20 characters"}
	}
	var memberIDs []uint
	if err := orms.Transaction(db.Tx, func(tx *gorm.DB) error {
		if _, _, oerr := requireGroupOperator(tx, id, viewer); oerr != nil {
			return oerr
		}
		target, terr := orms.First[db.ConversationMember](tx, "conversation_id = ? AND user_id = ?", id, targetID)
		if terr != nil {
			if terr == gorm.ErrRecordNotFound {
				return &fext.Fail{Code: internal.RecordNotFound, Status: fiber.StatusNotFound}
			}
			return &fext.Fail{Code: internal.OperationFailed, System: terr}
		}
		if target.Role != "member" {
			return &fext.Fail{Code: internal.InvalidData, Status: fiber.StatusConflict, Message: "only members can have custom tags"}
		}
		if err := tx.Model(&db.ConversationMember{}).
			Where("conversation_id = ? AND user_id = ?", id, targetID).
			Update("tag", tag).Error; err != nil {
			return &fext.Fail{Code: internal.UpdateFailed, System: err}
		}
		ids, merr := conversationMemberIDs(tx, id)
		if merr != nil {
			return &fext.Fail{Code: internal.OperationFailed, System: merr}
		}
		memberIDs = ids
		return nil
	}); err != nil {
		return err
	}
	notifyConversationChanged(id, memberIDs)
	return nil
}

// TransferGroupOwner godoc
//
//	@Summary		Transfer group ownership
//	@Description	Owner only. Promotes a member to owner and demotes the previous owner to admin.
//	@Tags			usrGroup
//	@ID				usrTransferGroupOwner
//	@Accept			json
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			id		path	int				true	"Group conversation ID"
//	@Param			body	body	GroupOwnerIn	true	"New owner"
//	@Success		200
//	@Failure		400	{object}	Fail
//	@Failure		401	{object}	Fail
//	@Failure		403	{object}	Fail
//	@Failure		404	{object}	Fail
//	@Failure		409	{object}	Fail
//	@Failure		500	{object}	Fail
//	@Router			/usr/api/v1/chat/group/{id}/owner [put]
func TransferGroupOwner(c fiber.Ctx) error {
	viewer, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	id, err := internal.ParseID(c)
	if err != nil {
		return err
	}
	d, err := fext.BodyVarser[GroupOwnerIn](c)
	if err != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: err.Error()}
	}
	if d.UserID == viewer {
		return &fext.Fail{Code: internal.InvalidData, Message: "already the owner"}
	}
	var memberIDs []uint
	if err := orms.Transaction(db.Tx, func(tx *gorm.DB) error {
		if _, _, oerr := requireGroupOwner(tx, id, viewer); oerr != nil {
			return oerr
		}
		if !orms.Exists[db.ConversationMember](tx.Where("conversation_id = ? AND user_id = ?", id, d.UserID)) {
			return &fext.Fail{Code: internal.RecordNotFound, Status: fiber.StatusNotFound, Message: "target is not a group member"}
		}
		if err := orms.UpdatesByID[db.Conversation](tx, id, map[string]any{"owner_id": d.UserID}); err != nil {
			return &fext.Fail{Code: internal.UpdateFailed, System: err}
		}
		if err := tx.Model(&db.ConversationMember{}).
			Where("conversation_id = ? AND user_id = ?", id, d.UserID).
			Update("role", "owner").Error; err != nil {
			return &fext.Fail{Code: internal.UpdateFailed, System: err}
		}
		if err := tx.Model(&db.ConversationMember{}).
			Where("conversation_id = ? AND user_id = ?", id, viewer).
			Update("role", "admin").Error; err != nil {
			return &fext.Fail{Code: internal.UpdateFailed, System: err}
		}
		ids, merr := conversationMemberIDs(tx, id)
		if merr != nil {
			return &fext.Fail{Code: internal.OperationFailed, System: merr}
		}
		memberIDs = ids
		return nil
	}); err != nil {
		return err
	}
	notifyConversationChanged(id, memberIDs)
	return nil
}

// LeaveGroup godoc
//
//	@Summary		Leave a group
//	@Description	Leave a group. The owner must transfer ownership or dissolve the group first (409). Removal sends conversation.removed to the leaver.
//	@Tags			usrGroup
//	@ID				usrLeaveGroup
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			id	path	int	true	"Group conversation ID"
//	@Success		200
//	@Failure		400	{object}	Fail
//	@Failure		401	{object}	Fail
//	@Failure		403	{object}	Fail
//	@Failure		404	{object}	Fail
//	@Failure		409	{object}	Fail
//	@Failure		500	{object}	Fail
//	@Router			/usr/api/v1/chat/group/{id}/leave [post]
func LeaveGroup(c fiber.Ctx) error {
	viewer, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	id, err := internal.ParseID(c)
	if err != nil {
		return err
	}
	var remaining []uint
	if err := orms.Transaction(db.Tx, func(tx *gorm.DB) error {
		conv, m, oerr := requireGroupMember(tx, id, viewer)
		if oerr != nil {
			return oerr
		}
		if conv.OwnerID == viewer || m.Role == "owner" {
			return &fext.Fail{Code: internal.InvalidData, Status: fiber.StatusConflict, Message: "transfer ownership or dissolve the group before leaving"}
		}
		if err := tx.Where("conversation_id = ? AND user_id = ?", id, viewer).Delete(&db.ConversationMember{}).Error; err != nil {
			return &fext.Fail{Code: internal.RemoveFailed, System: err}
		}
		ids, merr := conversationMemberIDs(tx, id)
		if merr == nil {
			remaining = ids
		}
		return nil
	}); err != nil {
		return err
	}
	notifyConversationRemoved(id, []uint{viewer})
	notifyConversationChanged(id, remaining)
	return nil
}

// RotateGroupCode godoc
//
//	@Summary		Rotate the group invite code
//	@Description	Owner only. Generates a new invite code and returns it.
//	@Tags			usrGroup
//	@ID				usrRotateGroupCode
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			id	path		int	true	"Group conversation ID"
//	@Success		200	{object}	InviteCodeOut
//	@Failure		400	{object}	Fail
//	@Failure		401	{object}	Fail
//	@Failure		403	{object}	Fail
//	@Failure		404	{object}	Fail
//	@Failure		500	{object}	Fail
//	@Router			/usr/api/v1/chat/group/{id}/code [post]
func RotateGroupCode(c fiber.Ctx) error {
	viewer, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	id, err := internal.ParseID(c)
	if err != nil {
		return err
	}
	var code string
	var memberIDs []uint
	if err := orms.Transaction(db.Tx, func(tx *gorm.DB) error {
		if _, _, oerr := requireGroupOwner(tx, id, viewer); oerr != nil {
			return oerr
		}
		fresh, cerr := freshInviteCode(tx)
		if cerr != nil {
			return cerr
		}
		code = fresh
		if err := orms.UpdatesByID[db.Conversation](tx, id, map[string]any{"invite_code": code}); err != nil {
			return &fext.Fail{Code: internal.UpdateFailed, System: err}
		}
		ids, merr := conversationMemberIDs(tx, id)
		if merr == nil {
			memberIDs = ids
		}
		return nil
	}); err != nil {
		return err
	}
	notifyConversationChanged(id, memberIDs)
	return c.JSON(InviteCodeOut{InviteCode: code})
}

// JoinGroup godoc
//
//	@Summary		Join a group by invite code
//	@Description	Join a group using its invite code. Already being a member is idempotent; a full group returns 409.
//	@Tags			usrGroup
//	@ID				usrJoinGroup
//	@Accept			json
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			body	body		GroupJoinIn	true	"Invite code"
//	@Success		200		{object}	ConversationDetail
//	@Failure		400		{object}	Fail
//	@Failure		401		{object}	Fail
//	@Failure		404		{object}	Fail
//	@Failure		409		{object}	Fail
//	@Failure		500		{object}	Fail
//	@Router			/usr/api/v1/chat/group/join [post]
func JoinGroup(c fiber.Ctx) error {
	viewer, claimErr := internal.ClaimsID(&jwt, c)
	if claimErr != nil {
		return claimErr
	}
	d, bodyErr := fext.BodyVarser[GroupJoinIn](c)
	if bodyErr != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: bodyErr.Error()}
	}
	code := strings.TrimSpace(d.Code)
	if code == "" {
		return &fext.Fail{Code: internal.InvalidData, Message: "code is required"}
	}
	var convID uint
	if err := orms.Transaction(db.Tx, func(tx *gorm.DB) error {
		conv, ferr := orms.First[db.Conversation](tx, "invite_code = ? AND type = ?", code, "group")
		if ferr != nil {
			if ferr == gorm.ErrRecordNotFound {
				return &fext.Fail{Code: internal.RecordNotFound, Status: fiber.StatusNotFound, Message: "invalid invite code"}
			}
			return &fext.Fail{Code: internal.OperationFailed, System: ferr}
		}
		convID = conv.ID
		if orms.Exists[db.ConversationMember](tx.Where("conversation_id = ? AND user_id = ?", conv.ID, viewer)) {
			return nil
		}
		current, merr := conversationMemberIDs(tx, conv.ID)
		if merr != nil {
			return &fext.Fail{Code: internal.OperationFailed, System: merr}
		}
		if len(current) >= maxGroupMembers {
			return &fext.Fail{Code: internal.InvalidData, Status: fiber.StatusConflict, Message: "group is full"}
		}
		m := db.ConversationMember{ConversationID: conv.ID, UserID: viewer, Role: "member"}
		if err := orms.Create(tx, &m); err != nil {
			return &fext.Fail{Code: internal.CreateFailed, System: err}
		}
		return nil
	}); err != nil {
		return err
	}
	memberIDs, merr := conversationMemberIDs(db.Tx, convID)
	if merr == nil {
		notifyConversationChanged(convID, memberIDs)
	}
	detail, err := loadConversationDetail(db.Tx, viewer, convID)
	if err != nil {
		return err
	}
	return c.JSON(detail)
}

// DissolveGroup godoc
//
//	@Summary		Dissolve a group
//	@Description	Owner only. Deletes the group, its members, messages, entities and attachment files, and notifies former members with conversation.removed.
//	@Tags			usrGroup
//	@ID				usrDissolveGroup
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			id	path	int	true	"Group conversation ID"
//	@Success		200
//	@Failure		400	{object}	Fail
//	@Failure		401	{object}	Fail
//	@Failure		403	{object}	Fail
//	@Failure		404	{object}	Fail
//	@Failure		500	{object}	Fail
//	@Router			/usr/api/v1/chat/group/{id} [delete]
func DissolveGroup(c fiber.Ctx) error {
	viewer, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	id, err := internal.ParseID(c)
	if err != nil {
		return err
	}
	var (
		memberIDs   []uint
		attachments []db.Attachment
	)
	if err := orms.Transaction(db.Tx, func(tx *gorm.DB) error {
		if _, _, oerr := requireGroupOwner(tx, id, viewer); oerr != nil {
			return oerr
		}
		ids, merr := conversationMemberIDs(tx, id)
		if merr != nil {
			return &fext.Fail{Code: internal.OperationFailed, System: merr}
		}
		memberIDs = ids
		var msgIDs []uint
		if err := tx.Model(&db.Message{}).Where("conversation_id = ?", id).Pluck("id", &msgIDs).Error; err != nil {
			return &fext.Fail{Code: internal.RemoveFailed, System: err}
		}
		if len(msgIDs) > 0 {
			rows, ferr := orms.Find[db.Attachment](tx, "message_id IN ?", msgIDs)
			if ferr != nil {
				return &fext.Fail{Code: internal.RemoveFailed, System: ferr}
			}
			attachments = rows
			if err := tx.Where("message_id IN ?", msgIDs).Delete(&db.Attachment{}).Error; err != nil {
				return &fext.Fail{Code: internal.RemoveFailed, System: err}
			}
			if err := tx.Where("message_id IN ?", msgIDs).Delete(&db.MessageEntity{}).Error; err != nil {
				return &fext.Fail{Code: internal.RemoveFailed, System: err}
			}
		}
		if err := tx.Where("conversation_id = ?", id).Delete(&db.Message{}).Error; err != nil {
			return &fext.Fail{Code: internal.RemoveFailed, System: err}
		}
		if err := tx.Where("conversation_id = ?", id).Delete(&db.ConversationMember{}).Error; err != nil {
			return &fext.Fail{Code: internal.RemoveFailed, System: err}
		}
		if err := tx.Delete(&db.Conversation{}, id).Error; err != nil {
			return &fext.Fail{Code: internal.RemoveFailed, System: err}
		}
		return nil
	}); err != nil {
		return err
	}
	for i := range attachments {
		if err := attachments[i].RemoveFile(); err != nil {
			log.Warn("remove dissolved group attachment file: ", err)
		}
	}
	notifyConversationRemoved(id, memberIDs)
	return nil
}
