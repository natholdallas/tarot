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
