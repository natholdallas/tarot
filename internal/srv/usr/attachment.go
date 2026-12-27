package usr

import (
	"errors"
	"io/fs"
	"mime"
	"os"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/log"
	"github.com/natholdallas/natools4go/fext"
	"github.com/natholdallas/natools4go/orms"
	"github.com/natholdallas/natools4go/strs"
	"gorm.io/gorm"

	"tarot/internal/attach"
	"tarot/internal/conf"
	"tarot/internal/db"
	"tarot/internal/srv/internal"
)

type AttachmentUploadOut struct {
	ID         uint   `json:"id"`
	Kind       string `json:"kind"`
	MIME       string `json:"mime"`
	Size       int64  `json:"size"`
	DurationMs int64  `json:"durationMs"`
	URL        string `json:"url"`
} //	@name	UsrAttachmentUploadOut

type AttachmentURLOut struct {
	URL string `json:"url"`
} //	@name	UsrAttachmentURLOut

// UploadAttachment godoc
//
//	@Summary		Upload a private attachment
//	@Description	Upload an image, video or 16 kHz mono PCM16 WAV voice attachment (voice 0.3-60 s, <= 2.2 MB). The file is stored privately and returned with its owner-signed URL.
//	@Tags			usrAttachment
//	@ID				usrUploadAttachment
//	@Accept			multipart/form-data
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			file	formData	file	true	"File to upload"
//	@Param			kind	formData	string	false	"Attachment kind: image/video/voice/file"
//	@Success		200		{object}	AttachmentUploadOut
//	@Failure		400		{object}	Fail
//	@Failure		401		{object}	Fail
//	@Failure		429		{object}	Fail
//	@Failure		500		{object}	Fail
//	@Router			/usr/api/v1/attachment [post]
func UploadAttachment(c fiber.Ctx) error {
	viewer, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	file, err := internal.ParseUploadFile(c)
	if err != nil {
		return err
	}
	raw := strings.ToLower(strings.TrimSpace(c.FormValue("kind")))
	var kind internal.Kind
	switch raw {
	case string(internal.KindImage), string(internal.KindVideo), string(internal.KindVoice):
		kind = internal.Kind(raw)
	case string(internal.KindFile):
		return &fext.Fail{Code: internal.AttachmentInvalid, Status: fiber.StatusBadRequest, Message: "file attachments use the chunked upload"}
	case "":
		kind = internal.KindOf(file.Filename)
		if kind == internal.KindFile {
			return &fext.Fail{Code: internal.AttachmentInvalid, Status: fiber.StatusBadRequest, Message: "file attachments use the chunked upload"}
		}
		if kind != internal.KindImage && kind != internal.KindVideo {
			return &fext.Fail{Code: internal.AttachmentInvalid, Status: fiber.StatusBadRequest, Message: "kind is required"}
		}
	default:
		return &fext.Fail{Code: internal.AttachmentInvalid, Status: fiber.StatusBadRequest, Message: "unsupported attachment kind"}
	}
	v, err := internal.SaveAttachment(c, file, kind, viewer)
	if err != nil {
		return err
	}
	return c.JSON(AttachmentUploadOut{
		ID:         v.ID,
		Kind:       v.Kind,
		MIME:       v.MIME,
		Size:       v.Size,
		DurationMs: v.DurationMs,
		URL:        internal.SignedAttachmentURL(v.ID, viewer),
	})
}

// canAccessAttachment re-checks the viewer's current right to read the file.
func canAccessAttachment(viewer uint, a *db.Attachment) error {
	if a.MessageID == nil && a.PostID == nil {
		if a.OwnerID != viewer {
			return &fext.Fail{Status: fiber.StatusForbidden}
		}
		return nil
	}
	if a.MessageID != nil {
		msg, err := orms.First[db.Message](db.Tx, *a.MessageID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return &fext.Fail{Code: internal.RecordNotFound, Status: fiber.StatusNotFound}
			}
			return &fext.Fail{Code: internal.OperationFailed, System: err}
		}
		if msg.RecalledAt != nil {
			return &fext.Fail{Code: internal.RecordNotFound, Status: fiber.StatusNotFound}
		}
		if !orms.Exists[db.ConversationMember](db.Tx.Where("conversation_id = ? AND user_id = ?", msg.ConversationID, viewer)) {
			return &fext.Fail{Status: fiber.StatusForbidden}
		}
		return nil
	}
	post, err := orms.First[db.Post](db.Tx, *a.PostID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return &fext.Fail{Code: internal.RecordNotFound, Status: fiber.StatusNotFound}
		}
		return &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	if !canViewPost(viewer, &post) {
		return &fext.Fail{Code: internal.RecordNotFound, Status: fiber.StatusNotFound}
	}
	return nil
}

