package usr

import (
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/log"
	"github.com/natholdallas/natools4go/fext"
	"github.com/natholdallas/natools4go/orms"
	"github.com/natholdallas/natools4go/pwd"
	"github.com/natholdallas/natools4go/strs"
	"gorm.io/gorm"

	"tarot/internal/auth"
	"tarot/internal/db"
	"tarot/internal/oauth"
	"tarot/internal/realtime"
	"tarot/internal/srv/internal"
)

type Profile struct {
	orms.Model[uint]
	TarotNo      uint64  `gorm:"column:tarot_no" json:"tarotNo"`
	Username     string  `json:"username"`
	Nickname     string  `json:"nickname"`
	Avatar       string  `json:"avatar"`
	Bio          string  `json:"bio"`
	Birthday     string  `json:"birthday"`
	Email        *string `json:"email" extensions:"x-nullable"`
	Phone        *string `json:"phone" extensions:"x-nullable"`
	GoogleEmail  *string `json:"googleEmail" extensions:"x-nullable"`
	GoogleName   *string `json:"googleName" extensions:"x-nullable"`
	GoogleAvatar *string `json:"googleAvatar" extensions:"x-nullable"`
	// The column tags are explicit: GORM's naming strategy turns the field name
	// "GitHubEmail" into "git_hub_email", which does not match the model column.
	GitHubEmail    *string `gorm:"column:github_email" json:"githubEmail" extensions:"x-nullable"`
	GitHubName     *string `gorm:"column:github_name" json:"githubName" extensions:"x-nullable"`
	GitHubAvatar   *string `gorm:"column:github_avatar" json:"githubAvatar" extensions:"x-nullable"`
	TelegramName   *string `json:"telegramName" extensions:"x-nullable"`
	TelegramAvatar *string `json:"telegramAvatar" extensions:"x-nullable"`
} //	@name	UsrProfile

// findProfile loads the profile projection for the given user ID.
func findProfile(id uint) (Profile, error) {
	p, err := orms.QM[Profile, db.User](db.Tx).First(id)
	if err != nil {
		return p, err
	}
	if strings.TrimSpace(p.Nickname) == "" {
		tarot := p.TarotNo
		if tarot == 0 {
			tarot = db.TarotNumber(p.ID)
		}
		p.Nickname = db.DefaultNickname(tarot)
	}
	return p, nil
}

// FindProfile godoc
//
//	@Summary		Current user profile
//	@Description	Return the signed-in user's profile, including bound third-party identities.
//	@Tags			usrProfile
//	@ID				usrFindProfile
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Success		200	{object}	Profile
//	@Failure		401	{object}	Fail
//	@Failure		404	{object}	Fail
//	@Router			/usr/api/v1/profile/me [get]
func FindProfile(c fiber.Ctx) error {
	uid, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	v, err := findProfile(uid)
	if err != nil {
		return &fext.Fail{Code: internal.RecordNotFound, Status: fiber.StatusNotFound}
	}
	return c.JSON(v)
}

// ProfileIn carries the fields a user may change on their own profile. The
// avatar is intentionally absent: it is written only by the avatar endpoints,
// which validate the upload and clean up the previous file.
type ProfileIn struct {
	Username string `json:"username" validate:"required,min=4,max=50"`
	Nickname string `json:"nickname" validate:"max=50"`
	Bio      string `json:"bio" validate:"max=512"`
	Birthday string `json:"birthday" validate:"max=10"`
} //	@name	UsrProfileIn

