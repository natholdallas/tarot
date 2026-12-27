package adm

import (
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/natholdallas/natools4go/fext"
	"github.com/natholdallas/natools4go/orms"
	"gorm.io/gorm"

	"tarot/internal/db"
	"tarot/internal/srv/internal"
)

type AuditQueries struct {
	orms.Pagination
	ActorID uint   `query:"actorId"`
	Action  string `query:"action"`
	From    string `query:"from"`
	To      string `query:"to"`
	Keyword string `query:"keyword"`
}

type AuditLogsPage struct {
	Total   int64         `json:"total"`
	Page    int64         `json:"page"`
	Content []db.AuditLog `json:"content"`
} //	@name	AdmAuditLogsPage

// ListAudit godoc
//
//	@Summary		List audit logs
//	@Description	List administrator actions newest first with optional filters. The log is append-only.
//	@Tags			admAudit
//	@ID				admListAudit
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			page	query		int		false	"Page number, starting at 1"
//	@Param			size	query		int		false	"Page size, 1-100 (default 20)"
//	@Param			actorId	query		int		false	"Filter by administrator ID"
//	@Param			action	query		string	false	"Filter by action literal"
//	@Param			from	query		string	false	"Created at or after (RFC3339)"
//	@Param			to		query		string	false	"Created at or before (RFC3339)"
//	@Param			keyword	query		string	false	"Match actor username, target ID or detail"
//	@Success		200		{object}	AuditLogsPage
//	@Failure		400		{object}	Fail
//	@Failure		401		{object}	Fail
//	@Failure		500		{object}	Fail
//	@Router			/adm/api/v1/audit [get]
func ListAudit(c fiber.Ctx) error {
	q, err := fext.QueryParser[AuditQueries](c)
	if err != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: err.Error()}
	}
	build := func() *gorm.DB {
		query := db.Tx.Model(&db.AuditLog{})
		if q.ActorID > 0 {
			query = query.Where("actor_id = ?", q.ActorID)
		}
		if action := strings.TrimSpace(q.Action); action != "" {
			query = query.Where("action = ?", action)
		}
		if from := strings.TrimSpace(q.From); from != "" {
			t, perr := time.Parse(time.RFC3339, from)
			if perr != nil {
				return nil
			}
			query = query.Where("created_at >= ?", t)
		}
		if to := strings.TrimSpace(q.To); to != "" {
			t, perr := time.Parse(time.RFC3339, to)
			if perr != nil {
				return nil
			}
			query = query.Where("created_at <= ?", t)
		}
		if kw := strings.TrimSpace(q.Keyword); kw != "" {
			like := "%" + internal.EscapeLike(kw) + "%"
			query = query.Where("(actor_username LIKE ? ESCAPE '!' OR target_id LIKE ? ESCAPE '!' OR detail LIKE ? ESCAPE '!')", like, like, like)
		}
		return query
	}
	// Validate the date filters before building twice.
	if from := strings.TrimSpace(q.From); from != "" {
		if _, perr := time.Parse(time.RFC3339, from); perr != nil {
			return &fext.Fail{Code: internal.InvalidData, Message: "invalid from (RFC3339)"}
		}
	}
	if to := strings.TrimSpace(q.To); to != "" {
		if _, perr := time.Parse(time.RFC3339, to); perr != nil {
			return &fext.Fail{Code: internal.InvalidData, Message: "invalid to (RFC3339)"}
		}
	}
	var total int64
	if err := build().Count(&total).Error; err != nil {
		return &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	content := []db.AuditLog{}
	if err := build().
		Order("created_at DESC").
		Order("id DESC").
		Scopes(q.Pagination.Scope).
		Find(&content).Error; err != nil {
		return &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	page := int64(q.Page)
	if page < 1 {
		page = 1
	}
	return c.JSON(AuditLogsPage{Total: total, Page: page, Content: content})
}
