package remote

import (
	"context"
	"fmt"
	"frog-cast/pkg/extractor"
	"frog-cast/pkg/filehelper"
	"frog-cast/pkg/folders"
	"frog-cast/pkg/hls"
	"frog-cast/pkg/subtitles"
	u "net/url"
	"os"
	"path/filepath"
	"sync"
)

type RemoteManager struct {
	mu    sync.Mutex // guards items
	items map[string]*MediaManager
	Cache bool
}

type ExtractionData struct {
	URL         string
	Cookies     map[string]string
	Headers     map[string]string
	Title       string
	ManifestURL string
	// Subtitles are the VTT files the page loaded beside its stream.
	Subtitles []PageSubtitle
}

// PageSubtitle is a subtitle file kept in the page's cache folder.
type PageSubtitle struct {
	Label string
	File  string // name within the page's cache folder
}

// PageSubtitleContent is a subtitle a page loaded, as fetched.
type PageSubtitleContent struct {
	Label   string
	Content string
}

func (m *RemoteManager) GetDownloadStatus(url string, mediaType string, track int) (*DownloadStatusQeuryResponse, error) {
	media, err := m.GetMedia(url)
	if err != nil {
		return nil, err
	}
	status, err := media.GetDownloadStatus(mediaType, track)
	if err != nil {
		return nil, err
	}
	return status, nil
}

func (m *RemoteManager) StopDownload(url string, mediaType string, index int) error {
	media, err := m.GetMedia(url)
	if err != nil {
		return err
	}
	return media.StopDownload(mediaType, index)
}

func (m *RemoteManager) StartDownload(url string, mediaType string, index int) error {
	media, err := m.GetMedia(url)
	if err != nil {
		return err
	}
	return media.StartDownload(mediaType, index)
}

// NewManager creates a new remote manager
func NewManager(cache bool) *RemoteManager {
	return &RemoteManager{
		items: make(map[string]*MediaManager),
		Cache: cache,
	}
}

func (m *RemoteManager) StopAllAndClear() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, item := range m.items {
		err := item.StopAllAndClear()
		if err != nil {
			return err
		}
	}
	return nil
}

func (m *RemoteManager) GetMedia(url string) (*MediaManager, error) {
	parsed, err := u.Parse(url)
	if err != nil {
		return nil, err
	}
	m.mu.Lock()
	item, exists := m.items[url]
	m.mu.Unlock()
	if exists {
		return item, nil
	}
	extractionFile := extractionFile(url)
	extractionData, err := filehelper.ReadJson[ExtractionData](extractionFile)

	var manifest *hls.ManifestPlaylist
	if err != nil {
		extractionData, manifest, err = m.doExtraction(parsed)
		if err != nil {
			return nil, err
		}
	}

	if err != nil {
		return nil, err
	}

	if manifest == nil {
		bytes, err := os.ReadFile(hlsFile(url))
		if err != nil {
			return nil, err
		}
		manifest, err = hls.ParseManifest(string(bytes))
		if err != nil {
			return nil, err
		}
	}

	manifestUrl, err := u.Parse(extractionData.ManifestURL)
	if err != nil {
		return nil, err
	}
	mediaItem := NewMediaManager(
		url,
		folders.Video(url),
		extractionData.Title,
		manifestUrl,
		manifest,
		&FileDownloader{
			Cookies: extractionData.Cookies,
			Headers: extractionData.Headers,
		},
		m.Cache,
	)
	m.mu.Lock()
	defer m.mu.Unlock()
	if item, exists := m.items[url]; exists {
		return item, nil
	}
	m.items[url] = mediaItem
	return mediaItem, nil
}

// HasExtraction reports whether the page's stream is known without
// extracting it again.
func (m *RemoteManager) HasExtraction(pageURL string) bool {
	m.mu.Lock()
	_, exists := m.items[pageURL]
	m.mu.Unlock()
	return exists || filehelper.Exists(extractionFile(pageURL))
}

// PageSubtitlePath is where a page's subtitle file is kept.
func PageSubtitlePath(pageURL string, sub PageSubtitle) string {
	return filepath.Join(folders.Video(pageURL), sub.File)
}

// CachedExtraction returns the page's stored extraction and its manifest.
func (m *RemoteManager) CachedExtraction(pageURL string) (*ExtractionData, string, error) {
	data, err := filehelper.ReadJson[ExtractionData](extractionFile(pageURL))
	if err != nil {
		return nil, "", err
	}
	manifest, err := os.ReadFile(hlsFile(pageURL))
	if err != nil {
		return nil, "", err
	}
	return data, string(manifest), nil
}