// DownloadAttachment godoc
//
//	@Summary		Download a private attachment
//	@Description	Serve a private attachment after verifying the URL signature and re-checking the viewer's current permission. Supports byte ranges for media playback. Failed or expired URLs return 403 and the client refreshes them via POST /attachment/{id}/url.
//	@Tags			usrAttachment
//	@ID				usrDownloadAttachment
//	@Produce		octet-stream
//	@Param			id	path		int		true	"Attachment ID"
//	@Param			u	query		int		true	"Viewer user ID"
//	@Param			e	query		int		true	"Expiry unix seconds"
//	@Param			s	query		string	true	"HMAC signature"
//	@Success		200	{file}		binary
//	@Failure		400	{object}	Fail
//	@Failure		403	{object}	Fail
//	@Failure		404	{object}	Fail
//	@Failure		500	{object}	Fail
//	@Router			/usr/api/v1/attachment/{id} [get]
func DownloadAttachment(c fiber.Ctx) error {
	id, err := internal.ParseID(c)
	if err != nil {
		return err
	}
	viewer, err := strs.ParseUintE[uint](c.Query("u"))
	if err != nil || viewer == 0 {
		return &fext.Fail{Status: fiber.StatusForbidden}
	}
	exp, ok := attach.ParseExp(c.Query("e"))
	if !ok {
		return &fext.Fail{Status: fiber.StatusForbidden}
	}
	if !attach.Verify(conf.App.SecretUsr, id, viewer, exp, c.Query("s")) {
		return &fext.Fail{Status: fiber.StatusForbidden}
	}
	if time.Now().Unix() > exp {
		return &fext.Fail{Status: fiber.StatusForbidden}
	}
	u, err := orms.First[db.User](db.Tx, viewer)
	if err != nil {
		return &fext.Fail{Status: fiber.StatusForbidden}
	}
	if u.IsBanned {
		return &fext.Fail{Code: internal.UserBanned, Status: fiber.StatusForbidden, Message: "user is banned"}
	}
	a, err := orms.First[db.Attachment](db.Tx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return &fext.Fail{Code: internal.RecordNotFound, Status: fiber.StatusNotFound}
		}
		return &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	if err := canAccessAttachment(viewer, &a); err != nil {
		return err
	}
	if _, err := os.Stat(a.LocalPath()); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return &fext.Fail{Code: internal.RecordNotFound, Status: fiber.StatusNotFound}
		}
		return &fext.Fail{Status: fiber.StatusInternalServerError, System: err}
	}
	if a.Kind == "file" {
		c.Set(fiber.HeaderContentType, "application/octet-stream")
		name := a.Name
		if name == "" {
			name = "file"
		}
		c.Set(fiber.HeaderContentDisposition, mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	} else {
		c.Set(fiber.HeaderContentType, a.MIME)
		c.Set(fiber.HeaderContentDisposition, "inline")
	}
	c.Set(fiber.HeaderCacheControl, "private, no-store")
	c.Set(fiber.HeaderAcceptRanges, "bytes")
	// A 20 GB download can outlive the server's WriteTimeout. Clear the
	// per-connection write deadline for this response only.
	if err := c.RequestCtx().SetWriteDeadline(time.Time{}); err != nil {
		log.Warn("disable attachment write deadline: ", err)
	}
	return c.SendFile(a.LocalPath(), fiber.SendFile{ByteRange: true, CacheDuration: -1})
}

// RefreshAttachmentURL godoc
//
//	@Summary		Refresh an attachment URL
//	@Description	Re-check permission and return a fresh one-hour signed URL for the attachment. Never returns file content.
//	@Tags			usrAttachment
//	@ID				usrRefreshAttachmentURL
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			id	path		int	true	"Attachment ID"
//	@Success		200	{object}	AttachmentURLOut
//	@Failure		400	{object}	Fail
//	@Failure		401	{object}	Fail
//	@Failure		403	{object}	Fail
//	@Failure		404	{object}	Fail
//	@Failure		500	{object}	Fail
//	@Router			/usr/api/v1/attachment/{id}/url [post]
func RefreshAttachmentURL(c fiber.Ctx) error {
	viewer, err := internal.ClaimsID(&jwt, c)
	if err != nil {
		return err
	}
	id, err := internal.ParseID(c)
	if err != nil {
		return err
	}
	a, err := orms.First[db.Attachment](db.Tx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return &fext.Fail{Code: internal.RecordNotFound, Status: fiber.StatusNotFound}
		}
		return &fext.Fail{Code: internal.OperationFailed, System: err}
	}
	if err := canAccessAttachment(viewer, &a); err != nil {
		return err
	}
	return c.JSON(AttachmentURLOut{URL: internal.SignedAttachmentURL(a.ID, viewer)})
}
