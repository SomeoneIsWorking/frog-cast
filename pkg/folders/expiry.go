package folders

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// unusedLimit is how long a film stays cached after its last cast or download.
const unusedLimit = 14 * 24 * time.Hour

// MarkUsed restarts the time a cached film is kept.
func MarkUsed(fileNameOrUrl string) error {
	now := time.Now()
	err := os.Chtimes(Video(fileNameOrUrl), now, now)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// DeleteUnused removes the films neither cast nor written to within unusedLimit.
func DeleteUnused() error {
	entries, err := os.ReadDir(Cache())
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	oldest := time.Now().Add(-unusedLimit)
	var failed []error
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		film := filepath.Join(Cache(), entry.Name())
		used, err := lastUsed(film)
		if err == nil && used.Before(oldest) {
			err = os.RemoveAll(film)
		}
		failed = append(failed, err)
	}
	return errors.Join(failed...)
}

// lastUsed is the newest change anywhere in a film's folder.
func lastUsed(film string) (time.Time, error) {
	var newest time.Time
	err := filepath.WalkDir(film, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if info.ModTime().After(newest) {
			newest = info.ModTime()
		}
		return nil
	})
	return newest, err
}
