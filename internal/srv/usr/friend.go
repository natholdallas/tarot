package usr

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gofiber/fiber/v3"
	"github.com/natholdallas/natools4go/fext"
	"github.com/natholdallas/natools4go/orms"
	"gorm.io/gorm"

	"tarot/internal/db"
	"tarot/internal/srv/internal"
)

type FriendsPage struct {
	Total   int64        `json:"total"`
	Page    int64        `json:"page"`
	Content []PublicUser `json:"content"`
} //	@name	UsrFriendsPage

type FriendRequestIn struct {
	TarotNo uint64 `json:"tarotNo" validate:"required,gt=0"`
	Message string `json:"message" validate:"max=255"`
} //	@name	UsrFriendRequestIn

type FriendRequestQueries struct {
	orms.Pagination
	Direction string `query:"direction"`
} //	@name	UsrFriendRequestQueries

type FriendRequestItem struct {
	ID        uint       `json:"id"`
	User      PublicUser `json:"user"`
	Message   string     `json:"message"`
	CreatedAt time.Time  `json:"createdAt"`
} //	@name	UsrFriendRequestItem

type FriendRequestsPage struct {
	Total   int64               `json:"total"`
	Page    int64               `json:"page"`
	Content []FriendRequestItem `json:"content"`
} //	@name	UsrFriendRequestsPage

// ListFriends godoc
//
//	@Summary		List my friends
//	@Description	List the signed-in user's accepted friends with pagination, sorted by username.
//	@Tags			usrFriend
//	@ID				usrListFriends
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			page	query		int	false	"Page number, starting at 1"
//	@Param			size	query		int	false	"Page size, 1-100 (default 20)"
//	@Success		200		{object}	FriendsPage
//	@Failure		400		{object}	Fail
//	@Failure		401		{object}	Fail
//	@Failure		500		{object}	Fail
//	@Router			/usr/api/v1/friend [get]
func ListFriends(c fiber.Ctx) error {
	viewer, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	q, err := fext.QueryParser[orms.Pagination](c)
	if err != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: err.Error()}
	}
	page := clampPage(q.Page)
	size := clampSize(q.Size)
	var total int64
	if err := db.Tx.Model(&db.Friendship{}).Where("user_id = ?", viewer).Count(&total).Error; err != nil {
		return &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	var users []db.User
	if err := db.Tx.Table("users AS u").
		Select("u.*").
		Joins("JOIN friendships f ON f.friend_id = u.id").
		Where("f.user_id = ?", viewer).
		Order("u.username ASC").
		Offset((page - 1) * size).
		Limit(size).
		Scan(&users).Error; err != nil {
		return &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	content := make([]PublicUser, 0, len(users))
	for i := range users {
		content = append(content, publicUser(users[i]))
	}
	return c.JSON(FriendsPage{Total: total, Page: totalPages(total, size), Content: content})
}

// CreateFriendRequest godoc
//
//	@Summary		Send a friend request
//	@Description	Send a friend request addressed by the recipient's tarot number; no other lookup is accepted. Fails with 404 for an unknown number and 409 when already friends or a pending request exists in either direction.
//	@Tags			usrFriend
//	@ID				usrCreateFriendRequest
//	@Accept			json
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			body	body	FriendRequestIn	true	"Friend request"
//	@Success		200
//	@Failure		400	{object}	Fail
//	@Failure		401	{object}	Fail
//	@Failure		403	{object}	Fail
//	@Failure		404	{object}	Fail
//	@Failure		409	{object}	Fail
//	@Failure		500	{object}	Fail
//	@Router			/usr/api/v1/friend/request [post]
func CreateFriendRequest(c fiber.Ctx) error {
	viewer, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	d, err := fext.BodyVarser[FriendRequestIn](c)
	if err != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: err.Error()}
	}
	message := strings.TrimSpace(d.Message)
	if utf8.RuneCountInString(message) > 255 {
		return &fext.Fail{Code: internal.InvalidData, Message: "message too long"}
	}
	var targetID uint
	if err := orms.Transaction(db.Tx, func(tx *gorm.DB) error {
		target, findErr := orms.First[db.User](tx, "tarot_no = ?", d.TarotNo)
		if findErr != nil {
			if findErr == gorm.ErrRecordNotFound {
				return &fext.Fail{Code: internal.RecordNotFound, Status: fiber.StatusNotFound, Message: "user not found"}
			}
			return &fext.Fail{Code: internal.OperationFailed, System: findErr}
		}
		targetID = target.ID
		if target.ID == viewer {
			return &fext.Fail{Code: internal.InvalidData, Message: "cannot add yourself"}
		}
		if areFriends(tx, viewer, target.ID) {
			return &fext.Fail{Code: internal.AlreadyFriends, Status: fiber.StatusConflict, Message: "already friends"}
		}
		var n int64
		if err := tx.Model(&db.FriendRequest{}).
			Where("status = ? AND ((from_id = ? AND to_id = ?) OR (from_id = ? AND to_id = ?))",
				"pending", viewer, target.ID, target.ID, viewer).
			Count(&n).Error; err != nil {
			return &fext.Fail{Code: internal.CreateFailed, System: err}
		}
		if n > 0 {
			return &fext.Fail{Code: internal.FriendRequestPending, Status: fiber.StatusConflict, Message: "friend request already pending"}
		}
		req := db.FriendRequest{FromID: viewer, ToID: target.ID, Message: message, Status: "pending"}
		if err := orms.Create(tx, &req); err != nil {
			if errors.Is(err, gorm.ErrDuplicatedKey) {
				return &fext.Fail{Code: internal.FriendRequestPending, Status: fiber.StatusConflict, Message: "friend request already pending"}
			}
			return &fext.Fail{Code: internal.CreateFailed, System: err}
		}
		return nil
	}); err != nil {
		return err
	}
	notifyFriendChanged(viewer, targetID)
	return nil
}

