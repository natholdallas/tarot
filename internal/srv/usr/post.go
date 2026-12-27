package usr

import (
	"errors"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/log"
	"github.com/natholdallas/natools4go/fext"
	"github.com/natholdallas/natools4go/orms"
	"gorm.io/gorm"

	"tarot/internal/db"
	"tarot/internal/srv/internal"
)

const (
	maxPostUnits     = 5000
	maxPostAttach    = 9
	maxCommentUnits  = 1000
	defaultFeedLimit = 20
	maxFeedLimit     = 50
)

type PostIn struct {
	Content       string `json:"content"`
	Visibility    string `json:"visibility" validate:"required"`
	AudienceIDs   []uint `json:"audienceIds"`
	AttachmentIDs []uint `json:"attachmentIds"`
} //	@name	UsrPostIn

type PostAudienceIn struct {
	Visibility  string `json:"visibility" validate:"required"`
	AudienceIDs []uint `json:"audienceIds"`
} //	@name	UsrPostAudienceIn

type PostDTO struct {
	ID           uint            `json:"id"`
	Author       PublicUser      `json:"author"`
	Content      string          `json:"content"`
	Visibility   string          `json:"visibility"`
	AudienceIDs  []uint          `json:"audienceIds"`
	Attachments  []AttachmentDTO `json:"attachments"`
	LikedByMe    bool            `json:"likedByMe"`
	LikeCount    int64           `json:"likeCount"`
	CommentCount int64           `json:"commentCount"`
	CreatedAt    time.Time       `json:"createdAt"`
} //	@name	UsrPost

type PostsFeed struct {
	Content []PostDTO `json:"content"`
	HasMore bool      `json:"hasMore"`
} //	@name	UsrPostsFeed

type PostCommentDTO struct {
	ID        uint       `json:"id"`
	User      PublicUser `json:"user"`
	Content   string     `json:"content"`
	CreatedAt time.Time  `json:"createdAt"`
} //	@name	UsrPostComment

type PostCommentsPage struct {
	Total   int64            `json:"total"`
	Page    int64            `json:"page"`
	Content []PostCommentDTO `json:"content"`
} //	@name	UsrPostCommentsPage

type PostCommentIn struct {
	Content string `json:"content" validate:"required"`
} //	@name	UsrPostCommentIn

type FeedQueries struct {
	Before uint `query:"before"`
	Limit  int  `query:"limit"`
} //	@name	UsrPostsFeedQueries

type CommentQueries struct {
	orms.Pagination
} //	@name	UsrPostCommentsQueries

// validateAudience validates visibility and selected audience IDs, returning
// the deduplicated audience (empty for non-selected visibility).
func validateAudience(tx *gorm.DB, viewer uint, visibility string, audienceIDs []uint) ([]uint, error) {
	switch visibility {
	case "friends", "private":
		return nil, nil
	case "selected":
	default:
		return nil, &fext.Fail{Code: internal.InvalidData, Message: "visibility must be friends, selected or private"}
	}
	if len(audienceIDs) == 0 {
		return nil, &fext.Fail{Code: internal.InvalidData, Message: "selected visibility requires audienceIds"}
	}
	ids, ok := dedupeUintIDs(audienceIDs)
	if !ok {
		return nil, &fext.Fail{Code: internal.InvalidData, Message: "invalid audienceIds"}
	}
	for _, id := range ids {
		if !areFriends(tx, viewer, id) {
			return nil, &fext.Fail{Code: internal.InvalidData, Message: "audience must be current friends"}
		}
	}
	return ids, nil
}

// validatePostAttachments validates 0-9 image/video attachments with at most
// one video, in the given order.
func validatePostAttachments(tx *gorm.DB, viewer uint, ids []uint) ([]db.Attachment, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	if len(ids) > maxPostAttach {
		return nil, &fext.Fail{Code: internal.InvalidData, Message: "too many attachments"}
	}
	clean, ok := dedupeUintIDs(ids)
	if !ok {
		return nil, &fext.Fail{Code: internal.InvalidData, Message: "invalid attachment ids"}
	}
	atts, err := loadOwnedAttachments(tx, viewer, clean)
	if err != nil {
		return nil, err
	}
	videos := 0
	for i := range atts {
		switch atts[i].Kind {
		case "image":
		case "video":
			videos++
		default:
			return nil, &fext.Fail{Code: internal.InvalidData, Message: "posts only accept image or video attachments"}
		}
	}
	if videos > 1 {
		return nil, &fext.Fail{Code: internal.InvalidData, Message: "at most one video per post"}
	}
	return atts, nil
}

