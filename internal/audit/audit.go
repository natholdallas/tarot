// Package audit records administrator actions in the append-only audit log.
package audit

import (
	"encoding/json"
	"errors"

	"github.com/gofiber/fiber/v3"
	"github.com/natholdallas/natools4go/orms"
	"gorm.io/gorm"

	"tarot/internal/db"
	"tarot/internal/geoip"
)

// Administrator action literals recorded in the audit log.
const (
	ActionAuthLogin           = "adm.auth.login"
	ActionProfileUpdate       = "adm.profile.update"
	ActionProfilePassword     = "adm.profile.password"
	ActionProfileAvatarUpload = "adm.profile.avatar.upload"
	ActionProfileAvatarDelete = "adm.profile.avatar.delete"
	ActionAdminCreate         = "adm.admin.create"
	ActionAdminUpdate         = "adm.admin.update"
	ActionAdminDelete         = "adm.admin.delete"
	ActionAdminResetPassword  = "adm.admin.reset_password"
	ActionUserCreate          = "adm.user.create"
	ActionUserUpdate          = "adm.user.update"
	ActionUserDelete          = "adm.user.delete"
	ActionUserResetPassword   = "adm.user.reset_password"
	ActionUserBan             = "adm.user.ban"
	ActionUserUnban           = "adm.user.unban"
	ActionMediaUpload         = "adm.media.upload"
	ActionMediaDelete         = "adm.media.delete"
	ActionRateSync            = "adm.rate.sync"
)

// Actions lists every audit action for filters and the admin UI.
var Actions = []string{
	ActionAuthLogin,
	ActionProfileUpdate,
	ActionProfilePassword,
	ActionProfileAvatarUpload,
	ActionProfileAvatarDelete,
	ActionAdminCreate,
	ActionAdminUpdate,
	ActionAdminDelete,
	ActionAdminResetPassword,
	ActionUserCreate,
	ActionUserUpdate,
	ActionUserDelete,
	ActionUserResetPassword,
	ActionUserBan,
	ActionUserUnban,
	ActionMediaUpload,
	ActionMediaDelete,
	ActionRateSync,
}

// RequestID returns the request id attached by the requestid middleware.
func RequestID(c fiber.Ctx) string {
	if id := c.Get(fiber.HeaderXRequestID); id != "" {
		return id
	}
	if id, ok := c.Locals("requestid").(string); ok && id != "" {
		return id
	}
	return string(c.Response().Header.Peek(fiber.HeaderXRequestID))
}

// Record inserts one audit row using tx. Callers pass the same transaction that
// performs the business change; detail must never contain passwords or tokens.
func Record(c fiber.Ctx, tx *gorm.DB, actorID uint, action, targetType, targetID string, detail map[string]any) error {
	username := ""
	if actorID != 0 {
		admin, err := orms.First[db.Admin](tx, actorID)
		if err != nil {
			if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
		} else {
			username = admin.Username
		}
	}
	detailJSON := ""
	if detail != nil {
		b, err := json.Marshal(detail)
		if err != nil {
			return err
		}
		detailJSON = string(b)
	}
	ip := c.IP()
	v := db.AuditLog{
		ActorID:       actorID,
		ActorUsername: username,
		Action:        action,
		TargetType:    targetType,
		TargetID:      targetID,
		Detail:        detailJSON,
		IP:            ip,
		Country:       geoip.Country(ip),
		RequestID:     RequestID(c),
	}
	return tx.Create(&v).Error
}
