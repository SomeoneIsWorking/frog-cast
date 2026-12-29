package main

// Remote-client methods let this desktop instance act as a controller for
// *another* frog-cast instance over its remote HTTP API. The actual HTTP
// client and mDNS discovery live in pkg/remote so the Fyne mobile app can
// share them.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"frog-cast/pkg/castapi"
	"frog-cast/pkg/options"
	"frog-cast/pkg/remote"
)

type CastInstance = castapi.CastInstance
type RemoteDevice = castapi.RemoteDevice
type RemotePlayOptions = castapi.PlayOptions
type TrackChange = castapi.TrackChange

func (a *App) DiscoverCastInstances() ([]CastInstance, error) {
	if a.pairing == nil {
		return nil, errors.New("this computer's pairing key could not be read; see the log")
	}
	found, err := castapi.Discover(context.Background())
	for i := range found {
		found[i].Token = castapi.DeviceKey(a.pairing.secret, found[i].Name)
	}
	return found, err
}

// RemotePaired reports whether another instance lets this machine in.
func (a *App) RemotePaired(base, token string) (bool, error) {
	_, err := castapi.New(base, token).State()
	if errors.Is(err, castapi.ErrNotPaired) {
		return false, nil
	}
	return err == nil, err
}

// RemotePair asks another instance to let this machine in and waits until
// someone there answers.
func (a *App) RemotePair(base, token string) error {
	return castapi.New(base, token).Pair(hostnameOrDefault())
}

func (a *App) RemotePing(base, token string) (bool, error) {
	return castapi.New(base, token).Ping()
}

func (a *App) RemoteLibrary(base, token string) ([]LibraryItem, error) {
	return castapi.New(base, token).Library()
}

func (a *App) RemoteDevices(base, token string) ([]RemoteDevice, error) {
	return castapi.New(base, token).Devices()
}

func (a *App) RemoteState(base, token string) (*PlaybackState, error) {
	return castapi.New(base, token).State()
}

func (a *App) RemotePlay(base, token, id, deviceIp string, opts RemotePlayOptions) (*PlaybackState, error) {
	var state *PlaybackState
	err := a.withExtraction(base, token, id, func(c *castapi.Client) (err error) {
		state, err = c.Play(id, deviceIp, opts)
		return err
	})
	return state, err
}

// withExtraction runs a request about a web page on another instance. When
// that instance can't extract the page, it is extracted here, sent there and
// the request made again.
func (a *App) withExtraction(base, token, pageURL string, request func(*castapi.Client) error) error {
	c := castapi.New(base, token)
	err := request(c)
	if !errors.Is(err, castapi.ErrNeedsExtraction) {
		return err
	}
	if _, err := a.sendExtracted(base, token, pageURL); err != nil {
		return err
	}
	return request(c)
}

func (a *App) RemoteControl(base, token, action string, value float64) (*PlaybackState, error) {
	return castapi.New(base, token).Control(action, value)
}

func (a *App) RemoteTrackInfo(base, token, id string) (*TrackDisplayInfo, error) {
	return castapi.New(base, token).TrackInfo(id)
}

func (a *App) RemoteAddTorrent(base, token, magnet string) error {
	return castapi.New(base, token).AddTorrent(magnet)
}

func (a *App) RemoteTorrents(base, token string) ([]TorrentStatus, error) {
	return castapi.New(base, token).Torrents()
}

func (a *App) RemoteDeleteTorrent(base, token, hash string, files bool) error {
	return castapi.New(base, token).DeleteTorrent(hash, files)
}

func (a *App) RemoteLibraryTree(base, token string) (*LibraryScanResult, error) {
	return castapi.New(base, token).LibraryTree()
}

func (a *App) RemoteIdentify(base, token string, result LibraryScanResult) (*LibraryScanResult, error) {
	return castapi.New(base, token).Identify(result)
}

func (a *App) RemoteOrganizePreview(base, token string, result LibraryScanResult) ([]OrganizeMove, error) {
	return castapi.New(base, token).OrganizePreview(result)
}

func (a *App) RemoteOrganizeExecute(base, token string, plan []OrganizeMove) error {
	return castapi.New(base, token).OrganizeExecute(plan)
}

func (a *App) RemoteTranslateSeason(base, token, showName, seasonName string, episodePaths []string, language string) error {
	return castapi.New(base, token).TranslateSeason(showName, seasonName, episodePaths, language)
}

func (a *App) RemoteSeasonStatus(base, token string) (*SeasonTranslateProgress, error) {
	return castapi.New(base, token).SeasonStatus()
}

func (a *App) RemoteSeasonCancel(base, token string) error {
	return castapi.New(base, token).SeasonCancel()
}

func (a *App) RemoteTranslateFile(base, token, id, language string) error {
	return castapi.New(base, token).TranslateFile(id, language)
}

func (a *App) RemoteTranslateStatus(base, token string) (*castapi.TranslateStatus, error) {
	return castapi.New(base, token).TranslateStatus()
}

func (a *App) RemoteTranslateCancel(base, token string) error {
	return castapi.New(base, token).TranslateCancel()
}

func (a *App) RemoteTranslationPrompt(base, token, id, language string) (string, error) {
	return castapi.New(base, token).TranslationPrompt(id, language)
}

