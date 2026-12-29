// Package remote provides a LAN HTTP client and mDNS discovery for talking to
// a frog-cast instance's remote API. It is shared by the desktop app (to act
// as a controller for another instance) and the Fyne mobile companion app.
package castapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"frog-cast/pkg/options"
)

// ErrNeedsExtraction: the instance can't extract the page without a browser
// someone can see; extract it here, SendExtracted, then Play.
var ErrNeedsExtraction = errors.New("the page needs extracting in a visible browser")

type Client struct {
	Base  string
	Token string
	HTTP  *http.Client
}

// A machine that is off fails the dial at once; one that answers gets the time
// to look at a web page's site.
var transport = &http.Transport{DialContext: (&net.Dialer{Timeout: 5 * time.Second}).DialContext}

var (
	httpClient = &http.Client{Transport: transport, Timeout: 50 * time.Second}
	// slowClient waits for work on a whole video file.
	slowClient = &http.Client{Transport: transport, Timeout: 30 * time.Minute}
)

func New(base, token string) *Client {
	return &Client{
		Base:  base,
		Token: token,
		HTTP:  httpClient,
	}
}

func (c *Client) do(method, path string, body, out any) error {
	base := strings.TrimRight(strings.TrimSpace(c.Base), "/")
	if base == "" {
		return fmt.Errorf("remote base URL is required")
	}
	if !strings.HasPrefix(base, "http://") && !strings.HasPrefix(base, "https://") {
		base = "http://" + base
	}

	var reader *bytes.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(data)
	} else {
		reader = bytes.NewReader(nil)
	}

	req, err := http.NewRequest(method, base+path, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.Token != "" {
		req.Header.Set("X-Cast-Token", c.Token)
	}

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var er ErrorResponse
		if json.NewDecoder(resp.Body).Decode(&er) == nil && er.Error != "" {
			if er.NeedsExtraction {
				return fmt.Errorf("remote: %s: %w", er.Error, ErrNeedsExtraction)
			}
			if er.NeedsPairing {
				return ErrNotPaired
			}
			return fmt.Errorf("remote: %s", er.Error)
		}
		return fmt.Errorf("remote: status %s", resp.Status)
	}

	if out != nil {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			return fmt.Errorf("remote: decode response: %w", err)
		}
	}
	return nil
}

func (c *Client) Ping() (bool, error) {
	var resp PingResponse
	if err := c.do(http.MethodGet, "/ping", nil, &resp); err != nil {
		return false, err
	}
	return resp.OK, nil
}

// Name is what the instance calls itself, as discovery names it.
func (c *Client) Name() (string, error) {
	var resp PingResponse
	if err := c.do(http.MethodGet, "/ping", nil, &resp); err != nil {
		return "", err
	}
	if resp.Name == "" {
		return "", errors.New("the instance is too old to pair with; update Frog Cast there")
	}
	return resp.Name, nil
}

func (c *Client) Library() ([]LibraryItem, error) {
	var resp LibraryResponse
	if err := c.do(http.MethodGet, "/library", nil, &resp); err != nil {
		return nil, err
	}
	if resp.Items == nil {
		resp.Items = []LibraryItem{}
	}
	return resp.Items, nil
}

func (c *Client) Devices() ([]RemoteDevice, error) {
	var resp struct {
		Items []RemoteDevice `json:"items"`
	}
	if err := c.do(http.MethodGet, "/devices", nil, &resp); err != nil {
		return nil, err
	}
	if resp.Items == nil {
		resp.Items = []RemoteDevice{}
	}
	return resp.Items, nil
}

func (c *Client) State() (*PlaybackState, error) {
	var state PlaybackState
	if err := c.do(http.MethodGet, "/state", nil, &state); err != nil {
		return nil, err
	}
	return &state, nil
}

func (c *Client) Play(id, deviceIp string, opts PlayOptions) (*PlaybackState, error) {
	body := map[string]any{
		"id":           id,
		"deviceIp":     deviceIp,
		"videoTrack":   opts.VideoTrack,
		"audioTrack":   opts.AudioTrack,
		"subtitlePath": opts.SubtitlePath,
		"quality":      opts.Quality,
		"subtitle":     opts.Subtitle,
	}
	var resp PlayResponse
	if err := c.do(http.MethodPost, "/play", body, &resp); err != nil {
		return nil, err
	}
	return &resp.State, nil
}

func (c *Client) Control(action string, value float64) (*PlaybackState, error) {
	body := map[string]any{"action": action, "value": value}
	var resp PlayResponse
	if err := c.do(http.MethodPost, "/control", body, &resp); err != nil {
		return nil, err
	}
	return &resp.State, nil
}