// ListFriendRequests godoc
//
//	@Summary		List my pending friend requests
//	@Description	List pending incoming or outgoing friend requests with the other user's public profile.
//	@Tags			usrFriend
//	@ID				usrListFriendRequests
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			direction	query		string	false	"incoming (default) or outgoing"
//	@Param			page		query		int		false	"Page number, starting at 1"
//	@Param			size		query		int		false	"Page size, 1-100 (default 20)"
//	@Success		200			{object}	FriendRequestsPage
//	@Failure		400			{object}	Fail
//	@Failure		401			{object}	Fail
//	@Failure		500			{object}	Fail
//	@Router			/usr/api/v1/friend/request [get]
func ListFriendRequests(c fiber.Ctx) error {
	viewer, claimErr := internal.ClaimsID(&jwt, c)
	if claimErr != nil {
		return claimErr
	}
	q, qErr := fext.QueryParser[FriendRequestQueries](c)
	if qErr != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: qErr.Error()}
	}
	direction := strings.ToLower(strings.TrimSpace(q.Direction))
	if direction == "" {
		direction = "incoming"
	}
	page := clampPage(q.Page)
	size := clampSize(q.Size)
	base := db.Tx.Model(&db.FriendRequest{}).Where("status = ?", "pending")
	switch direction {
	case "incoming":
		base = base.Where("to_id = ?", viewer)
	case "outgoing":
		base = base.Where("from_id = ?", viewer)
	default:
		return &fext.Fail{Code: internal.InvalidData, Message: "direction must be incoming or outgoing"}
	}
	var total int64
	if err := base.Count(&total).Error; err != nil {
		return &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	var reqs []db.FriendRequest
	if err := base.Order("created_at DESC").Order("id DESC").
		Offset((page - 1) * size).Limit(size).Find(&reqs).Error; err != nil {
		return &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	otherIDs := make([]uint, 0, len(reqs))
	for i := range reqs {
		if direction == "incoming" {
			otherIDs = append(otherIDs, reqs[i].FromID)
		} else {
			otherIDs = append(otherIDs, reqs[i].ToID)
		}
	}
	users, err := loadUsers(otherIDs)
	if err != nil {
		return &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	content := make([]FriendRequestItem, 0, len(reqs))
	for i := range reqs {
		other := reqs[i].FromID
		if direction == "outgoing" {
			other = reqs[i].ToID
		}
		content = append(content, FriendRequestItem{
			ID:        reqs[i].ID,
			User:      publicUser(users[other]),
			Message:   reqs[i].Message,
			CreatedAt: reqs[i].CreatedAt,
		})
	}
	return c.JSON(FriendRequestsPage{Total: total, Page: totalPages(total, size), Content: content})
}

// loadPendingIncoming loads a pending request for the recipient, else 404/403.
func loadRequestAsRecipient(tx *gorm.DB, id, viewer uint) (db.FriendRequest, error) {
	req, err := orms.First[db.FriendRequest](tx, id)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return req, &fext.Fail{Code: internal.RecordNotFound, Status: fiber.StatusNotFound}
		}
		return req, &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	if req.ToID != viewer {
		return req, &fext.Fail{Code: internal.ConversationMemberRequired, Status: fiber.StatusForbidden, Message: "only the recipient may answer a friend request"}
	}
	return req, nil
}

// AcceptFriendRequest godoc
//
//	@Summary		Accept a friend request
//	@Description	Accept an incoming pending friend request. Writes both friendship directions and marks this request and any reverse pending request accepted.
//	@Tags			usrFriend
//	@ID				usrAcceptFriendRequest
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			id	path	int	true	"Friend request ID"
//	@Success		200
//	@Failure		400	{object}	Fail
//	@Failure		401	{object}	Fail
//	@Failure		403	{object}	Fail
//	@Failure		404	{object}	Fail
//	@Failure		409	{object}	Fail
//	@Failure		500	{object}	Fail
//	@Router			/usr/api/v1/friend/request/{id}/accept [post]
func AcceptFriendRequest(c fiber.Ctx) error {
	viewer, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	id, err := internal.ParseID(c)
	if err != nil {
		return err
	}
	var fromID uint
	if err := orms.Transaction(db.Tx, func(tx *gorm.DB) error {
		req, err := loadRequestAsRecipient(tx, id, viewer)
		if err != nil {
			return err
		}
		if req.Status != "pending" {
			return &fext.Fail{Code: internal.InvalidData, Status: fiber.StatusConflict, Message: "friend request is not pending"}
		}
		fromID = req.FromID
		for _, pair := range [][2]uint{{req.FromID, req.ToID}, {req.ToID, req.FromID}} {
			if areFriends(tx, pair[0], pair[1]) {
				continue
			}
			if err := orms.Create(tx, &db.Friendship{UserID: pair[0], FriendID: pair[1]}); err != nil {
				return &fext.Fail{Code: internal.CreateFailed, System: err}
			}
		}
		if err := tx.Model(&db.FriendRequest{}).
			Where("status = ? AND ((from_id = ? AND to_id = ?) OR (from_id = ? AND to_id = ?))",
				"pending", req.FromID, req.ToID, req.ToID, req.FromID).
			Update("status", "accepted").Error; err != nil {
			return &fext.Fail{Code: internal.UpdateFailed, System: err}
		}
		return nil
	}); err != nil {
		return err
	}
	notifyFriendChanged(viewer, fromID)
	return nil
}

// RejectFriendRequest godoc
//
//	@Summary		Reject a friend request
//	@Description	Reject an incoming pending friend request.
//	@Tags			usrFriend
//	@ID				usrRejectFriendRequest
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			id	path	int	true	"Friend request ID"
//	@Success		200
//	@Failure		400	{object}	Fail
//	@Failure		401	{object}	Fail
//	@Failure		403	{object}	Fail
//	@Failure		404	{object}	Fail
//	@Failure		409	{object}	Fail
//	@Failure		500	{object}	Fail
//	@Router			/usr/api/v1/friend/request/{id}/reject [post]
func RejectFriendRequest(c fiber.Ctx) error {
	viewer, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	id, err := internal.ParseID(c)
	if err != nil {
		return err
	}
	var fromID uint
	if err := orms.Transaction(db.Tx, func(tx *gorm.DB) error {
		req, err := loadRequestAsRecipient(tx, id, viewer)
		if err != nil {
			return err
		}
		if req.Status == "accepted" {
			return &fext.Fail{Code: internal.InvalidData, Status: fiber.StatusConflict, Message: "friend request already accepted"}
		}
		if req.Status == "rejected" {
			fromID = req.FromID
			return nil
		}
		fromID = req.FromID
		if err := orms.UpdatesByID[db.FriendRequest](tx, id, map[string]any{"status": "rejected"}); err != nil {
			return &fext.Fail{Code: internal.UpdateFailed, System: err}
		}
		return nil
	}); err != nil {
		return err
	}
	notifyFriendChanged(viewer, fromID)
	return nil
}

// CancelFriendRequest godoc
//
//	@Summary		Cancel a friend request
//	@Description	Cancel an outgoing pending friend request.
//	@Tags			usrFriend
//	@ID				usrCancelFriendRequest
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			id	path	int	true	"Friend request ID"
//	@Success		200
//	@Failure		400	{object}	Fail
//	@Failure		401	{object}	Fail
//	@Failure		403	{object}	Fail
//	@Failure		404	{object}	Fail
//	@Failure		409	{object}	Fail
//	@Failure		500	{object}	Fail
//	@Router			/usr/api/v1/friend/request/{id} [delete]
func CancelFriendRequest(c fiber.Ctx) error {
	viewer, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	id, err := internal.ParseID(c)
	if err != nil {
		return err
	}
	var toID uint
	if err := orms.Transaction(db.Tx, func(tx *gorm.DB) error {
		req, err := orms.First[db.FriendRequest](tx, id)
		if err != nil {
			if err == gorm.ErrRecordNotFound {
				return &fext.Fail{Code: internal.RecordNotFound, Status: fiber.StatusNotFound}
			}
			return &fext.Fail{Code: internal.OperationFailed, System: err}
		}
		if req.FromID != viewer {
			return &fext.Fail{Code: internal.ConversationMemberRequired, Status: fiber.StatusForbidden, Message: "only the sender may cancel a friend request"}
		}
		if req.Status != "pending" {
			return &fext.Fail{Code: internal.InvalidData, Status: fiber.StatusConflict, Message: "friend request is not pending"}
		}
		toID = req.ToID
		if err := tx.Delete(&db.FriendRequest{}, id).Error; err != nil {
			return &fext.Fail{Code: internal.RemoveFailed, System: err}
		}
		return nil
	}); err != nil {
		return err
	}
	notifyFriendChanged(viewer, toID)
	return nil
}

// RemoveFriend godoc
//
//	@Summary		Remove a friend
//	@Description	Remove the friendship in both directions. Idempotent. Conversations and history are kept, but a private chat can no longer send new messages.
//	@Tags			usrFriend
//	@ID				usrRemoveFriend
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			id	path	int	true	"Friend user ID"
//	@Success		200
//	@Failure		400	{object}	Fail
//	@Failure		401	{object}	Fail
//	@Failure		404	{object}	Fail
//	@Failure		500	{object}	Fail
//	@Router			/usr/api/v1/friend/{id} [delete]
func RemoveFriend(c fiber.Ctx) error {
	viewer, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	id, err := internal.ParseID(c)
	if err != nil {
		return err
	}
	if id == viewer {
		return &fext.Fail{Code: internal.InvalidData, Message: "cannot remove yourself"}
	}
	if err := db.Tx.Where("(user_id = ? AND friend_id = ?) OR (user_id = ? AND friend_id = ?)",
		viewer, id, id, viewer).Delete(&db.Friendship{}).Error; err != nil {
		return &fext.Fail{Code: internal.RemoveFailed, System: err}
	}
	notifyFriendChanged(viewer, id)
	return nil
}
