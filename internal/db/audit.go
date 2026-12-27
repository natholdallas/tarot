package db

import (
	"github.com/natholdallas/natools4go/orms"
)

// LoginRecord stores one successful user sign-in (password or OAuth).
type LoginRecord struct {
	orms.Model[uint]
	UserID    uint   `gorm:"column:user_id;not null;index;comment:User ID" json:"user_id"`                               // User ID
	IP        string `gorm:"column:ip;size:64;not null;default:'';comment:Client IP" json:"ip"`                          // Client IP
	Country   string `gorm:"column:country;size:2;not null;default:'';comment:ISO country code" json:"country"`          // ISO country code
	UserAgent string `gorm:"column:user_agent;size:512;not null;default:'';comment:Client user agent" json:"user_agent"` // Client user agent
} //	@name	LoginRecord

// AuditLog is an append-only record of an administrator action.
type AuditLog struct {
	orms.Model[uint]
	ActorID       uint   `gorm:"column:actor_id;not null;index;comment:Administrator ID" json:"actor_id"`                                         // Administrator ID
	ActorUsername string `gorm:"column:actor_username;size:50;not null;default:'';comment:Administrator username snapshot" json:"actor_username"` // Administrator username snapshot
	Action        string `gorm:"column:action;size:64;not null;index;comment:Action name" json:"action"`                                          // Action name
	TargetType    string `gorm:"column:target_type;size:32;not null;default:'';comment:Target type" json:"target_type"`                           // Target type
	TargetID      string `gorm:"column:target_id;size:64;not null;default:'';comment:Target ID" json:"target_id"`                                 // Target ID
	Detail        string `gorm:"column:detail;type:text;comment:Detail JSON" json:"detail"`                                                       // Detail JSON
	IP            string `gorm:"column:ip;size:64;not null;default:'';comment:Client IP" json:"ip"`                                               // Client IP
	Country       string `gorm:"column:country;size:2;not null;default:'';comment:ISO country code" json:"country"`                               // ISO country code
	RequestID     string `gorm:"column:request_id;size:64;not null;default:'';comment:Request ID" json:"request_id"`                              // Request ID
} //	@name	AuditLog
