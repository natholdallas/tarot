// Package task to schedule task
package task

import (
	"fmt"
	"sync"
	"time"

	"github.com/gofiber/fiber/v3/log"
	"github.com/natholdallas/natools4go/orms"
	"github.com/robfig/cron/v3"
	"gorm.io/gorm"

	"tarot/internal/client"
	"tarot/internal/conf"
	"tarot/internal/db"
)

// Sync runs the scheduled jobs once. It is the --sync CLI script.
func Sync() error {
	if err := Rate(); err != nil {
		return err
	}
	return CleanupChatChanges()
}

// Start schedules the recurring jobs and returns the running schedule so the
// caller can stop it on shutdown.
func Start() *cron.Cron {
	schedule := cron.New(cron.WithSeconds())
	if _, err := schedule.AddFunc("0 0 0,12 * * ?", func() {
		if err := Rate(); err != nil {
			log.Info("caching rates failed: ", err)
		}
	}); err != nil {
		panic(fmt.Errorf("schedule rate task: %w", err))
	}
	if _, err := schedule.AddFunc("0 0 * * * ?", func() {
		if err := CleanupAttachments(); err != nil {
			log.Info("cleaning orphan attachments failed: ", err)
		}
	}); err != nil {
		panic(fmt.Errorf("schedule attachment cleanup: %w", err))
	}
	if _, err := schedule.AddFunc("0 0 3 * * ?", func() {
		if err := CleanupChatChanges(); err != nil {
			log.Info("cleaning chat changes failed: ", err)
		}
	}); err != nil {
		panic(fmt.Errorf("schedule chat change cleanup: %w", err))
	}
	schedule.Start()
	return schedule
}

// rateMu serializes rate rebuilds so the CLI and the admin endpoint cannot
// interleave their DELETE + insert and leave the table half-populated.
var rateMu sync.Mutex

// cleanupMu serializes attachment cleanup runs.
var cleanupMu sync.Mutex

// chatChangeRetention is how long chat changes stay available for incremental
// sync. Clients behind this window must resynchronize from scratch.
const chatChangeRetention = 30 * 24 * time.Hour

// CleanupChatChanges removes chat changes older than the retention window and
// advances the sync floor to the highest removed ID, all in one transaction.
func CleanupChatChanges() error {
	chatCleanupMu.Lock()
	defer chatCleanupMu.Unlock()
	cutoff := time.Now().UTC().Add(-chatChangeRetention)
	return db.Tx.Transaction(func(tx *gorm.DB) error {
		var maxDeleted uint
		if err := tx.Model(&db.ChatChange{}).
			Where("created_at < ?", cutoff).
			Select("COALESCE(MAX(id), 0)").
			Scan(&maxDeleted).Error; err != nil {
			return err
		}
		if maxDeleted == 0 {
			return nil
		}
		if err := tx.Where("created_at < ?", cutoff).Delete(&db.ChatChange{}).Error; err != nil {
			return err
		}
		state, err := orms.First[db.ChatSyncState](tx, 1)
		if err != nil {
			if err == gorm.ErrRecordNotFound {
				state = db.ChatSyncState{FloorID: maxDeleted}
				state.ID = 1
				return orms.Create(tx, &state)
			}
			return err
		}
		if maxDeleted > state.FloorID {
			if err := orms.UpdatesByID[db.ChatSyncState](tx, 1, map[string]any{"floor_id": maxDeleted}); err != nil {
				return err
			}
		}
		return nil
	})
}

// chatCleanupMu serializes chat change cleanup runs.
var chatCleanupMu sync.Mutex

// CleanupAttachments removes uploaded attachments older than 24 hours that are
// still unbound to any message or post. The file is deleted before the row; a
// failure on one file is logged and the rest continue.
func CleanupAttachments() error {
	cleanupMu.Lock()
	defer cleanupMu.Unlock()
	cutoff := time.Now().Add(-24 * time.Hour)
	atts, err := orms.Find[db.Attachment](db.Tx,
		"message_id IS NULL AND post_id IS NULL AND created_at < ?", cutoff)
	if err != nil {
		return err
	}
	for i := range atts {
		if remErr := atts[i].RemoveFile(); remErr != nil {
			log.Warn("remove orphan attachment file: ", remErr)
			continue
		}
		if delErr := db.Tx.Delete(&db.Attachment{}, atts[i].ID).Error; delErr != nil {
			log.Warn("remove orphan attachment row: ", delErr)
			continue
		}
	}
	stale, err := orms.Find[db.AttachmentUpload](db.Tx, "updated_at < ?", cutoff)
	if err != nil {
		return err
	}
	for i := range stale {
		if remErr := stale[i].RemoveFile(); remErr != nil {
			log.Warn("remove stale upload file: ", remErr)
			continue
		}
		if _, delErr := orms.DeleteByID[db.AttachmentUpload](db.Tx, stale[i].ID); delErr != nil {
			log.Warn("remove stale upload row: ", delErr)
			continue
		}
	}
	return nil
}

// Rate rebuilds the rates table from the configured exchange-rate provider. An
// unconfigured provider is a no-op, not an error.
func Rate() error {
	return RateWith(nil)
}

// RateWith rebuilds the rates table and invokes after inside the same
// transaction, for callers that must record an audit row atomically.
func RateWith(after func(tx *gorm.DB) error) error {
	rateMu.Lock()
	defer rateMu.Unlock()
	if conf.App.RateSite == "" || len(conf.App.RateCurrencies) == 0 {
		return nil
	}
	// Fetch every currency's rates first, failing fast before touching the DB
	// so a partial failure never leaves the table half-populated.
	var all []db.Rate
	for _, baseCode := range conf.App.RateCurrencies {
		log.Infof("caching rates %s ...", baseCode)
		rates, err := client.ExchangeRate(baseCode)
		if err != nil {
			return err
		}
		// A provider that omits base_code must not write an empty base
		// currency: fall back to the currency that was requested.
		base := rates.Code
		if base == "" {
			base = baseCode
		}
		for code, rate := range rates.Rates {
			all = append(all, db.Rate{BaseCode: base, Code: code, Rate: rate})
		}
	}
	// Rebuild the table atomically. Use DELETE (not TRUNCATE): on MySQL
	// TRUNCATE is DDL and causes an implicit commit, which would defeat the
	// transaction and leave the table empty on a later failure.
	return db.Tx.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("DELETE FROM rates").Error; err != nil {
			return err
		}
		if len(all) > 0 {
			if err := tx.CreateInBatches(&all, 500).Error; err != nil {
				return err
			}
		}
		if after != nil {
			return after(tx)
		}
		return nil
	})
}
