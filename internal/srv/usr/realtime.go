package usr

import (
	"errors"
	"strings"
	"time"

	"github.com/gofiber/contrib/v3/websocket"
	"github.com/gofiber/fiber/v3"
	"github.com/natholdallas/natools4go/fext"
	"github.com/natholdallas/natools4go/orms"
	"github.com/natholdallas/natools4go/rands"
	"github.com/natholdallas/natools4go/strs"
	"gorm.io/gorm"

	"tarot/internal/db"
	"tarot/internal/realtime"
	"tarot/internal/srv/internal"
)

const (
	wsTicketPrefix = "usr:ws:ticket:"
	wsTicketTTL    = 30 * time.Second
	wsUserKey      = "wsUserID"
)

type RealtimeTicketOut struct {
	Ticket string `json:"ticket"`
} //	@name	UsrRealtimeTicketOut

// CreateRealtimeTicket godoc
//
//	@Summary		Issue a WebSocket ticket
//	@Description	Generate a one-time 30-second ticket for the WebSocket connection.
//	@Tags			usrRealtime
//	@ID				usrCreateRealtimeTicket
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Success		200	{object}	RealtimeTicketOut
//	@Failure		401	{object}	Fail
//	@Failure		429	{object}	Fail
//	@Failure		500	{object}	Fail
//	@Router			/usr/api/v1/realtime/ticket [post]
func CreateRealtimeTicket(c fiber.Ctx) error {
	uid, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	if db.Rx == nil {
		return &fext.Fail{Status: fiber.StatusInternalServerError, Message: "redis unavailable"}
	}
	ticket := rands.Char(32)
	if err := db.Rx.Set(db.Rc, wsTicketPrefix+ticket, strs.FormatUint(uid), wsTicketTTL).Err(); err != nil {
		return &fext.Fail{Status: fiber.StatusInternalServerError, System: err}
	}
	return c.JSON(RealtimeTicketOut{Ticket: ticket})
}

// wsUpgrade is built once in Setup so the WebSocket handler is shared by the
// single mount point.
var wsUpgrade fiber.Handler

// upgradeWebSocket handles GET /usr/api/v1/ws. It validates the upgrade signal,
// the Origin and the one-time ticket before the handshake, then hands the
// connection to the realtime hub under the authenticated user ID.
func upgradeWebSocket(c fiber.Ctx) error {
	if !strings.Contains(strings.ToLower(c.Get(fiber.HeaderUpgrade)), "websocket") {
		return &fext.Fail{Status: fiber.StatusUpgradeRequired, Message: "websocket upgrade required"}
	}
	if !internal.OriginAllowed(c) {
		return &fext.Fail{Status: fiber.StatusForbidden}
	}
	ticket := c.Query("ticket")
	if ticket == "" {
		return &fext.Fail{Status: fiber.StatusUnauthorized}
	}
	if db.Rx == nil {
		return &fext.Fail{Status: fiber.StatusUnauthorized}
	}
	raw, err := db.Rx.GetDel(db.Rc, wsTicketPrefix+ticket).Result()
	if err != nil {
		return &fext.Fail{Status: fiber.StatusUnauthorized}
	}
	uid, err := strs.ParseUintE[uint](raw)
	if err != nil || uid == 0 {
		return &fext.Fail{Status: fiber.StatusUnauthorized}
	}
	v, err := orms.First[db.User](db.Tx, uid)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return &fext.Fail{Status: fiber.StatusUnauthorized}
		}
		return &fext.Fail{Status: fiber.StatusInternalServerError, System: err}
	}
	if v.IsBanned {
		return &fext.Fail{Code: internal.UserBanned, Status: fiber.StatusForbidden, Message: "user is banned"}
	}
	c.Locals(wsUserKey, uid)
	return wsUpgrade(c)
}

func initWebSocket() {
	wsUpgrade = websocket.New(func(conn *websocket.Conn) {
		uid, ok := conn.Locals(wsUserKey).(uint)
		if !ok || uid == 0 {
			return
		}
		realtime.Serve(conn, uid)
	})
}
