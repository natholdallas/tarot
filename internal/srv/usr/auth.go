package usr

import (
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/log"
	"github.com/natholdallas/natools4go/fext"
	"github.com/natholdallas/natools4go/orms"
	"github.com/natholdallas/natools4go/pwd"
	"github.com/natholdallas/natools4go/rands"
	"github.com/natholdallas/natools4go/strs"
	"gorm.io/gorm"

	"tarot/internal/auth"
	"tarot/internal/client"
	"tarot/internal/db"
	"tarot/internal/geoip"
	"tarot/internal/oauth"
	"tarot/internal/srv/internal"
)

// bannedFail is the common 403 response for a banned user on every sign-in path.
func bannedFail() error {
	return &fext.Fail{Code: internal.UserBanned, Status: fiber.StatusForbidden, Message: "user is banned"}
}

// recordLogin stores one successful sign-in with the client IP and GeoIP country.
func recordLogin(c fiber.Ctx, userID uint) error {
	ip := c.IP()
	v := db.LoginRecord{
		UserID:    userID,
		IP:        ip,
		Country:   geoip.Country(ip),
		UserAgent: truncateRunes(c.Get(fiber.HeaderUserAgent), 512),
	}
	return db.Tx.Create(&v).Error
}

// truncateRunes bounds a string to at most max bytes on a rune boundary.
func truncateRunes(s string, max int) string {
	if len(s) <= max {
		return s
	}
	var b strings.Builder
	for _, r := range s {
		if b.Len()+utf8.RuneLen(r) > max {
			break
		}
		b.WriteRune(r)
	}
	return b.String()
}

type Auth struct {
	ID          uint   `json:"id"`
	AccessToken string `json:"accessToken"`
} //	@name	UsrAuth

type AuthIn struct {
	Username string `json:"username" validate:"required"`
	Password string `json:"password" validate:"required,min=4,max=72"`
} //	@name	UsrAuthIn

// Login godoc
//
//	@Summary		User sign in
//	@Description	Sign in with username and password. The access token is returned in the body, the refresh token is set as an HttpOnly cookie scoped to /usr/api/v1/auth.
//	@Tags			usrAuth
//	@ID				usrSignIn
//	@Accept			json
//	@Produce		json
//	@Param			body	body		AuthIn	true	"Credentials"
//	@Success		200		{object}	Auth
//	@Failure		400		{object}	Fail
//	@Failure		403		{object}	Fail
//	@Failure		429		{object}	Fail
//	@Failure		500		{object}	Fail
//	@Router			/usr/api/v1/auth/login [post]
func Login(c fiber.Ctx) error {
	d, bodyErr := fext.BodyVarser[AuthIn](c)
	if bodyErr != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: bodyErr.Error()}
	}
	v, authErr := db.AuthUser(db.Tx, d.Username, d.Password)
	if authErr != nil {
		// No Status on purpose: 401 would make the SDK treat this as an expired
		// session and silently try /auth/refresh instead of showing the error.
		return &fext.Fail{Code: internal.SignInFailed, Message: "invalid username or password"}
	}
	if v.IsBanned {
		return bannedFail()
	}
	if err := recordLogin(c, v.ID); err != nil {
		return &fext.Fail{Status: fiber.StatusInternalServerError, System: err}
	}
	p, err := auth.Usr.GenPair(strs.FormatUint(v.ID))
	if err != nil {
		return &fext.Fail{Status: fiber.StatusInternalServerError, System: err}
	}
	auth.Usr.SetRefreshCookie(c, p.RefreshToken)
	return c.JSON(Auth{v.ID, p.AccessToken})
}

// Refresh godoc
//
//	@Summary		Rotate user tokens
//	@Description	Exchange the refresh-token cookie for a new access token and a
//	@Description	rotated refresh cookie. The request has no body.
//	@Tags			usrAuth
//	@ID				usrRefresh
//	@Produce		json
//	@Success		200	{object}	Auth
//	@Failure		401	{object}	Fail
//	@Failure		403	{object}	Fail
//	@Failure		429	{object}	Fail
//	@Failure		500	{object}	Fail
//	@Router			/usr/api/v1/auth/refresh [post]
func Refresh(c fiber.Ctx) error {
	token := auth.Usr.RefreshFromCookie(c)
	if token == "" {
		return &fext.Fail{Code: internal.SignInFailed, Status: fiber.StatusUnauthorized, Message: "missing refresh token"}
	}
	userID, err := auth.Usr.Rotate(token)
	if err != nil {
		return &fext.Fail{Code: internal.SignInFailed, Status: fiber.StatusUnauthorized, Message: "invalid refresh token"}
	}
	uid, err := strs.ParseUintE[uint](userID)
	if err != nil || uid == 0 {
		return &fext.Fail{Code: internal.SignInFailed, Status: fiber.StatusUnauthorized}
	}
	v, err := orms.First[db.User](db.Tx, uid)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return &fext.Fail{Code: internal.SignInFailed, Status: fiber.StatusUnauthorized, Message: "invalid refresh token"}
		}
		return &fext.Fail{Status: fiber.StatusInternalServerError, System: err}
	}
	if v.IsBanned {
		return bannedFail()
	}
	p, err := auth.Usr.GenPair(userID)
	if err != nil {
		return &fext.Fail{Status: fiber.StatusInternalServerError, System: err}
	}
	auth.Usr.SetRefreshCookie(c, p.RefreshToken)
	return c.JSON(Auth{uid, p.AccessToken})
}