// buildPostDTOs batch-loads authors, attachments, like and comment counts.
func buildPostDTOs(tx *gorm.DB, viewer uint, posts []db.Post) ([]PostDTO, error) {
	out := make([]PostDTO, 0, len(posts))
	if len(posts) == 0 {
		return out, nil
	}
	ids := make([]uint, 0, len(posts))
	authorIDs := make([]uint, 0, len(posts))
	for i := range posts {
		ids = append(ids, posts[i].ID)
		authorIDs = append(authorIDs, posts[i].UserID)
	}
	users, err := loadUsersTx(tx, authorIDs)
	if err != nil {
		return nil, &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	var atts []db.Attachment
	if err := tx.Where("post_id IN ?", ids).Order("position ASC").Find(&atts).Error; err != nil {
		return nil, &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	attByPost := map[uint][]db.Attachment{}
	for i := range atts {
		if atts[i].PostID == nil {
			continue
		}
		attByPost[*atts[i].PostID] = append(attByPost[*atts[i].PostID], atts[i])
	}
	type countRow struct {
		PostID uint  `gorm:"column:post_id"`
		Count  int64 `gorm:"column:count"`
	}
	var likeRows []countRow
	if err := tx.Model(&db.PostLike{}).
		Select("post_id, COUNT(*) AS count").
		Where("post_id IN ?", ids).
		Group("post_id").
		Scan(&likeRows).Error; err != nil {
		return nil, &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	likeCount := make(map[uint]int64, len(likeRows))
	for i := range likeRows {
		likeCount[likeRows[i].PostID] = likeRows[i].Count
	}
	var likedIDs []uint
	if err := tx.Model(&db.PostLike{}).
		Where("user_id = ? AND post_id IN ?", viewer, ids).
		Pluck("post_id", &likedIDs).Error; err != nil {
		return nil, &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	likedSet := make(map[uint]struct{}, len(likedIDs))
	for _, id := range likedIDs {
		likedSet[id] = struct{}{}
	}
	var commentRows []countRow
	if err := tx.Model(&db.PostComment{}).
		Select("post_id, COUNT(*) AS count").
		Where("post_id IN ?", ids).
		Group("post_id").
		Scan(&commentRows).Error; err != nil {
		return nil, &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	commentCount := make(map[uint]int64, len(commentRows))
	for i := range commentRows {
		commentCount[commentRows[i].PostID] = commentRows[i].Count
	}
	// The selected audience is only visible to the post owner.
	ownIDs := make([]uint, 0, len(posts))
	for i := range posts {
		if posts[i].UserID == viewer {
			ownIDs = append(ownIDs, posts[i].ID)
		}
	}
	audienceByPost := map[uint][]uint{}
	if len(ownIDs) > 0 {
		var audienceRows []db.PostAudience
		if err := tx.Where("post_id IN ?", ownIDs).Order("id ASC").Find(&audienceRows).Error; err != nil {
			return nil, &fext.Fail{Code: internal.OperationFailed, System: err}
		}
		for i := range audienceRows {
			audienceByPost[audienceRows[i].PostID] = append(audienceByPost[audienceRows[i].PostID], audienceRows[i].UserID)
		}
	}
	for i := range posts {
		_, liked := likedSet[posts[i].ID]
		audience := []uint{}
		if posts[i].UserID == viewer {
			if ids, ok := audienceByPost[posts[i].ID]; ok {
				audience = ids
			}
		}
		dto := PostDTO{
			ID:           posts[i].ID,
			Author:       publicUser(users[posts[i].UserID]),
			Content:      posts[i].Content,
			Visibility:   posts[i].Visibility,
			AudienceIDs:  audience,
			Attachments:  attachmentDTOs(attByPost[posts[i].ID], viewer),
			LikedByMe:    liked,
			LikeCount:    likeCount[posts[i].ID],
			CommentCount: commentCount[posts[i].ID],
			CreatedAt:    posts[i].CreatedAt,
		}
		out = append(out, dto)
	}
	return out, nil
}

// CreatePost godoc
//
//	@Summary		Publish a post
//	@Description	Publish a moment with friends, selected-friends or private visibility, up to 9 image/video attachments (at most one video).
//	@Tags			usrPost
//	@ID				usrCreatePost
//	@Accept			json
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			body	body		PostIn	true	"Post"
//	@Success		200		{object}	PostDTO
//	@Failure		400		{object}	Fail
//	@Failure		401		{object}	Fail
//	@Failure		403		{object}	Fail
//	@Failure		500		{object}	Fail
//	@Router			/usr/api/v1/post [post]
func CreatePost(c fiber.Ctx) error {
	viewer, claimErr := internal.ClaimsID(&jwt, c)
	if claimErr != nil {
		return claimErr
	}
	d, bodyErr := fext.BodyVarser[PostIn](c)
	if bodyErr != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: bodyErr.Error()}
	}
	if utf16Units(d.Content) > maxPostUnits {
		return &fext.Fail{Code: internal.InvalidData, Message: "content too long"}
	}
	if strings.TrimSpace(d.Content) == "" && len(d.AttachmentIDs) == 0 {
		return &fext.Fail{Code: internal.InvalidData, Message: "post content or attachments required"}
	}
	var post db.Post
	if err := orms.Transaction(db.Tx, func(tx *gorm.DB) error {
		audience, aerr := validateAudience(tx, viewer, d.Visibility, d.AudienceIDs)
		if aerr != nil {
			return aerr
		}
		atts, aerr := validatePostAttachments(tx, viewer, d.AttachmentIDs)
		if aerr != nil {
			return aerr
		}
		post = db.Post{UserID: viewer, Content: d.Content, Visibility: d.Visibility}
		if err := orms.Create(tx, &post); err != nil {
			return &fext.Fail{Code: internal.CreateFailed, System: err}
		}
		if len(audience) > 0 {
			rows := make([]db.PostAudience, 0, len(audience))
			for _, uid := range audience {
				rows = append(rows, db.PostAudience{PostID: post.ID, UserID: uid})
			}
			if err := tx.CreateInBatches(&rows, 100).Error; err != nil {
				return &fext.Fail{Code: internal.CreateFailed, System: err}
			}
		}
		for i := range atts {
			res := tx.Model(&db.Attachment{}).
				Where("id = ? AND owner_id = ? AND message_id IS NULL AND post_id IS NULL", atts[i].ID, viewer).
				Updates(map[string]any{"post_id": post.ID, "position": i})
			if res.Error != nil {
				return &fext.Fail{Code: internal.UpdateFailed, System: res.Error}
			}
			if res.RowsAffected != 1 {
				return &fext.Fail{Code: internal.AttachmentInvalid, Status: fiber.StatusConflict, Message: "attachment was already used"}
			}
		}
		return nil
	}); err != nil {
		return err
	}
	dtos, err := buildPostDTOs(db.Tx, viewer, []db.Post{post})
	if err != nil {
		return err
	}
	return c.JSON(dtos[0])
}

// UpdatePostAudience godoc
//
//	@Summary		Change post visibility
//	@Description	Author only. Replace the visibility and selected audience without touching content or attachments. Permission is re-checked on every attachment request.
//	@Tags			usrPost
//	@ID				usrUpdatePostAudience
//	@Accept			json
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			id		path	int				true	"Post ID"
//	@Param			body	body	PostAudienceIn	true	"Visibility"
//	@Success		200
//	@Failure		400	{object}	Fail
//	@Failure		401	{object}	Fail
//	@Failure		403	{object}	Fail
//	@Failure		404	{object}	Fail
//	@Failure		500	{object}	Fail
//	@Router			/usr/api/v1/post/{id}/audience [put]
func UpdatePostAudience(c fiber.Ctx) error {
	viewer, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	id, err := internal.ParseID(c)
	if err != nil {
		return err
	}
	d, err := fext.BodyVarser[PostAudienceIn](c)
	if err != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: err.Error()}
	}
	if err := orms.Transaction(db.Tx, func(tx *gorm.DB) error {
		post, ferr := orms.First[db.Post](tx, id)
		if ferr != nil {
			if errors.Is(ferr, gorm.ErrRecordNotFound) {
				return &fext.Fail{Code: internal.RecordNotFound, Status: fiber.StatusNotFound}
			}
			return &fext.Fail{Code: internal.OperationFailed, System: ferr}
		}
		if post.UserID != viewer {
			return &fext.Fail{Status: fiber.StatusForbidden, Message: "only the author can change visibility"}
		}
		audience, aerr := validateAudience(tx, viewer, d.Visibility, d.AudienceIDs)
		if aerr != nil {
			return aerr
		}
		if err := orms.UpdatesByID[db.Post](tx, id, map[string]any{"visibility": d.Visibility}); err != nil {
			return &fext.Fail{Code: internal.UpdateFailed, System: err}
		}
		if err := tx.Where("post_id = ?", id).Delete(&db.PostAudience{}).Error; err != nil {
			return &fext.Fail{Code: internal.UpdateFailed, System: err}
		}
		if len(audience) > 0 {
			rows := make([]db.PostAudience, 0, len(audience))
			for _, uid := range audience {
				rows = append(rows, db.PostAudience{PostID: id, UserID: uid})
			}
			if err := tx.CreateInBatches(&rows, 100).Error; err != nil {
				return &fext.Fail{Code: internal.UpdateFailed, System: err}
			}
		}
		return nil
	}); err != nil {
		return err
	}
	return nil
}

// RemovePost godoc
//
//	@Summary		Delete a post
//	@Description	Author only. Deletes the post, audience, likes, comments and attachment files.
//	@Tags			usrPost
//	@ID				usrDeletePost
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			id	path	int	true	"Post ID"
//	@Success		200
//	@Failure		400	{object}	Fail
//	@Failure		401	{object}	Fail
//	@Failure		403	{object}	Fail
//	@Failure		404	{object}	Fail
//	@Failure		500	{object}	Fail
//	@Router			/usr/api/v1/post/{id} [delete]
func RemovePost(c fiber.Ctx) error {
	viewer, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	id, err := internal.ParseID(c)
	if err != nil {
		return err
	}
	var attachments []db.Attachment
	if err := orms.Transaction(db.Tx, func(tx *gorm.DB) error {
		post, ferr := orms.First[db.Post](tx, id)
		if ferr != nil {
			if errors.Is(ferr, gorm.ErrRecordNotFound) {
				return &fext.Fail{Code: internal.RecordNotFound, Status: fiber.StatusNotFound}
			}
			return &fext.Fail{Code: internal.OperationFailed, System: ferr}
		}
		if post.UserID != viewer {
			return &fext.Fail{Status: fiber.StatusForbidden, Message: "only the author can delete a post"}
		}
		rows, aerr := orms.Find[db.Attachment](tx, "post_id = ?", id)
		if aerr != nil {
			return &fext.Fail{Code: internal.RemoveFailed, System: aerr}
		}
		attachments = rows
		if err := tx.Where("post_id = ?", id).Delete(&db.Attachment{}).Error; err != nil {
			return &fext.Fail{Code: internal.RemoveFailed, System: err}
		}
		if err := tx.Where("post_id = ?", id).Delete(&db.PostAudience{}).Error; err != nil {
			return &fext.Fail{Code: internal.RemoveFailed, System: err}
		}
		if err := tx.Where("post_id = ?", id).Delete(&db.PostLike{}).Error; err != nil {
			return &fext.Fail{Code: internal.RemoveFailed, System: err}
		}
		if err := tx.Where("post_id = ?", id).Delete(&db.PostComment{}).Error; err != nil {
			return &fext.Fail{Code: internal.RemoveFailed, System: err}
		}
		if err := tx.Delete(&db.Post{}, id).Error; err != nil {
			return &fext.Fail{Code: internal.RemoveFailed, System: err}
		}
		return nil
	}); err != nil {
		return err
	}
	for i := range attachments {
		if err := attachments[i].RemoveFile(); err != nil {
			log.Warn("remove post attachment file: ", err)
		}
	}
	return nil
}

// ListPosts godoc
//
//	@Summary		List the moments feed
//	@Description	Return visible posts newest first: own posts, friends posts and selected posts where the viewer is a current friend and in the audience.
//	@Tags			usrPost
//	@ID				usrListPosts
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			before	query		int	false	"Return posts with id < before"
//	@Param			limit	query		int	false	"Page size, 1-50 (default 20)"
//	@Success		200		{object}	PostsFeed
//	@Failure		400		{object}	Fail
//	@Failure		401		{object}	Fail
//	@Failure		500		{object}	Fail
//	@Router			/usr/api/v1/post/feed [get]
func ListPosts(c fiber.Ctx) error {
	viewer, claimErr := internal.ClaimsID(&jwt, c)
	if claimErr != nil {
		return claimErr
	}
	q, qErr := fext.QueryParser[FeedQueries](c)
	if qErr != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: qErr.Error()}
	}
	limit := q.Limit
	if limit < 1 {
		limit = defaultFeedLimit
	} else if limit > maxFeedLimit {
		limit = maxFeedLimit
	}
	visibilityCond := "(posts.user_id = ?) OR (posts.visibility = ? AND EXISTS (SELECT 1 FROM friendships f WHERE f.user_id = ? AND f.friend_id = posts.user_id)) OR (posts.visibility = ? AND EXISTS (SELECT 1 FROM friendships f WHERE f.user_id = ? AND f.friend_id = posts.user_id) AND EXISTS (SELECT 1 FROM post_audiences pa WHERE pa.post_id = posts.id AND pa.user_id = ?))"
	args := []any{viewer, "friends", viewer, "selected", viewer, viewer}
	query := db.Tx.Model(&db.Post{}).Where(visibilityCond, args...)
	if q.Before > 0 {
		query = query.Where("posts.id < ?", q.Before)
	}
	var posts []db.Post
	if err := query.Order("posts.id DESC").Limit(limit + 1).Find(&posts).Error; err != nil {
		return &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	hasMore := len(posts) > limit
	if hasMore {
		posts = posts[:limit]
	}
	content, err := buildPostDTOs(db.Tx, viewer, posts)
	if err != nil {
		return err
	}
	return c.JSON(PostsFeed{Content: content, HasMore: hasMore})
}

