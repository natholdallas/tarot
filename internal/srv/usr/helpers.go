package usr

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/log"
	"github.com/natholdallas/natools4go/fext"
	"github.com/natholdallas/natools4go/orms"
	"github.com/natholdallas/natools4go/rands"
	"gorm.io/gorm"

	"tarot/internal/db"
	"tarot/internal/realtime"
	"tarot/internal/srv/internal"
)

// PublicUser is the user summary exposed by every public user DTO. It never
// carries ban state or password data.
type PublicUser struct {
	ID       uint   `json:"id"`
	TarotNo  uint64 `json:"tarotNo"`
	Username string `json:"username"`
	Nickname string `json:"nickname"`
	Avatar   string `json:"avatar"`
	Bio      string `json:"bio"`
	Birthday string `json:"birthday"`
} //	@name	UsrPublicUser

// MessageSender is the compact sender summary attached to a message.
type MessageSender struct {
	ID       uint   `json:"id"`
	Nickname string `json:"nickname"`
	Avatar   string `json:"avatar"`
	Role     string `json:"role"`
	Tag      string `json:"tag"`
} //	@name	UsrMessageSender

// displayName returns the public display name: nickname, falling back to the
// default nickname for legacy rows with an empty nickname.
func displayName(u db.User) string {
	if name := strings.TrimSpace(u.Nickname); name != "" {
		return name
	}
	return db.DefaultNickname(tarotNo(u))
}

func publicUser(u db.User) PublicUser {
	return PublicUser{
		ID:       u.ID,
		TarotNo:  tarotNo(u),
		Username: u.Username,
		Nickname: displayName(u),
		Avatar:   u.Avatar,
		Bio:      u.Bio,
		Birthday: u.Birthday,
	}
}

func senderOf(u db.User) MessageSender {
	return MessageSender{ID: u.ID, Nickname: displayName(u), Avatar: u.Avatar}
}

// tarotNo falls back to the derived value for rows read before the backfill
// ran, so API responses always carry a usable number.
func tarotNo(u db.User) uint64 {
	if u.TarotNo != 0 {
		return u.TarotNo
	}
	return db.TarotNumber(u.ID)
}

// loadUsers returns user rows keyed by ID; missing IDs are absent.
func loadUsers(ids []uint) (map[uint]db.User, error) {
	return loadUsersTx(db.Tx, ids)
}

// loadUsersTx returns user rows keyed by ID using the given transaction.
func loadUsersTx(tx *gorm.DB, ids []uint) (map[uint]db.User, error) {
	out := make(map[uint]db.User, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	users, err := orms.Find[db.User](tx, "id IN ?", ids)
	if err != nil {
		return nil, err
	}
	for _, u := range users {
		out[u.ID] = u
	}
	return out, nil
}

// areFriends reports whether a and b have an accepted friend relation.
func areFriends(tx *gorm.DB, a, b uint) bool {
	if a == 0 || b == 0 || a == b {
		return false
	}
	return orms.Exists[db.Friendship](tx.Where("user_id = ? AND friend_id = ?", a, b))
}

// relationOf returns none|outgoing|incoming|friend for viewer -> other.
func relationOf(viewer, other uint) string {
	if viewer == other {
		return "none"
	}
	if areFriends(db.Tx, viewer, other) {
		return "friend"
	}
	req, err := orms.First[db.FriendRequest](db.Tx,
		"status = ? AND ((from_id = ? AND to_id = ?) OR (from_id = ? AND to_id = ?))",
		"pending", viewer, other, other, viewer)
	if err != nil {
		return "none"
	}
	if req.FromID == viewer {
		return "outgoing"
	}
	return "incoming"
}

// relationsFor computes relationOf for a batch of users.
func relationsFor(viewer uint, ids []uint) (map[uint]string, error) {
	res := make(map[uint]string, len(ids))
	if len(ids) == 0 {
		return res, nil
	}
	var friendIDs []uint
	if err := db.Tx.Model(&db.Friendship{}).
		Where("user_id = ? AND friend_id IN ?", viewer, ids).
		Pluck("friend_id", &friendIDs).Error; err != nil {
		return nil, err
	}
	for _, id := range friendIDs {
		res[id] = "friend"
	}
	pending, err := orms.Find[db.FriendRequest](db.Tx,
		"status = ? AND ((from_id = ? AND to_id IN ?) OR (to_id = ? AND from_id IN ?))",
		"pending", viewer, ids, viewer, ids)
	if err != nil {
		return nil, err
	}
	for _, r := range pending {
		if r.FromID == viewer {
			if res[r.ToID] == "" {
				res[r.ToID] = "outgoing"
			}
		} else if res[r.FromID] == "" {
			res[r.FromID] = "incoming"
		}
	}
	return res, nil
}

// clampSize normalizes a page size to 1..100 (default 20).
func clampSize(size int) int {
	if size < 1 {
		return 20
	}
	if size > 100 {
		return 100
	}
	return size
}

// clampPage normalizes a 1-based page number.
func clampPage(page int) int {
	if page < 1 {
		return 1
	}
	if page > 1_000_000 {
		return 1_000_000
	}
	return page
}

// totalPages computes the page count for a total and normalized size.
func totalPages(total int64, size int) int64 {
	return (total + int64(size) - 1) / int64(size)
}

// utf16Units counts UTF-16 code units, matching JavaScript String.length.
func utf16Units(s string) int {
	n := 0
	for _, r := range s {
		if r > 0xFFFF {
			n += 2
		} else {
			n++
		}
	}
	return n
}

// conversationMemberIDs returns every member user ID of a conversation.
func conversationMemberIDs(tx *gorm.DB, conversationID uint) ([]uint, error) {
	var ids []uint
	err := tx.Model(&db.ConversationMember{}).
		Where("conversation_id = ?", conversationID).
		Pluck("user_id", &ids).Error
	return ids, err
}

// membership returns the member row of viewer in conversationID, answering 403
// ConversationMemberRequired when the viewer is not a member.
func membership(tx *gorm.DB, conversationID, viewer uint) (db.ConversationMember, error) {
	m, err := orms.First[db.ConversationMember](tx,
		"conversation_id = ? AND user_id = ?", conversationID, viewer)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return m, &fext.Fail{
				Code:    internal.ConversationMemberRequired,
				Status:  fiber.StatusForbidden,
				Message: "not a conversation member",
			}
		}
		return m, &fext.Fail{
			Code:   internal.OperationFailed,
			Status: fiber.StatusInternalServerError,
			System: err,
		}
	}
	return m, nil
}

