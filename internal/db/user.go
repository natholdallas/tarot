package db

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/natholdallas/natools4go/orms"
	"github.com/natholdallas/natools4go/pwd"
	"github.com/natholdallas/natools4go/rands"
	"gorm.io/gorm"
)

// dummyHash burns the same argon2 work for unknown usernames so login timing
// does not reveal whether the account exists.
var dummyHash = sync.OnceValue(func() string { return pwd.MustHash(rands.Char(32)) })

// TarotBase offsets a user ID to make the 8-digit tarot number: ID 1 becomes
// 10000001. IDs above 89,999,999 simply grow past eight digits.
const TarotBase uint64 = 10_000_000

// DefaultNickname returns the display name assigned to users created without one.
func DefaultNickname(tarotNo uint64) string {
	return fmt.Sprintf("User%d", tarotNo)
}

// TarotNumber returns the tarot number for the given user ID.
func TarotNumber(id uint) uint64 {
	return TarotBase + uint64(id)
}

// AfterCreate assigns the tarot number and default nickname once the
// auto-increment ID exists so every creation path (registration, OAuth, admin
// and mock seeds) gets them.
func (u *User) AfterCreate(tx *gorm.DB) error {
	updates := map[string]any{}
	if u.TarotNo == 0 {
		u.TarotNo = TarotNumber(u.ID)
		updates["tarot_no"] = u.TarotNo
	}
	if strings.TrimSpace(u.Nickname) == "" {
		u.Nickname = DefaultNickname(u.TarotNo)
		updates["nickname"] = u.Nickname
	}
	if len(updates) == 0 {
		return nil
	}
	return tx.Model(&User{}).Where("id = ?", u.ID).Updates(updates).Error
}

type User struct {
	orms.Model[uint]
	TarotNo      uint64       `gorm:"column:tarot_no;index;not null;default:0;comment:Tarot number" json:"tarot_no"`                     // Tarot number
	Username     string       `gorm:"column:username;size:50;unique;comment:Username" json:"username"`                                   // Username
	Password     string       `gorm:"column:password;size:255;comment:Password" json:"-"`                                                // Password
	Email        *string      `gorm:"column:email;unique;size:256;comment:Email address" json:"email" extensions:"x-nullable"`           // Email address
	Phone        *string      `gorm:"column:phone;unique;size:32;comment:Phone number" json:"phone" extensions:"x-nullable"`             // Phone number
	Nickname     string       `gorm:"column:nickname;size:50;not null;default:'';comment:Nickname" json:"nickname"`                      // Nickname
	Avatar       string       `gorm:"column:avatar;size:512;index;comment:Avatar URL" json:"avatar"`                                     // Avatar URL
	Bio          string       `gorm:"column:bio;size:512;not null;default:'';comment:Profile biography" json:"bio"`                      // Profile biography
	Birthday     string       `gorm:"column:birthday;size:10;not null;default:'';comment:Birthday (YYYY-MM-DD)" json:"birthday"`         // Birthday (YYYY-MM-DD)
	IsBanned     bool         `gorm:"column:is_banned;not null;default:false;index;comment:Whether the user is banned" json:"is_banned"` // Whether the user is banned
	BanReason    string       `gorm:"column:ban_reason;size:255;not null;default:'';comment:Ban reason" json:"ban_reason"`               // Ban reason
	BannedAt     *time.Time   `gorm:"column:banned_at;comment:Banned time" json:"banned_at" extensions:"x-nullable"`                     // Banned time
	GoogleInfo   GoogleInfo   `gorm:"embedded;embeddedPrefix:google_" json:"-"`                                                          // Google login info
	GitHubInfo   GitHubInfo   `gorm:"embedded;embeddedPrefix:github_" json:"-"`                                                          // GitHub login info
	TelegramInfo TelegramInfo `gorm:"embedded;embeddedPrefix:telegram_" json:"-"`                                                        // Telegram login info
} //	@name	User

// GoogleInfo holds the Google login bindings (columns prefixed google_).
type GoogleInfo struct {
	Email  *string `gorm:"column:email;unique;size:256;comment:Google email" json:"email"` // Google email
	Name   *string `gorm:"column:name;size:256;comment:Google display name" json:"name"`   // Google display name
	Avatar *string `gorm:"column:avatar;size:256;comment:Google avatar URL" json:"avatar"` // Google avatar URL
} //	@name	GoogleInfo

// GitHubInfo holds the GitHub login bindings (columns prefixed github_).
type GitHubInfo struct {
	ID     *string `gorm:"column:id;unique;size:64;comment:GitHub user ID" json:"id"`      // GitHub user ID
	Name   *string `gorm:"column:name;size:256;comment:GitHub display name" json:"name"`   // GitHub display name
	Avatar *string `gorm:"column:avatar;size:256;comment:GitHub avatar URL" json:"avatar"` // GitHub avatar URL
	Email  *string `gorm:"column:email;size:256;comment:GitHub email" json:"email"`        // GitHub email
} //	@name	GitHubInfo

// TelegramInfo holds the Telegram login bindings (columns prefixed telegram_).
type TelegramInfo struct {
	ID     *string `gorm:"column:id;unique;size:256;comment:Telegram user ID" json:"id"`     // Telegram user ID
	Name   *string `gorm:"column:name;size:256;comment:Telegram display name" json:"name"`   // Telegram display name
	Avatar *string `gorm:"column:avatar;size:256;comment:Telegram avatar URL" json:"avatar"` // Telegram avatar URL
} //	@name	TelegramInfo

// FindUserByGoogle returns the user bound to the given Google email.
func FindUserByGoogle(tx *gorm.DB, email string) (User, error) {
	return orms.First[User](tx, "google_email = ?", email)
}

// FindUserByGitHub returns the user bound to the given GitHub numeric ID.
func FindUserByGitHub(tx *gorm.DB, id string) (User, error) {
	return orms.First[User](tx, "github_id = ?", id)
}

// FindUserByTelegram returns the user bound to the given Telegram numeric ID.
func FindUserByTelegram(tx *gorm.DB, id string) (User, error) {
	return orms.First[User](tx, "telegram_id = ?", id)
}

// FindUserByEmail returns the user bound to the given email address.
func FindUserByEmail(tx *gorm.DB, email string) (User, error) {
	return orms.First[User](tx, "email = ?", email)
}

// FindUserByPhone returns the user bound to the given phone number.
func FindUserByPhone(tx *gorm.DB, phone string) (User, error) {
	return orms.First[User](tx, "phone = ?", phone)
}

// AuthUser authenticates by username, email, or phone. Email matching is
// case-insensitive by normalizing the identifier to the lowercase form stored
// at registration/binding; phone identifiers are normalized by the caller.
func AuthUser(tx *gorm.DB, account, password string) (User, error) {
	account = strings.TrimSpace(account)
	if strings.Contains(account, "@") {
		account = strings.ToLower(account)
	}
	v, err := orms.First[User](tx, "username = ? OR email = ? OR phone = ?", account, account, account)
	if err != nil {
		pwd.Verify(password, dummyHash())
		return v, err
	}
	if !pwd.Verify(password, v.Password) {
		return v, gorm.ErrRecordNotFound
	}
	return v, nil
}
