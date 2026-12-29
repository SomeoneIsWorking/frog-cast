package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Deleting takes the one torrent asked for, keeps its files unless told
// otherwise, and never takes a file from under a running cast.
func TestDeletingATorrent(t *testing.T) {
	hash := strings.Repeat("ab", 20)
	var deleted []string
	qbt := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v2/torrents/info":
			fmt.Fprintf(w, `[{"hash":%q,"name":"Show","content_path":"/media/Show"}]`, hash)
		case "/api/v2/torrents/delete":
			deleted = append(deleted, r.FormValue("hashes")+" "+r.FormValue("deleteFiles"))
		}
	}))
	defer qbt.Close()
	a, _ := newTestApp(t)
	before := *a.settingsStore.Get()
	defer a.settingsStore.Update(before)
	settings := before
	settings.QbtURL = qbt.URL
	if err := a.settingsStore.Update(settings); err != nil {
		t.Fatal(err)
	}
	h := NewHTTPServer(a)
	remove := func(query string) int {
		rec := httptest.NewRecorder()
		h.handleTorrents(rec, httptest.NewRequest(http.MethodDelete, "/torrents?"+query, nil))
		return rec.Code
	}

	a.playbackState.Status, a.playbackState.MediaPath = "PAUSED", "/media/Show/e01.mkv"
	if code := remove("hash=" + hash + "&files=true"); code != http.StatusConflict {
		t.Errorf("deleting the files being cast answered %d", code)
	}
	if code := remove("hash=all&files=true"); code != http.StatusBadRequest {
		t.Errorf("deleting every torrent answered %d", code)
	}
	if len(deleted) != 0 {
		t.Fatalf("deleted %v", deleted)
	}
	if code := remove("hash=" + hash); code != http.StatusOK {
		t.Errorf("removing the torrent answered %d", code)
	}
	a.playbackState.MediaPath = "/media/Show 2/e01.mkv"
	if code := remove("hash=" + hash + "&files=true"); code != http.StatusOK {
		t.Errorf("deleting its files answered %d", code)
	}
	if got := strings.Join(deleted, ","); got != hash+" false,"+hash+" true" {
		t.Errorf("deleted %s", got)
	}
}
