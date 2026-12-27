package internal

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/log"
	"github.com/natholdallas/natools4go/fext"
	"github.com/natholdallas/natools4go/orms"
	"github.com/natholdallas/natools4go/rands"
	"github.com/natholdallas/natools4go/strs"
	"golang.org/x/image/webp"
	"gorm.io/gorm"

	"tarot/internal/attach"
	"tarot/internal/conf"
	"tarot/internal/db"
)

// Kind classifies an uploaded file and drives its validation rules.
type Kind string

const (
	KindImage Kind = "image"
	KindVideo Kind = "video"
	KindVoice Kind = "voice"
	KindFile  Kind = "file"
)

// kindConf holds the allowed extension and MIME rules for one kind.
type kindConf struct {
	exts  []string
	mimes []string
}

var kindConfs = map[Kind]kindConf{
	KindImage: {
		exts:  []string{".jpg", ".jpeg", ".png", ".webp", ".gif"},
		mimes: []string{"image/jpeg", "image/png", "image/webp", "image/gif"},
	},
	KindVideo: {
		exts:  []string{".mp4", ".webm", ".mov", ".m4v"},
		mimes: []string{"video/mp4", "video/webm", "video/quicktime"},
	},
	KindVoice: {
		exts:  []string{".wav"},
		mimes: []string{"audio/wave", "audio/wav", "audio/x-wav"},
	},
	KindFile: {
		exts: []string{
			".pdf", ".zip", ".gz", ".7z", ".rar", ".doc", ".docx",
			".xls", ".xlsx", ".ppt", ".pptx", ".txt", ".md", ".csv",
		},
	},
}

// UploadChunkSize is the fixed chunk size accepted by the resumable file
// attachment upload endpoints. Clients read it from the create response.
const UploadChunkSize int64 = 8 << 20

// Voice message constraints: 16 kHz mono PCM16 WAV, 0.3-60 seconds, <= 2.2 MB.
const (
	maxVoiceSize   = int64(2306867)
	voiceSampleHz  = 16000
	voiceChannels  = 1
	voiceBits      = 16
	minVoiceMillis = 300
	maxVoiceMillis = 60000
)

// avatarConf is deliberately narrower than KindImage: animated GIFs make poor
// avatars. The client always uploads a cropped image.
var avatarConf = kindConf{
	exts:  []string{".jpg", ".jpeg", ".png", ".webp"},
	mimes: []string{"image/jpeg", "image/png", "image/webp"},
}

// maxImageDimension caps the decoded pixel size so a tiny file cannot
// decompress into gigabytes of bitmap on the client.
const maxImageDimension = 4096

// KindOf infers the media kind from a filename extension, falling back to
// KindFile. Uploads that omit the "kind" field must not reject plain images.
func KindOf(filename string) Kind {
	ext := strings.ToLower(filepath.Ext(filename))
	if ext == "" {
		return KindFile
	}
	for _, k := range []Kind{KindImage, KindVideo} {
		if slices.Contains(kindConfs[k].exts, ext) {
			return k
		}
	}
	return KindFile
}

// blockedMIMEs can execute active content when served from our origin.
var blockedMIMEs = []string{
	"text/html", "application/xhtml+xml", "image/svg+xml",
	"application/javascript", "text/javascript", "application/x-javascript",
	"application/xml", "text/xml", "application/x-httpd-php",
}

// allowedMIMEPrefixes are the passive types a download may carry.
var allowedMIMEPrefixes = []string{
	"image/", "video/", "audio/", "text/plain", "application/pdf",
	"application/zip", "application/gzip", "application/x-tar",
	"application/x-7z-compressed", "application/x-rar-compressed",
	"application/vnd.rar", "application/x-gzip", "application/x-bzip2",
	"application/x-xz",
	"application/msword", "application/vnd.openxmlformats-officedocument.",
	"application/vnd.ms-", "application/json", "application/octet-stream",
}