// ListPostComments godoc
//
//	@Summary		List comments on a post
//	@Description	Return paginated comments for a post the viewer can currently see. Invisible posts answer 404.
//	@Tags			usrPost
//	@ID				usrListPostComments
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			id		path		int	true	"Post ID"
//	@Param			page	query		int	false	"Page number, starting at 1"
//	@Param			size	query		int	false	"Page size, 1-100 (default 20)"
//	@Success		200		{object}	PostCommentsPage
//	@Failure		400		{object}	Fail
//	@Failure		401		{object}	Fail
//	@Failure		404		{object}	Fail
//	@Failure		500		{object}	Fail
//	@Router			/usr/api/v1/post/{id}/comment [get]
func ListPostComments(c fiber.Ctx) error {
	viewer, claimErr := internal.ClaimsID(&jwt, c)
	if claimErr != nil {
		return claimErr
	}
	postID, postErr := internal.ParseID(c)
	if postErr != nil {
		return postErr
	}
	q, qErr := fext.QueryParser[CommentQueries](c)
	if qErr != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: qErr.Error()}
	}
	if _, viewErr := ensurePostViewable(viewer, postID); viewErr != nil {
		return viewErr
	}
	page := clampPage(q.Page)
	size := clampSize(q.Size)
	var total int64
	if err := db.Tx.Model(&db.PostComment{}).Where("post_id = ?", postID).Count(&total).Error; err != nil {
		return &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	var comments []db.PostComment
	if err := db.Tx.Where("post_id = ?", postID).Order("created_at ASC").Order("id ASC").
		Offset((page - 1) * size).Limit(size).Find(&comments).Error; err != nil {
		return &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	userIDs := make([]uint, 0, len(comments))
	for i := range comments {
		userIDs = append(userIDs, comments[i].UserID)
	}
	users, err := loadUsers(userIDs)
	if err != nil {
		return &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	content := make([]PostCommentDTO, 0, len(comments))
	for i := range comments {
		content = append(content, PostCommentDTO{
			ID:        comments[i].ID,
			User:      publicUser(users[comments[i].UserID]),
			Content:   comments[i].Content,
			CreatedAt: comments[i].CreatedAt,
		})
	}
	return c.JSON(PostCommentsPage{Total: total, Page: totalPages(total, size), Content: content})
}

// CreatePostComment godoc
//
//	@Summary		Comment on a post
//	@Description	Add a comment up to 1000 UTF-16 units to a visible post.
//	@Tags			usrPost
//	@ID				usrCreatePostComment
//	@Accept			json
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			id		path		int				true	"Post ID"
//	@Param			body	body		PostCommentIn	true	"Comment"
//	@Success		200		{object}	PostCommentDTO
//	@Failure		400		{object}	Fail
//	@Failure		401		{object}	Fail
//	@Failure		404		{object}	Fail
//	@Failure		500		{object}	Fail
//	@Router			/usr/api/v1/post/{id}/comment [post]
func CreatePostComment(c fiber.Ctx) error {
	viewer, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	postID, err := internal.ParseID(c)
	if err != nil {
		return err
	}
	d, err := fext.BodyVarser[PostCommentIn](c)
	if err != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: err.Error()}
	}
	content := strings.TrimSpace(d.Content)
	if content == "" || utf16Units(content) > maxCommentUnits {
		return &fext.Fail{Code: internal.InvalidData, Message: "comment must be 1-1000 characters"}
	}
	if _, err := ensurePostViewable(viewer, postID); err != nil {
		return err
	}
	comment := db.PostComment{PostID: postID, UserID: viewer, Content: content}
	if err := orms.Create(db.Tx, &comment); err != nil {
		return &fext.Fail{Code: internal.CreateFailed, System: err}
	}
	var user PublicUser
	if u, uerr := orms.First[db.User](db.Tx, viewer); uerr == nil {
		user = publicUser(u)
	}
	return c.JSON(PostCommentDTO{
		ID:        comment.ID,
		User:      user,
		Content:   comment.Content,
		CreatedAt: comment.CreatedAt,
	})
}

