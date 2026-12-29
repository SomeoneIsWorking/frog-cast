package main

import (
	"flag"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"frog-cast/pkg/castapi"
)

var (
	shots = flag.String("shots", "", "directory to write screen captures to")
	base  = flag.String("base", "", "instance to render against, e.g. http://127.0.0.1:9999 (read-only calls only)")
	page  = flag.String("page", "", "a web page the instance has extracted, for RenderPlaying")
)

// TestRenderScreens captures each screen against a live instance, for
// looking at the layout without a phone:
//
//	go test ./cmd/mobile -run RenderScreens -args -shots DIR -base URL
func TestRenderScreens(t *testing.T) {
	if *shots == "" || *base == "" {
		t.Skip("pass -shots and -base to render")
	}
	a := test.NewTempApp(t)
	a.Settings().SetTheme(frogTheme{})
	w := test.NewWindow(nil)
	w.Resize(fyne.NewSize(390, 844))
	u := &ui{fyneApp: a, window: w}

	snap := func(name string) {
		time.Sleep(4 * time.Second)
		f, err := os.Create(filepath.Join(*shots, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, w.Canvas().Capture()); err != nil {
			t.Fatal(err)
		}
	}

	u.showConnect()
	snap("1-connect")

	client, st, err := u.join(*base, func() { t.Log("allow this test with frog-cast pair on the instance") })
	if err != nil {
		t.Fatal(err)
	}
	u.openSession("fedora", client, st)
	s := u.session
	time.Sleep(2 * time.Second)
	s.tabs.Select(tabLibrary)
	snap("2-library")

	tree, err := s.client.LibraryTree()
	if err != nil || len(tree.Shows) == 0 {
		t.Fatalf("library: %v", err)
	}
	show := tree.Shows[0]
	s.library.openShow(show)
	snap("3-episodes")
	ep := show.Seasons[0].Episodes[0]
	s.showPlaySheet(ep.Path, show.Name+" · "+episodeTitle(ep))
	snap("4-play-sheet")
	closeOverlays(w)

	s.showPlaying()
	snap("5-playing")
	s.playing.setPolling(false)
	s.playing.show(&castapi.PlaybackState{Status: "PLAYING", MediaName: "Frieren - Beyond Journey's End · E01",
		DeviceURL: "local", CurrentTime: 312, Duration: 1440, Volume: 0.6})
	snap("5b-playing-active")
	if st := s.playing.state; st != nil && st.Status != "STOPPED" {
		s.showTracksSheet(st)
		snap("6-tracks")
		closeOverlays(w)
		s.showSubtitleSheet(st)
		snap("7-subtitles")
		closeOverlays(w)
	}

	s.tabs.Select(tabDownloads)
	snap("8-downloads")
	s.tabs.Select(tabManage)
	snap("9-manage")
	s.tabs.Select(tabLibrary)
	s.library.pages.back()
	s.library.pages.back()
	s.library.pages.push("History", s.history.content)
	s.history.show([]castapi.HistoryItem{
		{Path: "https://hlsjs.video-dev.org/demo/", Name: "hls.js demo", Timestamp: time.Now().Add(-2 * time.Hour).Format(time.RFC3339)},
		{Path: "/mnt/TV/Frieren/Season 1/S01E03.mkv", Name: "Frieren S01E03", Timestamp: time.Now().Add(-26 * time.Hour).Format(time.RFC3339)},
	})
	snap("12-history")
	s.library.pages.back()
	s.library.pages.push("Web page", s.web.content)
	s.web.link.SetText("https://www.example.test/film/sevimli-canavarlar-monsters-inc-2/")
	snap("10-web")
	// A page the instance has extracted before; reading its tracks is read-only.
	s.web.openPage("https://www.fullhdfilmizlesene.now/film/sevimli-canavarlar-monsters-inc-2/", nil)
	snap("11-cast-options")
	u.closeSession()
}

func closeOverlays(w fyne.Window) {
	for w.Canvas().Overlays().Top() != nil {
		w.Canvas().Overlays().Remove(w.Canvas().Overlays().Top())
	}
}

// TestRenderPlaying captures the Playing tab for a web page the instance has
// extracted, playing and then after the TV ended the session:
//
//	go test ./cmd/mobile -run RenderPlaying -args -shots DIR -base URL -page PAGE
func TestRenderPlaying(t *testing.T) {
	if *shots == "" || *base == "" || *page == "" {
		t.Skip("pass -shots, -base and -page to render")
	}
	a := test.NewTempApp(t)
	a.Settings().SetTheme(frogTheme{})
	w := test.NewWindow(nil)
	w.Resize(fyne.NewSize(390, 844))
	u := &ui{fyneApp: a, window: w}
	client, st, err := u.join(*base, func() { t.Log("allow this test with frog-cast pair on the instance") })
	if err != nil {
		t.Fatal(err)
	}
	u.openSession("fedora", client, st)
	s := u.session
	s.showPlaying()
	s.playing.setPolling(false)
	// Showing a state stands in for the poll; the tracks and downloads are read live.
	s.playing.stopPoll = make(chan struct{})
	state := castapi.PlaybackState{Status: "PAUSED", MediaPath: *page, MediaName: "Whiplash", DeviceURL: "192.168.1.101",
		CurrentTime: 3000, Duration: 6405, Volume: 0.07,
		Selection: &castapi.CastSelection{VideoTrack: 0, AudioTrack: 1, Quality: "5M", SubtitlePath: "none"}}
	s.playing.show(&state)
	time.Sleep(3 * time.Second)
	s.playing.show(&state)
	snap(t, w, "playing-active")
	state.Status = "STOPPED"
	s.playing.show(&state)
	snap(t, w, "playing-tv-slept")
	close(s.playing.stopPoll)
	s.playing.stopPoll = nil
	u.closeSession()
}

func snap(t *testing.T, w fyne.Window, name string) {
	t.Helper()
	time.Sleep(time.Second)
	f, err := os.Create(filepath.Join(*shots, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, w.Canvas().Capture()); err != nil {
		t.Fatal(err)
	}
}
