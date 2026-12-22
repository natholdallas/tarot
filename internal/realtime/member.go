package realtime

import (
	"github.com/gofiber/fiber/v3/log"

	"tarot/internal/db"
)

// isMember reports whether the user is a current member of the conversation.
func isMember(conversationID, userID uint) bool {
	var n int64
	if err := db.Tx.Model(&db.ConversationMember{}).
		Where("conversation_id = ? AND user_id = ?", conversationID, userID).
		Count(&n).Error; err != nil {
		log.Warn("check conversation member: ", err)
		return false
	}
	return n > 0
}
