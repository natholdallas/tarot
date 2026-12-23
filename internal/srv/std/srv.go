// Package std registers the public (unauthenticated) API routes.
package std

import (
	"time"

	"github.com/gofiber/fiber/v3"

	"tarot/internal/srv/internal"
)

func Setup(api fiber.Router) {
	api.Group("/rate").
		Get("/:code", FindRate)
	api.Group("/webhook").
		All("/wechat", WechatWebhook)
	api.Group("/config").
		Get("", FindConfig)
	api.Group("/group").
		Get("/invite/:code", internal.RateLimit(internal.IPKey, "std:group-invite", 60, time.Minute), FindGroupInvite)
}
