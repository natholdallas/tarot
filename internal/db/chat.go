package db

import (
	"time"

	"github.com/natholdallas/natools4go/orms"
)

// Conversation is a private chat or a group chat.
type Conversation struct {
	orms.Model[uint]
	Type          string     `gorm:"column:type;size:16;not null;comment:Conversation type private/group" json:"type"`                  // Conversation type private/group
	PrivateKey    *string    `gorm:"column:private_key;size:64;uniqueIndex;comment:Private key lower:upper user ID" json:"private_key"` // Private key lower:upper user ID
	Name          string     `gorm:"column:name;size:100;not null;default:'';comment:Group name" json:"name"`                           // Group name
	Avatar        string     `gorm:"column:avatar;size:512;not null;default:'';comment:Group avatar URL" json:"avatar"`                 // Group avatar URL
	Announcement  string     `gorm:"column:announcement;size:1000;not null;default:'';comment:Group announcement" json:"announcement"`  // Group announcement
	MuteAll       bool       `gorm:"column:mute_all;not null;default:false;comment:Mute all plain members" json:"mute_all"`             // Mute all plain members
	RecallAdmin   bool       `gorm:"column:recall_admin;not null;default:false;comment:Admins may recall messages" json:"recall_admin"` // Admins may recall messages
	EditAdmin     bool       `gorm:"column:edit_admin;not null;default:false;comment:Admins may edit own messages" json:"edit_admin"`   // Admins may edit own messages
	OwnerID       uint       `gorm:"column:owner_id;not null;default:0;comment:Group owner user ID" json:"owner_id"`                    // Group owner user ID
	InviteCode    *string    `gorm:"column:invite_code;size:16;uniqueIndex;comment:Group invite code" json:"invite_code"`               // Group invite code
	LastMessageAt *time.Time `gorm:"column:last_message_at;index;comment:Last message time" json:"last_message_at"`                     // Last message time
} //	@name	Conversation

// ConversationMember links a user to a conversation. CreatedAt is the join time.
type ConversationMember struct {
	orms.Model[uint]
	ConversationID    uint   `gorm:"column:conversation_id;not null;uniqueIndex:uidx_conversation_member_pair,priority:1;comment:Conversation ID" json:"conversation_id"` // Conversation ID
	UserID            uint   `gorm:"column:user_id;not null;index;uniqueIndex:uidx_conversation_member_pair,priority:2;comment:Member user ID" json:"user_id"`            // Member user ID
	Role              string `gorm:"column:role;size:16;not null;default:member;comment:Member role owner/admin/member" json:"role"`                                      // Member role owner/admin/member
	Tag               string `gorm:"column:tag;size:60;not null;default:'';comment:Member tag" json:"tag"`                                                                // Member tag
	LastReadMessageID uint   `gorm:"column:last_read_message_id;not null;default:0;comment:Last read message ID" json:"last_read_message_id"`                             // Last read message ID
	Pinned            bool   `gorm:"column:pinned;not null;default:false;comment:Conversation pinned to top" json:"pinned"`                                               // Conversation pinned to top
	Muted             bool   `gorm:"column:muted;not null;default:false;comment:Conversation muted" json:"muted"`                                                         // Conversation muted
} //	@name	ConversationMember

// Message is one chat message. CreatedAt is the ordering key; editable
// messages record their last edit time in EditedAt.
type Message struct {
	orms.Model[uint]
	ConversationID uint       `gorm:"column:conversation_id;not null;index;comment:Conversation ID" json:"conversation_id"`                                             // Conversation ID
	SenderID       uint       `gorm:"column:sender_id;not null;uniqueIndex:uidx_message_sender_client,priority:1;comment:Sender user ID" json:"sender_id"`              // Sender user ID
	Kind           string     `gorm:"column:kind;size:16;not null;comment:Message kind text/image/video/album/voice/file/sticker" json:"kind"`                          // Message kind text/image/video/album/voice/file/sticker
	Text           string     `gorm:"column:text;type:text;comment:Message text" json:"text"`                                                                           // Message text
	ClientID       string     `gorm:"column:client_id;size:64;not null;uniqueIndex:uidx_message_sender_client,priority:2;comment:Client generated ID" json:"client_id"` // Client generated ID
	RecalledAt     *time.Time `gorm:"column:recalled_at;comment:Recall time" json:"recalled_at"`                                                                        // Recall time
	EditedAt       *time.Time `gorm:"column:edited_at;comment:Last edit time" json:"edited_at"`                                                                         // Last edit time
	ReplyToID      *uint      `gorm:"column:reply_to_id;index;comment:Replied message ID" json:"reply_to_id"`                                                           // Replied message ID
	StickerID      *uint      `gorm:"column:sticker_id;index;comment:Sticker ID" json:"sticker_id"`                                                                     // Sticker ID
} //	@name	Message