// safeFileMIME reports whether a sniffed MIME type may be served statically
// without running active content (blocks HTML/SVG/JS/XML that could XSS).
func safeFileMIME(mime string) bool {
	// Prefix match: the sniffed type may carry parameters
	// ("text/html; charset=utf-8") and an exact comparison would let it pass.
	for _, p := range blockedMIMEs {
		if strings.HasPrefix(mime, p) {
			return false
		}
	}
	for _, p := range allowedMIMEPrefixes {
		if strings.HasPrefix(mime, p) {
			return true
		}
	}
	return false
}

// sniffMIME sniffs the real content type of an uploaded file using its first
// bytes instead of trusting the client-provided filename extension.
func sniffMIME(file *multipart.FileHeader) string {
	src, err := file.Open()
	if err != nil {
		return ""
	}
	defer src.Close()
	buf := make([]byte, 512)
	n, err := src.Read(buf)
	if err != nil && err != io.EOF {
		return ""
	}
	return http.DetectContentType(buf[:n])
}

// SaveFile validates and stores an uploaded file of the given kind, returning
// the persisted media record.
func SaveFile(c fiber.Ctx, file *multipart.FileHeader, kind Kind, userID uint) (*db.Media, error) {
	cf, ok := kindConfs[kind]
	if !ok {
		return nil, &fext.Fail{Code: InvalidMedia, Message: "unsupported media kind"}
	}

	suffix := strings.ToLower(filepath.Ext(file.Filename))
	if suffix == "" || !slices.Contains(cf.exts, suffix) {
		return nil, &fext.Fail{Code: UploadInvalidType, Message: "invalid file extension"}
	}

	if max := int64(conf.App.MediaMaxSize) * 1024 * 1024; max > 0 && file.Size > max {
		return nil, &fext.Fail{Code: UploadTooLarge, Message: "file too large"}
	}

	mime := sniffMIME(file)
	if kind == KindFile {
		if !safeFileMIME(mime) {
			return nil, &fext.Fail{Code: UploadInvalidType, Message: "file type not allowed"}
		}
	} else if !slices.Contains(cf.mimes, mime) {
		return nil, &fext.Fail{Code: UploadInvalidType, Message: "file content does not match its extension"}
	}
	if kind == KindImage {
		w, h, dimErr := imageDimensions(file, mime)
		if dimErr != nil {
			return nil, &fext.Fail{Code: InvalidMedia, Message: "invalid image"}
		}
		if w > maxImageDimension || h > maxImageDimension {
			return nil, &fext.Fail{Code: UploadInvalidType, Message: "image dimensions too large"}
		}
	}

	return storeFile(c, file, kind, suffix, mime, userID)
}

// SaveAvatar validates an avatar upload (extension, size, sniffed MIME and
// decoded pixel dimensions), then fully decodes and re-encodes the image so
// metadata, trailing payloads, animation frames and polyglots are discarded.
// The client is responsible for cropping the image to a square.
func SaveAvatar(file *multipart.FileHeader, userID uint) (*db.Media, error) {
	suffix := strings.ToLower(filepath.Ext(file.Filename))
	if suffix == "" || !slices.Contains(avatarConf.exts, suffix) {
		return nil, &fext.Fail{Code: UploadInvalidType, Message: "invalid avatar extension"}
	}

	if max := int64(conf.App.AvatarMaxSize) * 1024 * 1024; max > 0 && file.Size > max {
		return nil, &fext.Fail{Code: UploadTooLarge, Message: "avatar too large"}
	}

	mime := sniffMIME(file)
	if !slices.Contains(avatarConf.mimes, mime) {
		return nil, &fext.Fail{Code: InvalidMedia, Message: "invalid avatar image"}
	}
	if err := checkAvatarDimensions(file, mime); err != nil {
		return nil, err
	}
	img, err := decodeAvatar(file, mime)
	if err != nil {
		return nil, &fext.Fail{Code: InvalidMedia, Message: "invalid avatar image"}
	}
	opaque := false
	if o, ok := img.(interface{ Opaque() bool }); ok {
		opaque = o.Opaque()
	}
	var buf bytes.Buffer
	outSuffix := ".png"
	outMIME := "image/png"
	if opaque {
		outSuffix = ".jpg"
		outMIME = "image/jpeg"
		if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85}); err != nil {
			return nil, &fext.Fail{Code: InvalidMedia, Message: "invalid avatar image"}
		}
	} else if err := png.Encode(&buf, img); err != nil {
		return nil, &fext.Fail{Code: InvalidMedia, Message: "invalid avatar image"}
	}
	data := buf.Bytes()
	return saveMedia(
		TruncateName(file.Filename), KindImage, outSuffix, outMIME, int64(len(data)), userID,
		func(dest string) error { return os.WriteFile(dest, data, 0o644) },
	)
}