func (c *Client) TrackInfo(id string) (*TrackDisplayInfo, error) {
	var info TrackDisplayInfo
	path := "/track-info?id=" + url.QueryEscape(id)
	if err := c.do(http.MethodGet, path, nil, &info); err != nil {
		return nil, err
	}
	return &info, nil
}

func (c *Client) AddTorrent(magnet string) error {
	return c.do(http.MethodPost, "/torrent/add", map[string]any{"magnet": magnet}, nil)
}

func (c *Client) Torrents() ([]TorrentStatus, error) {
	var resp struct {
		Items []TorrentStatus `json:"items"`
	}
	if err := c.do(http.MethodGet, "/torrents", nil, &resp); err != nil {
		return nil, err
	}
	if resp.Items == nil {
		resp.Items = []TorrentStatus{}
	}
	return resp.Items, nil
}

// DeleteTorrent removes one torrent from the instance's qBittorrent, with its
// files or without.
func (c *Client) DeleteTorrent(hash string, files bool) error {
	q := url.Values{"hash": {hash}, "files": {strconv.FormatBool(files)}}
	return c.do(http.MethodDelete, "/torrents?"+q.Encode(), nil, nil)
}

func (c *Client) LibraryTree() (*LibraryScanResult, error) {
	var result LibraryScanResult
	if err := c.do(http.MethodGet, "/library/tree", nil, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) Identify(result LibraryScanResult) (*LibraryScanResult, error) {
	var out LibraryScanResult
	if err := c.do(http.MethodPost, "/library/identify", result, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) OrganizePreview(result LibraryScanResult) ([]OrganizeMove, error) {
	var resp struct {
		Plan []OrganizeMove `json:"plan"`
	}
	if err := c.do(http.MethodPost, "/library/organize/preview", result, &resp); err != nil {
		return nil, err
	}
	if resp.Plan == nil {
		resp.Plan = []OrganizeMove{}
	}
	return resp.Plan, nil
}

func (c *Client) OrganizeExecute(plan []OrganizeMove) error {
	return c.do(http.MethodPost, "/library/organize/execute", map[string]any{"plan": plan}, nil)
}

func (c *Client) TranslateSeason(showName, seasonName string, episodePaths []string, language string) error {
	body := map[string]any{
		"showName":     showName,
		"seasonName":   seasonName,
		"episodePaths": episodePaths,
		"language":     language,
	}
	return c.do(http.MethodPost, "/library/translate-season", body, nil)
}

func (c *Client) SeasonStatus() (*SeasonTranslateProgress, error) {
	var status SeasonTranslateProgress
	if err := c.do(http.MethodGet, "/library/translate-season/status", nil, &status); err != nil {
		return nil, err
	}
	return &status, nil
}

func (c *Client) SeasonCancel() error {
	return c.do(http.MethodPost, "/library/translate-season/cancel", nil, nil)
}

func (c *Client) TranslateFile(id, language string) error {
	return c.do(http.MethodPost, "/translate", map[string]any{"id": id, "language": language}, nil)
}

func (c *Client) TranslateStatus() (*TranslateStatus, error) {
	var status TranslateStatus
	if err := c.do(http.MethodGet, "/translate-status", nil, &status); err != nil {
		return nil, err
	}
	return &status, nil
}

func (c *Client) UpdateSubtitle(opts options.SubtitleCastOptions) error {
	return c.do(http.MethodPost, "/subtitle", opts, nil)
}

// ChangeTracks switches the running cast's tracks, quality or subtitle source.
func (c *Client) ChangeTracks(change TrackChange) (*PlaybackState, error) {
	var resp PlayResponse
	if err := c.do(http.MethodPost, "/tracks", change, &resp); err != nil {
		return nil, err
	}
	return &resp.State, nil
}

// SendExtracted gives the instance a web page extracted on this side, and
// returns the page's tracks; cast it with Play.
func (c *Client) SendExtracted(page ExtractedPage) (*TrackDisplayInfo, error) {
	var info TrackDisplayInfo
	if err := c.do(http.MethodPost, "/extracted", page, &info); err != nil {
		return nil, err
	}
	return &info, nil
}

// SetDownload starts or stops downloading one track of a web page on the
// instance.
func (c *Client) SetDownload(req DownloadRequest) (*DownloadStatus, error) {
	var status DownloadStatus
	if err := c.do(http.MethodPost, "/download", req, &status); err != nil {
		return nil, err
	}
	return &status, nil
}

// Download reports one web page track's download on the instance.
func (c *Client) Download(pageURL, kind string, track int) (*DownloadStatus, error) {
	var status DownloadStatus
	q := url.Values{"url": {pageURL}, "type": {kind}, "track": {strconv.Itoa(track)}}
	if err := c.do(http.MethodGet, "/download?"+q.Encode(), nil, &status); err != nil {
		return nil, err
	}
	return &status, nil
}

// Films lists the films downloaded to the instance.
func (c *Client) Films() ([]Film, error) {
	var resp FilmsResponse
	if err := c.do(http.MethodGet, "/films", nil, &resp); err != nil {
		return nil, err
	}
	return resp.Items, nil
}

// SetFilmDownload continues or stops a film's download on the instance.
func (c *Client) SetFilmDownload(req FilmDownloadRequest) error {
	return c.do(http.MethodPost, "/films/download", req, nil)
}

// DeleteFilm deletes one downloaded film from the instance.
func (c *Client) DeleteFilm(pageURL string) error {
	return c.do(http.MethodDelete, "/films?"+url.Values{"url": {pageURL}}.Encode(), nil, nil)
}

// Settings reads the instance's settings.
func (c *Client) Settings() (*InstanceSettings, error) {
	var resp struct {
		Settings InstanceSettings `json:"settings"`
	}
	if err := c.do(http.MethodGet, "/settings", nil, &resp); err != nil {
		return nil, err
	}
	return &resp.Settings, nil
}

// UpdateSettings replaces the instance's settings.
func (c *Client) UpdateSettings(settings InstanceSettings) error {
	return c.do(http.MethodPost, "/settings", settings, nil)
}

// slow is the client for requests that read a whole video file.
func (c *Client) slow() *Client {
	return &Client{Base: c.Base, Token: c.Token, HTTP: slowClient}
}

// ExportSubtitles writes a media file's embedded subtitles beside it.
func (c *Client) ExportSubtitles(id string) error {
	return c.slow().do(http.MethodPost, "/subtitles/export", map[string]any{"id": id}, nil)
}

// SendSubtitleFile gives the instance a subtitle file for a media item and
// returns its path there.
func (c *Client) SendSubtitleFile(file SubtitleFile) (string, error) {
	var resp struct {
		Path string `json:"path"`
	}
	err := c.do(http.MethodPost, "/subtitles/file", file, &resp)
	return resp.Path, err
}

// TranslateCancel stops the instance's running translation.
func (c *Client) TranslateCancel() error {
	return c.do(http.MethodPost, "/translate/cancel", nil, nil)
}

// TranslationPrompt is the prompt that translates a media item's subtitles.
func (c *Client) TranslationPrompt(id, language string) (string, error) {
	var resp struct {
		Prompt string `json:"prompt"`
	}
	err := c.slow().do(http.MethodPost, "/translate/prompt", TranslationAnswer{ID: id, Language: language}, &resp)
	return resp.Prompt, err
}

// SendTranslation stores a model's answer to the prompt as subtitles and
// returns their paths on the instance.
func (c *Client) SendTranslation(answer TranslationAnswer) ([]string, error) {
	var resp struct {
		Files []string `json:"files"`
	}
	err := c.slow().do(http.MethodPost, "/translate/answer", answer, &resp)
	return resp.Files, err
}

// History lists what the instance has cast, newest first.
func (c *Client) History() ([]HistoryItem, error) {
	var resp HistoryResponse
	if err := c.do(http.MethodGet, "/history", nil, &resp); err != nil {
		return nil, err
	}
	return resp.Items, nil
}

// RemoveHistory removes one entry from the instance's history; "" clears it.
func (c *Client) RemoveHistory(path string) error {
	q := ""
	if path != "" {
		q = "?" + url.Values{"path": {path}}.Encode()
	}
	return c.do(http.MethodDelete, "/history"+q, nil, nil)
}

// CacheStats reports the instance's media cache.
func (c *Client) CacheStats() (*CacheStats, error) {
	var stats CacheStats
	if err := c.do(http.MethodGet, "/cache", nil, &stats); err != nil {
		return nil, err
	}
	return &stats, nil
}

// ClearCache clears part of the instance's media cache (CacheTranscoded,
// CacheVideo or CacheAll) and reports what is left.
func (c *Client) ClearCache(part string) (*CacheStats, error) {
	var stats CacheStats
	if err := c.do(http.MethodPost, "/cache", CacheClearRequest{Clear: part}, &stats); err != nil {
		return nil, err
	}
	return &stats, nil
}