// Logout godoc
//
//	@Summary		Revoke user refresh token
//	@Description	Revoke the refresh-token cookie and clear it. Idempotent: a request
//	@Description	without a cookie still returns 200.
//	@Tags			usrAuth
//	@ID				usrLogout
//	@Produce		json
//	@Success		200
//	@Failure		403	{object}	Fail
//	@Failure		429	{object}	Fail
//	@Router			/usr/api/v1/auth/logout [post]
func Logout(c fiber.Ctx) error {
	if token := auth.Usr.RefreshFromCookie(c); token != "" {
		if err := auth.Usr.RevokeRefresh(token); err != nil {
			log.Warn("revoke refresh token failed: ", err)
		}
	}
	auth.Usr.ClearRefreshCookie(c)
	return nil
}

type GoogleAuthIn struct {
	Code string `json:"code" validate:"required"`
} //	@name	UsrGoogleAuthIn

type GitHubAuthIn struct {
	Code string `json:"code" validate:"required"`
} //	@name	UsrGitHubAuthIn

// SignInGoogle godoc
//
//	@Summary		Sign in with Google
//	@Description	Exchange a Google OAuth code for an access/refresh token pair.
//	@Description	Creates an account automatically when no user is bound to the Google email.
//	@Tags			usrAuth
//	@ID				usrSignInGoogle
//	@Accept			json
//	@Produce		json
//	@Param			body	body		GoogleAuthIn	true	"Google OAuth code"
//	@Success		200		{object}	Auth
//	@Failure		400		{object}	Fail
//	@Failure		403		{object}	Fail
//	@Failure		429		{object}	Fail
//	@Failure		500		{object}	Fail
//	@Router			/usr/api/v1/auth/google [post]
func SignInGoogle(c fiber.Ctx) error {
	d, bodyErr := fext.BodyVarser[GoogleAuthIn](c)
	if bodyErr != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: bodyErr.Error()}
	}
	user, oauthErr := oauth.GoogleExchange(d.Code)
	if oauthErr != nil {
		return &fext.Fail{Code: internal.OauthFailed, Status: fiber.StatusBadRequest, System: oauthErr}
	}
	if user.Email == "" {
		return &fext.Fail{Code: internal.OauthFailed, Message: "google email missing"}
	}
	if !user.VerifiedEmail {
		return &fext.Fail{Code: internal.OauthFailed, Message: "google email not verified"}
	}
	v, userErr := db.FindUserByGoogle(db.Tx, user.Email)
	if errors.Is(userErr, gorm.ErrRecordNotFound) {
		v, userErr = createGoogleUser(user.Email, user.Name, user.Picture)
		if userErr != nil {
			return &fext.Fail{Code: internal.CreateFailed, System: userErr}
		}
	} else if userErr != nil {
		return &fext.Fail{Code: internal.OperationFailed, System: userErr}
	}
	if v.IsBanned {
		return bannedFail()
	}
	if err := recordLogin(c, v.ID); err != nil {
		return &fext.Fail{Status: fiber.StatusInternalServerError, System: err}
	}
	p, err := auth.Usr.GenPair(strs.FormatUint(v.ID))
	if err != nil {
		return &fext.Fail{Status: fiber.StatusInternalServerError, System: err}
	}
	auth.Usr.SetRefreshCookie(c, p.RefreshToken)
	return c.JSON(Auth{v.ID, p.AccessToken})
}

// SignInGitHub godoc
//
//	@Summary		Sign in with GitHub
//	@Description	Exchange a GitHub OAuth code for an access/refresh token pair.
//	@Description	Creates an account automatically when no user is bound to the GitHub ID.
//	@Tags			usrAuth
//	@ID				usrSignInGitHub
//	@Accept			json
//	@Produce		json
//	@Param			body	body		GitHubAuthIn	true	"GitHub OAuth code"
//	@Success		200		{object}	Auth
//	@Failure		400		{object}	Fail
//	@Failure		403		{object}	Fail
//	@Failure		429		{object}	Fail
//	@Failure		500		{object}	Fail
//	@Router			/usr/api/v1/auth/github [post]
func SignInGitHub(c fiber.Ctx) error {
	d, bodyErr := fext.BodyVarser[GitHubAuthIn](c)
	if bodyErr != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: bodyErr.Error()}
	}
	user, oauthErr := oauth.GitHubExchange(d.Code)
	if oauthErr != nil {
		return &fext.Fail{Code: internal.OauthFailed, Status: fiber.StatusBadRequest, System: oauthErr}
	}
	// The numeric GitHub ID is the stable subject; a private (empty) email is
	// not a failure and never merges with an existing account.
	v, userErr := db.FindUserByGitHub(db.Tx, strconv.FormatInt(user.ID, 10))
	if errors.Is(userErr, gorm.ErrRecordNotFound) {
		v, userErr = createGitHubUser(user)
		if userErr != nil {
			return &fext.Fail{Code: internal.CreateFailed, System: userErr}
		}
	} else if userErr != nil {
		return &fext.Fail{Code: internal.OperationFailed, System: userErr}
	}
	if v.IsBanned {
		return bannedFail()
	}
	if err := recordLogin(c, v.ID); err != nil {
		return &fext.Fail{Status: fiber.StatusInternalServerError, System: err}
	}
	p, err := auth.Usr.GenPair(strs.FormatUint(v.ID))
	if err != nil {
		return &fext.Fail{Status: fiber.StatusInternalServerError, System: err}
	}
	auth.Usr.SetRefreshCookie(c, p.RefreshToken)
	return c.JSON(Auth{v.ID, p.AccessToken})
}