// decodeAvatar fully decodes the uploaded avatar so re-encoding can discard
// anything that is not part of the image bitmap.
func decodeAvatar(file *multipart.FileHeader, mime string) (image.Image, error) {
	src, err := file.Open()
	if err != nil {
		return nil, err
	}
	defer src.Close()
	switch mime {
	case "image/jpeg":
		return jpeg.Decode(src)
	case "image/png":
		return png.Decode(src)
	case "image/webp":
		return webp.Decode(src)
	default:
		return nil, errors.New("unsupported avatar mime")
	}
}

// imageDimensions decodes only the image header to bound the bitmap a client
// would allocate. WebP needs x/image because the stdlib cannot decode it.
func imageDimensions(file *multipart.FileHeader, mime string) (int, int, error) {
	src, err := file.Open()
	if err != nil {
		return 0, 0, err
	}
	defer src.Close()
	var cfg image.Config
	if mime == "image/webp" {
		cfg, err = webp.DecodeConfig(src)
	} else {
		cfg, _, err = image.DecodeConfig(src)
	}
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return 0, 0, errors.New("invalid image")
	}
	return cfg.Width, cfg.Height, nil
}

// checkAvatarDimensions bounds the decoded pixel size of an avatar.
func checkAvatarDimensions(file *multipart.FileHeader, mime string) error {
	w, h, err := imageDimensions(file, mime)
	if err != nil {
		return &fext.Fail{Code: InvalidMedia, Message: "invalid avatar image"}
	}
	if w > maxImageDimension || h > maxImageDimension {
		return &fext.Fail{Code: InvalidMedia, Message: "avatar dimensions too large"}
	}
	return nil
}

// storeFile writes an already validated upload under a dated sub-directory and
// persists its media row, removing the file again if the DB write fails.
func storeFile(
	c fiber.Ctx,
	file *multipart.FileHeader,
	kind Kind,
	suffix, mime string,
	userID uint,
) (*db.Media, error) {
	return saveMedia(
		TruncateName(file.Filename), kind, suffix, mime, file.Size, userID,
		func(dest string) error { return c.SaveFile(file, dest) },
	)
}

// saveMedia writes validated media bytes under a dated sub-directory and
// persists its media row, removing the file again if the DB write fails.
func saveMedia(
	name string,
	kind Kind,
	suffix, mime string,
	size int64,
	userID uint,
	write func(dest string) error,
) (*db.Media, error) {
	path := time.Now().Format("2006/01") + "/" + rands.Char(20) + suffix
	dest := conf.App.RMedia + "/" + path
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return nil, &fext.Fail{Status: fiber.StatusInternalServerError, System: err}
	}
	if err := write(dest); err != nil {
		return nil, &fext.Fail{Status: fiber.StatusInternalServerError, System: err}
	}

	v := db.Media{
		Name:   name,
		Path:   path,
		URL:    conf.App.MediaBase() + "/" + path,
		MIME:   mime,
		Kind:   string(kind),
		Size:   size,
		UserID: userID,
	}
	if err := db.Tx.Save(&v).Error; err != nil {
		if remErr := os.Remove(dest); remErr != nil {
			log.Warn("remove media file after DB failure: ", remErr)
		}
		return nil, &fext.Fail{Code: UploadFailed, System: err}
	}
	return &v, nil
}

