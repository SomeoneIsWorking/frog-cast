package remote

import (
	"context"
	stderrors "errors"
	"fmt"
	"frog-cast/pkg/filehelper"
	"frog-cast/pkg/hls"
	"frog-cast/pkg/mix"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/pkg/errors"
)

var (
	errCleared   = stderrors.New("the downloaded segments were deleted meanwhile")
	errDiscarded = stderrors.New("the film was deleted")
)

type TrackManager struct {
	FileDownloader     FileDownloader
	cacheChannel       chan int
	Manifest           *hls.TrackPlaylist
	ManifestURL        *url.URL
	Folder             string
	Cache              bool
	TrackType          string
	TrackIndex         int
	StorageDirectory   string
	DownloadStatus     string
	DownloadedSegments []bool
	cancelDownload     context.CancelFunc

	initMu   sync.Mutex
	initData []byte

	// fetchMu guards fetching, the read-ahead window, DownloadedSegments,
	// DownloadStatus, cancelDownload, cleared and discarded.
	fetchMu sync.Mutex
	// cleared counts the times the stored segments were deleted: a segment
	// requested before the last one is not stored.
	cleared int
	// discarded: the film was deleted, so nothing is stored any more.
	discarded    bool
	fetching     map[int]*segmentFetch
	aheadFrom    int
	aheadRunning bool
}

type DownloadStatusQeuryResponse struct {
	Status   string
	Segments []bool
}

func (this *TrackManager) StopDownload() error {
	this.fetchMu.Lock()
	if this.DownloadStatus == "INPROGRESS" {
		this.DownloadStatus = "STOPPED"
	}
	this.cancelLocked()
	this.fetchMu.Unlock()
	this.statusUpdate()
	return nil
}

// cancelLocked ends a running download. Called with fetchMu held.
func (this *TrackManager) cancelLocked() {
	if this.cancelDownload != nil {
		this.cancelDownload()
		this.cancelDownload = nil
	}
}

