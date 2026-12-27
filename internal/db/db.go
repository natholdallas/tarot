// Package db to setup database
package db

import (
	"context"
	"fmt"
	"time"

	"github.com/gofiber/fiber/v3/log"
	"github.com/natholdallas/natools4go/orms"
	"github.com/natholdallas/natools4go/pwd"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	"tarot/internal/attach"
	"tarot/internal/conf"
)

var (
	Tx *gorm.DB
	Rx *redis.Client
	Rc context.Context
)

var Models = []any{
	&Admin{},
	&User{},
	&Rate{},
	&Media{},
	&SysConf{},
	&Friendship{},
	&FriendRequest{},
	&Conversation{},
	&ConversationMember{},
	&Message{},
	&MessageEntity{},
	&MessageDeletion{},
	&GroupInvitation{},
	&Attachment{},
	&AttachmentUpload{},
	&ChatChange{},
	&ChatSyncState{},
	&StickerPack{},
	&Sticker{},
	&Post{},
	&PostAudience{},
	&PostLike{},
	&PostComment{},
	&LoginRecord{},
	&AuditLog{},
}

// openDB opens the database handle and configures the pool without touching
// Redis or auto-migration.
func openDB() {
	Tx = orms.MustNew(orms.MustDialector(
		conf.App.DBDriver,
		conf.App.DBDsn,
		conf.App.DBName,
		conf.App.DBQuery,
		conf.App.DBAutoCreate,
	), &gorm.Config{
		Logger:         orms.LogPreset(conf.App.LogWriter(), conf.App.LogLevelGorm),
		TranslateError: true,
	})
	configurePool()
}

// ConnectCLI opens only the database for one-shot CLI scripts. Redis-backed
// features and auto-migration are not needed there and must not block the
// command (for example --db-migrate has to run before Redis is configured).
func ConnectCLI() {
	openDB()
}

func Connect() {
	openDB()
	Rx = redis.NewClient(&redis.Options{
		Addr: conf.App.RedisAddr,
		DB:   conf.App.RedisIndex,
	})
	Rc = context.Background()
	// Redis backs refresh-token storage, so an unreachable server must fail the
	// boot instead of surfacing on the first sign-in attempt.
	if err := Rx.Ping(Rc).Err(); err != nil {
		panic(fmt.Errorf("connect redis: %w", err))
	}
	if conf.App.DBAutoMigrate {
		if err := Migrate(); err != nil {
			panic(fmt.Errorf("migrate database: %w", err))
		}
	}
}

// configurePool bounds the connection pool. SQLite takes a single writer on
// purpose: concurrent writers on one file surface as "database is locked"
// instead of waiting. Server databases get a normal pool with short-lived idle
// connections so a restarted database server does not leave dead sockets.
func configurePool() {
	sqlDB, err := Tx.DB()
	if err != nil {
		panic(fmt.Errorf("get database handle: %w", err))
	}
	// orms.New already pins file-backed SQLite to one connection (concurrent
	// writers on one file surface as "database is locked").
	if conf.App.DBDriver == "sqlite" || conf.App.DBDriver == "sqlite3" {
		return
	}
	sqlDB.SetMaxOpenConns(25)
	sqlDB.SetMaxIdleConns(10)
	sqlDB.SetConnMaxLifetime(time.Hour)
	sqlDB.SetConnMaxIdleTime(10 * time.Minute)
}

// Close releases the database and Redis handles. It is safe to call once at
// process shutdown after the HTTP server has stopped.
func Close() {
	if Tx != nil {
		if sqlDB, err := Tx.DB(); err != nil {
			log.Warn("get database handle: ", err)
		} else if err := sqlDB.Close(); err != nil {
			log.Warn("close database: ", err)
		}
	}
	if Rx != nil {
		if err := Rx.Close(); err != nil {
			log.Warn("close redis: ", err)
		}
	}
}

// Mock inserts the demo admin and user. It stops at the first failure so a
// duplicate seed (unique username) is reported instead of silently ignored.
func Mock() error {
	if err := orms.Create(Tx, &Admin{Username: "admin", Password: pwd.MustHash("123456")}); err != nil {
		return err
	}
	if err := orms.Create(Tx, &User{Username: "user", Password: pwd.MustHash("123456")}); err != nil {
		return err
	}
	return nil
}

func Migrate() error {
	if err := orms.AutoMigrate(Tx, Models...); err != nil {
		return err
	}
	if err := BackfillTarotNumbers(); err != nil {
		return err
	}
	return BackfillAttachmentDimensions()
}

// BackfillTarotNumbers derives tarot numbers for rows created before the
// column existed (or after a partial migration left it at zero).
func BackfillTarotNumbers() error {
	return Tx.Model(&User{}).Where("tarot_no = 0").
		UpdateColumn("tarot_no", gorm.Expr("? + id", TarotBase)).Error
}

// BackfillAttachmentDimensions fills image width/height for rows stored before
// those columns existed. Missing or unreadable files stay at zero so the client
// can fall back to its own placeholder.
func BackfillAttachmentDimensions() error {
	var atts []Attachment
	if err := Tx.Select("id", "path").
		Where("kind = ? AND (width = 0 OR height = 0)", "image").
		Find(&atts).Error; err != nil {
		return err
	}
	for i := range atts {
		w, h, err := attach.ImageDimensions(conf.App.RPrivate + "/" + atts[i].Path)
		if err != nil {
			log.Warn("read attachment dimensions: ", err)
			continue
		}
		if err := Tx.Model(&Attachment{}).Where("id = ?", atts[i].ID).
			Updates(map[string]any{"width": w, "height": h}).Error; err != nil {
			log.Warn("update attachment dimensions: ", err)
		}
	}
	return nil
}

func Reset() error {
	return orms.Reset(conf.App.DBName, conf.App.DBDriver, conf.App.DBDsn)
}

func AutoCreate() error {
	return orms.AutoCreateE(conf.App.DBName, conf.App.DBDriver, conf.App.DBDsn)
}