// SignInTelegram godoc
//
//	@Summary		Sign in with Telegram
//	@Description	Verify the Telegram Login Widget payload and return an access/refresh token pair.
//	@Description	Creates an account automatically when no user is bound to the Telegram ID.
//	@Tags			usrAuth
//	@ID				usrSignInTelegram
//	@Accept			json
//	@Produce		json
//	@Param			body	body		oauth.TelegramAuth	true	"Signed Telegram widget payload"
//	@Success		200		{object}	Auth
//	@Failure		400		{object}	Fail
//	@Failure		403		{object}	Fail
//	@Failure		429		{object}	Fail
//	@Failure		500		{object}	Fail
//	@Router			/usr/api/v1/auth/telegram [post]
func SignInTelegram(c fiber.Ctx) error {
	d, bodyErr := fext.BodyVarser[oauth.TelegramAuth](c)
	if bodyErr != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: bodyErr.Error()}
	}
	if checkErr := oauth.CheckTelegramAuth(&d); checkErr != nil {
		return &fext.Fail{Code: internal.OauthFailed, Status: fiber.StatusBadRequest, System: checkErr}
	}
	v, userErr := db.FindUserByTelegram(db.Tx, d.ID)
	if errors.Is(userErr, gorm.ErrRecordNotFound) {
		v, userErr = createTelegramUser(&d)
		if userErr != nil {
			return &fext.Fail{Code: internal.CreateFailed, System: userErr}
		}
	} else if userErr != nil {
		return &fext.Fail{Code: internal.OperationFailed, System: userErr}
	}
	if v.IsBanned {
		return bannedFail()
	}
	if err := recordLogin(c, v.ID); err != nil {
		return &fext.Fail{Status: fiber.StatusInternalServerError, System: err}
	}
	p, err := auth.Usr.GenPair(strs.FormatUint(v.ID))
	if err != nil {
		return &fext.Fail{Status: fiber.StatusInternalServerError, System: err}
	}
	auth.Usr.SetRefreshCookie(c, p.RefreshToken)
	return c.JSON(Auth{v.ID, p.AccessToken})
}

// oauthUsername derives a unique username (max 50 chars) from a base string.
func oauthUsername(base string) string {
	base = strings.TrimSpace(base)
	if i := strings.Index(base, "@"); i > 0 {
		base = base[:i]
	}
	var b strings.Builder
	for _, r := range base {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' {
			b.WriteRune(r)
		}
	}
	u := b.String()
	if u == "" {
		u = "user"
	}
	if len(u) > 42 {
		u = u[:42]
	}
	return u + "_" + rands.Char(4)
}

func strPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func randomPassword() string {
	return pwd.MustHash(rands.Char(20))
}

func createGoogleUser(email, name, picture string) (db.User, error) {
	u := db.User{
		Username: oauthUsername(email),
		Password: randomPassword(),
		GoogleInfo: db.GoogleInfo{
			Email:  strPtr(email),
			Name:   strPtr(name),
			Avatar: strPtr(picture),
		},
	}
	err := orms.Create(db.Tx, &u)
	return u, err
}

func createGitHubUser(u client.GitHubUser) (db.User, error) {
	id := strconv.FormatInt(u.ID, 10)
	base := u.Login
	if base == "" {
		base = "github_" + id
	}
	v := db.User{
		Username: oauthUsername(base),
		Password: randomPassword(),
		GitHubInfo: db.GitHubInfo{
			ID:     strPtr(id),
			Name:   strPtr(u.Name),
			Avatar: strPtr(u.AvatarURL),
			Email:  strPtr(u.Email),
		},
	}
	err := orms.Create(db.Tx, &v)
	return v, err
}

func createTelegramUser(d *oauth.TelegramAuth) (db.User, error) {
	name := strings.TrimSpace(d.FirstName + " " + d.LastName)
	base := d.Username
	if base == "" {
		base = "telegram_" + d.ID
	}
	u := db.User{
		Username: oauthUsername(base),
		Password: randomPassword(),
		TelegramInfo: db.TelegramInfo{
			ID:     strPtr(d.ID),
			Name:   strPtr(name),
			Avatar: strPtr(d.PhotoURL),
		},
	}
	err := orms.Create(db.Tx, &u)
	return u, err
}
