package remote

import (
	"context"
	"fmt"
	"frog-cast/pkg/events"
	"frog-cast/pkg/hls"
	"maps"
	"net/url"
	"path/filepath"
	"slices"
	"sync"
)

type MediaManager struct {
	URL            string
	Title          string
	mu             sync.Mutex // guards items
	items          map[string]*TrackManager
	FileDownloader *FileDownloader
	Manifest       *hls.ManifestPlaylist
	ManifestURL    *url.URL
	RootDir        string
	Cache          bool
}

// tracks are the tracks opened so far.
func (this *MediaManager) tracks() []*TrackManager {
	this.mu.Lock()
	defer this.mu.Unlock()
	return slices.Collect(maps.Values(this.items))
}

// opened is a track if it was opened already.
func (this *MediaManager) opened(key string) *TrackManager {
	this.mu.Lock()
	defer this.mu.Unlock()
	return this.items[key]
}

func (this *MediaManager) StartDownload(mediaType string, index int) error {
	trackManager, err := this.GetTrack(context.Background(), mediaType, index)
	if err != nil {
		return err
	}
	return trackManager.StartDownload()
}

func (this *MediaManager) StopDownload(mediaType string, index int) error {
	trackManager, err := this.GetTrack(context.Background(), mediaType, index)
	if err != nil {
		return err
	}
	return trackManager.StopDownload()
}

func (this *MediaManager) GetDownloadStatus(mediaType string, track int) (*DownloadStatusQeuryResponse, error) {
	trackManager, err := this.GetTrack(context.Background(), mediaType, track)
	if err != nil {
		return nil, err
	}
	status := trackManager.GetDownloadStatus()
	return status, nil
}

func (this *MediaManager) StopAllAndClear() error {
	for _, item := range this.tracks() {
		err := item.StopAndClear()
		if err != nil {
			return err
		}
	}
	return nil
}

// Probe checks that the video and audio tracks can still be fetched, for
// whatever isn't on disk yet. A negative index leaves that kind out.
func (this *MediaManager) Probe(ctx context.Context, videoTrack, audioTrack int) error {
	tracks := []struct {
		kind  string
		index int
	}{{"video", videoTrack}}
	if len(this.Manifest.AudioTracks) > 0 {
		tracks = append(tracks, struct {
			kind  string
			index int
		}{"audio", audioTrack})
	}
	for _, t := range tracks {
		if t.index < 0 {
			continue
		}
		track, err := this.GetTrack(ctx, t.kind, t.index)
		if err != nil {
			return err
		}
		if err := track.probe(ctx); err != nil {
			return fmt.Errorf("%s track: %w", t.kind, err)
		}
	}
	return nil
}

func (this *MediaManager) GetDuration(videoTrack int) float64 {
	trackManager, err := this.GetTrack(context.Background(), "video", videoTrack)
	if err != nil {
		return 0
	}
	return trackManager.GetDuration()
}

func NewMediaManager(
	url string,
	rootDir string,
	title string,
	manifestUrl *url.URL,
	manifest *hls.ManifestPlaylist,
	fileDownloader *FileDownloader,
	cache bool,
) *MediaManager {
	return &MediaManager{
		URL:            url,
		RootDir:        rootDir,
		items:          make(map[string]*TrackManager),
		FileDownloader: fileDownloader,
		Manifest:       manifest,
		ManifestURL:    manifestUrl,
		Title:          title,
		Cache:          cache,
	}
}

func (this *MediaManager) GetTrack(
	ctx context.Context,
	trackType string,
	trackIndex int,
) (*TrackManager, error) {
	key := fmt.Sprintf("%s_%d", trackType, trackIndex)
	if item := this.opened(key); item != nil {
		return item, nil
	}

	trackResolver := this.createTrackResolver(trackType, trackIndex)

	trackManifest, trackURL, err := trackResolver.GetPlaylist(ctx)
	if err != nil {
		return nil, err
	}

	cacheChannel := make(chan int)

	trackManager := NewTrackManager(
		*this.FileDownloader,
		trackManifest,
		trackURL,
		filepath.Join(this.RootDir, key),
		this.Cache,
		trackType,
		trackIndex,
		filepath.Join(this.RootDir, key),
		cacheChannel,
	)

	this.mu.Lock()
	defer this.mu.Unlock()
	if item, exists := this.items[key]; exists {
		return item, nil
	}
	go func() {
		for range cacheChannel {
			status := trackManager.GetDownloadStatus()
			events.Emit("download:progress", &DownloadStatus{
				Status:    status.Status,
				Segments:  status.Segments,
				URL:       this.URL,
				MediaType: trackType,
				Track:     trackIndex,
			})
		}
	}()
	this.items[key] = trackManager
	return trackManager, nil
}

func (this *MediaManager) createTrackResolver(trackType string, trackIndex int) *TrackResolver {
	trackResolver := &TrackResolver{
		Manifest:         this.Manifest,
		ManifestURL:      this.ManifestURL,
		TrackType:        trackType,
		TrackIndex:       trackIndex,
		StorageDirectory: filepath.Join(this.RootDir, fmt.Sprintf("%s_%d", trackType, trackIndex)),
		FileDownloader:   this.FileDownloader,
	}
	return trackResolver
}