func (a *App) RemoteSendTranslation(base, token string, answer castapi.TranslationAnswer) ([]string, error) {
	return castapi.New(base, token).SendTranslation(answer)
}

func (a *App) RemoteExportSubtitles(base, token, id string) error {
	return castapi.New(base, token).ExportSubtitles(id)
}

// RemoteSendSubtitleFile gives another instance a subtitle file of this
// machine for a media item, and returns its path there.
func (a *App) RemoteSendSubtitleFile(base, token, id, path string) (string, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return castapi.New(base, token).SendSubtitleFile(castapi.SubtitleFile{ID: id, Name: filepath.Base(path), Content: content})
}

func (a *App) RemoteSettings(base, token string) (*castapi.InstanceSettings, error) {
	return castapi.New(base, token).Settings()
}

func (a *App) RemoteUpdateSettings(base, token string, settings castapi.InstanceSettings) error {
	return castapi.New(base, token).UpdateSettings(settings)
}

func (a *App) RemoteUpdateSubtitle(base, token string, opts options.SubtitleCastOptions) error {
	return castapi.New(base, token).UpdateSubtitle(opts)
}

func (a *App) RemoteChangeTracks(base, token string, change TrackChange) (*PlaybackState, error) {
	return castapi.New(base, token).ChangeTracks(change)
}

// RemoteOpenPage returns a web page's tracks as another instance has them,
// to cast it there with RemotePlay: from its own extraction when it has one
// or a script for the page, else from one made here and sent to it.
func (a *App) RemoteOpenPage(base, token, pageURL string) (*TrackDisplayInfo, error) {
	var info *TrackDisplayInfo
	err := a.withExtraction(base, token, pageURL, func(c *castapi.Client) (err error) {
		info, err = c.TrackInfo(pageURL)
		return err
	})
	return info, err
}

// sendExtracted gives another instance a web page extracted here, in this
// machine's browser where someone can click play on a site without a
// script, and returns the page's tracks as that instance has them.
func (a *App) sendExtracted(base, token, pageURL string) (*TrackDisplayInfo, error) {
	if !isWebURL(pageURL) {
		return nil, fmt.Errorf("not a web page: %s", pageURL)
	}
	if err := a.readyToOpen(pageURL, true); err != nil {
		return nil, err
	}
	if _, err := a.RemoteManager.GetMedia(pageURL); err != nil {
		return nil, fmt.Errorf("extracting %s: %w", pageURL, err)
	}
	data, manifest, err := a.RemoteManager.CachedExtraction(pageURL)
	if err != nil {
		return nil, err
	}
	page := castapi.ExtractedPage{
		PageURL:     pageURL,
		Title:       data.Title,
		ManifestURL: data.ManifestURL,
		Manifest:    manifest,
		Headers:     data.Headers,
		Cookies:     data.Cookies,
	}
	for _, sub := range data.Subtitles {
		content, err := os.ReadFile(remote.PageSubtitlePath(pageURL, sub))
		if err != nil {
			return nil, err
		}
		page.Subtitles = append(page.Subtitles, castapi.PageSubtitle{Label: sub.Label, Content: string(content)})
	}
	return castapi.New(base, token).SendExtracted(page)
}

// RemoteSetDownload starts or stops downloading a web page track on another
// instance.
func (a *App) RemoteSetDownload(base, token string, req castapi.DownloadRequest) (*castapi.DownloadStatus, error) {
	var status *castapi.DownloadStatus
	err := a.withExtraction(base, token, req.URL, func(c *castapi.Client) (err error) {
		status, err = c.SetDownload(req)
		return err
	})
	return status, err
}

// RemoteDownload reports a web page track's download on another instance.
func (a *App) RemoteDownload(base, token, pageURL, kind string, track int) (*castapi.DownloadStatus, error) {
	return castapi.New(base, token).Download(pageURL, kind, track)
}

// RemoteFilms lists the films downloaded to another instance.
func (a *App) RemoteFilms(base, token string) ([]castapi.Film, error) {
	return castapi.New(base, token).Films()
}

// RemoteSetFilmDownload continues or stops a film's download on another
// instance.
func (a *App) RemoteSetFilmDownload(base, token string, req castapi.FilmDownloadRequest) error {
	return a.withExtraction(base, token, req.URL, func(c *castapi.Client) error {
		return c.SetFilmDownload(req)
	})
}

// RemoteDeleteFilm deletes one downloaded film from another instance.
func (a *App) RemoteDeleteFilm(base, token, pageURL string) error {
	return castapi.New(base, token).DeleteFilm(pageURL)
}

// RemoteHistory lists what another instance has cast, newest first.
func (a *App) RemoteHistory(base, token string) ([]castapi.HistoryItem, error) {
	return castapi.New(base, token).History()
}

// RemoteRemoveHistory removes one entry from another instance's history; ""
// clears it.
func (a *App) RemoteRemoveHistory(base, token, path string) error {
	return castapi.New(base, token).RemoveHistory(path)
}

// RemoteCacheStats reports another instance's media cache.
func (a *App) RemoteCacheStats(base, token string) (*castapi.CacheStats, error) {
	return castapi.New(base, token).CacheStats()
}

// RemoteClearCache clears part of another instance's media cache.
func (a *App) RemoteClearCache(base, token, part string) (*castapi.CacheStats, error) {
	return castapi.New(base, token).ClearCache(part)
}
