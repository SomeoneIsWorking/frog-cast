package folders

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// Films lists the names of the cache's folders, one per film.
func Films() ([]string, error) {
	entries, err := os.ReadDir(Cache())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var names []string
	for _, entry := range entries {
		if entry.IsDir() {
			names = append(names, entry.Name())
		}
	}
	return names, nil
}

// MarkUsed notes that a cached film is used now.
func MarkUsed(fileNameOrUrl string) error {
	now := time.Now()
	err := os.Chtimes(Video(fileNameOrUrl), now, now)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// Usage is the size of a film's folder and when it was last used: marked, or
// written to anywhere.
func Usage(film string) (size int64, used time.Time, err error) {
	err = filepath.WalkDir(film, func(path string, d fs.DirEntry, err error) error {
		// A download renames its files into place while this walks.
		if errors.Is(err, fs.ErrNotExist) && path != film {
			return nil
		}
		if err != nil {
			return err
		}
		info, err := d.Info()
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if !d.IsDir() {
			size += info.Size()
		}
		if info.ModTime().After(used) {
			used = info.ModTime()
		}
		return nil
	})
	return size, used, err
}