// RemovePostComment godoc
//
//	@Summary		Delete a comment
//	@Description	Delete a comment when the viewer wrote it or owns the post.
//	@Tags			usrPost
//	@ID				usrDeletePostComment
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			id			path	int	true	"Post ID"
//	@Param			commentId	path	int	true	"Comment ID"
//	@Success		200
//	@Failure		400	{object}	Fail
//	@Failure		401	{object}	Fail
//	@Failure		403	{object}	Fail
//	@Failure		404	{object}	Fail
//	@Failure		500	{object}	Fail
//	@Router			/usr/api/v1/post/{id}/comment/{commentId} [delete]
func RemovePostComment(c fiber.Ctx) error {
	viewer, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	postID, err := internal.ParseID(c)
	if err != nil {
		return err
	}
	commentID, err := internal.ParseID(c, "commentId")
	if err != nil {
		return err
	}
	post, err := orms.First[db.Post](db.Tx, postID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return &fext.Fail{Code: internal.RecordNotFound, Status: fiber.StatusNotFound}
		}
		return &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	comment, err := orms.First[db.PostComment](db.Tx, "id = ? AND post_id = ?", commentID, postID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return &fext.Fail{Code: internal.RecordNotFound, Status: fiber.StatusNotFound}
		}
		return &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	if comment.UserID != viewer && post.UserID != viewer {
		return &fext.Fail{Status: fiber.StatusForbidden, Message: "only the comment author or post author can delete a comment"}
	}
	if err := db.Tx.Delete(&db.PostComment{}, commentID).Error; err != nil {
		return &fext.Fail{Code: internal.RemoveFailed, System: err}
	}
	return nil
}

