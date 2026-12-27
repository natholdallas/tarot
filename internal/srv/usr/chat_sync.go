package usr

import (
	"errors"

	"github.com/gofiber/fiber/v3"
	"github.com/natholdallas/natools4go/fext"
	"github.com/natholdallas/natools4go/orms"
	"gorm.io/gorm"

	"tarot/internal/db"
	"tarot/internal/srv/internal"
)

type ChatSyncQueries struct {
	After uint `query:"after"`
	Limit int  `query:"limit"`
} //	@name	UsrChatSyncQueries

type ConversationSync struct {
	ConversationID uint                `json:"conversationId"`
	Removed        bool                `json:"removed"`
	ResetHistory   bool                `json:"resetHistory"`
	Item           *ConversationItem   `json:"item" extensions:"x-nullable"`
	Detail         *ConversationDetail `json:"detail" extensions:"x-nullable"`
} //	@name	UsrConversationSync

type MessageSync struct {
	ConversationID uint        `json:"conversationId"`
	MessageID      uint        `json:"messageId"`
	Removed        bool        `json:"removed"`
	Message        *MessageDTO `json:"message" extensions:"x-nullable"`
} //	@name	UsrMessageSync

type ChatSyncOut struct {
	Reset         bool               `json:"reset"`
	Cursor        uint               `json:"cursor"`
	HasMore       bool               `json:"hasMore"`
	Total         int64              `json:"total"`
	Conversations []ConversationSync `json:"conversations"`
	Messages      []MessageSync      `json:"messages"`
	Profiles      []PublicUser       `json:"profiles"`
} //	@name	UsrChatSyncOut

