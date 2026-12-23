package std

import (
	"errors"
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/natholdallas/natools4go/fext"
	"github.com/natholdallas/natools4go/orms"
	"gorm.io/gorm"

	"tarot/internal/db"
	"tarot/internal/srv/internal"
)

type GroupInvitePreview struct {
	Title       string `json:"title"`
	Avatar      string `json:"avatar"`
	MemberCount int    `json:"memberCount"`
} //	@name	GroupInvitePreview

// FindGroupInvite godoc
//
//	@Summary		Preview a group invite
//	@Description	Public preview of a group invite code: title, avatar and member count only. Missing codes and dissolved groups return 404.
//	@Tags			Group
//	@ID				findGroupInvite
//	@Produce		json
//	@Param			code	path		string	true	"Group invite code"
//	@Success		200		{object}	GroupInvitePreview
//	@Failure		404		{object}	Fail
//	@Failure		429		{object}	Fail
//	@Failure		500		{object}	Fail
//	@Router			/api/v1/group/invite/{code} [get]
func FindGroupInvite(c fiber.Ctx) error {
	code := strings.TrimSpace(c.Params("code"))
	if code == "" {
		return &fext.Fail{Code: internal.RecordNotFound, Status: fiber.StatusNotFound, Message: "invalid invite code"}
	}
	conv, err := orms.First[db.Conversation](db.Tx, "type = ? AND invite_code = ?", "group", code)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return &fext.Fail{Code: internal.RecordNotFound, Status: fiber.StatusNotFound, Message: "invalid invite code"}
		}
		return &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	var count int64
	if err := db.Tx.Model(&db.ConversationMember{}).Where("conversation_id = ?", conv.ID).Count(&count).Error; err != nil {
		return &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	title := conv.Name
	if title == "" {
		title = "群聊"
	}
	return c.JSON(GroupInvitePreview{Title: title, Avatar: conv.Avatar, MemberCount: int(count)})
}
