package castapi

import "frog-cast/pkg/options"

// CastInstance is a frog-cast instance discovered on the LAN over mDNS.
type CastInstance struct {
	Name string `json:"name"`
	Host string `json:"host"`
	Port int    `json:"port"`
	URL  string `json:"url"`
	// Token is this device's key for the instance, once it asked to pair.
	Token string `json:"token"`
}

// RemoteDevice is a cast target reported by a remote instance's /devices.
type RemoteDevice struct {
	Name string `json:"name"`
	Host string `json:"host"`
	Port int    `json:"port"`
	UUID string `json:"uuid"`
}

// PlayOptions is the optional track/subtitle/quality selection accepted by
// the remote /play and /play-url endpoints.
type PlayOptions struct {
	VideoTrack   int     `json:"videoTrack"`
	AudioTrack   int     `json:"audioTrack"`
	SubtitlePath string  `json:"subtitlePath"` // "" or "none" = no subtitle
	Quality      *string `json:"quality"`      // nil = the instance's default; "" = Original
	// Subtitle is the starting controller's subtitle style; nil uses the
	// casting instance's settings.
	Subtitle *SubtitleStyle `json:"subtitle,omitempty"`
}

// SubtitleStyle is a controller's default subtitle look for casts it starts.
type SubtitleStyle struct {
	FontSize int  `json:"fontSize"`
	Bold     bool `json:"bold"`
	Italic   bool `json:"italic"`
	BurnIn   bool `json:"burnIn"`
}

type LibraryItem struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Path     string `json:"path"`
	Duration int    `json:"duration,omitempty"`
}

type PlaybackState struct {
	Status      string  `json:"status"`
	MediaPath   string  `json:"mediaPath"`
	MediaName   string  `json:"mediaName"`
	DeviceURL   string  `json:"deviceUrl"`
	DeviceName  string  `json:"deviceName"`
	CurrentTime float64 `json:"currentTime"`
	Duration    float64 `json:"duration"`
	Volume      float64 `json:"volume"`
	Muted       bool    `json:"muted"`
	// Selection is what the current cast plays. Older instances omit it, and
	// a client treats a missing selection as unknown.
	Selection *CastSelection `json:"selection,omitempty"`
}

// TrackChange is the body of POST /tracks: the parts of a running cast's
// selection to switch. A nil field keeps the current choice.
type TrackChange struct {
	VideoTrack   *int    `json:"videoTrack,omitempty"`
	AudioTrack   *int    `json:"audioTrack,omitempty"`
	Quality      *string `json:"quality,omitempty"`
	SubtitlePath *string `json:"subtitlePath,omitempty"`
}

// CastSelection is the track, quality and subtitle choice of a running cast.
type CastSelection struct {
	VideoTrack   int     `json:"videoTrack"`
	AudioTrack   int     `json:"audioTrack"`
	Quality      string  `json:"quality"`
	SubtitlePath string  `json:"subtitlePath"`
	FontSize     int     `json:"fontSize"`
	Bold         bool    `json:"bold"`
	Italic       bool    `json:"italic"`
	DelaySeconds float64 `json:"delaySeconds"`
	BurnIn       bool    `json:"burnIn"`
	// IgnoreClosedCaptions drops closed-caption cues from the subtitles.
	IgnoreClosedCaptions bool `json:"ignoreClosedCaptions"`
}

type SubtitleDisplayItem struct {
	Path  string
	Label string
}

type AudioTracksDisplayItem struct {
	Index int
	// Language is the track's display name (HLS NAME, else LANGUAGE); the
	// field keeps its name for clients already installed.
	Language string
}

type VideoTrackDisplayItem struct {
	Index      int
	Codecs     string
	Resolution string
}

type TrackDisplayInfo struct {
	VideoTracks    []VideoTrackDisplayItem
	AudioTracks    []AudioTracksDisplayItem
	SubtitleTracks []SubtitleDisplayItem
	Path           string
	NearSubtitle   string
}

type QualityOption struct {
	Label   string
	Key     string
	Default bool
}

