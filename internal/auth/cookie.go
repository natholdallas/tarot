package auth

import (
	"errors"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/natholdallas/natools4go/fext"
	"github.com/redis/go-redis/v9"

	"tarot/internal/db"
)

// usedGrace is how long a refresh token's jti stays redeemable after it has
// already been rotated once. Two tabs (or a poller and a page load) may race on
// the same cookie: the winner rotates it, the loser must not be signed out for
// that, so the loser's replay is accepted inside this window. The value is
// deliberately short and is cleared by every revocation path.
const usedGrace = 30 * time.Second

// usedGraceMaxReplays bounds how many times a rotated token may replay inside
// usedGrace. It covers the concurrent tabs of one client refreshing together
// without leaving a rotated token redeemable indefinitely and without ever
// touching revocation, which clears every key.
const usedGraceMaxReplays = 2

// rotateScript atomically redeems a refresh token. KEYS: live, used, usedn,
// userSet. ARGV: subject, jti, graceMs, maxReplays. Returns 1 when the live
// token was rotated, 2 when a grace replay was accepted, -1 on subject
// mismatch, 0 when revoked or the replay cap is exhausted.
var rotateScript = redis.NewScript(`
local live = redis.call('GET', KEYS[1])
if live then
	if live ~= ARGV[1] then
		return -1
	end
	redis.call('DEL', KEYS[1])
	redis.call('SET', KEYS[2], ARGV[1], 'PX', ARGV[3])
	redis.call('DEL', KEYS[3])
	return 1
end
local used = redis.call('GET', KEYS[2])
if used then
	if used ~= ARGV[1] then
		return -1
	end
	if redis.call('SISMEMBER', KEYS[4], ARGV[2]) == 0 then
		return 0
	end
	local n = redis.call('INCR', KEYS[3])
	if n == 1 then
		redis.call('PEXPIRE', KEYS[3], ARGV[3])
	end
	if n > tonumber(ARGV[4]) then
		return 0
	end
	return 2
end
return 0
`)

// revokeAllScript deletes every refresh-token key belonging to one user.
// KEYS: userSet. ARGV: live/used/usedn key prefixes. Returns the token count.
var revokeAllScript = redis.NewScript(`
local jtis = redis.call('SMEMBERS', KEYS[1])
for _, jti in ipairs(jtis) do
	redis.call('DEL', ARGV[1] .. jti)
	redis.call('DEL', ARGV[2] .. jti)
	redis.call('DEL', ARGV[3] .. jti)
end
redis.call('DEL', KEYS[1])
return #jtis
`)

// tauriOrigins are the webview origins of the Tauri shells. They are cross-site
// with respect to the API host, so the refresh cookie must be SameSite=None
// when the request comes from one of them.
var tauriOrigins = []string{
	"tauri://localhost",
	"http://tauri.localhost",
	"https://tauri.localhost",
}

// CookieName is the refresh-token cookie name for this audience.
func (a *Auth) CookieName() string {
	return a.Prefix + "_refresh"
}

// CookiePath scopes the refresh cookie to the auth endpoints of this audience,
// so it is never sent to ordinary API calls.
func (a *Auth) CookiePath() string {
	return "/" + a.Prefix + "/api/v1/auth"
}

func (a *Auth) redisUsedKey(jti string) string {
	return a.Prefix + ":refresh:used:" + jti
}

// redisUsedCountKey tracks how many grace replays a rotated jti has spent.
func (a *Auth) redisUsedCountKey(jti string) string {
	return a.Prefix + ":refresh:usedn:" + jti
}

// SetRefreshCookie stores the refresh token in an HttpOnly cookie.
func (a *Auth) SetRefreshCookie(c fiber.Ctx, token string) {
	c.Cookie(&fiber.Cookie{
		Name:     a.CookieName(),
		Value:    token,
		Path:     a.CookiePath(),
		MaxAge:   int(a.RefreshTTL.Seconds()),
		Expires:  time.Now().Add(a.RefreshTTL),
		HTTPOnly: true,
		Secure:   cookieSecure(c),
		SameSite: cookieSameSite(c),
	})
}

// ClearRefreshCookie expires the refresh cookie. The attributes must match
// SetRefreshCookie or browsers keep the original cookie.
func (a *Auth) ClearRefreshCookie(c fiber.Ctx) {
	c.Cookie(&fiber.Cookie{
		Name:     a.CookieName(),
		Value:    "",
		Path:     a.CookiePath(),
		MaxAge:   -1,
		Expires:  time.Unix(1, 0),
		HTTPOnly: true,
		Secure:   cookieSecure(c),
		SameSite: cookieSameSite(c),
	})
}

// RefreshFromCookie returns the refresh token sent by the client, or "".
func (a *Auth) RefreshFromCookie(c fiber.Ctx) string {
	return c.Cookies(a.CookieName())
}

// cookieSecure reports whether the client reached us over HTTPS. The nginx and
// caddy templates set X-Forwarded-Proto, and the app itself runs behind them.
func cookieSecure(c fiber.Ctx) bool {
	return c.Secure() || strings.EqualFold(c.Get("X-Forwarded-Proto"), "https")
}

// cookieSameSite returns None for the cross-site Tauri webview (which requires
// Secure as well; without it browsers drop the cookie, so Lax is the fallback),
// and Lax for the ordinary same-origin web deployment.
func cookieSameSite(c fiber.Ctx) string {
	origin := c.Get(fiber.HeaderOrigin)
	for _, o := range tauriOrigins {
		if strings.EqualFold(origin, o) && cookieSecure(c) {
			return fiber.CookieSameSiteNoneMode
		}
	}
	return fiber.CookieSameSiteLaxMode
}

// Rotate redeems a refresh token exactly once and returns its user ID.
//
// A replay of a jti that was rotated within usedGrace is still accepted: two
// tabs sharing one cookie would otherwise sign each other out. Anything older
// than the grace window, or never issued, is rejected, so a stolen token that
// the legitimate client already refreshed cannot be redeemed later.
func (a *Auth) Rotate(token string) (string, error) {
	claims, err := fext.ParseToken(token, a.SecretKey)
	if err != nil {
		return "", err
	}
	if claims.ID == "" || claims.Subject == "" {
		return "", errors.New("invalid refresh token")
	}
	if db.Rx == nil {
		return "", errors.New("redis unavailable")
	}
	// One script makes lookup, rotation and grace replay a single atomic step.
	// The jti stays in the user-level set on purpose: RevokeAll iterates that
	// set to delete the grace markers above, so dropping it here would leave a
	// rotated token replayable for usedGrace after a logout or a password reset.
	res, evalErr := rotateScript.Run(db.Rc, db.Rx,
		[]string{
			a.redisKey(claims.ID),
			a.redisUsedKey(claims.ID),
			a.redisUsedCountKey(claims.ID),
			a.redisUserKey(claims.Subject),
		},
		claims.Subject,
		claims.ID,
		usedGrace.Milliseconds(),
		usedGraceMaxReplays,
	).Int()
	if evalErr != nil {
		return "", evalErr
	}
	switch res {
	case 1, 2:
		return claims.Subject, nil
	case -1:
		return "", errors.New("refresh token mismatch")
	default:
		return "", errors.New("refresh token revoked")
	}
}
