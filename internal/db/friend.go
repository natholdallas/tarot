package db

import (
	"github.com/natholdallas/natools4go/orms"
)

// Friendship is one direction of an accepted friend pair. Accepting a request
// writes both directions in the same transaction; a plain follow would only
// insert one row.
type Friendship struct {
	orms.Model[uint]
	UserID   uint `gorm:"column:user_id;not null;uniqueIndex:uidx_friendship_pair,priority:1;index;comment:Owner user ID" json:"user_id"`      // Owner user ID
	FriendID uint `gorm:"column:friend_id;not null;uniqueIndex:uidx_friendship_pair,priority:2;index;comment:Friend user ID" json:"friend_id"` // Friend user ID
} //	@name	Friendship

// FriendRequest is a pending, accepted or rejected friend invitation.
type FriendRequest struct {
	orms.Model[uint]
	FromID  uint   `gorm:"column:from_id;not null;index:idx_friend_request_pair,priority:1;comment:Sender user ID" json:"from_id"`                                                                                                     // Sender user ID
	ToID    uint   `gorm:"column:to_id;not null;index:idx_friend_request_pair,priority:2;index:idx_friend_request_to_status,priority:1;comment:Recipient user ID" json:"to_id"`                                                        // Recipient user ID
	Message string `gorm:"column:message;size:255;not null;default:'';comment:Verification message" json:"message"`                                                                                                                    // Verification message
	Status  string `gorm:"column:status;size:16;not null;default:pending;index;index:idx_friend_request_pair,priority:3;index:idx_friend_request_to_status,priority:2;comment:Request status pending/accepted/rejected" json:"status"` // Request status pending/accepted/rejected
} //	@name	FriendRequest
