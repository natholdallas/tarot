package usr

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/log"
	"github.com/natholdallas/natools4go/fext"
	"github.com/natholdallas/natools4go/orms"
	"github.com/natholdallas/natools4go/rands"
	"gorm.io/gorm"

	"tarot/internal/conf"
	"tarot/internal/db"
	"tarot/internal/srv/internal"
)

const (
	uploadSessionTTL  = 24 * time.Hour
	maxUploadSessions = 4
	uploadStagingDir  = "uploads"
	uploadStagingPerm = 0o750
)

type AttachmentUploadCreateIn struct {
	Name string `json:"name" validate:"required"`
	Size int64  `json:"size" validate:"gte=0"`
} //	@name	UsrAttachmentUploadCreateIn

type AttachmentUploadSession struct {
	ID        uint   `json:"id"`
	Name      string `json:"name"`
	Size      int64  `json:"size"`
	Offset    int64  `json:"offset"`
	ChunkSize int64  `json:"chunkSize"`
} //	@name	UsrAttachmentUploadSession

type uploadLockEntry struct {
	mu   sync.Mutex
	refs int
}

var (
	uploadLocksMu sync.Mutex
	uploadLocks   = map[uint]*uploadLockEntry{}
)

// lockUpload serializes chunk, complete, cancel and status operations on one
// upload session. The returned function releases the lock and drops the entry
// once no waiter references it.
func lockUpload(id uint) func() {
	uploadLocksMu.Lock()
	entry := uploadLocks[id]
	if entry == nil {
		entry = &uploadLockEntry{}
		uploadLocks[id] = entry
	}
	entry.refs++
	uploadLocksMu.Unlock()
	entry.mu.Lock()
	return func() {
		entry.mu.Unlock()
		uploadLocksMu.Lock()
		entry.refs--
		if entry.refs == 0 {
			delete(uploadLocks, id)
		}
		uploadLocksMu.Unlock()
	}
}

func uploadSessionDTO(s *db.AttachmentUpload) AttachmentUploadSession {
	return AttachmentUploadSession{
		ID:        s.ID,
		Name:      s.Name,
		Size:      s.Size,
		Offset:    s.Received,
		ChunkSize: internal.UploadChunkSize,
	}
}

// loadUploadSession loads a session owned by viewer and expires stale rows.
// Callers must hold the per-session lock.
func loadUploadSession(id, viewer uint) (db.AttachmentUpload, error) {
	s, err := orms.First[db.AttachmentUpload](db.Tx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return s, &fext.Fail{Code: internal.RecordNotFound, Status: fiber.StatusNotFound}
		}
		return s, &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	if s.OwnerID != viewer {
		return s, &fext.Fail{Code: internal.RecordNotFound, Status: fiber.StatusNotFound}
	}
	if time.Since(s.UpdatedAt) > uploadSessionTTL {
		if remErr := s.RemoveFile(); remErr != nil {
			log.Warn("remove expired upload file: ", remErr)
		}
		if _, delErr := orms.DeleteByID[db.AttachmentUpload](db.Tx, s.ID); delErr != nil {
			log.Warn("remove expired upload row: ", delErr)
		}
		return s, &fext.Fail{Code: internal.RecordNotFound, Status: fiber.StatusNotFound}
	}
	return s, nil
}

