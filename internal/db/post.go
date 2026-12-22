package db

import (
	"github.com/natholdallas/natools4go/orms"
)

// Post is a moment published by a user.
type Post struct {
	orms.Model[uint]
	UserID     uint   `gorm:"column:user_id;not null;index;comment:Author user ID" json:"user_id"`                                              // Author user ID
	Content    string `gorm:"column:content;type:text;comment:Post content" json:"content"`                                                     // Post content
	Visibility string `gorm:"column:visibility;size:16;not null;default:friends;comment:Visibility friends/selected/private" json:"visibility"` // Visibility friends/selected/private
} //	@name	Post

// PostAudience lists the selected users allowed to read a selected-visibility post.
type PostAudience struct {
	orms.Model[uint]
	PostID uint `gorm:"column:post_id;not null;uniqueIndex:uidx_post_audience_pair,priority:1;index;comment:Post ID" json:"post_id"`          // Post ID
	UserID uint `gorm:"column:user_id;not null;uniqueIndex:uidx_post_audience_pair,priority:2;index;comment:Audience user ID" json:"user_id"` // Audience user ID
} //	@name	PostAudience

// PostLike is one user's like on a post.
type PostLike struct {
	orms.Model[uint]
	PostID uint `gorm:"column:post_id;not null;uniqueIndex:uidx_post_like_pair,priority:1;index;comment:Post ID" json:"post_id"` // Post ID
	UserID uint `gorm:"column:user_id;not null;uniqueIndex:uidx_post_like_pair,priority:2;index;comment:User ID" json:"user_id"` // User ID
} //	@name	PostLike

// PostComment is a comment on a post.
type PostComment struct {
	orms.Model[uint]
	PostID  uint   `gorm:"column:post_id;not null;index;comment:Post ID" json:"post_id"`             // Post ID
	UserID  uint   `gorm:"column:user_id;not null;index;comment:Author user ID" json:"user_id"`      // Author user ID
	Content string `gorm:"column:content;size:1000;not null;comment:Comment content" json:"content"` // Comment content
} //	@name	PostComment