// UpdateProfile godoc
//
//	@Summary		Update current user profile
//	@Description	Update the signed-in user's username, nickname, bio, and birthday (YYYY-MM-DD). Returns an empty 200.
//	@Tags			usrProfile
//	@ID				usrUpdateProfile
//	@Accept			json
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			body	body	ProfileIn	true	"Profile object"
//	@Success		200
//	@Failure		400	{object}	Fail
//	@Failure		401	{object}	Fail
//	@Failure		409	{object}	Fail
//	@Failure		500	{object}	Fail
//	@Router			/usr/api/v1/profile/me [put]
func UpdateProfile(c fiber.Ctx) error {
	d, err := fext.BodyVarser[ProfileIn](c)
	if err != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: err.Error()}
	}
	uid, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	// UpdatesByID does not report a missing row, so an unknown ID would
	// otherwise answer 200 for a profile that does not exist.
	if !orms.Exists[db.User](db.Tx.Where("id = ?", uid)) {
		return &fext.Fail{Code: internal.RecordNotFound, Status: fiber.StatusNotFound}
	}
	username, err := normalizeUsername(d.Username)
	if err != nil {
		return err
	}
	if orms.Exists[db.User](db.Tx.Where("username = ? AND id <> ?", username, uid)) {
		return &fext.Fail{Code: internal.UsernameExists, Status: fiber.StatusConflict}
	}
	bio := strings.TrimSpace(d.Bio)
	if utf8.RuneCountInString(bio) > 512 {
		return &fext.Fail{Code: internal.InvalidData}
	}
	nickname := strings.TrimSpace(d.Nickname)
	if utf8.RuneCountInString(nickname) > 50 {
		return &fext.Fail{Code: internal.InvalidData}
	}
	birthday := strings.TrimSpace(d.Birthday)
	if birthday != "" {
		b, perr := time.Parse("2006-01-02", birthday)
		// Allow one day of timezone slack: a client ahead of the server may
		// legitimately pick its own "today".
		latest := time.Now().UTC().AddDate(0, 0, 1).Format("2006-01-02")
		if perr != nil || b.Year() < 1900 || birthday > latest {
			return &fext.Fail{Code: internal.InvalidData}
		}
		birthday = b.Format("2006-01-02")
	}
	if err := orms.Transaction(db.Tx, func(tx *gorm.DB) error {
		if err := orms.UpdatesByID[db.User](tx, uid, map[string]any{
			"username": username,
			"nickname": nickname,
			"bio":      bio,
			"birthday": birthday,
		}); err != nil {
			return &fext.Fail{Code: internal.UpdateFailed, System: err}
		}
		ids, aerr := profileAudience(tx, uid)
		if aerr != nil {
			return &fext.Fail{Code: internal.OperationFailed, System: aerr}
		}
		return recordChatChanges(tx, ids, 0, ChangeEntityProfile, uid, ChangeOpSync)
	}); err != nil {
		return err
	}
	notifyProfileChanged(uid)
	return nil
}

// UploadAvatar godoc
//
//	@Summary		Upload current user avatar
//	@Description	Store a cropped avatar for the signed-in user (jpg/png/webp, max 4096x4096) and replace the previous one.
//	@Tags			usrProfile
//	@ID				usrUploadAvatar
//	@Accept			multipart/form-data
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			file	formData	file	true	"Avatar image"
//	@Success		200		{object}	Profile
//	@Failure		400		{object}	Fail
//	@Failure		401		{object}	Fail
//	@Failure		404		{object}	Fail
//	@Failure		429		{object}	Fail
//	@Failure		500		{object}	Fail
//	@Router			/usr/api/v1/profile/avatar [post]
func UploadAvatar(c fiber.Ctx) error {
	uid, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	file, err := internal.ParseUploadFile(c)
	if err != nil {
		return err
	}
	v, err := internal.SaveAvatar(file, uid)
	if err != nil {
		return err
	}
	var old db.User
	if txErr := orms.Transaction(db.Tx, func(tx *gorm.DB) error {
		loaded, ferr := orms.First[db.User](tx, uid)
		if ferr != nil {
			return &fext.Fail{Code: internal.RecordNotFound, Status: fiber.StatusNotFound}
		}
		old = loaded
		if uerr := orms.UpdatesByID[db.User](tx, uid, map[string]any{"avatar": v.URL}); uerr != nil {
			return &fext.Fail{Code: internal.UpdateFailed, System: uerr}
		}
		ids, aerr := profileAudience(tx, uid)
		if aerr != nil {
			return &fext.Fail{Code: internal.OperationFailed, System: aerr}
		}
		return recordChatChanges(tx, ids, 0, ChangeEntityProfile, uid, ChangeOpSync)
	}); txErr != nil {
		if remErr := db.RemoveByID(db.Tx, v.ID); remErr != nil {
			log.Warn("remove avatar media after update failure: ", remErr)
		}
		return txErr
	}
	// Drop the previous file only after the new URL is committed, otherwise a
	// failed update would leave the account without an avatar.
	internal.RemoveMediaByURL(old.Avatar, uid)
	notifyProfileChanged(uid)
	p, err := findProfile(uid)
	if err != nil {
		return &fext.Fail{Code: internal.RecordNotFound, Status: fiber.StatusNotFound}
	}
	return c.JSON(p)
}

