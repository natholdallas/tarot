package adm

import (
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/log"
	"github.com/natholdallas/natools4go/fext"
	"github.com/natholdallas/natools4go/orms"
	"github.com/natholdallas/natools4go/pwd"
	"github.com/natholdallas/natools4go/rands"
	"github.com/natholdallas/natools4go/strs"
	"gorm.io/gorm"

	"tarot/internal/audit"
	"tarot/internal/auth"
	"tarot/internal/db"
	"tarot/internal/realtime"
	"tarot/internal/srv/internal"
)

type UserQueries struct {
	orms.Sorter
	orms.Pagination
	Banned string `query:"banned"`
}

type UsersPage struct {
	Total   int64     `json:"total"`
	Page    int64     `json:"page"`
	Content []db.User `json:"content"`
} //	@name	AdmUsersPage

type UserIn struct {
	Username string `json:"username" validate:"required,max=50"`
	Password string `json:"password" validate:"required,min=4,max=72"`
} //	@name	AdmUserIn

type UserUpdateIn struct {
	Username string `json:"username" validate:"required,max=50"`
} //	@name	AdmUserUpdateIn

type UserBanIn struct {
	Reason string `json:"reason" validate:"required,max=255"`
} //	@name	AdmUserBanIn

type UserFriend struct {
	ID       uint   `json:"id"`
	Username string `json:"username"`
	Avatar   string `json:"avatar"`
	Bio      string `json:"bio"`
	IsBanned bool   `json:"is_banned"`
} //	@name	AdmUserFriend

type UserFriendsPage struct {
	Total   int64        `json:"total"`
	Page    int64        `json:"page"`
	Content []UserFriend `json:"content"`
} //	@name	AdmUserFriendsPage

type UserFriendQueries struct {
	orms.Pagination
	Keyword string `query:"keyword"`
}

func (s *UserIn) Get() (*db.User, error) {
	hash, err := pwd.Hash(s.Password)
	if err != nil {
		return nil, err
	}
	return &db.User{
		Username: s.Username,
		Password: hash,
	}, nil
}

// ListUser godoc
//
//	@Summary		List Users
//	@Description	List users with pagination and sorting. Password hashes are never returned.
//	@Tags			admUser
//	@ID				admListUsers
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			column	query		string	false	"Sort column, a model field name"
//	@Param			desc	query		bool	false	"Sort descending"
//	@Param			page	query		int		false	"Page number, starting at 1"
//	@Param			size	query		int		false	"Page size, 1-100 (default 20)"
//	@Param			banned	query		bool	false	"Filter by banned state"
//	@Success		200		{object}	UsersPage
//	@Failure		400		{object}	Fail
//	@Failure		401		{object}	Fail
//	@Failure		500		{object}	Fail
//	@Router			/adm/api/v1/user [get]
func ListUser(c fiber.Ctx) error {
	q, err := fext.QueryParser[UserQueries](c)
	if err != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: err.Error()}
	}
	query := orms.QE[db.User](db.Tx).Scopes(q.Sorter.Scope)
	switch strings.ToLower(strings.TrimSpace(q.Banned)) {
	case "":
	case "true", "1":
		query = query.Where("is_banned = ?", true)
	case "false", "0":
		query = query.Where("is_banned = ?", false)
	default:
		return &fext.Fail{Code: internal.InvalidData, Message: "invalid banned filter"}
	}
	page, dbq := query.Paginate(q.Pagination)
	if dbq.Error != nil {
		return &fext.Fail{Code: internal.OperationFailed, System: dbq.Error}
	}
	return c.JSON(page)
}

// FindUser godoc
//
//	@Summary		Find User by ID
//	@Description	Find one user by ID. Password hashes are never returned.
//	@Tags			admUser
//	@ID				admFindUser
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			id	path		int	true	"User ID"
//	@Success		200	{object}	User
//	@Failure		400	{object}	Fail
//	@Failure		401	{object}	Fail
//	@Failure		404	{object}	Fail
//	@Router			/adm/api/v1/user/{id} [get]
func FindUser(c fiber.Ctx) error {
	id, err := internal.ParseID(c)
	if err != nil {
		return err
	}
	v, err := orms.First[db.User](db.Tx, id)
	if err != nil {
		return &fext.Fail{Code: internal.RecordNotFound, System: err, Status: fiber.StatusNotFound}
	}
	return c.JSON(v)
}

