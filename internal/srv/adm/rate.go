package adm

import (
	"github.com/gofiber/fiber/v3"
	"github.com/natholdallas/natools4go/fext"
	"github.com/natholdallas/natools4go/orms"
	"gorm.io/gorm"

	"tarot/internal/audit"
	"tarot/internal/conf"
	"tarot/internal/db"
	"tarot/internal/srv/internal"
	"tarot/internal/task"
)

type RateQueries struct {
	orms.Sorter
	orms.Pagination
}

// RatesPage adds the provider state to the paginated rates so the console can
// disable its sync action without a second request.
type RatesPage struct {
	Enabled    bool      `json:"enabled"`
	Currencies []string  `json:"currencies"`
	Total      int64     `json:"total"`
	Page       int64     `json:"page"`
	Content    []db.Rate `json:"content"`
} //	@name	AdmRatesPage

type SyncRateOut struct {
	Synced bool `json:"synced"`
} //	@name	AdmSyncRateOut

// rateEnabled reports whether an exchange-rate provider is configured. The
// console disables its sync button when this is false.
func rateEnabled() bool {
	return conf.App.RateSite != "" && len(conf.App.RateCurrencies) > 0
}

// ListRate godoc
//
//	@Summary		List cached exchange rates
//	@Description	List cached exchange rates plus the provider state the console uses to enable its sync action.
//	@Tags			admRate
//	@ID				admListRates
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			column	query		string	false	"Sort column, a model field name"
//	@Param			desc	query		bool	false	"Sort descending"
//	@Param			page	query		int		false	"Page number, starting at 1"
//	@Param			size	query		int		false	"Page size, 1-100 (default 20)"
//	@Success		200		{object}	RatesPage
//	@Failure		400		{object}	Fail
//	@Failure		401		{object}	Fail
//	@Failure		500		{object}	Fail
//	@Router			/adm/api/v1/rate [get]
func ListRate(c fiber.Ctx) error {
	q, err := fext.QueryParser[RateQueries](c)
	if err != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: err.Error()}
	}
	v, dbq := orms.QE[db.Rate](db.Tx).
		Scopes(q.Sorter.Scope).
		Paginate(q.Pagination)
	if dbq.Error != nil {
		return &fext.Fail{Code: internal.OperationFailed, System: dbq.Error}
	}
	currencies := conf.App.RateCurrencies
	if currencies == nil {
		currencies = []string{}
	}
	return c.JSON(RatesPage{
		Enabled:    rateEnabled(),
		Currencies: currencies,
		Total:      v.Total,
		Page:       v.Page,
		Content:    v.Content,
	})
}

// SyncRate godoc
//
//	@Summary		Rebuild the cached exchange rates
//	@Description	Fetches every configured base currency and replaces the cached rate rows
//	@Tags			admRate
//	@ID				admSyncRate
//	@Accept			json
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Success		200	{object}	SyncRateOut
//	@Failure		400	{object}	Fail
//	@Failure		401	{object}	Fail
//	@Failure		500	{object}	Fail
//	@Router			/adm/api/v1/rate/sync [post]
func SyncRate(c fiber.Ctx) error {
	if !rateEnabled() {
		return &fext.Fail{Code: internal.InvalidData, Message: "exchange rate not configured"}
	}
	actorID, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	if err := task.RateWith(func(tx *gorm.DB) error {
		if err := audit.Record(c, tx, actorID, audit.ActionRateSync, "rate", "",
			map[string]any{"currencies": conf.App.RateCurrencies}); err != nil {
			return &fext.Fail{Code: internal.OperationFailed, System: err}
		}
		return nil
	}); err != nil {
		if _, ok := err.(*fext.Fail); ok {
			return err
		}
		return &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	return c.JSON(SyncRateOut{Synced: true})
}