// CreateUpload godoc
//
//	@Summary		Create a chunked file upload session
//	@Description	Create a resumable staging session for an arbitrary-format chat file attachment up to the configured file size limit. Returns the session id, chunk size and current offset.
//	@Tags			usrAttachment
//	@ID				usrCreateUpload
//	@Accept			json
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			body	body		AttachmentUploadCreateIn	true	"Upload metadata"
//	@Success		200		{object}	AttachmentUploadSession
//	@Failure		400		{object}	Fail
//	@Failure		401		{object}	Fail
//	@Failure		413		{object}	Fail
//	@Failure		429		{object}	Fail
//	@Failure		500		{object}	Fail
//	@Router			/usr/api/v1/attachment/upload [post]
func CreateUpload(c fiber.Ctx) error {
	viewer, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	d, err := fext.BodyVarser[AttachmentUploadCreateIn](c)
	if err != nil {
		return &fext.Fail{Code: internal.InvalidData, Message: err.Error()}
	}
	name := internal.TruncateName(strings.TrimSpace(d.Name))
	if name == "" {
		return &fext.Fail{Code: internal.InvalidData, Message: "name is required"}
	}
	if d.Size < 0 {
		return &fext.Fail{Code: internal.InvalidData, Message: "invalid size"}
	}
	if d.Size > internal.FileAttachmentMaxSize() {
		return &fext.Fail{Code: internal.UploadTooLarge, Status: fiber.StatusRequestEntityTooLarge, Message: "file too large"}
	}
	cutoff := time.Now().Add(-uploadSessionTTL)
	stale, err := orms.Find[db.AttachmentUpload](db.Tx, "owner_id = ? AND updated_at < ?", viewer, cutoff)
	if err != nil {
		return &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	for i := range stale {
		if remErr := stale[i].RemoveFile(); remErr != nil {
			log.Warn("remove stale upload file: ", remErr)
			continue
		}
		if _, delErr := orms.DeleteByID[db.AttachmentUpload](db.Tx, stale[i].ID); delErr != nil {
			log.Warn("remove stale upload row: ", delErr)
		}
	}
	var active int64
	if err := db.Tx.Model(&db.AttachmentUpload{}).Where("owner_id = ?", viewer).Count(&active).Error; err != nil {
		return &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	if active >= maxUploadSessions {
		return &fext.Fail{Code: internal.TooManyRequests, Status: fiber.StatusTooManyRequests, Message: "too many active uploads"}
	}
	if err := os.MkdirAll(conf.App.RPrivate+"/"+uploadStagingDir, uploadStagingPerm); err != nil {
		return &fext.Fail{Status: fiber.StatusInternalServerError, System: err}
	}
	var (
		rel string
		f   *os.File
	)
	for range 5 {
		rel = uploadStagingDir + "/" + rands.Char(20)
		opened, openErr := os.OpenFile(conf.App.RPrivate+"/"+rel, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o640)
		if openErr == nil {
			f = opened
			break
		}
		if !os.IsExist(openErr) {
			return &fext.Fail{Status: fiber.StatusInternalServerError, System: openErr}
		}
	}
	if f == nil {
		return &fext.Fail{Status: fiber.StatusInternalServerError, Message: "unable to allocate upload path"}
	}
	if err := f.Close(); err != nil {
		log.Warn("close new upload file: ", err)
	}
	v := db.AttachmentUpload{
		OwnerID: viewer,
		Name:    name,
		Size:    d.Size,
		Path:    rel,
	}
	if err := db.Tx.Save(&v).Error; err != nil {
		if remErr := os.Remove(conf.App.RPrivate + "/" + rel); remErr != nil {
			log.Warn("remove upload file after DB failure: ", remErr)
		}
		return &fext.Fail{Code: internal.CreateFailed, System: err}
	}
	return c.JSON(uploadSessionDTO(&v))
}

// GetUpload godoc
//
//	@Summary		Get a chunked file upload session
//	@Description	Return the session's current received offset so a retrying client can resume from the server position.
//	@Tags			usrAttachment
//	@ID				usrGetUpload
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			id	path		int	true	"Upload session ID"
//	@Success		200	{object}	AttachmentUploadSession
//	@Failure		400	{object}	Fail
//	@Failure		401	{object}	Fail
//	@Failure		404	{object}	Fail
//	@Failure		500	{object}	Fail
//	@Router			/usr/api/v1/attachment/upload/{id} [get]
func GetUpload(c fiber.Ctx) error {
	viewer, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	id, err := internal.ParseID(c)
	if err != nil {
		return err
	}
	unlock := lockUpload(id)
	defer unlock()
	s, err := loadUploadSession(id, viewer)
	if err != nil {
		return err
	}
	return c.JSON(uploadSessionDTO(&s))
}

// UploadChunk godoc
//
//	@Summary		Upload one chunk of a file attachment
//	@Description	Append one chunk at the expected received offset. Offsets must match the server's current offset; mismatches return 409 so the client re-reads the offset before retrying.
//	@Tags			usrAttachment
//	@ID				usrUploadChunk
//	@Accept			multipart/form-data
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			id		path		int		true	"Upload session ID"
//	@Param			chunk	formData	file	true	"Chunk bytes"
//	@Param			offset	formData	int64	true	"Expected received byte offset"
//	@Success		200		{object}	AttachmentUploadSession
//	@Failure		400		{object}	Fail
//	@Failure		401		{object}	Fail
//	@Failure		404		{object}	Fail
//	@Failure		409		{object}	Fail
//	@Failure		413		{object}	Fail
//	@Failure		500		{object}	Fail
//	@Router			/usr/api/v1/attachment/upload/{id}/chunk [post]
func UploadChunk(c fiber.Ctx) error {
	viewer, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	id, err := internal.ParseID(c)
	if err != nil {
		return err
	}
	file, offset, err := internal.ParseChunkFile(c)
	if err != nil {
		return err
	}
	unlock := lockUpload(id)
	defer unlock()
	s, err := loadUploadSession(id, viewer)
	if err != nil {
		return err
	}
	if offset != s.Received {
		return &fext.Fail{Code: internal.AttachmentInvalid, Status: fiber.StatusConflict, Message: "chunk offset mismatch"}
	}
	if s.Size == 0 || file.Size > s.Size-offset {
		return &fext.Fail{Code: internal.AttachmentInvalid, Status: fiber.StatusBadRequest, Message: "chunk out of range"}
	}
	src, err := file.Open()
	if err != nil {
		return &fext.Fail{Code: internal.UploadFailed, System: err}
	}
	defer src.Close()
	dst, err := os.OpenFile(s.LocalPath(), os.O_WRONLY, 0)
	if err != nil {
		return &fext.Fail{Code: internal.UploadFailed, System: err}
	}
	info, err := dst.Stat()
	if err != nil {
		if closeErr := dst.Close(); closeErr != nil {
			log.Warn("close upload staging file: ", closeErr)
		}
		return &fext.Fail{Code: internal.UploadFailed, System: err}
	}
	if info.Size() < offset {
		if closeErr := dst.Close(); closeErr != nil {
			log.Warn("close upload staging file: ", closeErr)
		}
		return &fext.Fail{Code: internal.UploadFailed, Message: "upload staging corrupted"}
	}
	if info.Size() > offset {
		if err := dst.Truncate(offset); err != nil {
			if closeErr := dst.Close(); closeErr != nil {
				log.Warn("close upload staging file: ", closeErr)
			}
			return &fext.Fail{Code: internal.UploadFailed, System: err}
		}
	}
	if _, err := dst.Seek(offset, io.SeekStart); err != nil {
		if closeErr := dst.Close(); closeErr != nil {
			log.Warn("close upload staging file: ", closeErr)
		}
		return &fext.Fail{Code: internal.UploadFailed, System: err}
	}
	n, copyErr := io.Copy(dst, src)
	if copyErr != nil || n != file.Size {
		if err := dst.Truncate(offset); err != nil {
			log.Warn("rollback upload staging file: ", err)
		}
		if closeErr := dst.Close(); closeErr != nil {
			log.Warn("close upload staging file: ", closeErr)
		}
		return &fext.Fail{Code: internal.UploadFailed, Message: "upload failed", System: copyErr}
	}
	if err := dst.Sync(); err != nil {
		if terr := dst.Truncate(offset); terr != nil {
			log.Warn("rollback upload staging file: ", terr)
		}
		if closeErr := dst.Close(); closeErr != nil {
			log.Warn("close upload staging file: ", closeErr)
		}
		return &fext.Fail{Code: internal.UploadFailed, System: err}
	}
	if err := dst.Close(); err != nil {
		return &fext.Fail{Code: internal.UploadFailed, System: err}
	}
	if err := orms.UpdatesByID[db.AttachmentUpload](db.Tx, id, map[string]any{
		"received":   offset + n,
		"updated_at": time.Now().UTC(),
	}); err != nil {
		return &fext.Fail{Code: internal.UpdateFailed, System: err}
	}
	s.Received = offset + n
	return c.JSON(uploadSessionDTO(&s))
}

// CompleteUpload godoc
//
//	@Summary		Complete a chunked file upload
//	@Description	Move the fully received staging file into private attachment storage and return the file attachment with its owner-signed URL.
//	@Tags			usrAttachment
//	@ID				usrCompleteUpload
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			id	path		int	true	"Upload session ID"
//	@Success		200	{object}	AttachmentUploadOut
//	@Failure		400	{object}	Fail
//	@Failure		401	{object}	Fail
//	@Failure		404	{object}	Fail
//	@Failure		500	{object}	Fail
//	@Router			/usr/api/v1/attachment/upload/{id}/complete [post]
func CompleteUpload(c fiber.Ctx) error {
	viewer, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	id, err := internal.ParseID(c)
	if err != nil {
		return err
	}
	unlock := lockUpload(id)
	defer unlock()
	s, err := loadUploadSession(id, viewer)
	if err != nil {
		return err
	}
	if s.Received != s.Size {
		return &fext.Fail{Code: internal.AttachmentInvalid, Status: fiber.StatusBadRequest, Message: "upload incomplete"}
	}
	stage := s.LocalPath()
	info, statErr := os.Stat(stage)
	if statErr != nil || info.Size() != s.Size {
		if statErr != nil && !errors.Is(statErr, fs.ErrNotExist) {
			log.Warn("stat upload staging file: ", statErr)
		}
		return &fext.Fail{Code: internal.UploadFailed, Message: "upload staging corrupted"}
	}
	rel := time.Now().Format("2006/01") + "/" + rands.Char(20)
	final := conf.App.RPrivate + "/" + rel
	if err := os.MkdirAll(filepath.Dir(final), uploadStagingPerm); err != nil {
		return &fext.Fail{Status: fiber.StatusInternalServerError, System: err}
	}
	if err := os.Rename(stage, final); err != nil {
		return &fext.Fail{Code: internal.UploadFailed, System: err}
	}
	var attachment db.Attachment
	txErr := orms.Transaction(db.Tx, func(tx *gorm.DB) error {
		attachment = db.Attachment{
			OwnerID: viewer,
			Kind:    string(internal.KindFile),
			Path:    rel,
			MIME:    "application/octet-stream",
			Size:    s.Size,
			Name:    s.Name,
		}
		if err := orms.Create(tx, &attachment); err != nil {
			return err
		}
		if _, err := orms.DeleteByID[db.AttachmentUpload](tx, s.ID); err != nil {
			return err
		}
		return nil
	})
	if txErr != nil {
		if remErr := os.Remove(final); remErr != nil {
			log.Warn("remove final upload file after DB failure: ", remErr)
		}
		return &fext.Fail{Code: internal.CreateFailed, System: txErr}
	}
	return c.JSON(AttachmentUploadOut{
		ID:   attachment.ID,
		Kind: attachment.Kind,
		MIME: attachment.MIME,
		Size: attachment.Size,
		URL:  internal.SignedAttachmentURL(attachment.ID, viewer),
	})
}

// CancelUpload godoc
//
//	@Summary		Cancel a chunked file upload
//	@Description	Delete a resumable upload session and its staged bytes. Idempotent: a missing or foreign session still returns an empty 200.
//	@Tags			usrAttachment
//	@ID				usrCancelUpload
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			id	path	int	true	"Upload session ID"
//	@Success		200
//	@Failure		400	{object}	Fail
//	@Failure		401	{object}	Fail
//	@Failure		500	{object}	Fail
//	@Router			/usr/api/v1/attachment/upload/{id} [delete]
func CancelUpload(c fiber.Ctx) error {
	viewer, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	id, err := internal.ParseID(c)
	if err != nil {
		return err
	}
	unlock := lockUpload(id)
	defer unlock()
	s, err := orms.First[db.AttachmentUpload](db.Tx, "id = ? AND owner_id = ?", id, viewer)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		return &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	if remErr := s.RemoveFile(); remErr != nil {
		log.Warn("remove cancelled upload file: ", remErr)
	}
	if _, delErr := orms.DeleteByID[db.AttachmentUpload](db.Tx, s.ID); delErr != nil {
		return &fext.Fail{Code: internal.RemoveFailed, System: delErr}
	}
	return nil
}
