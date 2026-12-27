package usr

import (
	"cmp"
	"errors"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/log"
	"github.com/google/uuid"
	"github.com/natholdallas/natools4go/fext"
	"github.com/natholdallas/natools4go/orms"
	"github.com/natholdallas/natools4go/rands"
	"gorm.io/gorm"

	"tarot/internal/conf"
	"tarot/internal/db"
	"tarot/internal/realtime"
	"tarot/internal/srv/internal"
)

const (
	recallWindow  = 2 * time.Minute
	maxTextUnits  = 4096
	maxEntities   = 100
	maxMessageAtt = 9
)

var entityTypes = map[string]bool{
	"bold":          true,
	"italic":        true,
	"underline":     true,
	"strikethrough": true,
	"spoiler":       true,
	"code":          true,
	"pre":           true,
	"quote":         true,
	"link":          true,
	"mention":       true,
}

// parseMentionTarget extracts the mentioned user ID from a `user:<id>` URL.
func parseMentionTarget(raw string) (uint, bool) {
	if !strings.HasPrefix(raw, "user:") {
		return 0, false
	}
	rest := strings.TrimPrefix(raw, "user:")
	if rest == "" || len(rest) > 20 {
		return 0, false
	}
	n, err := strconv.ParseUint(rest, 10, 64)
	if err != nil || n == 0 || uint64(uint(n)) != n {
		return 0, false
	}
	return uint(n), true
}

// ---- DTOs ----

type LastMessagePreview struct {
	ID         uint       `json:"id"`
	SenderID   uint       `json:"senderId"`
	Kind       string     `json:"kind"`
	Text       string     `json:"text"`
	RecalledAt *time.Time `json:"recalledAt" extensions:"x-nullable"`
	EditedAt   *time.Time `json:"editedAt" extensions:"x-nullable"`
	CreatedAt  time.Time  `json:"createdAt"`
} //	@name	UsrLastMessagePreview

type ConversationGroupInfo struct {
	OwnerID      uint   `json:"ownerId"`
	Role         string `json:"role"`
	MemberCount  int    `json:"memberCount"`
	Announcement string `json:"announcement"`
	InviteCode   string `json:"inviteCode"`
	MuteAll      bool   `json:"muteAll"`
	RecallAdmin  bool   `json:"recallAdmin"`
	EditAdmin    bool   `json:"editAdmin"`
} //	@name	UsrConversationGroupInfo

type ConversationItem struct {
	ID            uint                   `json:"id"`
	Type          string                 `json:"type"`
	Title         string                 `json:"title"`
	Avatar        string                 `json:"avatar"`
	Peer          *PublicUser            `json:"peer" extensions:"x-nullable"`
	Group         *ConversationGroupInfo `json:"group" extensions:"x-nullable"`
	LastMessage   *LastMessagePreview    `json:"lastMessage" extensions:"x-nullable"`
	UnreadCount   int64                  `json:"unreadCount"`
	Pinned        bool                   `json:"pinned"`
	Muted         bool                   `json:"muted"`
	LastMessageAt *time.Time             `json:"lastMessageAt" extensions:"x-nullable"`
} //	@name	UsrConversation

type ConversationsPage struct {
	Total   int64              `json:"total"`
	Page    int64              `json:"page"`
	Content []ConversationItem `json:"content"`
} //	@name	UsrConversationsPage

type ConversationMemberItem struct {
	User              PublicUser `json:"user"`
	Role              string     `json:"role"`
	Tag               string     `json:"tag"`
	JoinedAt          time.Time  `json:"joinedAt"`
	LastReadMessageID uint       `json:"lastReadMessageId"`
} //	@name	UsrConversationMember

type ConversationDetail struct {
	ID            uint                     `json:"id"`
	Type          string                   `json:"type"`
	Title         string                   `json:"title"`
	Avatar        string                   `json:"avatar"`
	Peer          *PublicUser              `json:"peer" extensions:"x-nullable"`
	Group         *ConversationGroupInfo   `json:"group" extensions:"x-nullable"`
	Role          string                   `json:"role"`
	Members       []ConversationMemberItem `json:"members"`
	Pinned        bool                     `json:"pinned"`
	Muted         bool                     `json:"muted"`
	LastMessageAt *time.Time               `json:"lastMessageAt" extensions:"x-nullable"`
} //	@name	UsrConversationDetail

type MessageEntityDTO struct {
	Type   string `json:"type"`
	Offset int    `json:"offset"`
	Length int    `json:"length"`
	URL    string `json:"url"`
} //	@name	UsrMessageEntity

type AttachmentDTO struct {
	ID         uint   `json:"id"`
	Kind       string `json:"kind"`
	Name       string `json:"name"`
	MIME       string `json:"mime"`
	Size       int64  `json:"size"`
	DurationMs int64  `json:"durationMs"`
	Width      int    `json:"width"`
	Height     int    `json:"height"`
	URL        string `json:"url"`
	Position   int    `json:"position"`
} //	@name	UsrAttachment

type ReplyAttachment struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
} //	@name	UsrReplyAttachment

type MessageReply struct {
	ID          uint              `json:"id"`
	SenderID    uint              `json:"senderId"`
	Sender      *MessageSender    `json:"sender" extensions:"x-nullable"`
	Kind        string            `json:"kind"`
	Text        string            `json:"text"`
	RecalledAt  *time.Time        `json:"recalledAt" extensions:"x-nullable"`
	Sticker     *StickerDTO       `json:"sticker" extensions:"x-nullable"`
	Attachments []ReplyAttachment `json:"attachments"`
} //	@name	UsrMessageReply

type GroupInvitationDTO struct {
	ID          uint       `json:"id"`
	Status      string     `json:"status"`
	GroupID     uint       `json:"groupId"`
	GroupTitle  string     `json:"groupTitle"`
	GroupAvatar string     `json:"groupAvatar"`
	MemberCount int        `json:"memberCount"`
	InviterID   uint       `json:"inviterId"`
	InviteeID   uint       `json:"inviteeId"`
	RespondedAt *time.Time `json:"respondedAt" extensions:"x-nullable"`
} //	@name	UsrGroupInvitation

type MessageDTO struct {
	ID             uint                `json:"id"`
	ConversationID uint                `json:"conversationId"`
	SenderID       uint                `json:"senderId"`
	Sender         *MessageSender      `json:"sender" extensions:"x-nullable"`
	Kind           string              `json:"kind"`
	Text           string              `json:"text"`
	Entities       []MessageEntityDTO  `json:"entities"`
	Attachments    []AttachmentDTO     `json:"attachments"`
	Sticker        *StickerDTO         `json:"sticker" extensions:"x-nullable"`
	ReplyTo        *MessageReply       `json:"replyTo" extensions:"x-nullable"`
	Invitation     *GroupInvitationDTO `json:"invitation" extensions:"x-nullable"`
	ClientID       string              `json:"clientId"`
	RecalledAt     *time.Time          `json:"recalledAt" extensions:"x-nullable"`
	EditedAt       *time.Time          `json:"editedAt" extensions:"x-nullable"`
	CreatedAt      time.Time           `json:"createdAt"`
} //	@name	UsrMessage

type MessageHistory struct {
	Content      []MessageDTO `json:"content"`
	HasMore      bool         `json:"hasMore"`
	HasMoreNewer bool         `json:"hasMoreNewer"`
} //	@name	UsrMessageHistory

type MessageEntityIn struct {
	Type   string `json:"type"`
	Offset int    `json:"offset"`
	Length int    `json:"length"`
	URL    string `json:"url"`
} //	@name	UsrMessageEntityIn

type MessageIn struct {
	ClientID         string            `json:"clientId" validate:"required,max=64"`
	Text             string            `json:"text"`
	Entities         []MessageEntityIn `json:"entities"`
	AttachmentIDs    []uint            `json:"attachmentIds"`
	StickerID        uint              `json:"stickerId"`
	ReplyToMessageID uint              `json:"replyToMessageId"`
} //	@name	UsrMessageIn

type PrivateConversationIn struct {
	UserID uint `json:"userId" validate:"required,gt=0"`
} //	@name	UsrPrivateConversationIn

type MessageReadIn struct {
	MessageID uint `json:"messageId" validate:"required,gt=0"`
} //	@name	UsrMessageReadIn

type ConversationPreferenceIn struct {
	Pinned bool `json:"pinned"`
	Muted  bool `json:"muted"`
} //	@name	UsrConversationPreferenceIn

type MessageHistoryQueries struct {
	Before uint `query:"before"`
	After  uint `query:"after"`
	Around uint `query:"around"`
	Limit  int  `query:"limit"`
} //	@name	UsrMessageHistoryQueries

type MessageEditIn struct {
	Text     string            `json:"text"`
	Entities []MessageEntityIn `json:"entities"`
} //	@name	UsrMessageEditIn

type ForwardIn struct {
	MessageIDs     []uint `json:"messageIds" validate:"required"`
	ConversationID uint   `json:"conversationId" validate:"required,gt=0"`
} //	@name	UsrForwardIn

type MessageForwardOut struct {
	Content []MessageDTO `json:"content"`
} //	@name	UsrMessageForwardOut

type MessageSearchQueries struct {
	Q        string `query:"q"`
	Category string `query:"category"`
	Page     int    `query:"page"`
	Size     int    `query:"size"`
} //	@name	UsrMessageSearchQueries

type MessageSearchPage struct {
	Total   int64        `json:"total"`
	Page    int64        `json:"page"`
	Content []MessageDTO `json:"content"`
} //	@name	UsrMessageSearchPage

// ---- List + detail helpers ----

// buildConversationItem assembles one list row from preloaded maps.
func buildConversationItem(
	viewer uint,
	conv db.Conversation,
	members []db.ConversationMember,
	users map[uint]db.User,
	last *db.Message,
	unread int64,
) ConversationItem {
	item := ConversationItem{
		ID:            conv.ID,
		Type:          conv.Type,
		Title:         conv.Name,
		Avatar:        conv.Avatar,
		UnreadCount:   unread,
		LastMessageAt: conv.LastMessageAt,
	}
	role := "member"
	var peerID uint
	for i := range members {
		if members[i].UserID == viewer {
			role = members[i].Role
			item.Pinned = members[i].Pinned
			item.Muted = members[i].Muted
		} else if conv.Type == "private" {
			peerID = members[i].UserID
		}
	}
	if conv.Type == "private" {
		if u, ok := users[peerID]; ok {
			pu := publicUser(u)
			item.Peer = &pu
			item.Title = displayName(u)
			item.Avatar = u.Avatar
		} else {
			item.Title = "未知用户"
			item.Avatar = ""
		}
	} else {
		if item.Title == "" {
			item.Title = "群聊"
		}
		item.Group = &ConversationGroupInfo{
			OwnerID:      conv.OwnerID,
			Role:         role,
			MemberCount:  len(members),
			Announcement: conv.Announcement,
			InviteCode:   derefString(conv.InviteCode),
			MuteAll:      conv.MuteAll,
			RecallAdmin:  conv.RecallAdmin,
			EditAdmin:    conv.EditAdmin,
		}
	}
	if last != nil {
		preview := LastMessagePreview{
			ID:         last.ID,
			SenderID:   last.SenderID,
			Kind:       last.Kind,
			Text:       last.Text,
			RecalledAt: last.RecalledAt,
			EditedAt:   last.EditedAt,
			CreatedAt:  last.CreatedAt,
		}
		if last.RecalledAt != nil {
			preview.Text = ""
		}
		item.LastMessage = &preview
	}
	return item
}