func (this *TrackManager) StartDownload() error {
	this.fetchMu.Lock()
	if this.discarded {
		this.fetchMu.Unlock()
		return errDiscarded
	}
	if this.DownloadStatus == "INPROGRESS" {
		this.fetchMu.Unlock()
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	this.cancelDownload = cancel
	this.DownloadStatus = "INPROGRESS"
	this.fetchMu.Unlock()
	this.statusUpdate()

	go func() {
		defer cancel()
		status := "COMPLETED"
		for i := range this.Manifest.Segments {
			if ctx.Err() != nil {
				return
			}
			if _, err := this.GetSegment(ctx, i); err != nil {
				status = "ERROR"
				break
			}
		}
		this.fetchMu.Lock()
		// A stopped or cleared download no longer owns the status.
		if ctx.Err() == nil {
			this.DownloadStatus = status
		}
		this.fetchMu.Unlock()
		this.statusUpdate()
	}()

	return nil
}

func (this *TrackManager) GetDownloadStatus() *DownloadStatusQeuryResponse {
	this.fetchMu.Lock()
	defer this.fetchMu.Unlock()
	return &DownloadStatusQeuryResponse{
		Status:   this.DownloadStatus,
		Segments: slices.Clone(this.DownloadedSegments),
	}
}

// StopAndClear deletes the track's segments and keeps its playlist.
func (this *TrackManager) StopAndClear() error {
	this.fetchMu.Lock()
	err := this.clearLocked()
	this.fetchMu.Unlock()
	this.statusUpdate()
	return err
}

func (this *TrackManager) clearLocked() error {
	this.cancelLocked()
	this.cleared++
	this.DownloadedSegments = make([]bool, len(this.Manifest.Segments))
	this.DownloadStatus = "IDLE"
	return deleteSegments(this.Folder)
}

// discard ends the track for good: its film is being deleted.
func (this *TrackManager) discard() {
	this.fetchMu.Lock()
	this.cancelLocked()
	this.discarded = true
	this.fetchMu.Unlock()
}

// deleteSegments empties a track's folder but for its playlists.
func deleteSegments(folder string) error {
	files, err := filepath.Glob(filepath.Join(folder, "segment_*"))
	if err != nil {
		return err
	}
	var failed []error
	for _, file := range files {
		if err := os.Remove(file); err != nil && !os.IsNotExist(err) {
			failed = append(failed, err)
		}
	}
	return stderrors.Join(failed...)
}

func (this *TrackManager) GetDuration() float64 {
	var totalDuration float64
	for _, segment := range this.Manifest.Segments {
		totalDuration += segment.Duration
	}
	return totalDuration
}

func NewTrackManager(
	fileDownloader FileDownloader,
	manifest *hls.TrackPlaylist,
	manifestURL *url.URL,
	folder string,
	cache bool,
	trackType string,
	trackIndex int,
	storageDirectory string,
	cacheChannel chan int,
) *TrackManager {
	downloaded := computeDownloadedSegments(folder, len(manifest.Segments))
	status := "IDLE"
	allDownloaded := true
	for _, d := range downloaded {
		if !d {
			allDownloaded = false
			break
		}
	}
	if allDownloaded {
		status = "COMPLETED"
	}

	return &TrackManager{
		FileDownloader:     fileDownloader,
		Manifest:           manifest,
		ManifestURL:        manifestURL,
		Folder:             folder,
		Cache:              cache,
		TrackType:          trackType,
		TrackIndex:         trackIndex,
		StorageDirectory:   storageDirectory,
		DownloadedSegments: downloaded,
		cacheChannel:       cacheChannel,
		DownloadStatus:     status,
	}
}

func computeDownloadedSegments(folder string, total int) []bool {
	downloaded := make([]bool, total)
	for i := range total {
		segmentPath := getSegmentPath(folder, i)
		if filehelper.Exists(segmentPath) {
			downloaded[i] = true
		}
	}
	return downloaded
}

func (this *TrackManager) downloadSegment(ctx context.Context, segmentIndex int) ([]byte, error) {
	url, err := this.resolveSegmentURL(segmentIndex)
	if err != nil {
		return nil, errors.Wrapf(err, "failed to resolve segment URL for index: %d", segmentIndex)
	}
	data, err := this.FileDownloader.DownloadFile(ctx, url)
	if err != nil {
		return nil, errors.Wrapf(err, "failed to download segment: %s", url)
	}

	// Fragmented-MP4 tracks keep the codec setup in a separate init segment
	// (#EXT-X-MAP). A media segment alone can't be decoded, so prepend the
	// init segment to make every stored segment self-contained for ffmpeg.
	initData, err := this.getInitSegment(ctx)
	if err != nil {
		return nil, err
	}
	if initData != nil {
		data = append(append(make([]byte, 0, len(initData)+len(data)), initData...), data...)
	}

	return data, nil
}

// getInitSegment downloads (once) and returns the track's #EXT-X-MAP init
// segment, or nil when the track has none (MPEG-TS segments).
func (this *TrackManager) getInitSegment(ctx context.Context) ([]byte, error) {
	m := this.Manifest.Map
	if m == nil || m.URI == "" {
		return nil, nil
	}
	this.initMu.Lock()
	defer this.initMu.Unlock()
	if this.initData != nil {
		return this.initData, nil
	}
	ref, err := url.Parse(m.URI)
	if err != nil {
		return nil, errors.Wrapf(err, "invalid init segment URI: %s", m.URI)
	}
	initURL := this.ManifestURL.ResolveReference(ref)
	data, err := this.FileDownloader.DownloadFile(ctx, initURL)
	if err != nil {
		return nil, errors.Wrapf(err, "failed to download init segment: %s", initURL)
	}
	if br := m.ByteRange; br != nil {
		if br.Offset < 0 || br.Offset+br.Length > int64(len(data)) {
			return nil, fmt.Errorf("init segment byte range %d@%d out of bounds (%d bytes)", br.Length, br.Offset, len(data))
		}
		data = data[br.Offset : br.Offset+br.Length]
	}
	this.initData = data
	return data, nil
}

// probe checks that the first segment not yet on disk still downloads.
func (this *TrackManager) probe(ctx context.Context) error {
	for i, done := range this.GetDownloadStatus().Segments {
		if done {
			continue
		}
		url, err := this.resolveSegmentURL(i)
		if err != nil {
			return err
		}
		return this.FileDownloader.Probe(ctx, url)
	}
	return nil
}

func (this *TrackManager) resolveSegmentURL(segmentIndex int) (*url.URL, error) {
	segment := this.Manifest.Segments[segmentIndex]
	resolvedUrl := this.ManifestURL.ResolveReference(segment.URI)
	return resolvedUrl, nil
}

func (this *TrackManager) GetSegment(ctx context.Context, segmentIndex int) (*mix.FileOrBuffer, error) {
	cachePath := getSegmentPath(this.Folder, segmentIndex)

	if _, err := os.Stat(cachePath); err == nil {
		return mix.File(cachePath), nil
	}

	if !this.Cache {
		data, err := this.downloadSegment(ctx, segmentIndex)
		if err != nil {
			return nil, err
		}
		return mix.Buffer(data), nil
	}

	if err := this.fetchToCache(ctx, segmentIndex); err != nil {
		return nil, err
	}
	return mix.File(cachePath), nil
}

func (this *TrackManager) statusUpdate() {
	select {
	case this.cacheChannel <- 0:
	default:
	}
}

func getSegmentPath(folder string, segmentIndex int) string {
	return filepath.Join(folder, fmt.Sprintf("segment_%d_raw.ts", segmentIndex))
}
