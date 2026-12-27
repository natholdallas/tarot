package adm

import (
	"errors"
	"io/fs"
	"os"
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/log"
	"github.com/natholdallas/natools4go/fext"
	"github.com/natholdallas/natools4go/orms"
	"github.com/natholdallas/natools4go/strs"
	"gorm.io/gorm"

	"tarot/internal/audit"
	"tarot/internal/db"
	"tarot/internal/srv/internal"
)

type MediaQueries struct {
	orms.Sorter
	orms.Pagination
}

type MediaPage struct {
	Total   int64      `json:"total"`
	Page    int64      `json:"page"`
	Content []db.Media `json:"content"`
} //	@name	AdmMediaPage

// ListMedia godoc
//
//	@Summary		List all media files
//	@Description	List uploaded media with pagination and sorting.
//	@Tags			admMedia
//	@ID				admListMedia
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			column	query		string	false	"Sort column, a model field name"
//	@Param			desc	query		bool	false	"Sort descending"
//	@Param			page	query		int		false	"Page number, starting at 1"
//	@Param			size	query		int		false	"Page size, 1-100 (default 20)"
//	@Success		200		{object}	MediaPage
//	@Failure		400		{object}	Fail
//	@Failure		401		{object}	Fail
//	@Failure		500		{object}	Fail
//	@Router			/adm/api/v1/media [get]
func ListMedia(c fiber.Ctx) error {
	q, err := fext.QueryParser[MediaQueries](c)
	if err != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: err.Error()}
	}
	page, dbq := orms.QE[db.Media](db.Tx).
		Scopes(q.Sorter.Scope).
		Paginate(q.Pagination)
	if dbq.Error != nil {
		return &fext.Fail{Code: internal.OperationFailed, System: dbq.Error}
	}
	return c.JSON(page)
}

// UploadMedia godoc
//
//	@Summary		Upload a media file
//	@Description	Upload one media file. The stored row is returned with its public URL.
//	@Tags			admMedia
//	@ID				admUploadMedia
//	@Accept			multipart/form-data
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			file	formData	file	true	"File to upload"
//	@Param			kind	formData	string	false	"Media kind: image/video/file (default file)"
//	@Success		200		{object}	db.Media
//	@Failure		400		{object}	Fail
//	@Failure		401		{object}	Fail
//	@Failure		429		{object}	Fail
//	@Failure		500		{object}	Fail
//	@Router			/adm/api/v1/media [post]
func UploadMedia(c fiber.Ctx) error {
	file, err := internal.ParseUploadFile(c)
	if err != nil {
		return err
	}
	actorID, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	kind := internal.Kind(strings.ToLower(c.FormValue("kind")))
	if kind == "" {
		kind = internal.KindOf(file.Filename)
	}
	v, err := internal.SaveFile(c, file, kind, 0)
	if err != nil {
		return err
	}
	if err := audit.Record(c, db.Tx, actorID, audit.ActionMediaUpload, "media",
		strs.FormatUint(v.ID), map[string]any{"url": v.URL, "kind": v.Kind}); err != nil {
		if remErr := db.RemoveByID(db.Tx, v.ID); remErr != nil {
			log.Warn("remove media after audit failure: ", remErr)
		}
		return &fext.Fail{Code: internal.CreateFailed, System: err}
	}
	return c.JSON(v)
}

// RemoveMedia godoc
//
//	@Summary		Remove a media file
//	@Description	Delete a media file. Fails with 409 while the file is still referenced.
//	@Tags			admMedia
//	@ID				admDeleteMedia
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			id	path	int	true	"Media ID"
//	@Success		200
//	@Failure		400	{object}	Fail
//	@Failure		401	{object}	Fail
//	@Failure		404	{object}	Fail
//	@Failure		409	{object}	Fail
//	@Failure		500	{object}	Fail
//	@Router			/adm/api/v1/media/{id} [delete]
func RemoveMedia(c fiber.Ctx) error {
	id, err := internal.ParseID(c)
	if err != nil {
		return err
	}
	v, err := orms.First[db.Media](db.Tx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return &fext.Fail{Code: internal.RecordNotFound, Status: fiber.StatusNotFound}
		}
		return &fext.Fail{Code: internal.RemoveFailed, System: err}
	}
	if internal.AvatarInUse(v.URL) || internal.StickerInUse(v.URL) {
		return &fext.Fail{Status: fiber.StatusConflict, Code: internal.MediaInUse}
	}
	actorID, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	if err := orms.Transaction(db.Tx, func(tx *gorm.DB) error {
		// Delete the row without the AfterDelete hook so the file itself is
		// removed only after the transaction commits.
		if err := tx.Where("id = ?", v.ID).Delete(&db.Media{}).Error; err != nil {
			return &fext.Fail{Code: internal.RemoveFailed, System: err}
		}
		if err := audit.Record(c, tx, actorID, audit.ActionMediaDelete, "media",
			strs.FormatUint(v.ID), map[string]any{"url": v.URL}); err != nil {
			return &fext.Fail{Code: internal.RemoveFailed, System: err}
		}
		return nil
	}); err != nil {
		return err
	}
	if err := os.Remove(v.LocalPath()); err != nil && !errors.Is(err, fs.ErrNotExist) {
		log.Warn("remove media file: ", err)
	}
	return nil
}