// ensureUserTx reports a 404 for an ID that has no row inside a transaction.
func ensureUserTx(tx *gorm.DB, id uint) error {
	if !orms.Exists[db.User](tx.Where("id = ?", id)) {
		return &fext.Fail{Code: internal.RecordNotFound, Status: fiber.StatusNotFound}
	}
	return nil
}

// CreateUser godoc
//
//	@Summary		Create User
//	@Description	Create a user. Returns an empty 200; the username must be unique.
//	@Tags			admUser
//	@ID				admCreateUser
//	@Accept			json
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			body	body	UserIn	true	"User object"
//	@Success		200
//	@Failure		400	{object}	Fail
//	@Failure		401	{object}	Fail
//	@Failure		409	{object}	Fail
//	@Failure		500	{object}	Fail
//	@Router			/adm/api/v1/user [post]
func CreateUser(c fiber.Ctx) error {
	d, err := fext.BodyVarser[UserIn](c)
	if err != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: err.Error()}
	}
	actorID, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	v, err := d.Get()
	if err != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: err.Error()}
	}
	if err := orms.Transaction(db.Tx, func(tx *gorm.DB) error {
		if orms.Exists[db.User](tx.Where("username = ?", d.Username)) {
			return &fext.Fail{Code: internal.CreateFailed, Status: fiber.StatusConflict, Message: "username already exists"}
		}
		if err := orms.Create(tx, v); err != nil {
			return &fext.Fail{Code: internal.CreateFailed, System: err}
		}
		if err := audit.Record(c, tx, actorID, audit.ActionUserCreate, "user",
			strs.FormatUint(v.ID), map[string]any{"username": v.Username}); err != nil {
			return &fext.Fail{Code: internal.CreateFailed, System: err}
		}
		return nil
	}); err != nil {
		return err
	}
	return nil
}

// UpdateUser godoc
//
//	@Summary		Update User
//	@Description	Rename a user. Returns an empty 200; the username must be unique.
//	@Tags			admUser
//	@ID				admUpdateUser
//	@Accept			json
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			id		path	int				true	"User ID"
//	@Param			body	body	UserUpdateIn	true	"User object"
//	@Success		200
//	@Failure		400	{object}	Fail
//	@Failure		401	{object}	Fail
//	@Failure		404	{object}	Fail
//	@Failure		409	{object}	Fail
//	@Failure		500	{object}	Fail
//	@Router			/adm/api/v1/user/{id} [put]
func UpdateUser(c fiber.Ctx) error {
	id, err := internal.ParseID(c)
	if err != nil {
		return err
	}
	d, err := fext.BodyVarser[UserUpdateIn](c)
	if err != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: err.Error()}
	}
	actorID, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	if err := orms.Transaction(db.Tx, func(tx *gorm.DB) error {
		if err := ensureUserTx(tx, id); err != nil {
			return err
		}
		if orms.Exists[db.User](tx.Where("username = ? AND id <> ?", d.Username, id)) {
			return &fext.Fail{Code: internal.UpdateFailed, Status: fiber.StatusConflict, Message: "username already exists"}
		}
		if err := orms.UpdatesByID[db.User](tx, id, map[string]any{"username": d.Username}); err != nil {
			return &fext.Fail{Code: internal.UpdateFailed, System: err}
		}
		if err := audit.Record(c, tx, actorID, audit.ActionUserUpdate, "user",
			strs.FormatUint(id), map[string]any{"username": d.Username}); err != nil {
			return &fext.Fail{Code: internal.UpdateFailed, System: err}
		}
		return nil
	}); err != nil {
		return err
	}
	return nil
}

