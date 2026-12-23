package db

import (
	"time"

	"github.com/natholdallas/natools4go/orms"
)

// StickerPack is a user-owned personal sticker pack.
type StickerPack struct {
	orms.Model[uint]
	UserID     uint       `gorm:"column:user_id;not null;index;comment:Owner user ID" json:"user_id"` // Owner user ID
	Name       string     `gorm:"column:name;size:60;not null;comment:Pack name" json:"name"`         // Pack name
	ArchivedAt *time.Time `gorm:"column:archived_at;index;comment:Archive time" json:"archived_at"`   // Archive time
} //	@name	StickerPack

// Sticker is one image inside a personal sticker pack.
type Sticker struct {
	orms.Model[uint]
	PackID     uint       `gorm:"column:pack_id;not null;index;comment:Sticker pack ID" json:"pack_id"` // Sticker pack ID
	Name       string     `gorm:"column:name;size:60;not null;comment:Sticker name" json:"name"`        // Sticker name
	URL        string     `gorm:"column:url;size:512;not null;comment:Uploaded media URL" json:"url"`   // Uploaded media URL
	ArchivedAt *time.Time `gorm:"column:archived_at;index;comment:Archive time" json:"archived_at"`     // Archive time
} //	@name	Sticker