// TruncateName keeps a display name inside the size:255 column. The stored
// file name is a random path component, so this only affects what the client
// sees in the media list — a longer name must not fail the insert after the
// bytes were already written.
func TruncateName(name string) string {
	const maxName = 255
	if len(name) <= maxName {
		return name
	}
	var b strings.Builder
	for _, r := range name {
		if b.Len()+utf8.RuneLen(r) > maxName {
			break
		}
		b.WriteRune(r)
	}
	return b.String()
}

// AvatarInUse reports whether any user, admin, or group conversation currently
// points at the given media URL. A failed lookup returns false: blocking an
// admin delete on a transient DB error would be worse than allowing the delete.
func AvatarInUse(url string) bool {
	if url == "" {
		return false
	}
	var users, admins, groups int64
	if err := db.Tx.Model(&db.User{}).Where("avatar = ?", url).Count(&users).Error; err != nil {
		log.Warn("count user avatar usage: ", err)
		return false
	}
	if err := db.Tx.Model(&db.Admin{}).Where("avatar = ?", url).Count(&admins).Error; err != nil {
		log.Warn("count admin avatar usage: ", err)
		return false
	}
	if err := db.Tx.Model(&db.Conversation{}).Where("avatar = ?", url).Count(&groups).Error; err != nil {
		log.Warn("count group avatar usage: ", err)
		return false
	}
	return users+admins+groups > 0
}

// RemoveMediaByURL deletes the media row (and file) for the given URL when it
// is owned by one of owners. Only an owner's row is removed so shared URLs are
// never dropped, and a missing row is not an error: the avatar URL may predate
// the row. Admin callers pass 0 (the system namespace) together with the admin
// ID to also clear rows written before that split.
func RemoveMediaByURL(url string, owners ...uint) {
	if url == "" || len(owners) == 0 {
		return
	}
	v, err := orms.First[db.Media](db.Tx, "user_id IN ? AND url = ?", owners, url)
	if err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			log.Warn("find media by url: ", err)
		}
		return
	}
	if err := db.RemoveByID(db.Tx, v.ID); err != nil {
		log.Warn("remove media by url: ", err)
	}
}

// SignedAttachmentURL returns a fresh one-hour signed download URL for the
// attachment, scoped to the viewer.
func SignedAttachmentURL(id, viewer uint) string {
	return attach.SignedURL(conf.App.SecretUsr, id, viewer, time.Now())
}

// FileAttachmentMaxSize returns the total size limit for a chat file
// attachment in bytes. It is enforced on chunked sessions, not on one request.
func FileAttachmentMaxSize() int64 {
	return int64(conf.App.FileMaxSize) * 1024 * 1024
}

// AttachmentMaxSize returns the size limit for an attachment kind in bytes.
func AttachmentMaxSize(kind Kind) int64 {
	switch kind {
	case KindVoice:
		return maxVoiceSize
	case KindFile:
		return FileAttachmentMaxSize()
	}
	return int64(conf.App.MediaMaxSize) * 1024 * 1024
}

// StickerInUse reports whether any sticker (including archived ones) points at
// the given media URL. A failed lookup returns false for the same reason as
// AvatarInUse.
func StickerInUse(url string) bool {
	if url == "" {
		return false
	}
	var count int64
	if err := db.Tx.Model(&db.Sticker{}).Where("url = ?", url).Count(&count).Error; err != nil {
		log.Warn("count sticker usage: ", err)
		return false
	}
	return count > 0
}