type ResetPasswordIn struct {
	Old string `json:"old" validate:"required,min=4,max=72"`
	New string `json:"new" validate:"required,min=4,max=72"`
} //	@name	UsrResetPasswordIn

// ResetPassword godoc
//
//	@Summary		Reset current user password
//	@Description	Change the signed-in user's password and revoke every refresh token.
//	@Tags			usrProfile
//	@ID				usrResetPassword
//	@Accept			json
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			body	body	ResetPasswordIn	true	"Password object"
//	@Success		200
//	@Failure		400	{object}	Fail
//	@Failure		401	{object}	Fail
//	@Failure		500	{object}	Fail
//	@Router			/usr/api/v1/profile/password [put]
func ResetPassword(c fiber.Ctx) error {
	d, err := fext.BodyVarser[ResetPasswordIn](c)
	if err != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: err.Error()}
	}
	uid, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	v, err := orms.First[db.User](db.Tx, "id = ?", uid)
	if err != nil {
		return &fext.Fail{Code: internal.OperationFailed, Message: "incorrect old password"}
	}
	if !pwd.Verify(d.Old, v.Password) {
		return &fext.Fail{Code: internal.PasswordIncorrect, Message: "incorrect old password"}
	}
	hash, err := pwd.Hash(d.New)
	if err != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: err.Error()}
	}
	if err := orms.Transaction(db.Tx, func(tx *gorm.DB) error {
		if err := orms.UpdatesByID[db.User](tx, uid, map[string]any{"password": hash}); err != nil {
			return &fext.Fail{Code: internal.UpdateFailed, System: err}
		}
		// A password change must invalidate every existing session; a Redis
		// failure rolls the password update back.
		if err := auth.Usr.RevokeAll(strs.FormatUint(uid)); err != nil {
			return &fext.Fail{Status: fiber.StatusInternalServerError, System: err}
		}
		return nil
	}); err != nil {
		return err
	}
	realtime.Kick(uid)
	return nil
}

// BindGoogle godoc
//
//	@Summary		Bind Google account
//	@Description	Bind the Google account from the given OAuth code to the current user
//	@Tags			usrProfile
//	@ID				usrBindGoogle
//	@Accept			json
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			body	body	GoogleAuthIn	true	"Google OAuth code"
//	@Success		200
//	@Failure		400	{object}	Fail
//	@Failure		401	{object}	Fail
//	@Failure		500	{object}	Fail
//	@Router			/usr/api/v1/profile/bind/google [put]
func BindGoogle(c fiber.Ctx) error {
	d, err := fext.BodyVarser[GoogleAuthIn](c)
	if err != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: err.Error()}
	}
	user, err := oauth.GoogleExchange(d.Code)
	if err != nil {
		return &fext.Fail{Code: internal.OauthFailed, Status: fiber.StatusBadRequest, System: err}
	}
	if user.Email == "" {
		return &fext.Fail{Code: internal.OauthFailed, Message: "google email missing"}
	}
	if !user.VerifiedEmail {
		return &fext.Fail{Code: internal.OauthFailed, Message: "google email not verified"}
	}
	uid, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	if v, ferr := db.FindUserByGoogle(db.Tx, user.Email); ferr == nil && v.ID != uid {
		return &fext.Fail{Code: internal.OperationFailed, Message: "google account already bound to another user"}
	}
	if err := orms.UpdatesByID[db.User](db.Tx, uid, map[string]any{
		"google_email":  user.Email,
		"google_name":   user.Name,
		"google_avatar": user.Picture,
	}); err != nil {
		return &fext.Fail{Code: internal.UpdateFailed, System: err}
	}
	return nil
}

