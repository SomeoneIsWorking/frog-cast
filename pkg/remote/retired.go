package remote

import (
	"errors"
	"io/fs"
	"math"
	"os"
	"path/filepath"

	"frog-cast/pkg/folders"
	"frog-cast/pkg/hls"
)

const (
	trackPlaylist = "playlist.m3u8"
	// retiredPlaylist is a track's playlist from before its page's links were
	// renewed, kept to tell whether the segments on disk fit the new one.
	retiredPlaylist = "playlist_old.m3u8"
)

// retirePlaylists sets a page's track playlists aside, since their links no
// longer load. When the page offers other tracks than before, the track
// folders no longer mean the same tracks, and their segments go.
func retirePlaylists(pageURL string, sameTracks bool) error {
	dirs, err := trackFolders(folders.Video(pageURL))
	if err != nil {
		return err
	}
	for _, dir := range dirs {
		if !sameTracks {
			err = os.RemoveAll(dir.path)
		} else {
			err = os.Rename(filepath.Join(dir.path, trackPlaylist), filepath.Join(dir.path, retiredPlaylist))
		}
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

// settleRetired drops the segments cut differently from the track's new
// playlist, then forgets the retired one.
func settleRetired(folder string, current *hls.TrackPlaylist) error {
	path := filepath.Join(folder, retiredPlaylist)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	old, err := hls.ParseTrackPlaylist(string(data))
	if err != nil || !sameSegments(old, current) {
		if err := deleteSegments(folder); err != nil {
			return err
		}
	}
	return os.Remove(path)
}

func sameSegments(a, b *hls.TrackPlaylist) bool {
	if len(a.Segments) != len(b.Segments) {
		return false
	}
	for i := range a.Segments {
		if math.Abs(a.Segments[i].Duration-b.Segments[i].Duration) > 0.01 {
			return false
		}
	}
	return true
}

// sameTracks reports whether two manifests of a page list the same tracks in
// the same order; only their links may differ.
func sameTracks(a, b string) bool {
	old, err := hls.ParseManifest(a)
	if err != nil {
		return false
	}
	current, err := hls.ParseManifest(b)
	if err != nil || len(old.VideoTracks) != len(current.VideoTracks) || len(old.AudioTracks) != len(current.AudioTracks) {
		return false
	}
	for i, v := range old.VideoTracks {
		if w := current.VideoTracks[i]; v.Resolution != w.Resolution || v.Codecs != w.Codecs || v.Bandwidth != w.Bandwidth {
			return false
		}
	}
	for i, v := range old.AudioTracks {
		if w := current.AudioTracks[i]; v.Name != w.Name || v.Language != w.Language {
			return false
		}
	}
	return true
}
