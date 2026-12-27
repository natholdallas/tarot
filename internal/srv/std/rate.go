package std

import (
	"github.com/gofiber/fiber/v3"
	"github.com/natholdallas/natools4go/fext"

	"tarot/internal/db"
	"tarot/internal/srv/internal"
)

// FindRate godoc
//
//	@Summary		Get exchange rates
//	@Description	Get exchange rates by currency code
//	@Tags			Rate
//	@ID				findRate
//	@Produce		json
//	@Param			code	path		string	true	"Currency code"
//	@Success		200		{object}	map[string]float64
//	@Failure		500		{object}	Fail
//	@Router			/api/v1/rate/{code} [get]
func FindRate(c fiber.Ctx) error {
	v := map[string]float64{}
	rates, err := db.ListRateByBaseCode(db.Tx, c.Params("code"))
	if err != nil {
		return &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	for _, i := range rates {
		v[i.Code] = i.Rate
	}
	return c.JSON(v)
}