// BindGitHub godoc
//
//	@Summary		Bind GitHub account
//	@Description	Bind the GitHub account from the given OAuth code to the current user
//	@Tags			usrProfile
//	@ID				usrBindGitHub
//	@Accept			json
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			body	body	GitHubAuthIn	true	"GitHub OAuth code"
//	@Success		200
//	@Failure		400	{object}	Fail
//	@Failure		401	{object}	Fail
//	@Failure		500	{object}	Fail
//	@Router			/usr/api/v1/profile/bind/github [put]
func BindGitHub(c fiber.Ctx) error {
	d, err := fext.BodyVarser[GitHubAuthIn](c)
	if err != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: err.Error()}
	}
	user, err := oauth.GitHubExchange(d.Code)
	if err != nil {
		return &fext.Fail{Code: internal.OauthFailed, Status: fiber.StatusBadRequest, System: err}
	}
	uid, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	id := strconv.FormatInt(user.ID, 10)
	if v, ferr := db.FindUserByGitHub(db.Tx, id); ferr == nil && v.ID != uid {
		return &fext.Fail{Code: internal.OperationFailed, Message: "github account already bound to another user"}
	}
	values := map[string]any{"github_id": id}
	put := func(column, value string) {
		if value == "" {
			values[column] = gorm.Expr("NULL")
		} else {
			values[column] = value
		}
	}
	put("github_name", user.Name)
	put("github_avatar", user.AvatarURL)
	put("github_email", user.Email)
	if err := orms.UpdatesByID[db.User](db.Tx, uid, values); err != nil {
		return &fext.Fail{Code: internal.UpdateFailed, System: err}
	}
	return nil
}

// BindTelegram godoc
//
//	@Summary		Bind Telegram account
//	@Description	Verify the Telegram Login Widget payload and bind it to the current user
//	@Tags			usrProfile
//	@ID				usrBindTelegram
//	@Accept			json
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			body	body	oauth.TelegramAuth	true	"Signed Telegram widget payload"
//	@Success		200
//	@Failure		400	{object}	Fail
//	@Failure		401	{object}	Fail
//	@Failure		500	{object}	Fail
//	@Router			/usr/api/v1/profile/bind/telegram [put]
func BindTelegram(c fiber.Ctx) error {
	d, err := fext.BodyVarser[oauth.TelegramAuth](c)
	if err != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: err.Error()}
	}
	if err = oauth.CheckTelegramAuth(&d); err != nil {
		return &fext.Fail{Code: internal.OauthFailed, Status: fiber.StatusBadRequest, System: err}
	}
	uid, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	if v, ferr := db.FindUserByTelegram(db.Tx, d.ID); ferr == nil && v.ID != uid {
		return &fext.Fail{Code: internal.OperationFailed, Message: "telegram account already bound to another user"}
	}
	name := strings.TrimSpace(d.FirstName + " " + d.LastName)
	if err := orms.UpdatesByID[db.User](db.Tx, uid, map[string]any{
		"telegram_id":     d.ID,
		"telegram_name":   name,
		"telegram_avatar": d.PhotoURL,
	}); err != nil {
		return &fext.Fail{Code: internal.UpdateFailed, System: err}
	}
	return nil
}

type BindEmailIn struct {
	Email string `json:"email" validate:"required,max=256"`
	Code  string `json:"code" validate:"required,max=12"`
} //	@name	UsrBindEmailIn

type BindPhoneIn struct {
	Phone string `json:"phone" validate:"required,max=32"`
	Code  string `json:"code" validate:"required,max=12"`
} //	@name	UsrBindPhoneIn

// SendBindCode godoc
//
//	@Summary		Send binding verification code
//	@Description	Send a six-digit code to an email address or phone number the signed-in user wants to bind. The target must not already be bound to another account. Codes expire in 5 minutes; the same target can be requested once per minute.
//	@Tags			usrProfile
//	@ID				usrSendBindCode
//	@Accept			json
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			body	body		CodeIn	true	"Verification target"
//	@Success		200		{object}	CodeOut
//	@Failure		400		{object}	Fail
//	@Failure		401		{object}	Fail
//	@Failure		409		{object}	Fail
//	@Failure		429		{object}	Fail
//	@Failure		500		{object}	Fail
//	@Router			/usr/api/v1/profile/code [post]
func SendBindCode(c fiber.Ctx) error {
	uid, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	d, err := fext.BodyVarser[CodeIn](c)
	if err != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: err.Error()}
	}
	channel := strings.ToLower(strings.TrimSpace(d.Channel))
	target, fail := internal.NormalizeTarget(channel, d.Target)
	if fail != nil {
		return fail
	}
	if err := ensureTargetAvailable(channel, target, uid); err != nil {
		return err
	}
	devCode, sendErr := internal.SendCode(channel, internal.VerifyPurposeBind, target)
	if sendErr != nil {
		return sendErr
	}
	return c.JSON(codeOut(devCode))
}

