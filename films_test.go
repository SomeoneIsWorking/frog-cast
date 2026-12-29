package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"frog-cast/pkg/castapi"
	"frog-cast/pkg/folders"
	"frog-cast/pkg/remote"
)

// filmSite serves a film of three segments. A segment named in held waits
// until its channel closes, and with expired set the site refuses segments.
type filmSite struct {
	*httptest.Server
	held    map[string]chan struct{}
	asked   chan string
	expired bool
}

func newFilmSite(t *testing.T) *filmSite {
	t.Helper()
	site := &filmSite{held: map[string]chan struct{}{}, asked: make(chan string, 100)}
	site.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := filepath.Base(r.URL.Path)
		if !strings.HasSuffix(name, ".ts") {
			fmt.Fprint(w, "#EXTM3U\n#EXT-X-TARGETDURATION:6\n#EXTINF:6.0,\ns0.ts\n#EXTINF:6.0,\ns1.ts\n#EXTINF:6.0,\ns2.ts\n#EXT-X-ENDLIST\n")
			return
		}
		if site.expired {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		site.asked <- name
		if hold := site.held[name]; hold != nil {
			<-hold
		}
		fmt.Fprint(w, "segment")
	}))
	t.Cleanup(site.Close)
	return site
}

func filmApp(t *testing.T) *App {
	t.Helper()
	if err := os.RemoveAll(folders.Cache()); err != nil {
		t.Fatal(err)
	}
	a, _ := newTestApp(t)
	a.RemoteManager = remote.NewManager(true)
	a.playbackState.Status = "STOPPED"
	return a
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); !ok(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("never happened: " + what)
		}
	}
}

func onlyFilm(t *testing.T, a *App) castapi.Film {
	t.Helper()
	films, err := a.Films()
	if err != nil || len(films) != 1 {
		t.Fatalf("films = %+v, %v", films, err)
	}
	return films[0]
}

func startFilm(t *testing.T, a *App, page string) {
	t.Helper()
	if _, err := a.setDownload(castapi.DownloadRequest{URL: page, Type: "video", Start: true}, false); err != nil {
		t.Fatal(err)
	}
}

// A segment still arriving when the cache is cleared used to be stored after
// it, leaving a piece of a film nobody could see.
func TestClearingTheCacheMidDownloadLeavesNothing(t *testing.T) {
	a, site := filmApp(t), newFilmSite(t)
	hold := make(chan struct{})
	site.held["s1.ts"] = hold
	page := "https://example.test/clear/"
	seedPage(t, a, page, site.URL+"/a/master.m3u8")
	startFilm(t, a, page)
	eventually(t, "the second segment asked for", func() bool { return <-site.asked == "s1.ts" })

	media, err := a.RemoteManager.GetMedia(page)
	if err != nil {
		t.Fatal(err)
	}
	track, err := media.GetTrack(t.Context(), "video", 0)
	if err != nil {
		t.Fatal(err)
	}
	late := make(chan error, 1)
	go func() {
		_, err := track.GetSegment(t.Context(), 1) // joins the running fetch
		late <- err
	}()
	time.Sleep(20 * time.Millisecond)
	if err := a.ClearCache(); err != nil {
		t.Fatal(err)
	}
	close(hold)
	if err := <-late; err == nil {
		t.Error("a segment of a deleted film was served as stored")
	}
	if stats, err := a.GetCacheStats(); err != nil || stats.Total != 0 {
		t.Errorf("left after clearing: %+v, %v", stats, err)
	}
}

// A film that was downloaded and never cast is listed after a restart, and
// can be continued and deleted from the list.
func TestADownloadedFilmOutlivesARestart(t *testing.T) {
	a, site := filmApp(t), newFilmSite(t)
	hold := make(chan struct{})
	site.held["s1.ts"] = hold
	page := "https://example.test/kept/"
	seedPage(t, a, page, site.URL+"/a/master.m3u8")
	startFilm(t, a, page)
	eventually(t, "the second segment asked for", func() bool { return <-site.asked == "s1.ts" })
	if film := onlyFilm(t, a); film.Status != "INPROGRESS" {
		t.Errorf("while downloading: %+v", film)
	}
	if err := a.setFilmDownload(castapi.FilmDownloadRequest{URL: page}, false); err != nil {
		t.Fatal(err)
	}
	close(hold)
	eventually(t, "the arriving segment stored", func() bool { return onlyFilm(t, a).Done == 2 })

	a.RemoteManager = remote.NewManager(true) // the instance starts again
	film := onlyFilm(t, a)
	if film.URL != page || film.Title != "Film" || film.Status != "STOPPED" || film.Total != 3 || film.Size == 0 {
		t.Errorf("after a restart: %+v", film)
	}
	if err := a.setFilmDownload(castapi.FilmDownloadRequest{URL: page, Start: true}, false); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the film finished", func() bool { return onlyFilm(t, a).Status == "COMPLETED" })

	h := NewHTTPServer(a)
	remove := func() int {
		rec := httptest.NewRecorder()
		h.handleFilms(rec, httptest.NewRequest(http.MethodDelete, "/films?url="+url.QueryEscape(page), nil))
		return rec.Code
	}
	a.playbackState.Status, a.playbackState.MediaPath = "PAUSED", page
	if code := remove(); code != http.StatusConflict {
		t.Errorf("deleting the film being cast answered %d", code)
	}
	onlyFilm(t, a)
	a.playbackState.Status = "STOPPED"
	if code := remove(); code != http.StatusOK {
		t.Errorf("delete answered %d", code)
	}
	if films, err := a.Films(); err != nil || len(films) != 0 {
		t.Errorf("after deleting: %+v, %v", films, err)
	}
}

