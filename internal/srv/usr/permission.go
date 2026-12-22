package usr

import (
	"github.com/gofiber/fiber/v3"
	"github.com/natholdallas/natools4go/fext"
	"github.com/natholdallas/natools4go/orms"
	"gorm.io/gorm"

	"tarot/internal/db"
	"tarot/internal/srv/internal"
)

// canViewPost is the shared post visibility check used by the feed, likes,
// comments, and private attachment download.
func canViewPost(viewer uint, post *db.Post) bool {
	return canViewPostTx(db.Tx, viewer, post)
}

// canViewPostTx checks visibility against an explicit transaction.
func canViewPostTx(tx *gorm.DB, viewer uint, post *db.Post) bool {
	if post == nil {
		return false
	}
	if post.UserID == viewer {
		return true
	}
	switch post.Visibility {
	case "private":
		return false
	case "friends":
		return areFriends(tx, viewer, post.UserID)
	case "selected":
		if !areFriends(tx, viewer, post.UserID) {
			return false
		}
		return orms.Exists[db.PostAudience](tx.Where("post_id = ? AND user_id = ?", post.ID, viewer))
	default:
		return false
	}
}

// ensurePostViewable loads a post and reports 404 when it does not exist or the
// viewer may not see it, so existence is never leaked.
func ensurePostViewable(viewer, postID uint) (db.Post, error) {
	post, err := orms.First[db.Post](db.Tx, postID)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return post, &fext.Fail{Code: internal.RecordNotFound, Status: fiber.StatusNotFound}
		}
		return post, &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	if !canViewPost(viewer, &post) {
		return post, &fext.Fail{Code: internal.RecordNotFound, Status: fiber.StatusNotFound}
	}
	return post, nil
}