type TorrentStatus struct {
	Hash        string  `json:"hash"`
	Name        string  `json:"name"`
	Progress    float64 `json:"progress"`
	State       string  `json:"state"`
	DlSpeed     int64   `json:"dlspeed"`
	Eta         int64   `json:"eta"`
	Size        int64   `json:"size"`
	ContentPath string  `json:"content_path"`
	SavePath    string  `json:"save_path"`
}

type LibraryEpisode struct {
	Path         string `json:"path"`
	Name         string `json:"name"`
	Season       int    `json:"season"`
	Episode      int    `json:"episode"`
	HasSubtitles bool   `json:"hasSubtitles"`
	Translated   bool   `json:"translated"`
	EpisodeName  string `json:"episodeName"`
	Identified   bool   `json:"identified"`
}

type LibrarySeason struct {
	Name     string           `json:"name"`
	Number   int              `json:"number"`
	Episodes []LibraryEpisode `json:"episodes"`
}

type LibraryShow struct {
	Name       string          `json:"name"`
	Path       string          `json:"path"`
	Seasons    []LibrarySeason `json:"seasons"`
	TMDBID     int             `json:"tmdbId"`
	IMDBID     string          `json:"imdbId"`
	Year       int             `json:"year"`
	Identified bool            `json:"identified"`
}

type LibraryScanResult struct {
	RootPath string        `json:"rootPath"`
	Shows    []LibraryShow `json:"shows"`
}

type OrganizeMove struct {
	SrcVideo    string `json:"srcVideo"`
	DstVideo    string `json:"dstVideo"`
	SrcSubDir   string `json:"srcSubDir"`
	DstSubDir   string `json:"dstSubDir"`
	Description string `json:"description"`
}

type LibraryIdentifyProgress struct {
	Total    int    `json:"total"`
	Current  int    `json:"current"`
	ShowName string `json:"showName"`
	Status   string `json:"status"`
	Message  string `json:"message"`
}

type SeasonTranslateProgress struct {
	ShowName       string `json:"showName"`
	SeasonName     string `json:"seasonName"`
	TargetLanguage string `json:"targetLanguage"`
	TotalEpisodes  int    `json:"totalEpisodes"`
	CurrentEpisode int    `json:"currentEpisode"`
	Status         string `json:"status"`
	Message        string `json:"message"`
}

type TranslateStatus struct {
	InProgress bool     `json:"inProgress"`
	Language   string   `json:"language"`
	Files      []string `json:"files"`
	Error      string   `json:"error"`
	// Stream is the model's output so far.
	Stream string `json:"stream"`
}

// InstanceSettings are the settings of an instance that a controller can read
// and change.
type InstanceSettings struct {
	SubtitleBurnIn             bool   `json:"subtitleBurnIn"`
	IgnoreClosedCaptions       bool   `json:"ignoreClosedCaptions"`
	SubtitleFontSize           int    `json:"subtitleFontSize"`
	SubtitleBold               bool   `json:"subtitleBold"`
	SubtitleItalic             bool   `json:"subtitleItalic"`
	DefaultTranslationLanguage string `json:"defaultTranslationLanguage"`
	TranslatePromptTemplate    string `json:"translatePromptTemplate"`
	MaxSubtitleSamples         int    `json:"maxSubtitleSamples"`
	DefaultQuality             string `json:"defaultQuality"`
	MaxOutputWidth             int    `json:"maxOutputWidth"`
	NoTranscodeCache           bool   `json:"noTranscodeCache"`
	// DeleteUnusedDays is after how many days a film neither cast nor
	// downloaded into is deleted; 0 never deletes one.
	DeleteUnusedDays int `json:"deleteUnusedDays"`
}

// SubtitleFile is a subtitle file on the controller, for a media item of the
// instance (POST /subtitles/file).
type SubtitleFile struct {
	ID      string `json:"id"` // media path or page URL
	Name    string `json:"name"`
	Content []byte `json:"content"`
}

// TranslationAnswer is a model's pasted answer (POST /translate/answer).
// Without Answer it asks for the prompt (POST /translate/prompt).
type TranslationAnswer struct {
	ID       string `json:"id"`
	Language string `json:"language"`
	Answer   string `json:"answer,omitempty"`
}

type PingResponse struct {
	OK        bool   `json:"ok"`
	AppName   string `json:"app"`
	Name      string `json:"name"`    // the instance's
	Casting   bool   `json:"casting"` // something is being cast
	Timestamp string `json:"timestamp"`
}