// ensurePrivateConversation returns the private conversation for the pair,
// creating the conversation and both member rows when absent.
func ensurePrivateConversation(tx *gorm.DB, a, b uint) (db.Conversation, error) {
	lo, hi := a, b
	if lo > hi {
		lo, hi = hi, lo
	}
	key := fmt.Sprintf("%d:%d", lo, hi)
	conv, err := orms.First[db.Conversation](tx, "private_key = ?", key)
	if err == nil {
		return conv, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return conv, &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	k := key
	conv = db.Conversation{Type: "private", PrivateKey: &k}
	if err := orms.Create(tx, &conv); err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			existing, ferr := orms.First[db.Conversation](tx, "private_key = ?", key)
			if ferr != nil {
				return conv, &fext.Fail{Code: internal.OperationFailed, System: ferr}
			}
			return existing, nil
		}
		return conv, &fext.Fail{Code: internal.CreateFailed, System: err}
	}
	joined, jerr := currentChatChangeID(tx)
	if jerr != nil {
		return conv, jerr
	}
	for _, uid := range []uint{lo, hi} {
		m := db.ConversationMember{ConversationID: conv.ID, UserID: uid, Role: "member", JoinedChangeID: joined}
		if err := orms.Create(tx, &m); err != nil {
			return conv, &fext.Fail{Code: internal.CreateFailed, System: err}
		}
	}
	return conv, nil
}

// notifyConversationChanged tells every listed user to reload the conversation.
func notifyConversationChanged(conversationID uint, userIDs []uint) {
	if len(userIDs) == 0 {
		return
	}
	realtime.Publish(userIDs, "conversation.changed", map[string]any{"conversationId": conversationID})
}

// notifyConversationRemoved tells the listed users the conversation is gone.
func notifyConversationRemoved(conversationID uint, userIDs []uint) {
	if len(userIDs) == 0 {
		return
	}
	realtime.Publish(userIDs, "conversation.removed", map[string]any{"conversationId": conversationID})
}

// notifyFriendChanged tells both sides to reload contacts and requests.
func notifyFriendChanged(a, b uint) {
	realtime.Publish([]uint{a, b}, "friend.changed", map[string]any{"userId": a, "friendId": b})
}

// profileAudience returns every user holding a snapshot of the profile: the
// user themself, friends, pending request counterparts, and co-members of
// every shared conversation.
func profileAudience(tx *gorm.DB, userID uint) ([]uint, error) {
	ids := []uint{userID}
	seen := map[uint]bool{userID: true}
	add := func(id uint) {
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	var friendIDs []uint
	if err := tx.Model(&db.Friendship{}).
		Where("user_id = ?", userID).
		Pluck("friend_id", &friendIDs).Error; err != nil {
		return nil, err
	}
	for _, id := range friendIDs {
		add(id)
	}
	pending, err := orms.Find[db.FriendRequest](tx,
		"status = ? AND (from_id = ? OR to_id = ?)", "pending", userID, userID)
	if err != nil {
		return nil, err
	}
	for _, req := range pending {
		if req.FromID == userID {
			add(req.ToID)
		} else {
			add(req.FromID)
		}
	}
	var convIDs []uint
	if err := tx.Model(&db.ConversationMember{}).
		Where("user_id = ?", userID).
		Pluck("conversation_id", &convIDs).Error; err != nil {
		return nil, err
	}
	if len(convIDs) > 0 {
		var memberIDs []uint
		if err := tx.Model(&db.ConversationMember{}).
			Where("conversation_id IN ? AND user_id <> ?", convIDs, userID).
			Pluck("user_id", &memberIDs).Error; err != nil {
			return nil, err
		}
		for _, id := range memberIDs {
			add(id)
		}
	}
	return ids, nil
}

// notifyProfileChanged pushes the user's public profile to everyone holding a
// snapshot of it: the user's own other tabs, friends, pending request
// counterparts, and co-members of every shared conversation.
func notifyProfileChanged(userID uint) {
	u, err := orms.First[db.User](db.Tx, userID)
	if err != nil {
		log.Warn("notifyProfileChanged: load user: ", err)
		return
	}
	ids, audienceErr := profileAudience(db.Tx, userID)
	if audienceErr != nil {
		log.Warn("notifyProfileChanged: load audience: ", audienceErr)
		return
	}
	realtime.Publish(ids, "profile.changed", publicUser(u))
}

// freshInviteCode returns a random invite code not already used by a group.
func freshInviteCode(tx *gorm.DB) (string, error) {
	for range 8 {
		code := rands.Char(12)
		if !orms.Exists[db.Conversation](tx.Where("invite_code = ?", code)) {
			return code, nil
		}
	}
	return "", &fext.Fail{Status: fiber.StatusInternalServerError, Message: "could not allocate invite code"}
}

// nowUTC returns the current time in UTC.
func nowUTC() time.Time {
	return time.Now().UTC()
}
