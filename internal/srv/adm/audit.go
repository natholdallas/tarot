package adm

import (
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/natholdallas/natools4go/fext"
	"github.com/natholdallas/natools4go/orms"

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
	build := func() *orms.Query[db.AuditLog] {
		query := orms.QE[db.AuditLog](db.Tx)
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
			like := "%" + kw + "%"
			query = query.Where("(actor_username LIKE ? OR target_id LIKE ? OR detail LIKE ?)", like, like, like)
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
	total := build().Count()
	content := build().
		Order("created_at DESC").
		Order("id DESC").
		Scopes(q.Pagination.Scope).
		IFind()
	if content == nil {
		content = []db.AuditLog{}
	}
	size := q.Size
	if size < 1 {
		size = 20
	} else if size > 100 {
		size = 100
	}
	totalPages := (total + int64(size) - 1) / int64(size)
	return c.JSON(AuditLogsPage{Total: total, Page: totalPages, Content: content})
}