type LibraryResponse struct {
	Items []LibraryItem `json:"items"`
}

type PlayResponse struct {
	OK    bool          `json:"ok"`
	State PlaybackState `json:"state"`
}

type ErrorResponse struct {
	Error string `json:"error"`
	// NeedsExtraction: the page has to be extracted in a browser someone can
	// see first; send it with /extracted from a controller that can, then /play.
	NeedsExtraction bool `json:"needsExtraction,omitempty"`
	// NeedsPairing: the device has to pair with the instance first.
	NeedsPairing bool `json:"needsPairing,omitempty"`
}

// ExtractedPage is a web page's stream as a controller's browser found it,
// sent with POST /extracted.
type ExtractedPage struct {
	PageURL     string            `json:"pageUrl"`
	Title       string            `json:"title"`
	ManifestURL string            `json:"manifestUrl"` // absolute
	Manifest    string            `json:"manifest"`
	Headers     map[string]string `json:"headers"`
	Cookies     map[string]string `json:"cookies"`
	Subtitles   []PageSubtitle    `json:"subtitles,omitempty"`
}

// PageSubtitle is a VTT subtitle a web page loaded beside its stream.
type PageSubtitle struct {
	Label   string `json:"label"`
	Content string `json:"content"`
}

// DownloadRequest names one track of a web page; Start starts or stops its
// download (POST /download).
type DownloadRequest struct {
	URL   string `json:"url"`
	Type  string `json:"type"` // video or audio
	Track int    `json:"track"`
	Start bool   `json:"start"`
}

// DownloadStatus is a track's download: IDLE, INPROGRESS, STOPPED or
// COMPLETED, and how many of its segments are on disk.
type DownloadStatus struct {
	Status string `json:"status"`
	Done   int    `json:"done"`
	Total  int    `json:"total"`
}

// OKResponse acknowledges a request that returns nothing else.
type OKResponse struct {
	OK bool `json:"ok"`
}

// HistoryItem is one media an instance cast: a library file path or a web
// page URL, as passed back to /track-info and /play.
type HistoryItem struct {
	Path      string `json:"path"`
	Name      string `json:"name"`
	Timestamp string `json:"timestamp"` // RFC 3339
	// CastOptions are the tracks it was last cast with.
	CastOptions *options.CastOptions `json:"castOptions,omitempty"`
}

// HistoryResponse is GET /history, newest first.
type HistoryResponse struct {
	Items []HistoryItem `json:"items"`
}

// Cache parts POST /cache clears.
const (
	CacheTranscoded = "transcoded" // re-encoded segments
	CacheVideo      = "video"      // re-encoded and downloaded segments
	CacheAll        = "all"        // everything, extractions included
)

// CacheClearRequest is the body of POST /cache.
type CacheClearRequest struct {
	Clear string `json:"clear"`
}

// CacheStats is an instance's media cache, in bytes.
type CacheStats struct {
	Total       int64 `json:"total"`
	Transcoded  int64 `json:"transcoded"`
	RawSegments int64 `json:"rawSegments"`
	Metadata    int64 `json:"metadata"`
}

// Film is a web page downloaded to an instance, wholly or in part. It is
// listed for as long as its files are on disk.
type Film struct {
	URL   string `json:"url"`
	Title string `json:"title"`
	Size  int64  `json:"size"` // bytes on disk
	// Status is INPROGRESS, COMPLETED, ERROR, or STOPPED when part of it is
	// missing.
	Status string `json:"status"`
	// Done and Total count the segments of the tracks it would be cast with.
	Done       int    `json:"done"`
	Total      int    `json:"total"`
	VideoTrack int    `json:"videoTrack"`
	AudioTrack int    `json:"audioTrack"`
	LastUsed   string `json:"lastUsed"` // RFC 3339: last cast or downloaded into
	Casting    bool   `json:"casting"`
}

// FilmsResponse is GET /films, last used first.
type FilmsResponse struct {
	Items []Film `json:"items"`
}

// FilmDownloadRequest continues or stops a film's download (POST
// /films/download).
type FilmDownloadRequest struct {
	URL   string `json:"url"`
	Start bool   `json:"start"`
}