func derefString(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// ListConversations godoc
//
//	@Summary		List my conversations
//	@Description	List the signed-in user's conversations ordered by last activity, with last message preview, unread count, peer or group info.
//	@Tags			usrChat
//	@ID				usrListConversations
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			page	query		int	false	"Page number, starting at 1"
//	@Param			size	query		int	false	"Page size, 1-100 (default 20)"
//	@Success		200		{object}	ConversationsPage
//	@Failure		400		{object}	Fail
//	@Failure		401		{object}	Fail
//	@Failure		500		{object}	Fail
//	@Router			/usr/api/v1/chat/conversation [get]
func ListConversations(c fiber.Ctx) error {
	viewer, claimErr := internal.ClaimsID(&jwt, c)
	if claimErr != nil {
		return claimErr
	}
	q, qErr := fext.QueryParser[orms.Pagination](c)
	if qErr != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: qErr.Error()}
	}
	page := clampPage(q.Page)
	size := clampSize(q.Size)
	var total int64
	if err := db.Tx.Model(&db.ConversationMember{}).Where("user_id = ? AND hidden = ?", viewer, false).Count(&total).Error; err != nil {
		return &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	var convs []db.Conversation
	if err := db.Tx.Model(&db.Conversation{}).
		Joins("JOIN conversation_members m ON m.conversation_id = conversations.id AND m.user_id = ? AND m.hidden = ?", viewer, false).
		Order("m.pinned DESC").
		Order("COALESCE(conversations.last_message_at, conversations.created_at) DESC").
		Order("conversations.id DESC").
		Offset((page - 1) * size).
		Limit(size).
		Find(&convs).Error; err != nil {
		return &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	if len(convs) == 0 {
		return c.JSON(ConversationsPage{Total: total, Page: totalPages(total, size), Content: []ConversationItem{}})
	}
	convIDs := make([]uint, 0, len(convs))
	for i := range convs {
		convIDs = append(convIDs, convs[i].ID)
	}
	content, err := loadConversationItems(db.Tx, viewer, convIDs)
	if err != nil {
		return err
	}
	return c.JSON(ConversationsPage{Total: total, Page: totalPages(total, size), Content: content})
}

// loadConversationItems assembles list rows for convIDs ordered by activity
// with last-message preview, unread count and peer or group info. List and
// incremental sync share it so both produce identical DTOs.
func loadConversationItems(tx *gorm.DB, viewer uint, convIDs []uint) ([]ConversationItem, error) {
	content := make([]ConversationItem, 0, len(convIDs))
	if len(convIDs) == 0 {
		return content, nil
	}
	var convs []db.Conversation
	if err := tx.Model(&db.Conversation{}).
		Joins("JOIN conversation_members m ON m.conversation_id = conversations.id AND m.user_id = ? AND m.hidden = ?", viewer, false).
		Where("conversations.id IN ?", convIDs).
		Order("m.pinned DESC").
		Order("COALESCE(conversations.last_message_at, conversations.created_at) DESC").
		Order("conversations.id DESC").
		Find(&convs).Error; err != nil {
		return nil, &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	if len(convs) == 0 {
		return content, nil
	}
	listed := make([]uint, 0, len(convs))
	for i := range convs {
		listed = append(listed, convs[i].ID)
	}
	var members []db.ConversationMember
	if err := tx.Where("conversation_id IN ?", listed).Order("id ASC").Find(&members).Error; err != nil {
		return nil, &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	membersByConv := map[uint][]db.ConversationMember{}
	peerIDs := []uint{}
	for i := range members {
		membersByConv[members[i].ConversationID] = append(membersByConv[members[i].ConversationID], members[i])
	}
	for i := range convs {
		if convs[i].Type != "private" {
			continue
		}
		for _, m := range membersByConv[convs[i].ID] {
			if m.UserID != viewer {
				peerIDs = append(peerIDs, m.UserID)
			}
		}
	}
	users, usersErr := loadUsersTx(tx, peerIDs)
	if usersErr != nil {
		return nil, &fext.Fail{Code: internal.OperationFailed, System: usersErr}
	}
	// Last message per conversation: one grouped MAX(id) subquery, excluding
	// messages the viewer deleted from their own history.
	lastSub := tx.Table("messages AS lm").
		Select("MAX(lm.id)").
		Where("lm.conversation_id IN ?", listed).
		Where("NOT EXISTS (SELECT 1 FROM message_deletions md WHERE md.message_id = lm.id AND md.user_id = ?)", viewer).
		Group("lm.conversation_id")
	var lastMsgs []db.Message
	if err := tx.Where(
		"conversation_id IN ? AND id IN (?)", listed, lastSub,
	).Find(&lastMsgs).Error; err != nil {
		return nil, &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	lastByConv := make(map[uint]*db.Message, len(lastMsgs))
	for i := range lastMsgs {
		lastByConv[lastMsgs[i].ConversationID] = &lastMsgs[i]
	}
	// Unread counts: one grouped join query across all listed conversations.
	type unreadRow struct {
		ConversationID uint  `gorm:"column:conversation_id"`
		Count          int64 `gorm:"column:count"`
	}
	var unreadRows []unreadRow
	if err := tx.Table("messages AS m").
		Select("m.conversation_id AS conversation_id, COUNT(*) AS count").
		Joins("JOIN conversation_members cm ON cm.conversation_id = m.conversation_id AND cm.user_id = ?", viewer).
		Where("m.conversation_id IN ? AND m.id > cm.last_read_message_id AND m.created_at >= cm.created_at AND m.sender_id <> ?", listed, viewer).
		Where("NOT EXISTS (SELECT 1 FROM message_deletions md WHERE md.message_id = m.id AND md.user_id = ?)", viewer).
		Group("m.conversation_id").
		Scan(&unreadRows).Error; err != nil {
		return nil, &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	unreadByConv := make(map[uint]int64, len(unreadRows))
	for i := range unreadRows {
		unreadByConv[unreadRows[i].ConversationID] = unreadRows[i].Count
	}
	for i := range convs {
		content = append(content, buildConversationItem(
			viewer, convs[i], membersByConv[convs[i].ID], users, lastByConv[convs[i].ID], unreadByConv[convs[i].ID],
		))
	}
	return content, nil
}

// loadConversationDetail assembles the detail DTO for a member.
func loadConversationDetail(tx *gorm.DB, viewer, convID uint) (ConversationDetail, error) {
	conv, convErr := orms.First[db.Conversation](tx, convID)
	if convErr != nil {
		if convErr == gorm.ErrRecordNotFound {
			return ConversationDetail{}, &fext.Fail{Code: internal.RecordNotFound, Status: fiber.StatusNotFound}
		}
		return ConversationDetail{}, &fext.Fail{Code: internal.OperationFailed, System: convErr}
	}
	self, selfErr := membership(tx, convID, viewer)
	if selfErr != nil {
		return ConversationDetail{}, selfErr
	}
	var members []db.ConversationMember
	if err := tx.Where("conversation_id = ?", convID).Order("id ASC").Find(&members).Error; err != nil {
		return ConversationDetail{}, &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	memberIDs := make([]uint, 0, len(members))
	for i := range members {
		memberIDs = append(memberIDs, members[i].UserID)
	}
	users, usersErr := loadUsersTx(tx, memberIDs)
	if usersErr != nil {
		return ConversationDetail{}, &fext.Fail{Code: internal.OperationFailed, System: usersErr}
	}
	return buildConversationDetail(viewer, conv, self, members, users), nil
}

// buildConversationDetail assembles the detail DTO from preloaded rows.
func buildConversationDetail(viewer uint, conv db.Conversation, self db.ConversationMember, members []db.ConversationMember, users map[uint]db.User) ConversationDetail {
	peerID := uint(0)
	for i := range members {
		if members[i].UserID != viewer && conv.Type == "private" {
			peerID = members[i].UserID
		}
	}
	detail := ConversationDetail{
		ID:            conv.ID,
		Type:          conv.Type,
		Title:         conv.Name,
		Avatar:        conv.Avatar,
		Role:          self.Role,
		Members:       make([]ConversationMemberItem, 0, len(members)),
		Pinned:        self.Pinned,
		Muted:         self.Muted,
		LastMessageAt: conv.LastMessageAt,
	}
	for i := range members {
		detail.Members = append(detail.Members, ConversationMemberItem{
			User:              publicUser(users[members[i].UserID]),
			Role:              members[i].Role,
			Tag:               members[i].Tag,
			JoinedAt:          members[i].CreatedAt,
			LastReadMessageID: members[i].LastReadMessageID,
		})
	}
	if conv.Type == "private" {
		if u, ok := users[peerID]; ok {
			pu := publicUser(u)
			detail.Peer = &pu
			detail.Title = displayName(u)
			detail.Avatar = u.Avatar
		} else {
			detail.Title = "未知用户"
		}
	} else {
		if detail.Title == "" {
			detail.Title = "群聊"
		}
		detail.Group = &ConversationGroupInfo{
			OwnerID:      conv.OwnerID,
			Role:         self.Role,
			MemberCount:  len(members),
			Announcement: conv.Announcement,
			InviteCode:   derefString(conv.InviteCode),
			MuteAll:      conv.MuteAll,
			RecallAdmin:  conv.RecallAdmin,
			EditAdmin:    conv.EditAdmin,
		}
	}
	return detail
}

// FindConversation godoc
//
//	@Summary		Get conversation detail
//	@Description	Return a conversation's detail including the viewer's role and every member's public profile.
//	@Tags			usrChat
//	@ID				usrFindConversation
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			id	path		int	true	"Conversation ID"
//	@Success		200	{object}	ConversationDetail
//	@Failure		400	{object}	Fail
//	@Failure		401	{object}	Fail
//	@Failure		403	{object}	Fail
//	@Failure		404	{object}	Fail
//	@Failure		500	{object}	Fail
//	@Router			/usr/api/v1/chat/conversation/{id} [get]
func FindConversation(c fiber.Ctx) error {
	viewer, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	id, err := internal.ParseID(c)
	if err != nil {
		return err
	}
	detail, err := loadConversationDetail(db.Tx, viewer, id)
	if err != nil {
		return err
	}
	return c.JSON(detail)
}

// CreatePrivateConversation godoc
//
//	@Summary		Start or open a private conversation
//	@Description	Create a private conversation with a current friend or return the existing one, then notify both users.
//	@Tags			usrChat
//	@ID				usrCreatePrivateConversation
//	@Accept			json
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			body	body		PrivateConversationIn	true	"Peer user"
//	@Success		200		{object}	ConversationDetail
//	@Failure		400		{object}	Fail
//	@Failure		401		{object}	Fail
//	@Failure		403		{object}	Fail
//	@Failure		500		{object}	Fail
//	@Router			/usr/api/v1/chat/conversation/private [post]
func CreatePrivateConversation(c fiber.Ctx) error {
	viewer, claimErr := internal.ClaimsID(&jwt, c)
	if claimErr != nil {
		return claimErr
	}
	d, bodyErr := fext.BodyVarser[PrivateConversationIn](c)
	if bodyErr != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: bodyErr.Error()}
	}
	if d.UserID == viewer {
		return &fext.Fail{Code: internal.InvalidData, Message: "cannot chat with yourself"}
	}
	if !areFriends(db.Tx, viewer, d.UserID) {
		return &fext.Fail{Code: internal.FriendsRequired, Status: fiber.StatusForbidden, Message: "friends required"}
	}
	var convID uint
	if err := orms.Transaction(db.Tx, func(tx *gorm.DB) error {
		conv, err := ensurePrivateConversation(tx, viewer, d.UserID)
		if err != nil {
			return err
		}
		if uerr := tx.Model(&db.ConversationMember{}).
			Where("conversation_id = ? AND user_id = ?", conv.ID, viewer).
			Update("hidden", false).Error; uerr != nil {
			return &fext.Fail{Code: internal.UpdateFailed, System: uerr}
		}
		if cerr := recordChatChange(tx, 0, conv.ID, ChangeEntityConversation, conv.ID, ChangeOpSync); cerr != nil {
			return cerr
		}
		convID = conv.ID
		return nil
	}); err != nil {
		return err
	}
	notifyConversationChanged(convID, []uint{viewer, d.UserID})
	detail, err := loadConversationDetail(db.Tx, viewer, convID)
	if err != nil {
		return err
	}
	return c.JSON(detail)
}

// ---- Message validation and DTO assembly ----

// validateMessageEntities validates entity ranges, link URLs and mention
// targets; every mentioned user must be a member of the conversation.
func validateMessageEntities(tx *gorm.DB, convID uint, entities []MessageEntityIn, textLen int) ([]db.MessageEntity, error) {
	if len(entities) > maxEntities {
		return nil, &fext.Fail{Code: internal.InvalidData, Message: "too many entities"}
	}
	out := make([]db.MessageEntity, 0, len(entities))
	mentionIDs := make([]uint, 0)
	seenMentions := make(map[uint]struct{})
	for _, e := range entities {
		if !entityTypes[e.Type] {
			return nil, &fext.Fail{Code: internal.InvalidData, Message: "invalid entity type"}
		}
		if e.Offset < 0 || e.Length <= 0 || e.Offset+e.Length > textLen {
			return nil, &fext.Fail{Code: internal.InvalidData, Message: "entity range out of bounds"}
		}
		switch e.Type {
		case "link":
			if len(e.URL) == 0 || len(e.URL) > 2048 {
				return nil, &fext.Fail{Code: internal.InvalidData, Message: "invalid link URL"}
			}
			u, err := url.Parse(e.URL)
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
				return nil, &fext.Fail{Code: internal.InvalidData, Message: "link must be http or https"}
			}
		case "mention":
			targetID, ok := parseMentionTarget(e.URL)
			if !ok {
				return nil, &fext.Fail{Code: internal.InvalidData, Message: "invalid mention target"}
			}
			if _, seen := seenMentions[targetID]; !seen {
				seenMentions[targetID] = struct{}{}
				mentionIDs = append(mentionIDs, targetID)
			}
		default:
			if e.URL != "" {
				return nil, &fext.Fail{Code: internal.InvalidData, Message: "url is only allowed on link and mention entities"}
			}
		}
		out = append(out, db.MessageEntity{
			Type:   e.Type,
			Offset: e.Offset,
			Length: e.Length,
			URL:    e.URL,
		})
	}
	if len(mentionIDs) > 0 {
		var count int64
		if err := tx.Model(&db.ConversationMember{}).
			Where("conversation_id = ? AND user_id IN ?", convID, mentionIDs).
			Count(&count).Error; err != nil {
			return nil, &fext.Fail{Code: internal.OperationFailed, System: err}
		}
		if count != int64(len(mentionIDs)) {
			return nil, &fext.Fail{Code: internal.InvalidData, Message: "mention target is not a conversation member"}
		}
	}
	return out, nil
}

// dedupeUintIDs rejects duplicate IDs and returns the slice after checking.
func dedupeUintIDs(ids []uint) ([]uint, bool) {
	seen := make(map[uint]struct{}, len(ids))
	out := make([]uint, 0, len(ids))
	for _, id := range ids {
		if id == 0 {
			return nil, false
		}
		if _, ok := seen[id]; ok {
			return nil, false
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out, true
}

// loadOwnedAttachments loads unbound attachments owned by the viewer in the
// requested order, failing when any is missing or unavailable.
func loadOwnedAttachments(tx *gorm.DB, viewer uint, ids []uint) ([]db.Attachment, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := orms.Find[db.Attachment](tx,
		"id IN ? AND owner_id = ? AND message_id IS NULL AND post_id IS NULL", ids, viewer)
	if err != nil {
		return nil, &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	byID := make(map[uint]db.Attachment, len(rows))
	for i := range rows {
		byID[rows[i].ID] = rows[i]
	}
	out := make([]db.Attachment, 0, len(ids))
	for _, id := range ids {
		a, ok := byID[id]
		if !ok {
			return nil, &fext.Fail{Code: internal.AttachmentInvalid, Status: fiber.StatusBadRequest, Message: "attachment unavailable"}
		}
		out = append(out, a)
	}
	return out, nil
}

// incomingMessageKind validates the attachment/caption mix and returns the
// message kind plus attachments ordered by position.
func incomingMessageKind(text string, entityCount int, atts []db.Attachment, stickerID uint) (string, error) {
	if stickerID != 0 {
		if text != "" || entityCount > 0 || len(atts) > 0 {
			return "", &fext.Fail{Code: internal.InvalidData, Message: "sticker message cannot have text or attachments"}
		}
		return "sticker", nil
	}
	images, videos, voices, files := 0, 0, 0, 0
	for i := range atts {
		switch atts[i].Kind {
		case "image":
			images++
		case "video":
			videos++
		case "voice":
			voices++
		case "file":
			files++
		default:
			return "", &fext.Fail{Code: internal.AttachmentInvalid, Status: fiber.StatusBadRequest, Message: "unsupported attachment kind"}
		}
	}
	if files > 0 {
		if len(atts) != 1 || images+videos+voices > 0 {
			return "", &fext.Fail{Code: internal.InvalidData, Message: "file message must have exactly one file attachment"}
		}
		if text != "" || entityCount > 0 {
			return "", &fext.Fail{Code: internal.InvalidData, Message: "file message cannot have text"}
		}
		return "file", nil
	}
	if voices > 0 {
		if len(atts) != 1 || images+videos > 0 {
			return "", &fext.Fail{Code: internal.InvalidData, Message: "voice message must have exactly one voice attachment"}
		}
		if text != "" || entityCount > 0 {
			return "", &fext.Fail{Code: internal.InvalidData, Message: "voice message cannot have text"}
		}
		return "voice", nil
	}
	if len(atts) == 0 {
		if text == "" {
			return "", &fext.Fail{Code: internal.InvalidData, Message: "message text or attachments required"}
		}
		return "text", nil
	}
	if videos > 1 {
		return "", &fext.Fail{Code: internal.InvalidData, Message: "at most one video per message"}
	}
	if videos == 1 {
		if len(atts) == 1 {
			return "video", nil
		}
		return "album", nil
	}
	if len(atts) == 1 {
		return "image", nil
	}
	return "album", nil
}

func attachmentDTOs(atts []db.Attachment, viewer uint) []AttachmentDTO {
	out := make([]AttachmentDTO, 0, len(atts))
	for i := range atts {
		out = append(out, AttachmentDTO{
			ID:         atts[i].ID,
			Kind:       atts[i].Kind,
			Name:       atts[i].Name,
			MIME:       atts[i].MIME,
			Size:       atts[i].Size,
			DurationMs: atts[i].DurationMs,
			Width:      atts[i].Width,
			Height:     atts[i].Height,
			URL:        internal.SignedAttachmentURL(atts[i].ID, viewer),
			Position:   atts[i].Position,
		})
	}
	return out
}

func truncateRuneCount(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	return string([]rune(s)[:max])
}

func buildMessageDTO(msg db.Message, sender *MessageSender, entities []db.MessageEntity, atts []db.Attachment, sticker *StickerDTO, reply *MessageReply, invitation *GroupInvitationDTO, viewer uint) MessageDTO {
	dto := MessageDTO{
		ID:             msg.ID,
		ConversationID: msg.ConversationID,
		SenderID:       msg.SenderID,
		Sender:         sender,
		Kind:           msg.Kind,
		ClientID:       msg.ClientID,
		RecalledAt:     msg.RecalledAt,
		EditedAt:       msg.EditedAt,
		CreatedAt:      msg.CreatedAt,
		Entities:       []MessageEntityDTO{},
		Attachments:    []AttachmentDTO{},
	}
	if msg.RecalledAt != nil {
		return dto
	}
	dto.Text = msg.Text
	dto.Sticker = sticker
	dto.ReplyTo = reply
	dto.Invitation = invitation
	for i := range entities {
		dto.Entities = append(dto.Entities, MessageEntityDTO{
			Type:   entities[i].Type,
			Offset: entities[i].Offset,
			Length: entities[i].Length,
			URL:    entities[i].URL,
		})
	}
	dto.Attachments = attachmentDTOs(atts, viewer)
	return dto
}

// messageLoadContext holds the per-message rows shared by every viewer DTO so
// a broadcast signs attachment URLs per member without re-querying.
type messageLoadContext struct {
	users           map[uint]db.User
	entByMsg        map[uint][]db.MessageEntity
	attByMsg        map[uint][]db.Attachment
	stickerByID     map[uint]StickerDTO
	replyByID       map[uint]*MessageReply
	invitationByMsg map[uint]*GroupInvitationDTO
	memberByConv    map[uint]map[uint]db.ConversationMember
}

func loadMessageContext(msgs []db.Message) (messageLoadContext, error) {
	ctx := messageLoadContext{
		entByMsg:        map[uint][]db.MessageEntity{},
		attByMsg:        map[uint][]db.Attachment{},
		stickerByID:     map[uint]StickerDTO{},
		replyByID:       map[uint]*MessageReply{},
		invitationByMsg: map[uint]*GroupInvitationDTO{},
		memberByConv:    map[uint]map[uint]db.ConversationMember{},
	}
	if len(msgs) == 0 {
		return ctx, nil
	}
	ids := make([]uint, 0, len(msgs))
	replyIDs := make([]uint, 0, len(msgs))
	senderIDs := make([]uint, 0, len(msgs))
	stickerIDs := make([]uint, 0, len(msgs))
	for i := range msgs {
		ids = append(ids, msgs[i].ID)
		senderIDs = append(senderIDs, msgs[i].SenderID)
		if msgs[i].StickerID != nil {
			stickerIDs = append(stickerIDs, *msgs[i].StickerID)
		}
		if msgs[i].ReplyToID != nil {
			replyIDs = append(replyIDs, *msgs[i].ReplyToID)
		}
	}
	var replyMsgs []db.Message
	if len(replyIDs) > 0 {
		rows, rerr := orms.Find[db.Message](db.Tx, "id IN ?", replyIDs)
		if rerr != nil {
			return ctx, &fext.Fail{Code: internal.OperationFailed, System: rerr}
		}
		replyMsgs = rows
		for i := range replyMsgs {
			senderIDs = append(senderIDs, replyMsgs[i].SenderID)
			if replyMsgs[i].StickerID != nil {
				stickerIDs = append(stickerIDs, *replyMsgs[i].StickerID)
			}
		}
	}
	users, err := loadUsers(senderIDs)
	if err != nil {
		return ctx, &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	ctx.users = users
	convIDs := make([]uint, 0, len(msgs)+len(replyMsgs))
	for i := range msgs {
		convIDs = append(convIDs, msgs[i].ConversationID)
	}
	for i := range replyMsgs {
		convIDs = append(convIDs, replyMsgs[i].ConversationID)
	}
	if len(convIDs) > 0 {
		var members []db.ConversationMember
		if err := db.Tx.Where("conversation_id IN ? AND user_id IN ?", convIDs, senderIDs).Find(&members).Error; err != nil {
			return ctx, &fext.Fail{Code: internal.OperationFailed, System: err}
		}
		for i := range members {
			byUser := ctx.memberByConv[members[i].ConversationID]
			if byUser == nil {
				byUser = map[uint]db.ConversationMember{}
				ctx.memberByConv[members[i].ConversationID] = byUser
			}
			byUser[members[i].UserID] = members[i]
		}
	}
	var entities []db.MessageEntity
	if err := db.Tx.Where("message_id IN ?", ids).Find(&entities).Error; err != nil {
		return ctx, &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	slices.SortFunc(entities, func(a, b db.MessageEntity) int {
		if c := cmp.Compare(a.Offset, b.Offset); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Length, b.Length); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})
	for i := range entities {
		ctx.entByMsg[entities[i].MessageID] = append(ctx.entByMsg[entities[i].MessageID], entities[i])
	}
	allIDs := make([]uint, 0, len(ids)+len(replyIDs))
	allIDs = append(allIDs, ids...)
	allIDs = append(allIDs, replyIDs...)
	var atts []db.Attachment
	if err := db.Tx.Where("message_id IN ?", allIDs).Order("position ASC, id ASC").Find(&atts).Error; err != nil {
		return ctx, &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	for i := range atts {
		if atts[i].MessageID == nil {
			continue
		}
		ctx.attByMsg[*atts[i].MessageID] = append(ctx.attByMsg[*atts[i].MessageID], atts[i])
	}
	if len(stickerIDs) > 0 {
		rows, serr := orms.Find[db.Sticker](db.Tx, "id IN ?", stickerIDs)
		if serr != nil {
			return ctx, &fext.Fail{Code: internal.OperationFailed, System: serr}
		}
		for i := range rows {
			ctx.stickerByID[rows[i].ID] = stickerDTOOf(rows[i])
		}
	}
	for i := range replyMsgs {
		rm := replyMsgs[i]
		var sender *MessageSender
		if u, ok := users[rm.SenderID]; ok {
			s := senderOf(u)
			if m, ok := ctx.memberByConv[rm.ConversationID][rm.SenderID]; ok {
				s.Role = m.Role
				s.Tag = m.Tag
			}
			sender = &s
		} else {
			sender = &MessageSender{ID: rm.SenderID}
		}
		reply := &MessageReply{
			ID:          rm.ID,
			SenderID:    rm.SenderID,
			Sender:      sender,
			Kind:        rm.Kind,
			RecalledAt:  rm.RecalledAt,
			Attachments: []ReplyAttachment{},
		}
		if rm.RecalledAt == nil {
			reply.Text = truncateRuneCount(rm.Text, 120)
			if rm.StickerID != nil {
				if s, ok := ctx.stickerByID[*rm.StickerID]; ok {
					sc := s
					reply.Sticker = &sc
				}
			}
			for _, a := range ctx.attByMsg[rm.ID] {
				reply.Attachments = append(reply.Attachments, ReplyAttachment{Kind: a.Kind, Name: a.Name})
			}
		}
		ctx.replyByID[rm.ID] = reply
	}
	var invRows []db.GroupInvitation
	if err := db.Tx.Where("message_id IN ?", ids).Find(&invRows).Error; err != nil {
		return ctx, &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	if len(invRows) > 0 {
		groupIDs := make([]uint, 0, len(invRows))
		groupSeen := map[uint]struct{}{}
		for i := range invRows {
			if _, ok := groupSeen[invRows[i].GroupID]; !ok {
				groupSeen[invRows[i].GroupID] = struct{}{}
				groupIDs = append(groupIDs, invRows[i].GroupID)
			}
		}
		convs, cerr := orms.Find[db.Conversation](db.Tx, "id IN ? AND type = ?", groupIDs, "group")
		if cerr != nil {
			return ctx, &fext.Fail{Code: internal.OperationFailed, System: cerr}
		}
		convByID := make(map[uint]db.Conversation, len(convs))
		for i := range convs {
			convByID[convs[i].ID] = convs[i]
		}
		type memberCountRow struct {
			ConversationID uint
			Count          int
		}
		var countRows []memberCountRow
		if err := db.Tx.Model(&db.ConversationMember{}).
			Select("conversation_id, COUNT(*) AS count").
			Where("conversation_id IN ?", groupIDs).
			Group("conversation_id").
			Scan(&countRows).Error; err != nil {
			return ctx, &fext.Fail{Code: internal.OperationFailed, System: err}
		}
		countByID := make(map[uint]int, len(countRows))
		for i := range countRows {
			countByID[countRows[i].ConversationID] = countRows[i].Count
		}
		for i := range invRows {
			inv := invRows[i]
			var title, avatar string
			if conv, ok := convByID[inv.GroupID]; ok {
				title = conv.Name
				avatar = conv.Avatar
			}
			ctx.invitationByMsg[inv.MessageID] = &GroupInvitationDTO{
				ID:          inv.ID,
				Status:      inv.Status,
				GroupID:     inv.GroupID,
				GroupTitle:  title,
				GroupAvatar: avatar,
				MemberCount: countByID[inv.GroupID],
				InviterID:   inv.InviterID,
				InviteeID:   inv.InviteeID,
				RespondedAt: inv.RespondedAt,
			}
		}
	}
	return ctx, nil
}

func buildMessageDTOs(viewer uint, msgs []db.Message, ctx messageLoadContext) []MessageDTO {
	out := make([]MessageDTO, 0, len(msgs))
	for i := range msgs {
		var sender *MessageSender
		if u, ok := ctx.users[msgs[i].SenderID]; ok {
			s := senderOf(u)
			if m, ok := ctx.memberByConv[msgs[i].ConversationID][msgs[i].SenderID]; ok {
				s.Role = m.Role
				s.Tag = m.Tag
			}
			sender = &s
		} else {
			sender = &MessageSender{ID: msgs[i].SenderID}
		}
		var sticker *StickerDTO
		if msgs[i].StickerID != nil {
			if s, ok := ctx.stickerByID[*msgs[i].StickerID]; ok {
				sc := s
				sticker = &sc
			}
		}
		var reply *MessageReply
		if msgs[i].ReplyToID != nil {
			reply = ctx.replyByID[*msgs[i].ReplyToID]
		}
		out = append(out, buildMessageDTO(msgs[i], sender, ctx.entByMsg[msgs[i].ID], ctx.attByMsg[msgs[i].ID], sticker, reply, ctx.invitationByMsg[msgs[i].ID], viewer))
	}
	return out
}

// loadMessageDTOs batch-loads senders, entities, attachments, stickers and
// replied messages for msgs in the given order, producing per-viewer signed
// URLs.
func loadMessageDTOs(viewer uint, msgs []db.Message) ([]MessageDTO, error) {
	if len(msgs) == 0 {
		return []MessageDTO{}, nil
	}
	ctx, err := loadMessageContext(msgs)
	if err != nil {
		return nil, err
	}
	return buildMessageDTOs(viewer, msgs, ctx), nil
}

// SendMessage godoc
//
//	@Summary		Send a message
//	@Description	Send a text, image, video, album, voice, file or sticker message to a conversation, optionally replying to another message. clientId makes retries idempotent. Private messages require the pair to still be friends.
//	@Tags			usrChat
//	@ID				usrSendMessage
//	@Accept			json
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			id		path		int			true	"Conversation ID"
//	@Param			body	body		MessageIn	true	"Message"
//	@Success		200		{object}	MessageDTO
//	@Failure		400		{object}	Fail
//	@Failure		401		{object}	Fail
//	@Failure		403		{object}	Fail
//	@Failure		404		{object}	Fail
//	@Failure		500		{object}	Fail
//	@Router			/usr/api/v1/chat/conversation/{id}/message [post]
func SendMessage(c fiber.Ctx) error {
	viewer, claimErr := internal.ClaimsID(&jwt, c)
	if claimErr != nil {
		return claimErr
	}
	convID, convIDErr := internal.ParseID(c)
	if convIDErr != nil {
		return convIDErr
	}
	d, bodyErr := fext.BodyVarser[MessageIn](c)
	if bodyErr != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: bodyErr.Error()}
	}
	clientID := strings.TrimSpace(d.ClientID)
	if clientID == "" || len(clientID) > 64 {
		return &fext.Fail{Code: internal.InvalidData, Message: "invalid clientId"}
	}
	if _, perr := uuid.Parse(clientID); perr != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: "clientId must be a UUID"}
	}

	member, memberErr := membership(db.Tx, convID, viewer)
	if memberErr != nil {
		return memberErr
	}
	conv, convErr := orms.First[db.Conversation](db.Tx, convID)
	if convErr != nil {
		if convErr == gorm.ErrRecordNotFound {
			return &fext.Fail{Code: internal.RecordNotFound, Status: fiber.StatusNotFound}
		}
		return &fext.Fail{Code: internal.OperationFailed, System: convErr}
	}
	if conv.Type == "group" && conv.MuteAll && member.Role == "member" {
		return &fext.Fail{Code: internal.GroupMuted, Status: fiber.StatusForbidden, Message: "group is muted"}
	}
	if conv.Type == "private" {
		members, merr := conversationMemberIDs(db.Tx, convID)
		if merr != nil {
			return &fext.Fail{Code: internal.OperationFailed, System: merr}
		}
		for _, uid := range members {
			if uid != viewer && !areFriends(db.Tx, viewer, uid) {
				return &fext.Fail{Code: internal.FriendsRequired, Status: fiber.StatusForbidden, Message: "friends required"}
			}
		}
	}

	// Idempotency: a retried clientId returns the stored message.
	if existing, ferr := orms.First[db.Message](db.Tx, "sender_id = ? AND client_id = ?", viewer, clientID); ferr == nil {
		if existing.ConversationID != convID {
			return &fext.Fail{Code: internal.InvalidData, Message: "clientId already used in another conversation"}
		}
		dtos, derr := loadMessageDTOs(viewer, []db.Message{existing})
		if derr != nil {
			return derr
		}
		return c.JSON(dtos[0])
	} else if !errors.Is(ferr, gorm.ErrRecordNotFound) {
		return &fext.Fail{Code: internal.OperationFailed, System: ferr}
	}

	textLen := utf16Units(d.Text)
	if textLen > maxTextUnits {
		return &fext.Fail{Code: internal.InvalidData, Message: "message text too long"}
	}
	entities, entityErr := validateMessageEntities(db.Tx, convID, d.Entities, textLen)
	if entityErr != nil {
		return entityErr
	}
	if len(d.AttachmentIDs) > maxMessageAtt {
		return &fext.Fail{Code: internal.InvalidData, Message: "too many attachments"}
	}
	attIDs, ok := dedupeUintIDs(d.AttachmentIDs)
	if !ok {
		return &fext.Fail{Code: internal.InvalidData, Message: "invalid attachment ids"}
	}
	atts, attachErr := loadOwnedAttachments(db.Tx, viewer, attIDs)
	if attachErr != nil {
		return attachErr
	}
	if d.StickerID != 0 {
		st, stErr := orms.First[db.Sticker](db.Tx, "id = ? AND archived_at IS NULL", d.StickerID)
		if stErr != nil {
			return &fext.Fail{Code: internal.InvalidData, Status: fiber.StatusBadRequest, Message: "sticker unavailable"}
		}
		pack, packErr := orms.First[db.StickerPack](db.Tx, "id = ? AND archived_at IS NULL", st.PackID)
		if packErr != nil || pack.UserID != viewer {
			return &fext.Fail{Code: internal.InvalidData, Status: fiber.StatusBadRequest, Message: "sticker unavailable"}
		}
	}
	if d.ReplyToMessageID != 0 {
		target, rerr := orms.First[db.Message](
			db.Tx.Where("NOT EXISTS (SELECT 1 FROM message_deletions md WHERE md.message_id = messages.id AND md.user_id = ?)", viewer),
			"id = ? AND conversation_id = ?", d.ReplyToMessageID, convID,
		)
		if rerr != nil || target.RecalledAt != nil || target.Kind == "invitation" {
			return &fext.Fail{Code: internal.InvalidData, Message: "reply target unavailable"}
		}
	}
	kind, kindErr := incomingMessageKind(d.Text, len(entities), atts, d.StickerID)
	if kindErr != nil {
		return kindErr
	}

	msg := db.Message{
		ConversationID: convID,
		SenderID:       viewer,
		Kind:           kind,
		Text:           d.Text,
		ClientID:       clientID,
	}
	if d.StickerID != 0 {
		sid := d.StickerID
		msg.StickerID = &sid
	}
	if d.ReplyToMessageID != 0 {
		rid := d.ReplyToMessageID
		msg.ReplyToID = &rid
	}
	now := nowUTC()
	txErr := orms.Transaction(db.Tx, func(tx *gorm.DB) error {
		if err := orms.Create(tx, &msg); err != nil {
			return &fext.Fail{Code: internal.CreateFailed, System: err}
		}
		if len(entities) > 0 {
			for i := range entities {
				entities[i].MessageID = msg.ID
			}
			if err := tx.CreateInBatches(&entities, 100).Error; err != nil {
				return &fext.Fail{Code: internal.CreateFailed, System: err}
			}
		}
		for i := range atts {
			res := tx.Model(&db.Attachment{}).
				Where("id = ? AND owner_id = ? AND message_id IS NULL AND post_id IS NULL", atts[i].ID, viewer).
				Updates(map[string]any{"message_id": msg.ID, "position": i})
			if res.Error != nil {
				return &fext.Fail{Code: internal.UpdateFailed, System: res.Error}
			}
			if res.RowsAffected != 1 {
				return &fext.Fail{Code: internal.AttachmentInvalid, Status: fiber.StatusConflict, Message: "attachment was already used"}
			}
			atts[i].MessageID = &msg.ID
			atts[i].Position = i
		}
		if err := orms.UpdatesByID[db.Conversation](tx, convID, map[string]any{"last_message_at": now}); err != nil {
			return &fext.Fail{Code: internal.UpdateFailed, System: err}
		}
		if err := tx.Model(&db.ConversationMember{}).
			Where("conversation_id = ? AND hidden = ?", convID, true).
			Update("hidden", false).Error; err != nil {
			return &fext.Fail{Code: internal.UpdateFailed, System: err}
		}
		if cerr := recordChatChange(tx, 0, convID, ChangeEntityMessage, msg.ID, ChangeOpSync); cerr != nil {
			return cerr
		}
		return nil
	})
	if txErr != nil {
		return txErr
	}
	memberIDs, membersErr := conversationMemberIDs(db.Tx, convID)
	if membersErr != nil {
		return &fext.Fail{Code: internal.OperationFailed, System: membersErr}
	}
	ctx, ctxErr := loadMessageContext([]db.Message{msg})
	if ctxErr != nil {
		return ctxErr
	}
	var selfDTO MessageDTO
	for _, uid := range memberIDs {
		dto := buildMessageDTOs(uid, []db.Message{msg}, ctx)[0]
		realtime.Publish([]uint{uid}, "message.new", dto)
		if uid == viewer {
			selfDTO = dto
		}
	}
	if selfDTO.ID == 0 {
		selfDTO = buildMessageDTOs(viewer, []db.Message{msg}, ctx)[0]
	}
	return c.JSON(selfDTO)
}

// ListMessages godoc
//
//	@Summary		List conversation messages
//	@Description	Return conversation messages in ascending order. Without anchors the latest page is returned; before pages towards older messages, after pages towards newer messages, and around centers on a message. Recalled messages only expose recalledAt.
//	@Tags			usrChat
//	@ID				usrListMessages
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			id		path		int	true	"Conversation ID"
//	@Param			before	query		int	false	"Return messages with id < before"
//	@Param			after	query		int	false	"Return messages with id > after"
//	@Param			around	query		int	false	"Return messages around this message ID"
//	@Param			limit	query		int	false	"Page size, 1-100 (default 50)"
//	@Success		200		{object}	MessageHistory
//	@Failure		400		{object}	Fail
//	@Failure		401		{object}	Fail
//	@Failure		403		{object}	Fail
//	@Failure		404		{object}	Fail
//	@Failure		500		{object}	Fail
//	@Router			/usr/api/v1/chat/conversation/{id}/message [get]
func ListMessages(c fiber.Ctx) error {
	viewer, claimErr := internal.ClaimsID(&jwt, c)
	if claimErr != nil {
		return claimErr
	}
	convID, convIDErr := internal.ParseID(c)
	if convIDErr != nil {
		return convIDErr
	}
	q, qErr := fext.QueryParser[MessageHistoryQueries](c)
	if qErr != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: qErr.Error()}
	}
	if _, memberErr := membership(db.Tx, convID, viewer); memberErr != nil {
		return memberErr
	}
	anchors := 0
	if q.Before > 0 {
		anchors++
	}
	if q.After > 0 {
		anchors++
	}
	if q.Around > 0 {
		anchors++
	}
	if anchors > 1 {
		return &fext.Fail{Code: internal.InvalidData, Message: "only one of before, after, around may be set"}
	}
	limit := q.Limit
	if limit < 1 {
		limit = 50
	} else if limit > 100 {
		limit = 100
	}
	hiddenCond := "NOT EXISTS (SELECT 1 FROM message_deletions md WHERE md.message_id = messages.id AND md.user_id = ?)"
	if q.Around > 0 {
		var target db.Message
		terr := db.Tx.Model(&db.Message{}).
			Where("id = ? AND conversation_id = ?", q.Around, convID).
			Where(hiddenCond, viewer).
			First(&target).Error
		if terr != nil {
			if errors.Is(terr, gorm.ErrRecordNotFound) {
				return &fext.Fail{Code: internal.RecordNotFound, Status: fiber.StatusNotFound, Message: "message not found"}
			}
			return &fext.Fail{Code: internal.OperationFailed, System: terr}
		}
		if target.RecalledAt != nil {
			return &fext.Fail{Code: internal.RecordNotFound, Status: fiber.StatusNotFound, Message: "message recalled"}
		}
		oldLimit := (limit + 1) / 2
		newLimit := limit - oldLimit
		var older []db.Message
		if err := db.Tx.Model(&db.Message{}).
			Where("conversation_id = ? AND id <= ?", convID, q.Around).
			Where(hiddenCond, viewer).
			Order("id DESC").Limit(oldLimit + 1).Find(&older).Error; err != nil {
			return &fext.Fail{Code: internal.OperationFailed, System: err}
		}
		hasMore := len(older) > oldLimit
		if hasMore {
			older = older[:oldLimit]
		}
		slices.Reverse(older)
		var newer []db.Message
		hasMoreNewer := false
		if newLimit > 0 {
			if err := db.Tx.Model(&db.Message{}).
				Where("conversation_id = ? AND id > ?", convID, q.Around).
				Where(hiddenCond, viewer).
				Order("id ASC").Limit(newLimit + 1).Find(&newer).Error; err != nil {
				return &fext.Fail{Code: internal.OperationFailed, System: err}
			}
			hasMoreNewer = len(newer) > newLimit
			if hasMoreNewer {
				newer = newer[:newLimit]
			}
		}
		msgs := make([]db.Message, 0, len(older)+len(newer))
		msgs = append(msgs, older...)
		msgs = append(msgs, newer...)
		content, err := loadMessageDTOs(viewer, msgs)
		if err != nil {
			return err
		}
		return c.JSON(MessageHistory{Content: content, HasMore: hasMore, HasMoreNewer: hasMoreNewer})
	}
	if q.After > 0 {
		var msgs []db.Message
		if err := db.Tx.Model(&db.Message{}).
			Where("conversation_id = ? AND id > ?", convID, q.After).
			Where(hiddenCond, viewer).
			Order("id ASC").Limit(limit + 1).Find(&msgs).Error; err != nil {
			return &fext.Fail{Code: internal.OperationFailed, System: err}
		}
		hasMoreNewer := len(msgs) > limit
		if hasMoreNewer {
			msgs = msgs[:limit]
		}
		content, err := loadMessageDTOs(viewer, msgs)
		if err != nil {
			return err
		}
		return c.JSON(MessageHistory{Content: content, HasMore: false, HasMoreNewer: hasMoreNewer})
	}
	query := db.Tx.Model(&db.Message{}).Where("conversation_id = ?", convID).Where(hiddenCond, viewer)
	if q.Before > 0 {
		query = query.Where("id < ?", q.Before)
	}
	var msgs []db.Message
	if err := query.Order("id DESC").Limit(limit + 1).Find(&msgs).Error; err != nil {
		return &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	hasMore := len(msgs) > limit
	if hasMore {
		msgs = msgs[:limit]
	}
	slices.Reverse(msgs)
	content, err := loadMessageDTOs(viewer, msgs)
	if err != nil {
		return err
	}
	return c.JSON(MessageHistory{Content: content, HasMore: hasMore, HasMoreNewer: false})
}

// ReadMessage godoc
//
//	@Summary		Mark conversation read
//	@Description	Advance the viewer's last-read message ID to a real message in the conversation. Publishes conversation.read to every conversation member so receipts update in real time.
//	@Tags			usrChat
//	@ID				usrReadMessage
//	@Accept			json
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			id		path	int				true	"Conversation ID"
//	@Param			body	body	MessageReadIn	true	"Read position"
//	@Success		200
//	@Failure		400	{object}	Fail
//	@Failure		401	{object}	Fail
//	@Failure		403	{object}	Fail
//	@Failure		404	{object}	Fail
//	@Failure		500	{object}	Fail
//	@Router			/usr/api/v1/chat/conversation/{id}/read [put]
func ReadMessage(c fiber.Ctx) error {
	viewer, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	convID, err := internal.ParseID(c)
	if err != nil {
		return err
	}
	d, err := fext.BodyVarser[MessageReadIn](c)
	if err != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: err.Error()}
	}
	member, err := membership(db.Tx, convID, viewer)
	if err != nil {
		return err
	}
	if !orms.Exists[db.Message](db.Tx.Where("id = ? AND conversation_id = ?", d.MessageID, convID)) {
		return &fext.Fail{Code: internal.RecordNotFound, Status: fiber.StatusNotFound, Message: "message not found"}
	}
	if txErr := orms.Transaction(db.Tx, func(tx *gorm.DB) error {
		if d.MessageID > member.LastReadMessageID {
			if uerr := tx.Model(&db.ConversationMember{}).
				Where("conversation_id = ? AND user_id = ? AND last_read_message_id < ?", convID, viewer, d.MessageID).
				Update("last_read_message_id", d.MessageID).Error; uerr != nil {
				return &fext.Fail{Code: internal.UpdateFailed, System: uerr}
			}
		}
		return recordChatChange(tx, 0, convID, ChangeEntityConversation, convID, ChangeOpSync)
	}); txErr != nil {
		return txErr
	}
	effective, err := membership(db.Tx, convID, viewer)
	if err != nil {
		return err
	}
	memberIDs, err := conversationMemberIDs(db.Tx, convID)
	if err != nil {
		return &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	realtime.Publish(memberIDs, "conversation.read", map[string]any{
		"conversationId": convID,
		"userId":         viewer,
		"messageId":      effective.LastReadMessageID,
	})
	return nil
}

// RecallMessage godoc
//
//	@Summary		Recall a message
//	@Description	Recall one of the viewer's own messages within two minutes of sending. Group owners may always recall any message; when admin recall is enabled, group admins may recall any message too and plain members cannot recall. Deletes entities and attachments and notifies members. Members who left cannot recall old messages.
//	@Tags			usrChat
//	@ID				usrRecallMessage
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			id			path	int	true	"Conversation ID"
//	@Param			messageId	path	int	true	"Message ID"
//	@Success		200
//	@Failure		400	{object}	Fail
//	@Failure		401	{object}	Fail
//	@Failure		403	{object}	Fail
//	@Failure		404	{object}	Fail
//	@Failure		409	{object}	Fail
//	@Failure		500	{object}	Fail
//	@Router			/usr/api/v1/chat/conversation/{id}/message/{messageId} [delete]
func RecallMessage(c fiber.Ctx) error {
	viewer, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	convID, err := internal.ParseID(c)
	if err != nil {
		return err
	}
	messageID, err := internal.ParseID(c, "messageId")
	if err != nil {
		return err
	}
	member, err := membership(db.Tx, convID, viewer)
	if err != nil {
		return err
	}
	conv, convErr := orms.First[db.Conversation](db.Tx, convID)
	if convErr != nil {
		if errors.Is(convErr, gorm.ErrRecordNotFound) {
			return &fext.Fail{Code: internal.RecordNotFound, Status: fiber.StatusNotFound}
		}
		return &fext.Fail{Code: internal.OperationFailed, System: convErr}
	}
	var attachments []db.Attachment
	if err := orms.Transaction(db.Tx, func(tx *gorm.DB) error {
		msg, ferr := orms.First[db.Message](tx, "id = ? AND conversation_id = ?", messageID, convID)
		if ferr != nil {
			if errors.Is(ferr, gorm.ErrRecordNotFound) {
				return &fext.Fail{Code: internal.RecordNotFound, Status: fiber.StatusNotFound}
			}
			return &fext.Fail{Code: internal.OperationFailed, System: ferr}
		}
		if msg.Kind == "invitation" {
			return &fext.Fail{Code: internal.InvalidData, Status: fiber.StatusConflict, Message: "invitation message cannot be recalled"}
		}
		if msg.RecalledAt != nil {
			return &fext.Fail{Code: internal.InvalidData, Status: fiber.StatusConflict, Message: "message already recalled"}
		}
		if conv.Type == "group" && (member.Role == "owner" || conv.RecallAdmin) {
			if member.Role != "owner" && member.Role != "admin" {
				return &fext.Fail{Status: fiber.StatusForbidden, Message: "recall not allowed for your role"}
			}
		} else {
			if msg.SenderID != viewer {
				return &fext.Fail{Status: fiber.StatusForbidden, Message: "only the sender can recall"}
			}
			if time.Since(msg.CreatedAt) > recallWindow {
				return &fext.Fail{Code: internal.RecallExpired, Status: fiber.StatusConflict, Message: "recall window expired"}
			}
		}
		now := nowUTC()
		if err := orms.UpdatesByID[db.Message](tx, messageID, map[string]any{
			"recalled_at": now,
			"text":        "",
		}); err != nil {
			return &fext.Fail{Code: internal.UpdateFailed, System: err}
		}
		if err := tx.Where("message_id = ?", messageID).Delete(&db.MessageEntity{}).Error; err != nil {
			return &fext.Fail{Code: internal.RemoveFailed, System: err}
		}
		rows, ferr := orms.Find[db.Attachment](tx, "message_id = ?", messageID)
		if ferr != nil {
			return &fext.Fail{Code: internal.RemoveFailed, System: ferr}
		}
		attachments = rows
		if err := tx.Where("message_id = ?", messageID).Delete(&db.Attachment{}).Error; err != nil {
			return &fext.Fail{Code: internal.RemoveFailed, System: err}
		}
		if cerr := recordChatChange(tx, 0, convID, ChangeEntityMessage, messageID, ChangeOpSync); cerr != nil {
			return cerr
		}
		return nil
	}); err != nil {
		return err
	}
	for i := range attachments {
		if err := attachments[i].RemoveFile(); err != nil {
			log.Warn("remove recalled attachment file: ", err)
		}
	}
	memberIDs, merr := conversationMemberIDs(db.Tx, convID)
	if merr != nil {
		log.Warn("recall lookup members: ", merr)
	}
	realtime.Publish(memberIDs, "message.recalled", map[string]any{
		"conversationId": convID,
		"messageId":      messageID,
	})
	return nil
}

// HideMessage godoc
//
//	@Summary		Delete a message for me
//	@Description	Hide a message from the viewer's own conversation history without affecting other members. Publishes message.hidden to the viewer's own connections.
//	@Tags			usrChat
//	@ID				usrHideMessage
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			id			path	int	true	"Conversation ID"
//	@Param			messageId	path	int	true	"Message ID"
//	@Success		200
//	@Failure		400	{object}	Fail
//	@Failure		401	{object}	Fail
//	@Failure		403	{object}	Fail
//	@Failure		404	{object}	Fail
//	@Failure		409	{object}	Fail
//	@Failure		500	{object}	Fail
//	@Router			/usr/api/v1/chat/conversation/{id}/message/{messageId}/hide [delete]
func HideMessage(c fiber.Ctx) error {
	viewer, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	convID, err := internal.ParseID(c)
	if err != nil {
		return err
	}
	messageID, err := internal.ParseID(c, "messageId")
	if err != nil {
		return err
	}
	if _, merr := membership(db.Tx, convID, viewer); merr != nil {
		return merr
	}
	if txErr := orms.Transaction(db.Tx, func(tx *gorm.DB) error {
		msg, ferr := orms.First[db.Message](tx, "id = ? AND conversation_id = ?", messageID, convID)
		if ferr != nil {
			if errors.Is(ferr, gorm.ErrRecordNotFound) {
				return &fext.Fail{Code: internal.RecordNotFound, Status: fiber.StatusNotFound}
			}
			return &fext.Fail{Code: internal.OperationFailed, System: ferr}
		}
		if msg.RecalledAt != nil {
			return &fext.Fail{Code: internal.InvalidData, Status: fiber.StatusConflict, Message: "message recalled"}
		}
		if !orms.Exists[db.MessageDeletion](tx.Where(
			"message_id = ? AND user_id = ?", messageID, viewer,
		)) {
			row := db.MessageDeletion{MessageID: messageID, ConversationID: convID, UserID: viewer}
			if err := orms.Create(tx, &row); err != nil {
				return &fext.Fail{Code: internal.CreateFailed, System: err}
			}
		}
		return recordChatChange(tx, viewer, convID, ChangeEntityMessage, messageID, ChangeOpSync)
	}); txErr != nil {
		return txErr
	}
	realtime.Publish([]uint{viewer}, "message.hidden", map[string]any{
		"conversationId": convID,
		"messageId":      messageID,
	})
	return nil
}

// EditMessage godoc
//
//	@Summary		Edit a message
//	@Description	Edit the text and rich entities of the viewer's own un-recalled text/image/video/album message. Voice, sticker and file messages are not editable. When group admin editing is enabled, only the owner and admins may edit their own messages; otherwise every member may. Members receive message.edited.
//	@Tags			usrChat
//	@ID				usrEditMessage
//	@Accept			json
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			id			path		int				true	"Conversation ID"
//	@Param			messageId	path		int				true	"Message ID"
//	@Param			body		body		MessageEditIn	true	"Message edit"
//	@Success		200			{object}	MessageDTO
//	@Failure		400			{object}	Fail
//	@Failure		401			{object}	Fail
//	@Failure		403			{object}	Fail
//	@Failure		404			{object}	Fail
//	@Failure		409			{object}	Fail
//	@Failure		500			{object}	Fail
//	@Router			/usr/api/v1/chat/conversation/{id}/message/{messageId} [put]
func EditMessage(c fiber.Ctx) error {
	viewer, claimErr := internal.ClaimsID(&jwt, c)
	if claimErr != nil {
		return claimErr
	}
	convID, convIDErr := internal.ParseID(c)
	if convIDErr != nil {
		return convIDErr
	}
	messageID, messageIDErr := internal.ParseID(c, "messageId")
	if messageIDErr != nil {
		return messageIDErr
	}
	d, bodyErr := fext.BodyVarser[MessageEditIn](c)
	if bodyErr != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: bodyErr.Error()}
	}
	member, memberErr := membership(db.Tx, convID, viewer)
	if memberErr != nil {
		return memberErr
	}
	msg, msgErr := orms.First[db.Message](db.Tx, "id = ? AND conversation_id = ?", messageID, convID)
	if msgErr != nil {
		if errors.Is(msgErr, gorm.ErrRecordNotFound) {
			return &fext.Fail{Code: internal.RecordNotFound, Status: fiber.StatusNotFound}
		}
		return &fext.Fail{Code: internal.OperationFailed, System: msgErr}
	}
	if msg.SenderID != viewer {
		return &fext.Fail{Status: fiber.StatusForbidden, Message: "only the sender can edit"}
	}
	if msg.RecalledAt != nil {
		return &fext.Fail{Code: internal.InvalidData, Status: fiber.StatusConflict, Message: "message recalled"}
	}
	if msg.Kind == "voice" || msg.Kind == "sticker" || msg.Kind == "file" || msg.Kind == "invitation" {
		return &fext.Fail{Code: internal.InvalidData, Message: "message not editable"}
	}
	textLen := utf16Units(d.Text)
	if textLen > maxTextUnits {
		return &fext.Fail{Code: internal.InvalidData, Message: "message text too long"}
	}
	entities, entityErr := validateMessageEntities(db.Tx, convID, d.Entities, textLen)
	if entityErr != nil {
		return entityErr
	}
	var atts []db.Attachment
	if err := db.Tx.Where("message_id = ?", messageID).Order("position ASC, id ASC").Find(&atts).Error; err != nil {
		return &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	kind, kindErr := incomingMessageKind(d.Text, len(entities), atts, 0)
	if kindErr != nil {
		return kindErr
	}
	conv, convErr := orms.First[db.Conversation](db.Tx, convID)
	if convErr != nil {
		if errors.Is(convErr, gorm.ErrRecordNotFound) {
			return &fext.Fail{Code: internal.RecordNotFound, Status: fiber.StatusNotFound}
		}
		return &fext.Fail{Code: internal.OperationFailed, System: convErr}
	}
	if conv.Type == "group" && conv.EditAdmin && member.Role != "owner" && member.Role != "admin" {
		return &fext.Fail{Status: fiber.StatusForbidden, Message: "edit not allowed for your role"}
	}
	now := nowUTC()
	if err := orms.Transaction(db.Tx, func(tx *gorm.DB) error {
		if err := orms.UpdatesByID[db.Message](tx, messageID, map[string]any{
			"text":      d.Text,
			"kind":      kind,
			"edited_at": now,
		}); err != nil {
			return &fext.Fail{Code: internal.UpdateFailed, System: err}
		}
		if err := tx.Where("message_id = ?", messageID).Delete(&db.MessageEntity{}).Error; err != nil {
			return &fext.Fail{Code: internal.RemoveFailed, System: err}
		}
		if len(entities) > 0 {
			for i := range entities {
				entities[i].MessageID = messageID
			}
			if err := tx.CreateInBatches(&entities, 100).Error; err != nil {
				return &fext.Fail{Code: internal.CreateFailed, System: err}
			}
		}
		if cerr := recordChatChange(tx, 0, convID, ChangeEntityMessage, messageID, ChangeOpSync); cerr != nil {
			return cerr
		}
		return nil
	}); err != nil {
		return err
	}
	msg.Text = d.Text
	msg.Kind = kind
	msg.EditedAt = &now
	memberIDs, memberErr := conversationMemberIDs(db.Tx, convID)
	if memberErr != nil {
		return &fext.Fail{Code: internal.OperationFailed, System: memberErr}
	}
	ctx, ctxErr := loadMessageContext([]db.Message{msg})
	if ctxErr != nil {
		return ctxErr
	}
	var selfDTO MessageDTO
	for _, uid := range memberIDs {
		dto := buildMessageDTOs(uid, []db.Message{msg}, ctx)[0]
		realtime.Publish([]uint{uid}, "message.edited", dto)
		if uid == viewer {
			selfDTO = dto
		}
	}
	if selfDTO.ID == 0 {
		selfDTO = buildMessageDTOs(viewer, []db.Message{msg}, ctx)[0]
	}
	return c.JSON(selfDTO)
}

func cloneAttachmentFile(src db.Attachment) (string, error) {
	in, openErr := src.OpenFile()
	if openErr != nil {
		return "", openErr
	}
	defer func() {
		if cerr := in.Close(); cerr != nil {
			log.Warn("close source attachment: ", cerr)
		}
	}()
	suffix := strings.ToLower(filepath.Ext(src.Path))
	path := time.Now().UTC().Format("2006/01") + "/" + rands.Char(20) + suffix
	dest := conf.App.RPrivate + "/" + path
	if dirErr := os.MkdirAll(filepath.Dir(dest), 0o750); dirErr != nil {
		return "", dirErr
	}
	out, createErr := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o640)
	if createErr != nil {
		return "", createErr
	}
	if _, copyErr := io.Copy(out, in); copyErr != nil {
		if cerr := out.Close(); cerr != nil {
			log.Warn("close cloned attachment: ", cerr)
		}
		if rerr := os.Remove(dest); rerr != nil && !errors.Is(rerr, fs.ErrNotExist) {
			log.Warn("remove cloned attachment: ", rerr)
		}
		return "", copyErr
	}
	if closeErr := out.Close(); closeErr != nil {
		if rerr := os.Remove(dest); rerr != nil && !errors.Is(rerr, fs.ErrNotExist) {
			log.Warn("remove cloned attachment: ", rerr)
		}
		return "", closeErr
	}
	return path, nil
}

func removeClonedFiles(paths []string) {
	for _, p := range paths {
		if err := os.Remove(conf.App.RPrivate + "/" + p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			log.Warn("remove cloned attachment file: ", err)
		}
	}
}

// ForwardMessages godoc
//
//	@Summary		Forward messages
//	@Description	Copy up to 50 messages from one conversation the viewer belongs to into another conversation the viewer belongs to. Attachments are cloned and replies are dropped. Target members receive message.new.
//	@Tags			usrChat
//	@ID				usrForwardMessages
//	@Accept			json
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			body	body		ForwardIn	true	"Forward request"
//	@Success		200		{object}	MessageForwardOut
//	@Failure		400		{object}	Fail
//	@Failure		401		{object}	Fail
//	@Failure		403		{object}	Fail
//	@Failure		404		{object}	Fail
//	@Failure		409		{object}	Fail
//	@Failure		500		{object}	Fail
//	@Router			/usr/api/v1/chat/forward [post]
func ForwardMessages(c fiber.Ctx) error {
	viewer, claimErr := internal.ClaimsID(&jwt, c)
	if claimErr != nil {
		return claimErr
	}
	d, bodyErr := fext.BodyVarser[ForwardIn](c)
	if bodyErr != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: bodyErr.Error()}
	}
	seen := make(map[uint]struct{}, len(d.MessageIDs))
	ids := make([]uint, 0, len(d.MessageIDs))
	for _, id := range d.MessageIDs {
		if id == 0 {
			return &fext.Fail{Code: internal.InvalidData, Message: "invalid message ids"}
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	if len(ids) < 1 || len(ids) > 50 {
		return &fext.Fail{Code: internal.InvalidData, Message: "messageIds must contain 1-50 messages"}
	}
	slices.Sort(ids)
	var srcMsgs []db.Message
	if err := db.Tx.Model(&db.Message{}).
		Where("id IN ?", ids).
		Where("NOT EXISTS (SELECT 1 FROM message_deletions md WHERE md.message_id = messages.id AND md.user_id = ?)", viewer).
		Find(&srcMsgs).Error; err != nil {
		return &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	if len(srcMsgs) != len(ids) {
		return &fext.Fail{Code: internal.RecordNotFound, Status: fiber.StatusNotFound, Message: "message not found"}
	}
	srcByID := make(map[uint]db.Message, len(srcMsgs))
	srcConvID := srcMsgs[0].ConversationID
	for i := range srcMsgs {
		if srcMsgs[i].ConversationID != srcConvID {
			return &fext.Fail{Code: internal.InvalidData, Message: "messages must belong to one conversation"}
		}
		srcByID[srcMsgs[i].ID] = srcMsgs[i]
	}
	if _, err := membership(db.Tx, srcConvID, viewer); err != nil {
		return err
	}
	targetConv, targetConvErr := orms.First[db.Conversation](db.Tx, d.ConversationID)
	if targetConvErr != nil {
		if errors.Is(targetConvErr, gorm.ErrRecordNotFound) {
			return &fext.Fail{Code: internal.RecordNotFound, Status: fiber.StatusNotFound}
		}
		return &fext.Fail{Code: internal.OperationFailed, System: targetConvErr}
	}
	if _, err := membership(db.Tx, targetConv.ID, viewer); err != nil {
		return err
	}
	targetMemberIDs, merr := conversationMemberIDs(db.Tx, targetConv.ID)
	if merr != nil {
		return &fext.Fail{Code: internal.OperationFailed, System: merr}
	}
	targetMemberSet := make(map[uint]struct{}, len(targetMemberIDs))
	for _, uid := range targetMemberIDs {
		targetMemberSet[uid] = struct{}{}
	}
	if targetConv.Type == "private" {
		for _, uid := range targetMemberIDs {
			if uid != viewer && !areFriends(db.Tx, viewer, uid) {
				return &fext.Fail{Code: internal.FriendsRequired, Status: fiber.StatusForbidden, Message: "friends required"}
			}
		}
	}
	ordered := make([]db.Message, 0, len(ids))
	for _, id := range ids {
		msg := srcByID[id]
		if msg.RecalledAt != nil {
			return &fext.Fail{Code: internal.InvalidData, Status: fiber.StatusConflict, Message: "message recalled"}
		}
		if msg.Kind == "invitation" {
			return &fext.Fail{Code: internal.InvalidData, Status: fiber.StatusConflict, Message: "invitation messages cannot be forwarded"}
		}
		ordered = append(ordered, msg)
	}
	var srcEntities []db.MessageEntity
	if err := db.Tx.Where("message_id IN ?", ids).Find(&srcEntities).Error; err != nil {
		return &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	entBySrc := make(map[uint][]db.MessageEntity, len(ordered))
	for i := range srcEntities {
		entBySrc[srcEntities[i].MessageID] = append(entBySrc[srcEntities[i].MessageID], srcEntities[i])
	}
	var srcAtts []db.Attachment
	if err := db.Tx.Where("message_id IN ?", ids).Order("position ASC, id ASC").Find(&srcAtts).Error; err != nil {
		return &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	attBySrc := make(map[uint][]db.Attachment, len(ordered))
	for i := range srcAtts {
		if srcAtts[i].MessageID == nil {
			continue
		}
		attBySrc[*srcAtts[i].MessageID] = append(attBySrc[*srcAtts[i].MessageID], srcAtts[i])
	}
	type clonedAttachment struct {
		source db.Attachment
		path   string
		msgIdx int
	}
	var (
		clones     []clonedAttachment
		clonePaths []string
	)
	for i := range ordered {
		for _, src := range attBySrc[ordered[i].ID] {
			path, cerr := cloneAttachmentFile(src)
			if cerr != nil {
				removeClonedFiles(clonePaths)
				if errors.Is(cerr, fs.ErrNotExist) {
					return &fext.Fail{Code: internal.AttachmentInvalid, Status: fiber.StatusConflict, Message: "attachment unavailable"}
				}
				return &fext.Fail{Code: internal.OperationFailed, System: cerr}
			}
			clonePaths = append(clonePaths, path)
			clones = append(clones, clonedAttachment{source: src, path: path, msgIdx: i})
		}
	}
	newMsgs := make([]db.Message, len(ordered))
	for i := range ordered {
		src := ordered[i]
		nm := db.Message{
			ConversationID: targetConv.ID,
			SenderID:       viewer,
			Kind:           src.Kind,
			Text:           src.Text,
			ClientID:       uuid.NewString(),
		}
		if src.StickerID != nil {
			sid := *src.StickerID
			nm.StickerID = &sid
		}
		newMsgs[i] = nm
	}
	now := nowUTC()
	if err := orms.Transaction(db.Tx, func(tx *gorm.DB) error {
		for i := range newMsgs {
			if err := orms.Create(tx, &newMsgs[i]); err != nil {
				return &fext.Fail{Code: internal.CreateFailed, System: err}
			}
		}
		var newEntities []db.MessageEntity
		for i := range ordered {
			for _, ent := range entBySrc[ordered[i].ID] {
				if ent.Type == "mention" {
					targetID, ok := parseMentionTarget(ent.URL)
					if !ok {
						continue
					}
					if _, member := targetMemberSet[targetID]; !member {
						continue
					}
				}
				newEntities = append(newEntities, db.MessageEntity{
					MessageID: newMsgs[i].ID,
					Type:      ent.Type,
					Offset:    ent.Offset,
					Length:    ent.Length,
					URL:       ent.URL,
				})
			}
		}
		if len(newEntities) > 0 {
			if err := tx.CreateInBatches(&newEntities, 100).Error; err != nil {
				return &fext.Fail{Code: internal.CreateFailed, System: err}
			}
		}
		for i := range clones {
			mid := newMsgs[clones[i].msgIdx].ID
			row := db.Attachment{
				OwnerID:    viewer,
				Kind:       clones[i].source.Kind,
				Path:       clones[i].path,
				MIME:       clones[i].source.MIME,
				Size:       clones[i].source.Size,
				DurationMs: clones[i].source.DurationMs,
				Width:      clones[i].source.Width,
				Height:     clones[i].source.Height,
				Name:       clones[i].source.Name,
				MessageID:  &mid,
				Position:   clones[i].source.Position,
			}
			if err := orms.Create(tx, &row); err != nil {
				return &fext.Fail{Code: internal.CreateFailed, System: err}
			}
		}
		if err := orms.UpdatesByID[db.Conversation](tx, targetConv.ID, map[string]any{"last_message_at": now}); err != nil {
			return &fext.Fail{Code: internal.UpdateFailed, System: err}
		}
		if err := tx.Model(&db.ConversationMember{}).
			Where("conversation_id = ? AND hidden = ?", targetConv.ID, true).
			Update("hidden", false).Error; err != nil {
			return &fext.Fail{Code: internal.UpdateFailed, System: err}
		}
		for i := range newMsgs {
			if cerr := recordChatChange(tx, 0, targetConv.ID, ChangeEntityMessage, newMsgs[i].ID, ChangeOpSync); cerr != nil {
				return cerr
			}
		}
		return nil
	}); err != nil {
		removeClonedFiles(clonePaths)
		return err
	}
	memberIDs, memberErr := conversationMemberIDs(db.Tx, targetConv.ID)
	if memberErr != nil {
		return &fext.Fail{Code: internal.OperationFailed, System: memberErr}
	}
	ctx, ctxErr := loadMessageContext(newMsgs)
	if ctxErr != nil {
		return ctxErr
	}
	var selfDTOs []MessageDTO
	for _, uid := range memberIDs {
		dtos := buildMessageDTOs(uid, newMsgs, ctx)
		for j := range dtos {
			realtime.Publish([]uint{uid}, "message.new", dtos[j])
		}
		if uid == viewer {
			selfDTOs = dtos
		}
	}
	if selfDTOs == nil {
		selfDTOs = buildMessageDTOs(viewer, newMsgs, ctx)
	}
	return c.JSON(MessageForwardOut{Content: selfDTOs})
}

// HideConversation godoc
//
//	@Summary		Delete a conversation for me
//	@Description	Hide a conversation from the viewer's own conversation list without removing the membership, friendship, messages or group role. Publishes conversation.removed to the viewer's own connections. Idempotent.
//	@Tags			usrChat
//	@ID				usrHideConversation
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			id	path	int	true	"Conversation ID"
//	@Success		200
//	@Failure		400	{object}	Fail
//	@Failure		401	{object}	Fail
//	@Failure		403	{object}	Fail
//	@Failure		404	{object}	Fail
//	@Failure		500	{object}	Fail
//	@Router			/usr/api/v1/chat/conversation/{id} [delete]
func HideConversation(c fiber.Ctx) error {
	viewer, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	convID, err := internal.ParseID(c)
	if err != nil {
		return err
	}
	if _, merr := membership(db.Tx, convID, viewer); merr != nil {
		return merr
	}
	if txErr := orms.Transaction(db.Tx, func(tx *gorm.DB) error {
		if err := tx.Model(&db.ConversationMember{}).
			Where("conversation_id = ? AND user_id = ?", convID, viewer).
			Update("hidden", true).Error; err != nil {
			return &fext.Fail{Code: internal.UpdateFailed, System: err}
		}
		return recordChatChange(tx, viewer, convID, ChangeEntityConversation, convID, ChangeOpSync)
	}); txErr != nil {
		return txErr
	}
	notifyConversationRemoved(convID, []uint{viewer})
	return nil
}

// SearchMessages godoc
//
//	@Summary		Search conversation messages
//	@Description	Search the viewer's conversation messages by keyword and category, newest first. Recalled messages are excluded.
//	@Tags			usrChat
//	@ID				usrSearchMessages
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			id			path		int		true	"Conversation ID"
//	@Param			q			query		string	false	"Keyword, up to 100 runes"
//	@Param			category	query		string	false	"Category: all/media/sticker/file/link (default all)"
//	@Param			page		query		int		false	"Page number, starting at 1"
//	@Param			size		query		int		false	"Page size, 1-100 (default 20)"
//	@Success		200			{object}	MessageSearchPage
//	@Failure		400			{object}	Fail
//	@Failure		401			{object}	Fail
//	@Failure		403			{object}	Fail
//	@Failure		404			{object}	Fail
//	@Failure		500			{object}	Fail
//	@Router			/usr/api/v1/chat/conversation/{id}/message/search [get]
func SearchMessages(c fiber.Ctx) error {
	viewer, claimErr := internal.ClaimsID(&jwt, c)
	if claimErr != nil {
		return claimErr
	}
	convID, convIDErr := internal.ParseID(c)
	if convIDErr != nil {
		return convIDErr
	}
	q, queryErr := fext.QueryParser[MessageSearchQueries](c)
	if queryErr != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: queryErr.Error()}
	}
	if _, memberErr := membership(db.Tx, convID, viewer); memberErr != nil {
		return memberErr
	}
	category := strings.ToLower(strings.TrimSpace(q.Category))
	if category == "" {
		category = "all"
	}
	switch category {
	case "all", "media", "sticker", "file", "link":
	default:
		return &fext.Fail{Code: internal.InvalidData, Message: "invalid category"}
	}
	keyword := strings.TrimSpace(q.Q)
	if utf8.RuneCountInString(keyword) > 100 {
		return &fext.Fail{Code: internal.InvalidData, Message: "query too long"}
	}
	page := clampPage(q.Page)
	size := clampSize(q.Size)
	scope := func() *gorm.DB {
		qdb := db.Tx.Model(&db.Message{}).
			Where("messages.conversation_id = ? AND messages.recalled_at IS NULL", convID).
			Where("NOT EXISTS (SELECT 1 FROM message_deletions md WHERE md.message_id = messages.id AND md.user_id = ?)", viewer)
		switch category {
		case "media":
			qdb = qdb.Where("messages.kind IN ?", []string{"image", "video", "album"})
		case "sticker":
			qdb = qdb.Where("messages.kind = ?", "sticker")
		case "file":
			qdb = qdb.Where("messages.kind = ?", "file")
		case "link":
			qdb = qdb.Where("EXISTS (SELECT 1 FROM message_entities me WHERE me.message_id = messages.id AND me.type = 'link')")
		}
		if keyword == "" {
			return qdb
		}
		pattern := "%" + internal.EscapeLike(strings.ToLower(keyword)) + "%"
		switch category {
		case "media":
			qdb = qdb.Where("LOWER(messages.text) LIKE ? ESCAPE '!'", pattern)
		case "link":
			qdb = qdb.Where("(LOWER(messages.text) LIKE ? ESCAPE '!' OR EXISTS (SELECT 1 FROM message_entities me WHERE me.message_id = messages.id AND me.type = 'link' AND LOWER(me.url) LIKE ? ESCAPE '!'))", pattern, pattern)
		case "file":
			qdb = qdb.Where("EXISTS (SELECT 1 FROM attachments a WHERE a.message_id = messages.id AND LOWER(a.name) LIKE ? ESCAPE '!')", pattern)
		case "sticker":
			qdb = qdb.Where("EXISTS (SELECT 1 FROM stickers s WHERE s.id = messages.sticker_id AND LOWER(s.name) LIKE ? ESCAPE '!')", pattern)
		default:
			qdb = qdb.Where(
				"(LOWER(messages.text) LIKE ? ESCAPE '!' OR EXISTS (SELECT 1 FROM message_entities me WHERE me.message_id = messages.id AND me.type = 'link' AND LOWER(me.url) LIKE ? ESCAPE '!') OR EXISTS (SELECT 1 FROM attachments a WHERE a.message_id = messages.id AND LOWER(a.name) LIKE ? ESCAPE '!') OR EXISTS (SELECT 1 FROM stickers s WHERE s.id = messages.sticker_id AND LOWER(s.name) LIKE ? ESCAPE '!'))",
				pattern, pattern, pattern, pattern,
			)
		}
		return qdb
	}
	var total int64
	if err := scope().Count(&total).Error; err != nil {
		return &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	msgs := []db.Message{}
	if total > 0 {
		if err := scope().Order("messages.id DESC").Offset((page - 1) * size).Limit(size).Find(&msgs).Error; err != nil {
			return &fext.Fail{Code: internal.OperationFailed, System: err}
		}
	}
	content, err := loadMessageDTOs(viewer, msgs)
	if err != nil {
		return err
	}
	return c.JSON(MessageSearchPage{Total: total, Page: totalPages(total, size), Content: content})
}

// UpdateConversationPreference godoc
//
//	@Summary		Update conversation preference
//	@Description	Set the viewer's pinned and muted preference for a conversation. Publishes conversation.preference to the viewer.
//	@Tags			usrChat
//	@ID				usrUpdateConversationPreference
//	@Accept			json
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			id		path	int							true	"Conversation ID"
//	@Param			body	body	ConversationPreferenceIn	true	"Preference"
//	@Success		200
//	@Failure		400	{object}	Fail
//	@Failure		401	{object}	Fail
//	@Failure		403	{object}	Fail
//	@Failure		404	{object}	Fail
//	@Failure		500	{object}	Fail
//	@Router			/usr/api/v1/chat/conversation/{id}/preference [put]
func UpdateConversationPreference(c fiber.Ctx) error {
	viewer, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	convID, err := internal.ParseID(c)
	if err != nil {
		return err
	}
	d, err := fext.BodyVarser[ConversationPreferenceIn](c)
	if err != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: err.Error()}
	}
	if _, err := membership(db.Tx, convID, viewer); err != nil {
		return err
	}
	if txErr := orms.Transaction(db.Tx, func(tx *gorm.DB) error {
		if err := tx.Model(&db.ConversationMember{}).
			Where("conversation_id = ? AND user_id = ?", convID, viewer).
			Updates(map[string]any{"pinned": d.Pinned, "muted": d.Muted}).Error; err != nil {
			return &fext.Fail{Code: internal.UpdateFailed, System: err}
		}
		return recordChatChange(tx, viewer, convID, ChangeEntityConversation, convID, ChangeOpSync)
	}); txErr != nil {
		return txErr
	}
	realtime.Publish([]uint{viewer}, "conversation.preference", map[string]any{
		"conversationId": convID,
		"pinned":         d.Pinned,
		"muted":          d.Muted,
	})
	return nil
}
