package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"time"

	"frog-cast/pkg/castapi"
	"frog-cast/pkg/folders"
	"frog-cast/pkg/remote"
)

var errFilmCasting = errors.New("the film is being cast; stop the cast first")

// Films lists the films downloaded to this instance, last used first.
func (a *App) Films() ([]castapi.Film, error) {
	films, err := a.RemoteManager.Films()
	if err != nil {
		return nil, err
	}
	items := make([]castapi.Film, 0, len(films))
	for _, f := range films {
		item := castapi.Film{
			URL: f.URL, Title: f.Title, Size: f.Size, Status: f.Status,
			Done: f.Video.Done, Total: f.Video.Total, VideoTrack: f.Video.Index,
			LastUsed: f.LastUsed.Format(time.RFC3339),
			Casting:  a.isCasting(folders.Video(f.URL)),
		}
		if audio := f.Audio; audio != nil {
			item.AudioTrack = audio.Index
			item.Done += audio.Done
			item.Total += audio.Total
			if audio.Total == 0 {
				item.Total += f.Video.Total // not looked up yet; about as many
			}
		}
		items = append(items, item)
	}
	return items, nil
}

// SetFilmDownload continues or stops the download of a film's tracks.
func (a *App) SetFilmDownload(req castapi.FilmDownloadRequest) error {
	return a.setFilmDownload(req, true)
}

func (a *App) setFilmDownload(req castapi.FilmDownloadRequest, browserHere bool) error {
	film, err := a.RemoteManager.Film(req.URL)
	if err != nil {
		return err
	}
	if film == nil {
		return errors.New("the film is not downloaded here")
	}
	set := func(kind string, track *remote.FilmTrack) error {
		if track == nil || (req.Start && track.Total > 0 && track.Done == track.Total) {
			return nil
		}
		_, err := a.setDownload(castapi.DownloadRequest{URL: req.URL, Type: kind, Track: track.Index, Start: req.Start}, browserHere)
		return err
	}
	if err := set("video", film.Video); err != nil {
		return err
	}
	return set("audio", film.Audio)
}

// DeleteFilm deletes one downloaded film.
func (a *App) DeleteFilm(pageURL string) error {
	folder := folders.Video(pageURL)
	if a.isCasting(folder) {
		return errFilmCasting
	}
	return a.RemoteManager.Delete(folder)
}

// isCasting reports whether a cache folder is of the media being cast.
func (a *App) isCasting(folder string) bool {
	path := a.castingPath()
	return path != "" && folders.Video(path) == folder
}

// castingPath is the file or page being cast, "" when none is.
func (a *App) castingPath() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.playbackState.Status == "STOPPED" {
		return ""
	}
	return a.playbackState.MediaPath
}

// markFilmUsed restarts the time a film is kept unused.
func (a *App) markFilmUsed(fileNameOrUrl string) {
	a.filmMu.Lock()
	defer a.filmMu.Unlock()
	if err := folders.MarkUsed(fileNameOrUrl); err != nil {
		logger.Warn("Failed to mark a film as used", "media", fileNameOrUrl, "error", err)
	}
}

func (a *App) deleteUnusedFilmsHourly(ctx context.Context) {
	tick := time.NewTicker(time.Hour)
	defer tick.Stop()
	for {
		a.deleteUnusedFilms()
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// deleteUnusedFilms deletes the films neither cast nor downloaded into for
// the days chosen in the settings; none unless a time was chosen.
func (a *App) deleteUnusedFilms() {
	days := a.settingsStore.Get().DeleteUnusedDays
	if days <= 0 {
		return
	}
	names, err := folders.Films()
	if err != nil {
		logger.Error("Failed to look for unused films", "error", err)
		return
	}
	oldest := time.Now().AddDate(0, 0, -days)
	for _, name := range names {
		folder := filepath.Join(folders.Cache(), name)
		deleted, err := a.deleteIfUnused(folder, oldest)
		if err != nil {
			logger.Error("Failed to delete an unused film", "folder", folder, "error", err)
		} else if deleted {
			logger.Info("Deleted an unused film", "folder", folder, "days", days)
		}
	}
}

func (a *App) deleteIfUnused(folder string, oldest time.Time) (bool, error) {
	a.filmMu.Lock()
	defer a.filmMu.Unlock()
	if a.isCasting(folder) || a.RemoteManager.Downloading(folder) {
		return false, nil
	}
	_, used, err := folders.Usage(folder)
	if err != nil || !used.Before(oldest) {
		return false, err
	}
	return true, a.RemoteManager.Delete(folder)
}

// handleFilms lists the downloaded films and deletes one.
// GET    /films           → castapi.FilmsResponse
// DELETE /films?url=<url>
func (h *HTTPServer) handleFilms(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		films, err := h.app.Films()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, errorResponse{Error: err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, castapi.FilmsResponse{Items: films})
	case http.MethodDelete:
		pageURL := r.URL.Query().Get("url")
		if !isWebURL(pageURL) {
			writeJSON(w, http.StatusBadRequest, errorResponse{Error: "url must be a web page"})
			return
		}
		err := h.app.DeleteFilm(pageURL)
		if errors.Is(err, errFilmCasting) {
			writeJSON(w, http.StatusConflict, errorResponse{Error: err.Error()})
			return
		}
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, errorResponse{Error: err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, castapi.OKResponse{OK: true})
	default:
		writeJSON(w, http.StatusMethodNotAllowed, errorResponse{Error: "method not allowed"})
	}
}

// handleFilmDownload continues or stops a film's download.
// POST /films/download (castapi.FilmDownloadRequest)
func (h *HTTPServer) handleFilmDownload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, errorResponse{Error: "method not allowed"})
		return
	}
	var req castapi.FilmDownloadRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid JSON body"})
		return
	}
	if err := h.app.setFilmDownload(req, false); err != nil {
		writeCastError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, castapi.OKResponse{OK: true})
}