// LikePost godoc
//
//	@Summary		Like a post
//	@Description	Set the viewer's like on a visible post. Idempotent.
//	@Tags			usrPost
//	@ID				usrLikePost
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			id	path	int	true	"Post ID"
//	@Success		200
//	@Failure		400	{object}	Fail
//	@Failure		401	{object}	Fail
//	@Failure		404	{object}	Fail
//	@Failure		500	{object}	Fail
//	@Router			/usr/api/v1/post/{id}/like [put]
func LikePost(c fiber.Ctx) error {
	viewer, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	postID, err := internal.ParseID(c)
	if err != nil {
		return err
	}
	if _, err := ensurePostViewable(viewer, postID); err != nil {
		return err
	}
	if !orms.Exists[db.PostLike](db.Tx.Where("post_id = ? AND user_id = ?", postID, viewer)) {
		if err := orms.Create(db.Tx, &db.PostLike{PostID: postID, UserID: viewer}); err != nil &&
			!errors.Is(err, gorm.ErrDuplicatedKey) {
			return &fext.Fail{Code: internal.CreateFailed, System: err}
		}
	}
	return nil
}

// UnlikePost godoc
//
//	@Summary		Unlike a post
//	@Description	Remove the viewer's like from a visible post. Idempotent.
//	@Tags			usrPost
//	@ID				usrUnlikePost
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			id	path	int	true	"Post ID"
//	@Success		200
//	@Failure		400	{object}	Fail
//	@Failure		401	{object}	Fail
//	@Failure		404	{object}	Fail
//	@Failure		500	{object}	Fail
//	@Router			/usr/api/v1/post/{id}/like [delete]
func UnlikePost(c fiber.Ctx) error {
	viewer, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	postID, err := internal.ParseID(c)
	if err != nil {
		return err
	}
	if _, err := ensurePostViewable(viewer, postID); err != nil {
		return err
	}
	if err := db.Tx.Where("post_id = ? AND user_id = ?", postID, viewer).Delete(&db.PostLike{}).Error; err != nil {
		return &fext.Fail{Code: internal.RemoveFailed, System: err}
	}
	return nil
}