// loadConversationDetails batch-loads detail DTOs for every conversation the
// viewer still belongs to.
func loadConversationDetails(tx *gorm.DB, viewer uint, convIDs []uint) (map[uint]ConversationDetail, error) {
	out := make(map[uint]ConversationDetail, len(convIDs))
	if len(convIDs) == 0 {
		return out, nil
	}
	convs, err := orms.Find[db.Conversation](tx, "id IN ?", convIDs)
	if err != nil {
		return nil, &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	convByID := make(map[uint]db.Conversation, len(convs))
	for i := range convs {
		convByID[convs[i].ID] = convs[i]
	}
	var members []db.ConversationMember
	if err := tx.Where("conversation_id IN ?", convIDs).Order("id ASC").Find(&members).Error; err != nil {
		return nil, &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	membersByConv := make(map[uint][]db.ConversationMember, len(convIDs))
	selfByConv := map[uint]db.ConversationMember{}
	userIDs := make([]uint, 0, len(members))
	for i := range members {
		m := members[i]
		membersByConv[m.ConversationID] = append(membersByConv[m.ConversationID], m)
		userIDs = append(userIDs, m.UserID)
		if m.UserID == viewer {
			selfByConv[m.ConversationID] = m
		}
	}
	users, uerr := loadUsersTx(tx, userIDs)
	if uerr != nil {
		return nil, &fext.Fail{Code: internal.OperationFailed, System: uerr}
	}
	for _, id := range convIDs {
		conv, ok := convByID[id]
		if !ok {
			continue
		}
		self, ok := selfByConv[id]
		if !ok {
			continue
		}
		out[id] = buildConversationDetail(viewer, conv, self, membersByConv[id], users)
	}
	return out, nil
}

// SyncChat godoc
//
//	@Summary		Incremental chat sync
//	@Description	Return chat changes after the given cursor, backfilled with the current final state of every changed conversation, message and profile. A reset answer tells the client to clear its chat cache and reseed conversations.
//	@Tags			usrChat
//	@ID				usrSyncChat
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			after	query		int	false	"Last cursor, 0 for the first sync"
//	@Param			limit	query		int	false	"Change batch size, 1-200 (default 100)"
//	@Success		200		{object}	ChatSyncOut
//	@Failure		400		{object}	Fail
//	@Failure		401		{object}	Fail
//	@Failure		500		{object}	Fail
//	@Router			/usr/api/v1/chat/sync [get]
func SyncChat(c fiber.Ctx) error {
	viewer, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	q, qerr := fext.QueryParser[ChatSyncQueries](c)
	if qerr != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: qerr.Error()}
	}
	limit := q.Limit
	if limit < 1 {
		limit = 100
	} else if limit > 200 {
		limit = 200
	}
	out := ChatSyncOut{
		Conversations: []ConversationSync{},
		Messages:      []MessageSync{},
		Profiles:      []PublicUser{},
	}
	var floor uint
	state, stateErr := orms.First[db.ChatSyncState](db.Tx, 1)
	if stateErr == nil {
		floor = state.FloorID
	} else if !errors.Is(stateErr, gorm.ErrRecordNotFound) {
		return &fext.Fail{Code: internal.OperationFailed, System: stateErr}
	}
	if err := db.Tx.Model(&db.ConversationMember{}).
		Where("user_id = ? AND hidden = ?", viewer, false).
		Count(&out.Total).Error; err != nil {
		return &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	maxID, maxErr := currentChatChangeID(db.Tx)
	if maxErr != nil {
		return maxErr
	}
	if q.After == 0 || q.After < floor {
		out.Reset = true
		out.Cursor = maxID
		return c.JSON(out)
	}
	var changes []db.ChatChange
	if err := db.Tx.Model(&db.ChatChange{}).
		Where("id > ? AND id <= ?", q.After, maxID).
		Where(
			"target_user_id = ? OR (target_user_id = 0 AND EXISTS (SELECT 1 FROM conversation_members cm WHERE cm.conversation_id = chat_changes.conversation_id AND cm.user_id = ? AND chat_changes.id > cm.joined_change_id))",
			viewer, viewer,
		).
		Order("id ASC").
		Limit(limit + 1).
		Find(&changes).Error; err != nil {
		return &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	if len(changes) > limit {
		out.HasMore = true
		changes = changes[:limit]
		out.Cursor = changes[len(changes)-1].ID
	} else {
		out.Cursor = maxID
	}
	if len(changes) == 0 {
		return c.JSON(out)
	}

	convOrder := make([]uint, 0)
	convSeen := map[uint]struct{}{}
	convReset := map[uint]bool{}
	addConv := func(id uint) {
		if _, ok := convSeen[id]; ok {
			return
		}
		convSeen[id] = struct{}{}
		convOrder = append(convOrder, id)
	}
	msgOrder := make([]uint, 0)
	msgUnit := make(map[uint]uint, len(changes))
	msgSeen := map[uint]struct{}{}
	profileOrder := make([]uint, 0)
	profileSeen := map[uint]struct{}{}
	for i := range changes {
		ch := changes[i]
		switch ch.Entity {
		case ChangeEntityConversation:
			id := ch.EntityID
			if id == 0 {
				id = ch.ConversationID
			}
			addConv(id)
			if ch.Op == ChangeOpReset {
				convReset[id] = true
			}
		case ChangeEntityMessage:
			if _, ok := msgSeen[ch.EntityID]; !ok {
				msgSeen[ch.EntityID] = struct{}{}
				msgOrder = append(msgOrder, ch.EntityID)
				msgUnit[ch.EntityID] = ch.ConversationID
			}
			addConv(ch.ConversationID)
		case ChangeEntityProfile:
			if _, ok := profileSeen[ch.EntityID]; !ok {
				profileSeen[ch.EntityID] = struct{}{}
				profileOrder = append(profileOrder, ch.EntityID)
			}
		}
	}

	// Decide which referenced conversations are still visible to the viewer.
	visible := map[uint]bool{}
	if len(convOrder) > 0 {
		convs, cerr := orms.Find[db.Conversation](db.Tx, "id IN ?", convOrder)
		if cerr != nil {
			return &fext.Fail{Code: internal.OperationFailed, System: cerr}
		}
		exists := make(map[uint]struct{}, len(convs))
		for i := range convs {
			exists[convs[i].ID] = struct{}{}
		}
		var members []db.ConversationMember
		if merr := db.Tx.Where("conversation_id IN ? AND user_id = ?", convOrder, viewer).Find(&members).Error; merr != nil {
			return &fext.Fail{Code: internal.OperationFailed, System: merr}
		}
		byConv := make(map[uint]db.ConversationMember, len(members))
		for i := range members {
			byConv[members[i].ConversationID] = members[i]
		}
		for _, id := range convOrder {
			if _, ok := exists[id]; !ok {
				continue
			}
			m, ok := byConv[id]
			if !ok || m.Hidden {
				continue
			}
			visible[id] = true
		}
	}

	// Backfill conversation items and details in batches.
	visibleIDs := make([]uint, 0, len(convOrder))
	for _, id := range convOrder {
		if visible[id] {
			visibleIDs = append(visibleIDs, id)
		}
	}
	itemsByConv := map[uint]ConversationItem{}
	detailsByConv := map[uint]ConversationDetail{}
	if len(visibleIDs) > 0 {
		items, ierr := loadConversationItems(db.Tx, viewer, visibleIDs)
		if ierr != nil {
			return ierr
		}
		for i := range items {
			itemsByConv[items[i].ID] = items[i]
		}
		details, derr := loadConversationDetails(db.Tx, viewer, visibleIDs)
		if derr != nil {
			return derr
		}
		detailsByConv = details
	}
	for _, id := range convOrder {
		cs := ConversationSync{ConversationID: id, ResetHistory: convReset[id]}
		item, itemOK := itemsByConv[id]
		if !visible[id] || !itemOK {
			cs.Removed = true
			out.Conversations = append(out.Conversations, cs)
			continue
		}
		cs.Item = &item
		if detail, ok := detailsByConv[id]; ok {
			d := detail
			cs.Detail = &d
		}
		out.Conversations = append(out.Conversations, cs)
	}

	// Backfill messages that belong to conversations still visible to the
	// viewer. Deleted conversations are covered by the conversation entry.
	if len(msgOrder) > 0 {
		msgs, merr := orms.Find[db.Message](db.Tx, "id IN ?", msgOrder)
		if merr != nil {
			return &fext.Fail{Code: internal.OperationFailed, System: merr}
		}
		msgByID := make(map[uint]db.Message, len(msgs))
		for i := range msgs {
			msgByID[msgs[i].ID] = msgs[i]
		}
		var deletions []db.MessageDeletion
		if derr := db.Tx.Where("user_id = ? AND message_id IN ?", viewer, msgOrder).Find(&deletions).Error; derr != nil {
			return &fext.Fail{Code: internal.OperationFailed, System: derr}
		}
		deleted := make(map[uint]struct{}, len(deletions))
		for i := range deletions {
			deleted[deletions[i].MessageID] = struct{}{}
		}
		live := make([]db.Message, 0, len(msgOrder))
		for _, id := range msgOrder {
			if _, removed := deleted[id]; removed {
				continue
			}
			if msg, ok := msgByID[id]; ok {
				live = append(live, msg)
			}
		}
		dtos, lerr := loadMessageDTOs(viewer, live)
		if lerr != nil {
			return lerr
		}
		dtoByID := make(map[uint]MessageDTO, len(dtos))
		for i := range dtos {
			dtoByID[dtos[i].ID] = dtos[i]
		}
		for _, id := range msgOrder {
			convID := msgUnit[id]
			if !visible[convID] {
				continue
			}
			ms := MessageSync{ConversationID: convID, MessageID: id}
			if dto, ok := dtoByID[id]; ok {
				d := dto
				ms.Message = &d
			} else {
				ms.Removed = true
			}
			out.Messages = append(out.Messages, ms)
		}
	}

	// Backfill changed profiles in batches.
	if len(profileOrder) > 0 {
		users, uerr := loadUsersTx(db.Tx, profileOrder)
		if uerr != nil {
			return &fext.Fail{Code: internal.OperationFailed, System: uerr}
		}
		for _, id := range profileOrder {
			if u, ok := users[id]; ok {
				out.Profiles = append(out.Profiles, publicUser(u))
			}
		}
	}
	return c.JSON(out)
}
