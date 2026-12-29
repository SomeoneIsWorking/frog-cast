package folders

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A film left alone for weeks must go, and one cast again lately must stay.
func TestDeleteUnusedKeepsFilmsInUse(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "cache"))
	old := time.Now().Add(-unusedLimit - time.Hour)
	for _, film := range []string{"forgotten", "cast again"} {
		track := Track(film, "video", 0)
		if err := os.MkdirAll(track, 0o755); err != nil {
			t.Fatal(err)
		}
		segment := filepath.Join(track, "segment_0_raw.ts")
		if err := os.WriteFile(segment, []byte("film"), 0o644); err != nil {
			t.Fatal(err)
		}
		for _, path := range []string{segment, track, Video(film)} {
			if err := os.Chtimes(path, old, old); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := MarkUsed("cast again"); err != nil {
		t.Fatal(err)
	}
	if err := DeleteUnused(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(Video("forgotten")); !os.IsNotExist(err) {
		t.Errorf("a film unused past the limit is still cached: %v", err)
	}
	if _, err := os.Stat(filepath.Join(Track("cast again", "video", 0), "segment_0_raw.ts")); err != nil {
		t.Errorf("a film cast lately was removed: %v", err)
	}
}