// Seed stores an extraction made elsewhere (another instance's browser) as
// if this instance had extracted the page itself.
func (m *RemoteManager) Seed(data ExtractionData, manifest string, subtitles []PageSubtitleContent) error {
	if _, err := u.Parse(data.ManifestURL); err != nil || data.ManifestURL == "" {
		return fmt.Errorf("invalid manifest URL %q", data.ManifestURL)
	}
	if _, err := hls.ParseManifest(manifest); err != nil {
		return fmt.Errorf("invalid manifest: %w", err)
	}
	return m.store(&data, manifest, subtitles)
}

// Refresh extracts a page again, for links that no longer load.
func (m *RemoteManager) Refresh(pageURL string) error {
	parsed, err := u.Parse(pageURL)
	if err != nil {
		return err
	}
	_, _, err = m.doExtraction(parsed)
	return err
}

// CheckLinks reports why a page's stream no longer loads for the tracks a
// cast would play, or nil. A negative index leaves that kind out. A track
// that is fully downloaded needs no links. A page not extracted has none to
// check.
func (m *RemoteManager) CheckLinks(ctx context.Context, pageURL string, videoTrack, audioTrack int) error {
	if !m.HasExtraction(pageURL) {
		return nil
	}
	media, err := m.GetMedia(pageURL)
	if err != nil {
		return err
	}
	return media.Probe(ctx, videoTrack, audioTrack)
}

// store keeps a page's extraction. New links replace the page's old ones, and
// its downloaded segments stay for as long as they fit the new stream.
func (m *RemoteManager) store(data *ExtractionData, manifest string, subtitles []PageSubtitleContent) error {
	old, oldManifest, err := m.CachedExtraction(data.URL)
	if err == nil && (old.ManifestURL != data.ManifestURL || oldManifest != manifest) {
		m.close(data.URL)
		if err := retirePlaylists(data.URL, sameTracks(oldManifest, manifest)); err != nil {
			return err
		}
	}
	return storeExtraction(data, manifest, subtitles)
}

// close stops the page's downloads and drops it from memory.
func (m *RemoteManager) close(pageURL string) {
	m.mu.Lock()
	item := m.items[pageURL]
	delete(m.items, pageURL)
	m.mu.Unlock()
	if item != nil {
		for _, track := range item.tracks() {
			track.StopDownload()
		}
	}
}

// storeExtraction writes the per-page cache that GetMedia reads, with the
// page's subtitle files.
func storeExtraction(data *ExtractionData, manifest string, subtitles []PageSubtitleContent) error {
	if err := filehelper.WriteFile(hlsFile(data.URL), []byte(manifest)); err != nil {
		return err
	}
	data.Subtitles = nil
	for i, sub := range subtitles {
		stored := PageSubtitle{Label: sub.Label, File: fmt.Sprintf("page_subtitle_%d.vtt", i)}
		if err := filehelper.WriteFile(PageSubtitlePath(data.URL, stored), []byte(sub.Content)); err != nil {
			return err
		}
		data.Subtitles = append(data.Subtitles, stored)
	}
	return filehelper.WriteJson(extractionFile(data.URL), data)
}

// PageSubtitleNames names a page's stored subtitles by the language of their
// text, since pages often serve them under opaque tokens; the page's own name
// is kept when the language can't be told. Repeats are numbered: "English",
// "English 2".
func PageSubtitleNames(pageURL string, subs []PageSubtitle) []string {
	labels := make([]string, len(subs))
	seen := map[string]int{}
	for i, sub := range subs {
		content, _ := os.ReadFile(PageSubtitlePath(pageURL, sub))
		label := subtitles.Language(string(content))
		if label == "" {
			label = sub.Label
		}
		seen[label]++
		if n := seen[label]; n > 1 {
			label = fmt.Sprintf("%s %d", label, n)
		}
		labels[i] = label
	}
	return labels
}

func extractionFile(url string) string {
	return filepath.Join(folders.Video(url), "extraction.json")
}

func (m *RemoteManager) doExtraction(url *u.URL) (*ExtractionData, *hls.ManifestPlaylist, error) {
	extraction, err := extractor.Extract(url.String(), nil)
	if err != nil {
		return nil, nil, err
	}

	manifest, err := hls.ParseManifest(extraction.Manifest)
	if err != nil {
		return nil, nil, err
	}
	extractionData := &ExtractionData{
		URL:         url.String(),
		Cookies:     extraction.Cookies,
		Headers:     extraction.Headers,
		Title:       extraction.Title,
		ManifestURL: extraction.ManifestURL,
	}
	subtitles := make([]PageSubtitleContent, 0, len(extraction.Subtitles))
	for _, sub := range extraction.Subtitles {
		subtitles = append(subtitles, PageSubtitleContent{Label: sub.Label, Content: sub.Content})
	}
	if err := m.store(extractionData, extraction.Manifest, subtitles); err != nil {
		return nil, nil, err
	}
	return extractionData, manifest, nil
}

func hlsFile(url string) string {
	videoFolder := folders.Video(url)
	hlsFile := filepath.Join(videoFolder, "playlist.m3u8")
	return hlsFile
}
