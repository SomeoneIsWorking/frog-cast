package remote

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"frog-cast/pkg/filehelper"
	"frog-cast/pkg/folders"
	"frog-cast/pkg/hls"
)

// Film is a web page with something downloaded, as its folder has it.
type Film struct {
	URL      string
	Title    string
	Size     int64 // bytes on disk, transcodes included
	LastUsed time.Time
	// Video and Audio are the tracks downloaded furthest. Audio is nil when
	// the page has no separate audio tracks.
	Video *FilmTrack
	Audio *FilmTrack
	// Status is INPROGRESS, COMPLETED, ERROR or STOPPED.
	Status string
}

// FilmTrack is how much of one track is on disk. Total is 0 when nothing of
// it was fetched yet.
type FilmTrack struct {
	Index  int
	Done   int
	Total  int
	status string // of its download, when it was opened since start
}

func (t FilmTrack) complete() bool { return t.Total > 0 && t.Done == t.Total }

// Films lists the downloaded films, last used first. The folders are the only
// record, so a film stays listed until its folder goes.
func (m *RemoteManager) Films() ([]Film, error) {
	names, err := folders.Films()
	if err != nil {
		return nil, err
	}
	films := []Film{}
	for _, name := range names {
		film, err := m.film(filepath.Join(folders.Cache(), name))
		if errors.Is(err, fs.ErrNotExist) {
			continue // a local file's transcodes, or deleted meanwhile
		}
		if err != nil {
			return nil, err
		}
		if film != nil {
			films = append(films, *film)
		}
	}
	slices.SortFunc(films, func(a, b Film) int { return b.LastUsed.Compare(a.LastUsed) })
	return films, nil
}

// Film is one page's downloads, or nil when nothing of it is downloaded.
func (m *RemoteManager) Film(pageURL string) (*Film, error) {
	film, err := m.film(folders.Video(pageURL))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return film, err
}

func (m *RemoteManager) film(folder string) (*Film, error) {
	data, err := filehelper.ReadJson[ExtractionData](filepath.Join(folder, "extraction.json"))
	if err != nil {
		return nil, err
	}
	dirs, err := trackFolders(folder)
	if err != nil {
		return nil, err
	}
	m.mu.Lock()
	media := m.items[data.URL]
	m.mu.Unlock()

	film := &Film{URL: data.URL, Title: data.Title, Status: "STOPPED"}
	for _, dir := range dirs {
		track, err := readTrack(dir)
		if err != nil {
			return nil, err
		}
		if media != nil {
			if open := media.opened(filepath.Base(dir.path)); open != nil {
				track.status = open.GetDownloadStatus().Status
			}
		}
		if track.Done == 0 && track.status != "INPROGRESS" {
			continue
		}
		if dir.kind == "video" {
			film.Video = further(film.Video, track)
		} else {
			film.Audio = further(film.Audio, track)
		}
	}
	if film.Video == nil && film.Audio == nil {
		return nil, nil
	}

	manifest, err := os.ReadFile(filepath.Join(folder, "playlist.m3u8"))
	if err != nil {
		return nil, err
	}
	master, err := hls.ParseManifest(string(manifest))
	if err != nil {
		return nil, err
	}
	if film.Video == nil {
		film.Video = &FilmTrack{}
	}
	if film.Audio == nil && len(master.AudioTracks) > 0 {
		film.Audio = &FilmTrack{}
	}
	film.Status = film.status()
	film.Size, film.LastUsed, err = folders.Usage(folder)
	return film, err
}

func (f *Film) status() string {
	tracks := []*FilmTrack{f.Video}
	if f.Audio != nil {
		tracks = append(tracks, f.Audio)
	}
	is := func(status string) bool {
		return slices.ContainsFunc(tracks, func(t *FilmTrack) bool { return t.status == status })
	}
	switch {
	case is("INPROGRESS"):
		return "INPROGRESS"
	case !slices.ContainsFunc(tracks, func(t *FilmTrack) bool { return !t.complete() }):
		return "COMPLETED"
	case is("ERROR"):
		return "ERROR"
	default:
		return "STOPPED"
	}
}

// further is the track being downloaded, else the one with the larger share
// on disk.
func further(a *FilmTrack, b FilmTrack) *FilmTrack {
	switch {
	case a == nil:
		return &b
	case (a.status == "INPROGRESS") != (b.status == "INPROGRESS"):
		if b.status == "INPROGRESS" {
			return &b
		}
		return a
	case b.Done*a.Total > a.Done*b.Total:
		return &b
	default:
		return a
	}
}

// Delete removes a film's folder and everything known about the page. A
// segment still arriving is not stored.
func (m *RemoteManager) Delete(folder string) error {
	m.mu.Lock()
	var open *MediaManager
	for url, item := range m.items {
		if item.RootDir == folder {
			open = item
			delete(m.items, url)
		}
	}
	m.mu.Unlock()
	if open != nil {
		for _, track := range open.tracks() {
			track.discard()
		}
	}
	return os.RemoveAll(folder)
}

// Downloading reports whether a film's folder is being downloaded into.
func (m *RemoteManager) Downloading(folder string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, item := range m.items {
		if item.RootDir != folder {
			continue
		}
		for _, track := range item.tracks() {
			if track.GetDownloadStatus().Status == "INPROGRESS" {
				return true
			}
		}
	}
	return false
}

// trackFolder is a film's folder for one track, "video_0" or "audio_2".
type trackFolder struct {
	path  string
	kind  string
	index int
}

func trackFolders(film string) ([]trackFolder, error) {
	entries, err := os.ReadDir(film)
	if err != nil {
		return nil, err
	}
	var out []trackFolder
	for _, entry := range entries {
		kind, number, ok := strings.Cut(entry.Name(), "_")
		index, err := strconv.Atoi(number)
		if !ok || err != nil || !entry.IsDir() || (kind != "video" && kind != "audio") {
			continue
		}
		out = append(out, trackFolder{path: filepath.Join(film, entry.Name()), kind: kind, index: index})
	}
	return out, nil
}

func readTrack(dir trackFolder) (FilmTrack, error) {
	track := FilmTrack{Index: dir.index}
	data, err := os.ReadFile(filepath.Join(dir.path, trackPlaylist))
	if errors.Is(err, fs.ErrNotExist) {
		data, err = os.ReadFile(filepath.Join(dir.path, retiredPlaylist))
	}
	if errors.Is(err, fs.ErrNotExist) {
		return track, nil
	}
	if err != nil {
		return track, err
	}
	playlist, err := hls.ParseTrackPlaylist(string(data))
	if err != nil {
		return track, err
	}
	track.Total = len(playlist.Segments)
	for _, done := range computeDownloadedSegments(dir.path, track.Total) {
		if done {
			track.Done++
		}
	}
	return track, nil
}
