package usr

import (
	"github.com/natholdallas/natools4go/fext"
	"gorm.io/gorm"

	"tarot/internal/db"
	"tarot/internal/srv/internal"
)

const (
	ChangeEntityConversation = "conversation"
	ChangeEntityMessage      = "message"
	ChangeEntityProfile      = "profile"
	ChangeOpSync             = "sync"
	ChangeOpReset            = "reset"
)

// currentChatChangeID returns the highest ChatChange ID currently stored.
func currentChatChangeID(tx *gorm.DB) (uint, error) {
	var maxID uint
	if err := tx.Model(&db.ChatChange{}).Select("COALESCE(MAX(id), 0)").Scan(&maxID).Error; err != nil {
		return 0, &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	return maxID, nil
}

// recordChatChange appends one change row inside the caller's transaction.
// targetUserID 0 broadcasts to the conversation's current members.
func recordChatChange(tx *gorm.DB, targetUserID, conversationID uint, entity string, entityID uint, op string) error {
	if op == "" {
		op = ChangeOpSync
	}
	row := db.ChatChange{
		TargetUserID:   targetUserID,
		ConversationID: conversationID,
		Entity:         entity,
		EntityID:       entityID,
		Op:             op,
	}
	if err := tx.Create(&row).Error; err != nil {
		return &fext.Fail{Code: internal.CreateFailed, System: err}
	}
	return nil
}

// recordChatChanges appends one row per distinct target user inside the
// caller's transaction.
func recordChatChanges(tx *gorm.DB, targetUserIDs []uint, conversationID uint, entity string, entityID uint, op string) error {
	if op == "" {
		op = ChangeOpSync
	}
	if len(targetUserIDs) == 0 {
		return nil
	}
	seen := make(map[uint]struct{}, len(targetUserIDs))
	rows := make([]db.ChatChange, 0, len(targetUserIDs))
	for _, uid := range targetUserIDs {
		if _, ok := seen[uid]; ok {
			continue
		}
		seen[uid] = struct{}{}
		rows = append(rows, db.ChatChange{
			TargetUserID:   uid,
			ConversationID: conversationID,
			Entity:         entity,
			EntityID:       entityID,
			Op:             op,
		})
	}
	if len(rows) == 0 {
		return nil
	}
	if err := tx.CreateInBatches(&rows, 100).Error; err != nil {
		return &fext.Fail{Code: internal.CreateFailed, System: err}
	}
	return nil
}
