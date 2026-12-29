package main

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"frog-cast/pkg/castapi"
	"frog-cast/pkg/filehelper"
	"frog-cast/pkg/folders"
)

// maxSubtitleFile bounds a subtitle file sent by a controller.
const maxSubtitleFile = 20 << 20

// decodePost reads the JSON body of a POST, answering anything else itself.
func decodePost(w http.ResponseWriter, r *http.Request, into any) bool {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, errorResponse{Error: "method not allowed"})
		return false
	}
	if err := json.NewDecoder(r.Body).Decode(into); err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid JSON body"})
		return false
	}
	return true
}

// allowSlow lifts the write deadline for work that reads a whole video file.
func allowSlow(w http.ResponseWriter) {
	if err := http.NewResponseController(w).SetWriteDeadline(time.Time{}); err != nil {
		logger.Warn("Remote API: no write deadline control", "error", err)
	}
}

// handleSubtitleExport writes a media file's embedded subtitles beside it.
// POST /subtitles/export {id}
func (h *HTTPServer) handleSubtitleExport(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID string `json:"id"`
	}
	if !decodePost(w, r, &req) {
		return
	}
	allowSlow(w)
	if err := h.app.ExportEmbeddedSubtitles(req.ID); err != nil {
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, castapi.OKResponse{OK: true})
}

// handleSubtitleFile stores a subtitle file from the controller in the
// media's cache folder.
// POST /subtitles/file (castapi.SubtitleFile) → {path}
func (h *HTTPServer) handleSubtitleFile(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 2*maxSubtitleFile)
	var file castapi.SubtitleFile
	if !decodePost(w, r, &file) {
		return
	}
	name := filehelper.ConvertToUsableFilename(file.Name)
	if file.ID == "" || !slices.Contains([]string{".srt", ".vtt", ".ass", ".ssa"}, strings.ToLower(filepath.Ext(name))) {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "id and an srt, vtt, ass or ssa file are required"})
		return
	}
	path := filepath.Join(folders.Video(file.ID), "sent", name)
	if err := filehelper.WriteFile(path, file.Content); err != nil {
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"path": path})
}

// handleTranslateCancel stops the running translation.
// POST /translate/cancel
func (h *HTTPServer) handleTranslateCancel(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, errorResponse{Error: "method not allowed"})
		return
	}
	h.app.CancelTranslation()
	writeJSON(w, http.StatusOK, castapi.OKResponse{OK: true})
}

// handleTranslatePrompt builds the prompt that translates a media item.
// POST /translate/prompt {id, language} → {prompt}
func (h *HTTPServer) handleTranslatePrompt(w http.ResponseWriter, r *http.Request) {
	var req castapi.TranslationAnswer
	if !decodePost(w, r, &req) {
		return
	}
	allowSlow(w)
	prompt, err := h.app.GenerateTranslationPrompt(req.ID, req.Language)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"prompt": prompt})
}

// handleTranslateAnswer stores a model's pasted answer as subtitles.
// POST /translate/answer (castapi.TranslationAnswer) → {files}
func (h *HTTPServer) handleTranslateAnswer(w http.ResponseWriter, r *http.Request) {
	var req castapi.TranslationAnswer
	if !decodePost(w, r, &req) {
		return
	}
	allowSlow(w)
	files, err := h.app.ProcessPastedTranslation(req.ID, req.Language, req.Answer)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string][]string{"files": files})
}