// SaveAttachment validates a private message/moment attachment (image, video,
// voice WAV or file) and stores it under conf.App.RPrivate with its db row. It
// never touches the public media directory.
func SaveAttachment(c fiber.Ctx, file *multipart.FileHeader, kind Kind, userID uint) (*db.Attachment, error) {
	cf, ok := kindConfs[kind]
	if !ok {
		return nil, &fext.Fail{Code: AttachmentInvalid, Message: "unsupported attachment kind"}
	}
	if kind == KindFile {
		return nil, &fext.Fail{Code: AttachmentInvalid, Status: fiber.StatusBadRequest, Message: "file attachments use the chunked upload"}
	}
	suffix := strings.ToLower(filepath.Ext(file.Filename))
	if suffix == "" || !slices.Contains(cf.exts, suffix) {
		return nil, &fext.Fail{Code: UploadInvalidType, Message: "invalid file extension"}
	}
	if max := AttachmentMaxSize(kind); max > 0 && file.Size > max {
		return nil, &fext.Fail{Code: UploadTooLarge, Message: "file too large"}
	}
	mime := sniffMIME(file)
	if kind == KindFile {
		if !safeFileMIME(mime) {
			return nil, &fext.Fail{Code: UploadInvalidType, Message: "file type not allowed"}
		}
	} else if !slices.Contains(cf.mimes, mime) {
		return nil, &fext.Fail{Code: UploadInvalidType, Message: "file content does not match its extension"}
	}
	var durationMs int64
	if kind == KindVoice {
		ms, err := validateVoiceWAV(file)
		if err != nil {
			return nil, err
		}
		durationMs = ms
		mime = "audio/wav"
	}
	var width, height int
	if kind == KindImage {
		w, h, dimErr := imageDimensions(file, mime)
		if dimErr != nil {
			return nil, &fext.Fail{Code: InvalidMedia, Message: "invalid image"}
		}
		if w > maxImageDimension || h > maxImageDimension {
			return nil, &fext.Fail{Code: UploadInvalidType, Message: "image dimensions too large"}
		}
		width, height = w, h
	}

	path := time.Now().Format("2006/01") + "/" + rands.Char(20) + suffix
	dest := conf.App.RPrivate + "/" + path
	if err := os.MkdirAll(filepath.Dir(dest), 0o750); err != nil {
		return nil, &fext.Fail{Status: fiber.StatusInternalServerError, System: err}
	}
	if err := c.SaveFile(file, dest); err != nil {
		return nil, &fext.Fail{Status: fiber.StatusInternalServerError, System: err}
	}
	v := db.Attachment{
		OwnerID:    userID,
		Kind:       string(kind),
		Path:       path,
		MIME:       mime,
		Size:       file.Size,
		DurationMs: durationMs,
		Width:      width,
		Height:     height,
		Name:       TruncateName(file.Filename),
	}
	if err := db.Tx.Save(&v).Error; err != nil {
		if remErr := os.Remove(dest); remErr != nil {
			log.Warn("remove attachment after DB failure: ", remErr)
		}
		return nil, &fext.Fail{Code: UploadFailed, System: err}
	}
	return &v, nil
}