// BanUser godoc
//
//	@Summary		Ban User
//	@Description	Ban a user immediately: the next request returns 403 err.user.banned, refresh tokens are revoked and live WebSocket connections are closed with code 4001. Idempotent.
//	@Tags			admUser
//	@ID				admBanUser
//	@Accept			json
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			id		path	int			true	"User ID"
//	@Param			body	body	UserBanIn	true	"Ban reason"
//	@Success		200
//	@Failure		400	{object}	Fail
//	@Failure		401	{object}	Fail
//	@Failure		404	{object}	Fail
//	@Failure		500	{object}	Fail
//	@Router			/adm/api/v1/user/{id}/ban [post]
func BanUser(c fiber.Ctx) error {
	id, err := internal.ParseID(c)
	if err != nil {
		return err
	}
	d, err := fext.BodyVarser[UserBanIn](c)
	if err != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: err.Error()}
	}
	reason := strings.TrimSpace(d.Reason)
	if reason == "" {
		return &fext.Fail{Code: internal.InvalidData, Message: "ban reason is required"}
	}
	actorID, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	now := time.Now()
	if err := orms.Transaction(db.Tx, func(tx *gorm.DB) error {
		u, err := orms.First[db.User](tx, id)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return &fext.Fail{Code: internal.RecordNotFound, Status: fiber.StatusNotFound}
			}
			return &fext.Fail{Code: internal.UpdateFailed, System: err}
		}
		if err := orms.UpdatesByID[db.User](tx, id, map[string]any{
			"is_banned":  true,
			"ban_reason": reason,
			"banned_at":  now,
		}); err != nil {
			return &fext.Fail{Code: internal.UpdateFailed, System: err}
		}
		if err := audit.Record(c, tx, actorID, audit.ActionUserBan, "user",
			strs.FormatUint(id), map[string]any{"username": u.Username, "reason": reason}); err != nil {
			return &fext.Fail{Code: internal.UpdateFailed, System: err}
		}
		if err := auth.Usr.RevokeAll(strs.FormatUint(id)); err != nil {
			return &fext.Fail{Status: fiber.StatusInternalServerError, System: err}
		}
		return nil
	}); err != nil {
		return err
	}
	realtime.Kick(id)
	return nil
}

// UnbanUser godoc
//
//	@Summary		Unban User
//	@Description	Clear a user's ban reason and time. Idempotent.
//	@Tags			admUser
//	@ID				admUnbanUser
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			id	path	int	true	"User ID"
//	@Success		200
//	@Failure		400	{object}	Fail
//	@Failure		401	{object}	Fail
//	@Failure		404	{object}	Fail
//	@Failure		500	{object}	Fail
//	@Router			/adm/api/v1/user/{id}/ban [delete]
func UnbanUser(c fiber.Ctx) error {
	id, err := internal.ParseID(c)
	if err != nil {
		return err
	}
	actorID, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	if err := orms.Transaction(db.Tx, func(tx *gorm.DB) error {
		u, err := orms.First[db.User](tx, id)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return &fext.Fail{Code: internal.RecordNotFound, Status: fiber.StatusNotFound}
			}
			return &fext.Fail{Code: internal.UpdateFailed, System: err}
		}
		if err := orms.UpdatesByID[db.User](tx, id, map[string]any{
			"is_banned":  false,
			"ban_reason": "",
			"banned_at":  gorm.Expr("NULL"),
		}); err != nil {
			return &fext.Fail{Code: internal.UpdateFailed, System: err}
		}
		if err := audit.Record(c, tx, actorID, audit.ActionUserUnban, "user",
			strs.FormatUint(id), map[string]any{"username": u.Username}); err != nil {
			return &fext.Fail{Code: internal.UpdateFailed, System: err}
		}
		return nil
	}); err != nil {
		return err
	}
	return nil
}

