package db

import (
	"time"

	"github.com/natholdallas/natools4go/orms"
)

// StickerPack is a user-owned personal sticker pack.
type StickerPack struct {
	orms.Model[uint]
	UserID     uint       `gorm:"column:user_id;not null;index;uniqueIndex:idx_sticker_pack_default;comment:Owner user ID" json:"user_id"`                          // Owner user ID
	Name       string     `gorm:"column:name;size:60;not null;comment:Pack name" json:"name"`                                                                       // Pack name
	Icon       string     `gorm:"column:icon;size:32;not null;default:'';comment:Sticker pack icon key" json:"icon"`                                                // Sticker pack icon key
	Emoji      string     `gorm:"column:emoji;size:32;not null;default:'';comment:Sticker pack emoji" json:"emoji"`                                                 // Sticker pack emoji
	IsDefault  *bool      `gorm:"column:is_default;uniqueIndex:idx_sticker_pack_default;comment:Whether this is the user's default sticker pack" json:"is_default"` // Whether this is the user's default sticker pack
	ArchivedAt *time.Time `gorm:"column:archived_at;index;comment:Archive time" json:"archived_at"`                                                                 // Archive time
} //	@name	StickerPack

// Sticker is one image inside a personal sticker pack.
type Sticker struct {
	orms.Model[uint]
	PackID     uint       `gorm:"column:pack_id;not null;index;comment:Sticker pack ID" json:"pack_id"`     // Sticker pack ID
	Name       string     `gorm:"column:name;size:60;not null;comment:Sticker name" json:"name"`            // Sticker name
	URL        string     `gorm:"column:url;size:512;not null;index;comment:Uploaded media URL" json:"url"` // Uploaded media URL
	ArchivedAt *time.Time `gorm:"column:archived_at;index;comment:Archive time" json:"archived_at"`         // Archive time
} //	@name	Sticker