// A page's links expire within hours. What was downloaded has to survive that:
// a finished film plays without them, and a partial one goes on with new ones.
func TestExpiredLinksKeepTheDownloadedFilm(t *testing.T) {
	a, site := filmApp(t), newFilmSite(t)
	page := "https://unscripted.example.test/expired/"
	seedPage(t, a, page, site.URL+"/old/master.m3u8")
	startFilm(t, a, page)
	eventually(t, "the film finished", func() bool { return onlyFilm(t, a).Status == "COMPLETED" })
	site.expired = true
	if err := a.readyToOpen(page, false); err != nil {
		t.Errorf("a finished film needs its links: %v", err)
	}

	missing := filepath.Join(folders.Track(page, "video", 0), "segment_2_raw.ts")
	if err := os.Remove(missing); err != nil {
		t.Fatal(err)
	}
	a.RemoteManager = remote.NewManager(true)
	if err := a.readyToOpen(page, false); err == nil {
		t.Error("expired links went unnoticed")
	}
	if film := onlyFilm(t, a); film.Done != 2 {
		t.Errorf("after the links expired: %+v", film)
	}

	site.expired = false
	seedPage(t, a, page, site.URL+"/new/master.m3u8")
	if film := onlyFilm(t, a); film.Done != 2 || film.Total != 3 {
		t.Errorf("after new links: %+v", film)
	}
	if err := a.setFilmDownload(castapi.FilmDownloadRequest{URL: page, Start: true}, false); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the film finished with the new links", func() bool { return onlyFilm(t, a).Status == "COMPLETED" })
}

// Only films left alone for the chosen time go, only once a time is chosen,
// and never one that is being cast or downloaded.
func TestUnusedFilmsGoOnlyWhenAsked(t *testing.T) {
	a, site := filmApp(t), newFilmSite(t)
	hold := make(chan struct{})
	defer close(hold)
	site.held["s2.ts"] = hold
	old := time.Now().AddDate(0, 0, -8)
	age := func(page string) {
		t.Helper()
		err := filepath.WalkDir(folders.Video(page), func(path string, _ os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			return os.Chtimes(path, old, old)
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	names := []string{"forgotten", "casting", "downloading", "cast-lately"}
	for _, name := range names {
		seedPage(t, a, "https://example.test/"+name+"/", site.URL+"/"+name+"/master.m3u8")
	}
	startFilm(t, a, "https://example.test/downloading/")
	eventually(t, "the last segment asked for", func() bool { return <-site.asked == "s2.ts" })
	for _, name := range names {
		age("https://example.test/" + name + "/")
	}
	a.playbackState.Status, a.playbackState.MediaPath = "PAUSED", "https://example.test/casting/"
	a.markFilmUsed("https://example.test/cast-lately/")

	left := func() string {
		var out []string
		for _, name := range names {
			if _, err := os.Stat(folders.Video("https://example.test/" + name + "/")); err == nil {
				out = append(out, name)
			}
		}
		return strings.Join(out, " ")
	}
	a.deleteUnusedFilms()
	if got := left(); got != strings.Join(names, " ") {
		t.Errorf("left with the setting off: %s", got)
	}

	before := a.settingsStore.Get().SubtitleFontSize
	defer func() {
		settings := a.settingsStore.Get()
		settings.DeleteUnusedDays = 0
		a.settingsStore.Update(*settings)
	}()
	postJSON(t, NewHTTPServer(a).handleSettings, "/settings", map[string]any{"deleteUnusedDays": 7})
	eventually(t, "the forgotten film deleted", func() bool { return left() == "casting downloading cast-lately" })
	if got := a.settingsStore.Get().SubtitleFontSize; got != before {
		t.Errorf("changing one setting moved another: font size %d, was %d", got, before)
	}
}

// Casting a page through an instance that cannot extract it sends it this
// machine's extraction, whether or not that instance is casting already.
func TestAPageIsCastThroughAnInstanceThatCannotExtractIt(t *testing.T) {
	a, site := filmApp(t), newFilmSite(t)
	page := "https://unscripted.example.test/through/"
	seedPage(t, a, page, site.URL+"/a/master.m3u8")

	var sent, played bool
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/extracted":
			sent = true
			writeJSON(w, http.StatusOK, castapi.TrackDisplayInfo{Path: page})
		case !sent:
			writeCastError(w, castapi.ErrNeedsExtraction)
		default:
			played = r.URL.Path == "/play"
			writeJSON(w, http.StatusOK, playResponse{OK: true, State: PlaybackState{Status: "PLAYING", MediaPath: page}})
		}
	}))
	defer other.Close()
	state, err := a.RemotePlay(other.URL, "", page, "local", RemotePlayOptions{})
	if err != nil || !sent || !played || state.MediaPath != page {
		t.Fatalf("sent %v, played %v, state %+v, %v", sent, played, state, err)
	}
	if history := a.historyStore.GetAll(); len(history) > 0 && history[0].FileNameOrUrl == page {
		t.Error("the controller recorded a cast it did not make")
	}
}