// ensureTargetAvailable rejects an email/phone already bound to another user.
func ensureTargetAvailable(channel, target string, uid uint) error {
	if channel == internal.VerifyChannelEmail {
		if orms.Exists[db.User](db.Tx.Where("email = ? AND id <> ?", target, uid)) {
			return &fext.Fail{Code: internal.EmailExists, Status: fiber.StatusConflict}
		}
		return nil
	}
	if orms.Exists[db.User](db.Tx.Where("phone = ? AND id <> ?", target, uid)) {
		return &fext.Fail{Code: internal.PhoneExists, Status: fiber.StatusConflict}
	}
	return nil
}

// bindTarget verifies the code and stores the email or phone column.
func bindTarget(c fiber.Ctx, channel, raw, code string) error {
	uid, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	target, fail := internal.NormalizeTarget(channel, raw)
	if fail != nil {
		return fail
	}
	if err := ensureTargetAvailable(channel, target, uid); err != nil {
		return err
	}
	if err := internal.VerifyCode(channel, internal.VerifyPurposeBind, target, code); err != nil {
		return err
	}
	column := "email"
	if channel == internal.VerifyChannelPhone {
		column = "phone"
	}
	if err := orms.UpdatesByID[db.User](db.Tx, uid, map[string]any{column: target}); err != nil {
		return &fext.Fail{Code: internal.UpdateFailed, System: err}
	}
	return nil
}

// BindEmail godoc
//
//	@Summary		Bind or change email
//	@Description	Verify the code sent to the email and bind it to the signed-in user as a login identifier. Returns an empty 200.
//	@Tags			usrProfile
//	@ID				usrBindEmail
//	@Accept			json
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			body	body	BindEmailIn	true	"Email and verification code"
//	@Success		200
//	@Failure		400	{object}	Fail
//	@Failure		401	{object}	Fail
//	@Failure		409	{object}	Fail
//	@Failure		500	{object}	Fail
//	@Router			/usr/api/v1/profile/bind/email [put]
func BindEmail(c fiber.Ctx) error {
	d, err := fext.BodyVarser[BindEmailIn](c)
	if err != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: err.Error()}
	}
	return bindTarget(c, internal.VerifyChannelEmail, d.Email, d.Code)
}

// BindPhone godoc
//
//	@Summary		Bind or change phone number
//	@Description	Verify the code sent to the phone number and bind it to the signed-in user as a login identifier. Returns an empty 200.
//	@Tags			usrProfile
//	@ID				usrBindPhone
//	@Accept			json
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			body	body	BindPhoneIn	true	"Phone number and verification code"
//	@Success		200
//	@Failure		400	{object}	Fail
//	@Failure		401	{object}	Fail
//	@Failure		409	{object}	Fail
//	@Failure		500	{object}	Fail
//	@Router			/usr/api/v1/profile/bind/phone [put]
func BindPhone(c fiber.Ctx) error {
	d, err := fext.BodyVarser[BindPhoneIn](c)
	if err != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: err.Error()}
	}
	return bindTarget(c, internal.VerifyChannelPhone, d.Phone, d.Code)
}

// UnbindPlatform godoc
//
//	@Summary		Unbind a login platform
//	@Description	Remove the Google, GitHub or Telegram binding from the current user
//	@Tags			usrProfile
//	@ID				usrUnbindPlatform
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			platform	path	string	true	"Platform: google, github or telegram"
//	@Success		200
//	@Failure		400	{object}	Fail
//	@Failure		401	{object}	Fail
//	@Failure		500	{object}	Fail
//	@Router			/usr/api/v1/profile/bind/{platform} [delete]
func UnbindPlatform(c fiber.Ctx) error {
	platform := strings.ToLower(c.Params("platform"))
	var cols []string
	switch platform {
	case "google":
		cols = []string{"google_email", "google_name", "google_avatar"}
	case "github":
		cols = []string{"github_id", "github_name", "github_avatar", "github_email"}
	case "telegram":
		cols = []string{"telegram_id", "telegram_name", "telegram_avatar"}
	default:
		return &fext.Fail{Code: internal.InvalidData, Message: "unknown platform"}
	}
	values := map[string]any{}
	for _, col := range cols {
		values[col] = gorm.Expr("NULL")
	}
	uid, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	if err := orms.UpdatesByID[db.User](db.Tx, uid, values); err != nil {
		return &fext.Fail{Code: internal.UpdateFailed, System: err}
	}
	return nil
}