// ListUserFriends godoc
//
//	@Summary		List a user's friends
//	@Description	Paginated list of the user's accepted friends, sorted by username. Password hashes are never returned.
//	@Tags			admUser
//	@ID				admListUserFriends
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			id		path		int		true	"User ID"
//	@Param			page	query		int		false	"Page number, starting at 1"
//	@Param			size	query		int		false	"Page size, 1-100 (default 20)"
//	@Param			keyword	query		string	false	"Username prefix filter"
//	@Success		200		{object}	UserFriendsPage
//	@Failure		400		{object}	Fail
//	@Failure		401		{object}	Fail
//	@Failure		404		{object}	Fail
//	@Failure		500		{object}	Fail
//	@Router			/adm/api/v1/user/{id}/friends [get]
func ListUserFriends(c fiber.Ctx) error {
	id, err := internal.ParseID(c)
	if err != nil {
		return err
	}
	q, err := fext.QueryParser[UserFriendQueries](c)
	if err != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: err.Error()}
	}
	if !orms.Exists[db.User](db.Tx.Where("id = ?", id)) {
		return &fext.Fail{Code: internal.RecordNotFound, Status: fiber.StatusNotFound}
	}
	keyword := strings.TrimSpace(q.Keyword)
	build := func() *gorm.DB {
		base := db.Tx.Table("users AS u").
			Joins("JOIN friendships f ON f.friend_id = u.id").
			Where("f.user_id = ?", id)
		if keyword != "" {
			base = base.Where("u.username LIKE ? ESCAPE '!'", internal.EscapeLike(keyword)+"%")
		}
		return base
	}
	var total int64
	if err := build().Count(&total).Error; err != nil {
		return &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	var content []UserFriend
	if err := build().
		Select("u.id, u.username, u.avatar, u.bio, u.is_banned").
		Order("u.username ASC").
		Scopes(q.Pagination.Scope).
		Scan(&content).Error; err != nil {
		return &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	if content == nil {
		content = []UserFriend{}
	}
	page := int64(q.Page)
	if page < 1 {
		page = 1
	}
	return c.JSON(UserFriendsPage{Total: total, Page: page, Content: content})
}

// RemoveUser godoc
//
//	@Summary		Remove User
//	@Description	Delete a user, its posts/comments/likes, private conversations, group memberships, friends, login records, messages, attachments and media rows, and revoke every refresh token issued to it.
//	@Tags			admUser
//	@ID				admDeleteUser
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			id	path	int	true	"User ID"
//	@Success		200
//	@Failure		400	{object}	Fail
//	@Failure		401	{object}	Fail
//	@Failure		404	{object}	Fail
//	@Failure		500	{object}	Fail
//	@Router			/adm/api/v1/user/{id} [delete]
func RemoveUser(c fiber.Ctx) error {
	id, idErr := internal.ParseID(c)
	if idErr != nil {
		return idErr
	}
	actorID, claimErr := internal.ClaimsID(&jwt, c)
	if claimErr != nil {
		return claimErr
	}
	v, userErr := orms.First[db.User](db.Tx, id)
	if userErr != nil {
		if errors.Is(userErr, gorm.ErrRecordNotFound) {
			return &fext.Fail{Code: internal.RecordNotFound, Status: fiber.StatusNotFound}
		}
		return &fext.Fail{Code: internal.RemoveFailed, System: userErr}
	}
	var (
		attachments     []db.Attachment
		mediaRows       []db.Media
		notifyGroups    = map[uint][]uint{}
		dissolvedConvs  []uint
		deleteAttachIDs = map[uint]struct{}{}
	)
	collectAttachments := func(tx *gorm.DB, query string, args ...any) error {
		conds := append([]any{query}, args...)
		rows, err := orms.Find[db.Attachment](tx, conds...)
		if err != nil {
			return err
		}
		for i := range rows {
			if _, ok := deleteAttachIDs[rows[i].ID]; ok {
				continue
			}
			deleteAttachIDs[rows[i].ID] = struct{}{}
			attachments = append(attachments, rows[i])
		}
		return nil
	}
	if err := orms.Transaction(db.Tx, func(tx *gorm.DB) error {
		// Posts owned by the user: remove their comments, likes, audience and
		// attachments first.
		var postIDs []uint
		if err := tx.Model(&db.Post{}).Where("user_id = ?", id).Pluck("id", &postIDs).Error; err != nil {
			return &fext.Fail{Code: internal.RemoveFailed, System: err}
		}
		if len(postIDs) > 0 {
			if err := collectAttachments(tx, "post_id IN ?", postIDs); err != nil {
				return &fext.Fail{Code: internal.RemoveFailed, System: err}
			}
			if err := tx.Where("post_id IN ?", postIDs).Delete(&db.Attachment{}).Error; err != nil {
				return &fext.Fail{Code: internal.RemoveFailed, System: err}
			}
			if err := tx.Where("post_id IN ?", postIDs).Delete(&db.PostComment{}).Error; err != nil {
				return &fext.Fail{Code: internal.RemoveFailed, System: err}
			}
			if err := tx.Where("post_id IN ?", postIDs).Delete(&db.PostLike{}).Error; err != nil {
				return &fext.Fail{Code: internal.RemoveFailed, System: err}
			}
			if err := tx.Where("post_id IN ?", postIDs).Delete(&db.PostAudience{}).Error; err != nil {
				return &fext.Fail{Code: internal.RemoveFailed, System: err}
			}
			if err := tx.Where("id IN ?", postIDs).Delete(&db.Post{}).Error; err != nil {
				return &fext.Fail{Code: internal.RemoveFailed, System: err}
			}
		}
		// Comments, likes, and selected-audience rows this user created on other
		// posts also go.
		if err := tx.Where("user_id = ?", id).Delete(&db.PostComment{}).Error; err != nil {
			return &fext.Fail{Code: internal.RemoveFailed, System: err}
		}
		if err := tx.Where("user_id = ?", id).Delete(&db.PostLike{}).Error; err != nil {
			return &fext.Fail{Code: internal.RemoveFailed, System: err}
		}
		if err := tx.Where("user_id = ?", id).Delete(&db.PostAudience{}).Error; err != nil {
			return &fext.Fail{Code: internal.RemoveFailed, System: err}
		}

		// Conversations the user belongs to: private chats are deleted outright;
		// groups the user owns are dissolved; other groups only lose the member.
		// Sticker packs and their stickers belong to the user.
		var packIDs []uint
		if err := tx.Model(&db.StickerPack{}).Where("user_id = ?", id).Pluck("id", &packIDs).Error; err != nil {
			return &fext.Fail{Code: internal.RemoveFailed, System: err}
		}
		if len(packIDs) > 0 {
			if err := tx.Where("pack_id IN ?", packIDs).Delete(&db.Sticker{}).Error; err != nil {
				return &fext.Fail{Code: internal.RemoveFailed, System: err}
			}
		}
		if err := tx.Where("user_id = ?", id).Delete(&db.StickerPack{}).Error; err != nil {
			return &fext.Fail{Code: internal.RemoveFailed, System: err}
		}

		var convIDs []uint
		var dissolveIDs []uint
		if err := tx.Model(&db.ConversationMember{}).Where("user_id = ?", id).Pluck("conversation_id", &convIDs).Error; err != nil {
			return &fext.Fail{Code: internal.RemoveFailed, System: err}
		}
		if len(convIDs) > 0 {
			var toDelete []db.Conversation
			if err := tx.Where("id IN ? AND (type = ? OR owner_id = ?)", convIDs, "private", id).
				Find(&toDelete).Error; err != nil {
				return &fext.Fail{Code: internal.RemoveFailed, System: err}
			}
			dissolvedConvs = make([]uint, 0, len(toDelete))
			dissolveIDs = make([]uint, 0, len(toDelete))
			for i := range toDelete {
				dissolveIDs = append(dissolveIDs, toDelete[i].ID)
				dissolvedConvs = append(dissolvedConvs, toDelete[i].ID)
				var members []uint
				if err := tx.Model(&db.ConversationMember{}).
					Where("conversation_id = ? AND user_id <> ?", toDelete[i].ID, id).
					Pluck("user_id", &members).Error; err != nil {
					return &fext.Fail{Code: internal.RemoveFailed, System: err}
				}
				notifyGroups[toDelete[i].ID] = members
			}
			if len(dissolveIDs) > 0 {
				var msgIDs []uint
				if err := tx.Model(&db.Message{}).Where("conversation_id IN ?", dissolveIDs).Pluck("id", &msgIDs).Error; err != nil {
					return &fext.Fail{Code: internal.RemoveFailed, System: err}
				}
				if len(msgIDs) > 0 {
					if err := collectAttachments(tx, "message_id IN ?", msgIDs); err != nil {
						return &fext.Fail{Code: internal.RemoveFailed, System: err}
					}
					if err := tx.Where("message_id IN ?", msgIDs).Delete(&db.Attachment{}).Error; err != nil {
						return &fext.Fail{Code: internal.RemoveFailed, System: err}
					}
					if err := tx.Where("message_id IN ?", msgIDs).Delete(&db.MessageEntity{}).Error; err != nil {
						return &fext.Fail{Code: internal.RemoveFailed, System: err}
					}
				}
				if err := tx.Where("conversation_id IN ?", dissolveIDs).Delete(&db.Message{}).Error; err != nil {
					return &fext.Fail{Code: internal.RemoveFailed, System: err}
				}
				if err := tx.Where("conversation_id IN ?", dissolveIDs).Delete(&db.ConversationMember{}).Error; err != nil {
					return &fext.Fail{Code: internal.RemoveFailed, System: err}
				}
				if err := tx.Where("id IN ?", dissolveIDs).Delete(&db.Conversation{}).Error; err != nil {
					return &fext.Fail{Code: internal.RemoveFailed, System: err}
				}
			}
		}
		// Per-viewer message deletions and group invitations tied to the user
		// or to a conversation that was dissolved with them.
		if len(dissolveIDs) > 0 {
			if err := tx.Where("user_id = ? OR conversation_id IN ?", id, dissolveIDs).
				Delete(&db.MessageDeletion{}).Error; err != nil {
				return &fext.Fail{Code: internal.RemoveFailed, System: err}
			}
			if err := tx.Where("inviter_id = ? OR invitee_id = ? OR conversation_id IN ? OR group_id IN ?",
				id, id, dissolveIDs, dissolveIDs).
				Delete(&db.GroupInvitation{}).Error; err != nil {
				return &fext.Fail{Code: internal.RemoveFailed, System: err}
			}
		} else {
			if err := tx.Where("user_id = ?", id).Delete(&db.MessageDeletion{}).Error; err != nil {
				return &fext.Fail{Code: internal.RemoveFailed, System: err}
			}
			if err := tx.Where("inviter_id = ? OR invitee_id = ?", id, id).
				Delete(&db.GroupInvitation{}).Error; err != nil {
				return &fext.Fail{Code: internal.RemoveFailed, System: err}
			}
		}

		// Messages sent by this user in surviving groups and their attachments.
		var sentIDs []uint
		if err := tx.Model(&db.Message{}).Where("sender_id = ?", id).Pluck("id", &sentIDs).Error; err != nil {
			return &fext.Fail{Code: internal.RemoveFailed, System: err}
		}
		if len(sentIDs) > 0 {
			if err := collectAttachments(tx, "message_id IN ?", sentIDs); err != nil {
				return &fext.Fail{Code: internal.RemoveFailed, System: err}
			}
			if err := tx.Where("message_id IN ?", sentIDs).Delete(&db.Attachment{}).Error; err != nil {
				return &fext.Fail{Code: internal.RemoveFailed, System: err}
			}
			if err := tx.Where("message_id IN ?", sentIDs).Delete(&db.MessageEntity{}).Error; err != nil {
				return &fext.Fail{Code: internal.RemoveFailed, System: err}
			}
			if err := tx.Where("id IN ?", sentIDs).Delete(&db.Message{}).Error; err != nil {
				return &fext.Fail{Code: internal.RemoveFailed, System: err}
			}
		}
		if err := tx.Where("user_id = ?", id).Delete(&db.ConversationMember{}).Error; err != nil {
			return &fext.Fail{Code: internal.RemoveFailed, System: err}
		}

		// Every attachment owned by the user (including unbound uploads).
		if err := collectAttachments(tx, "owner_id = ?", id); err != nil {
			return &fext.Fail{Code: internal.RemoveFailed, System: err}
		}
		if err := tx.Where("owner_id = ?", id).Delete(&db.Attachment{}).Error; err != nil {
			return &fext.Fail{Code: internal.RemoveFailed, System: err}
		}

		// Social graph and sign-in history.
		if err := tx.Where("user_id = ? OR friend_id = ?", id, id).Delete(&db.Friendship{}).Error; err != nil {
			return &fext.Fail{Code: internal.RemoveFailed, System: err}
		}
		if err := tx.Where("from_id = ? OR to_id = ?", id, id).Delete(&db.FriendRequest{}).Error; err != nil {
			return &fext.Fail{Code: internal.RemoveFailed, System: err}
		}
		if err := tx.Where("user_id = ?", id).Delete(&db.LoginRecord{}).Error; err != nil {
			return &fext.Fail{Code: internal.RemoveFailed, System: err}
		}

		rows, findErr := orms.Find[db.Media](tx, "user_id = ?", id)
		if findErr != nil {
			return &fext.Fail{Code: internal.RemoveFailed, System: findErr}
		}
		mediaRows = rows
		if err := audit.Record(c, tx, actorID, audit.ActionUserDelete, "user",
			strs.FormatUint(id), map[string]any{"username": v.Username}); err != nil {
			return &fext.Fail{Code: internal.RemoveFailed, System: err}
		}
		if err := tx.Delete(&db.User{}, id).Error; err != nil {
			return &fext.Fail{Code: internal.RemoveFailed, System: err}
		}
		if err := auth.Usr.RevokeAll(strs.FormatUint(id)); err != nil {
			return &fext.Fail{Status: fiber.StatusInternalServerError, System: err}
		}
		return nil
	}); err != nil {
		return err
	}

	// After commit: attachment files, public media, avatar, tokens, sockets and
	// conversation-removed notifications.
	for i := range attachments {
		if err := attachments[i].RemoveFile(); err != nil {
			log.Warn("remove user attachment file: ", err)
		}
	}
	adminAvatars, perr := orms.PluckStrings[db.Admin](db.Tx, "avatar")
	if perr != nil {
		log.Warn("list admin avatars: ", perr)
	}
	for i := range mediaRows {
		if mediaRows[i].URL != "" && slices.Contains(adminAvatars, mediaRows[i].URL) {
			continue
		}
		if rerr := db.RemoveByID(db.Tx, mediaRows[i].ID); rerr != nil {
			log.Warn("remove user media: ", rerr)
		}
	}
	if !slices.Contains(adminAvatars, v.Avatar) {
		internal.RemoveMediaByURL(v.Avatar, id)
	}
	realtime.Kick(id)
	for _, convID := range dissolvedConvs {
		if members := notifyGroups[convID]; len(members) > 0 {
			realtime.Publish(members, "conversation.removed", map[string]any{"conversationId": convID})
		}
	}
	return nil
}

type ResetUserPasswordOut struct {
	Password string `json:"password"`
} //	@name	AdmResetUserPasswordOut

// ResetUserPassword godoc
//
//	@Summary		Reset User password
//	@Description	Reset a user password to a new one, returned once. An empty password generates a random one.
//	@Tags			admUser
//	@ID				admResetUserPassword
//	@Accept			json
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			id		path		int					true	"User ID"
//	@Param			body	body		TargetPasswordIn	true	"Password object (empty password = random)"
//	@Success		200		{object}	ResetUserPasswordOut
//	@Failure		400		{object}	Fail
//	@Failure		401		{object}	Fail
//	@Failure		404		{object}	Fail
//	@Failure		500		{object}	Fail
//	@Router			/adm/api/v1/user/{id}/reset-password [post]
func ResetUserPassword(c fiber.Ctx) error {
	id, err := internal.ParseID(c)
	if err != nil {
		return err
	}
	d, err := fext.BodyVarser[TargetPasswordIn](c)
	if err != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: err.Error()}
	}
	actorID, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	plain := d.Password
	if plain == "" {
		plain = rands.Char(20)
	}
	hash, err := pwd.Hash(plain)
	if err != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: err.Error()}
	}
	if err := orms.Transaction(db.Tx, func(tx *gorm.DB) error {
		if err := ensureUserTx(tx, id); err != nil {
			return err
		}
		if err := orms.UpdatesByID[db.User](tx, id, map[string]any{"password": hash}); err != nil {
			return &fext.Fail{Code: internal.UpdateFailed, System: err}
		}
		if err := audit.Record(c, tx, actorID, audit.ActionUserResetPassword, "user",
			strs.FormatUint(id), nil); err != nil {
			return &fext.Fail{Code: internal.UpdateFailed, System: err}
		}
		if err := auth.Usr.RevokeAll(strs.FormatUint(id)); err != nil {
			return &fext.Fail{Status: fiber.StatusInternalServerError, System: err}
		}
		return nil
	}); err != nil {
		return err
	}
	realtime.Kick(id)
	return c.JSON(ResetUserPasswordOut{Password: plain})
}