// MessageEntity is a rich-text entity referencing a UTF-16 range of Message.Text.
type MessageEntity struct {
	orms.IDModel[uint]
	MessageID uint   `gorm:"column:message_id;not null;index;comment:Message ID" json:"message_id"`              // Message ID
	Type      string `gorm:"column:type;size:20;not null;comment:Entity type" json:"type"`                       // Entity type bold/italic/underline/strikethrough/spoiler/code/pre/quote/link
	Offset    int    `gorm:"column:offset;not null;default:0;comment:Start UTF-16 offset" json:"offset"`         // Start UTF-16 offset
	Length    int    `gorm:"column:length;not null;default:0;comment:Length in UTF-16 code units" json:"length"` // Length in UTF-16 code units
	URL       string `gorm:"column:url;size:2048;not null;default:'';comment:Link URL" json:"url"`               // Link URL (link entities only)
} //	@name	MessageEntity

// MessageDeletion hides a message from one viewer's history without affecting
// other members.
type MessageDeletion struct {
	orms.IDModel[uint]
	MessageID      uint `gorm:"column:message_id;not null;uniqueIndex:uidx_message_deletion_pair,priority:1;index;comment:Message ID" json:"message_id"` // Message ID
	ConversationID uint `gorm:"column:conversation_id;not null;index;comment:Conversation ID" json:"conversation_id"`                                    // Conversation ID
	UserID         uint `gorm:"column:user_id;not null;uniqueIndex:uidx_message_deletion_pair,priority:2;index;comment:Viewer user ID" json:"user_id"`   // Viewer user ID
} //	@name	MessageDeletion

// Attachment is a private uploaded file bound to a message or post once sent.
type Attachment struct {
	orms.Model[uint]
	OwnerID    uint   `gorm:"column:owner_id;not null;index;comment:Owner user ID" json:"owner_id"`                            // Owner user ID
	Kind       string `gorm:"column:kind;size:16;not null;comment:Attachment kind image/video/voice/file" json:"kind"`         // Attachment kind image/video/voice/file
	Path       string `gorm:"column:path;size:255;not null;unique;comment:Relative private path" json:"path"`                  // Relative private path
	MIME       string `gorm:"column:mime;size:64;not null;comment:MIME type" json:"mime"`                                      // MIME type
	Size       int64  `gorm:"column:size;not null;default:0;comment:Byte size" json:"size"`                                    // Byte size
	DurationMs int64  `gorm:"column:duration_ms;not null;default:0;comment:Audio duration in milliseconds" json:"duration_ms"` // Audio duration in milliseconds
	Width      int    `gorm:"column:width;not null;default:0;comment:Image width in pixels" json:"width"`                      // Image width in pixels
	Height     int    `gorm:"column:height;not null;default:0;comment:Image height in pixels" json:"height"`                   // Image height in pixels
	Name       string `gorm:"column:name;size:255;not null;default:'';comment:Original file name" json:"name"`                 // Original file name
	MessageID  *uint  `gorm:"column:message_id;index;comment:Message ID" json:"message_id"`                                    // Message ID
	PostID     *uint  `gorm:"column:post_id;index;comment:Post ID" json:"post_id"`                                             // Post ID
	Position   int    `gorm:"column:position;not null;default:0;comment:Position in message or post" json:"position"`          // Position in message or post
} //	@name	Attachment