// validateVoiceWAV parses the RIFF/WAVE header and enforces PCM16 mono 16 kHz
// with a 0.3-60 s duration. It returns the data duration in milliseconds.
func validateVoiceWAV(file *multipart.FileHeader) (int64, error) {
	src, err := file.Open()
	if err != nil {
		return 0, &fext.Fail{Code: AttachmentInvalid, Message: "invalid voice file"}
	}
	defer src.Close()
	data, err := io.ReadAll(io.LimitReader(src, maxVoiceSize+1))
	if err != nil || int64(len(data)) > maxVoiceSize {
		return 0, &fext.Fail{Code: UploadTooLarge, Message: "voice file too large"}
	}
	if len(data) < 12 || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WAVE" {
		return 0, &fext.Fail{Code: AttachmentInvalid, Message: "invalid WAV header"}
	}
	var (
		formatOK  bool
		haveData  bool
		dataSize  uint32
		formatTag uint16
		channels  uint16
		sampleHz  uint32
		bits      uint16
	)
	for off := 12; off+8 <= len(data); {
		id := string(data[off : off+4])
		size := binary.LittleEndian.Uint32(data[off+4 : off+8])
		body := off + 8
		switch id {
		case "fmt ":
			if size < 16 || body+16 > len(data) {
				return 0, &fext.Fail{Code: AttachmentInvalid, Message: "invalid WAV format chunk"}
			}
			formatTag = binary.LittleEndian.Uint16(data[body : body+2])
			channels = binary.LittleEndian.Uint16(data[body+2 : body+4])
			sampleHz = binary.LittleEndian.Uint32(data[body+4 : body+8])
			bits = binary.LittleEndian.Uint16(data[body+14 : body+16])
			formatOK = true
		case "data":
			haveData = true
			dataSize = size
		}
		step := int64(size)
		if step%2 == 1 {
			step++
		}
		next := int64(body) + step
		if next <= int64(off) {
			break
		}
		off = int(next)
	}
	if !formatOK || !haveData {
		return 0, &fext.Fail{Code: AttachmentInvalid, Message: "incomplete WAV file"}
	}
	if formatTag != 1 || channels != voiceChannels || sampleHz != voiceSampleHz || bits != voiceBits {
		return 0, &fext.Fail{Code: AttachmentInvalid, Message: "voice must be 16 kHz mono PCM16"}
	}
	bytesPerMs := int64(voiceSampleHz) * int64(voiceChannels) * int64(voiceBits) / 8 / 1000
	ms := int64(dataSize) / bytesPerMs
	if ms < minVoiceMillis || ms > maxVoiceMillis {
		return 0, &fext.Fail{Code: AttachmentInvalid, Message: "voice duration must be 0.3-60 seconds"}
	}
	return ms, nil
}

// ParseChunkFile reads the "chunk" file part and its "offset" field from a
// resumable file upload request. Only the multipart fields "chunk" and
// "offset" are accepted. The Content-Length is checked first so an oversized
// request is rejected before it is parsed into memory.
func ParseChunkFile(c fiber.Ctx) (*multipart.FileHeader, int64, error) {
	if length := int64(c.Request().Header.ContentLength()); length > UploadChunkSize+(1<<20) {
		return nil, 0, &fext.Fail{Code: UploadTooLarge, Status: fiber.StatusRequestEntityTooLarge, Message: "file too large"}
	}
	file, err := c.FormFile("chunk")
	if err != nil {
		return nil, 0, &fext.Fail{Code: InvalidData, Status: fiber.StatusBadRequest, Message: "missing chunk"}
	}
	if file.Size <= 0 || file.Size > UploadChunkSize {
		return nil, 0, &fext.Fail{Code: AttachmentInvalid, Status: fiber.StatusBadRequest, Message: "invalid chunk size"}
	}
	raw := strings.TrimSpace(c.FormValue("offset"))
	offset, parseErr := strs.ParseIntE[int64](raw)
	if raw == "" || parseErr != nil || offset < 0 {
		return nil, 0, &fext.Fail{Code: InvalidData, Status: fiber.StatusBadRequest, Message: "invalid offset"}
	}
	return file, offset, nil
}

// ParseUploadFile reads the "file" field from the multipart request. The
// Content-Length is checked first so an oversized body is rejected before it
// is parsed into memory; a chunked request (length -1) falls through to the
// per-kind size checks in SaveFile/SaveAttachment.
func ParseUploadFile(c fiber.Ctx) (*multipart.FileHeader, error) {
	if max := int64(conf.App.MediaMaxSize) * 1024 * 1024; max > 0 {
		if length := int64(c.Request().Header.ContentLength()); length > max+(1<<20) {
			return nil, &fext.Fail{Code: UploadTooLarge, Status: fiber.StatusRequestEntityTooLarge, Message: "file too large"}
		}
	}
	file, err := c.FormFile(UploadFormFile)
	if err != nil {
		return nil, &fext.Fail{Code: InvalidData, Status: fiber.StatusBadRequest, System: err}
	}
	return file, nil
}
