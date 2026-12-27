package db

import (
	"errors"
	"io/fs"
	"os"

	"tarot/internal/conf"
)

// LocalPath returns the absolute path of the private attachment on disk.
func (a *Attachment) LocalPath() string {
	return conf.App.RPrivate + "/" + a.Path
}

// OpenFile opens the private attachment for reading.
func (a *Attachment) OpenFile() (*os.File, error) {
	return os.Open(a.LocalPath())
}

// LocalPath returns the absolute path of the staging upload file on disk.
func (a *AttachmentUpload) LocalPath() string {
	return conf.App.RPrivate + "/" + a.Path
}

// RemoveFile deletes the staging upload file from disk. A missing file is not
// an error: the row is the source of truth and cleanup must stay idempotent.
func (a *AttachmentUpload) RemoveFile() error {
	if a.Path == "" {
		return nil
	}
	if err := os.Remove(a.LocalPath()); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// RemoveFile deletes the attachment file from disk. A missing file is not an
// error: the row is the source of truth and cleanup must stay idempotent.
func (a *Attachment) RemoveFile() error {
	if a.Path == "" {
		return nil
	}
	if err := os.Remove(a.LocalPath()); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
