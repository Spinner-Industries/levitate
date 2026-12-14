package handlers

import (
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strconv"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func (h *AdminHandler) ListMedia(w http.ResponseWriter, r *http.Request) {
	offset := 0
	if raw := r.URL.Query().Get("offset"); raw != "" {
		var err error
		offset, err = strconv.Atoi(raw)
		if err != nil || offset < 0 {
			http.Error(w, "invalid offset", 400)
			return
		}
	}
	items, err := h.adminStore.ListMedia(r.Context(), 200, offset)
	if err != nil {
		telemetry.Logf(r.Context(), "AdminHandler.ListMedia: %v", err)
		http.Error(w, "database error", 500)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(items)
}

func validMediaPath(r *http.Request) bool {
	entity, kind := chi.URLParam(r, "entity"), chi.URLParam(r, "kind")
	_, err := uuid.Parse(chi.URLParam(r, "id"))
	return err == nil && ((entity == "machine_type" && kind == "image") ||
		((entity == "movement" || entity == "workout_exercise") && (kind == "photo" || kind == "video")))
}

func (h *AdminHandler) PreviewMedia(w http.ResponseWriter, r *http.Request) {
	if !validMediaPath(r) || chi.URLParam(r, "kind") != "photo" {
		http.Error(w, "invalid media", 400)
		return
	}
	photo, err := h.adminStore.MediaPhoto(r.Context(), chi.URLParam(r, "entity"), chi.URLParam(r, "id"), r.URL.Query().Get("fingerprint"))
	if err != nil || len(photo) == 0 {
		http.Error(w, "not found", 404)
		return
	}
	contentType := http.DetectContentType(photo)
	if contentType != "image/jpeg" && contentType != "image/png" && contentType != "image/gif" && contentType != "image/webp" {
		http.Error(w, "unsupported image format", http.StatusUnsupportedMediaType)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Type", contentType)
	w.Write(photo)
}

func (h *AdminHandler) ReviewMedia(w http.ResponseWriter, r *http.Request) {
	if !validMediaPath(r) {
		http.Error(w, "invalid media", 400)
		return
	}
	var req struct {
		Fingerprint string `json:"fingerprint"`
		Status      string `json:"status"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		http.Error(w, "invalid request", 400)
		return
	}
	fingerprint, err := hex.DecodeString(req.Fingerprint)
	if err != nil || len(fingerprint) != 32 || (req.Status != "owner_created" && req.Status != "unverified") {
		http.Error(w, "invalid decision", 400)
		return
	}
	updated, err := h.adminStore.ReviewMedia(r.Context(), chi.URLParam(r, "entity"), chi.URLParam(r, "id"), chi.URLParam(r, "kind"), req.Fingerprint, req.Status, authmiddleware.GetUserID(r))
	if err != nil {
		telemetry.Logf(r.Context(), "AdminHandler.ReviewMedia: %v", err)
		http.Error(w, "database error", 500)
		return
	}
	if !updated {
		http.Error(w, "media changed or removed; refresh before reviewing", http.StatusConflict)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(http.StatusNoContent)
}

// DeleteMedia removes media from the entity that carries it. The original is
// archived to deleted_media first, so the deletion is reversible.
//
// The fingerprint is required and comes from the listing the admin acted on;
// if the media changed since then the request is a 409 and nothing is deleted.
func (h *AdminHandler) DeleteMedia(w http.ResponseWriter, r *http.Request) {
	if !validMediaPath(r) {
		http.Error(w, "invalid media", 400)
		return
	}
	rawFingerprint := r.URL.Query().Get("fingerprint")
	fingerprint, err := hex.DecodeString(rawFingerprint)
	if err != nil || len(fingerprint) != 32 {
		http.Error(w, "invalid fingerprint", 400)
		return
	}
	deleted, err := h.adminStore.DeleteMedia(r.Context(), chi.URLParam(r, "entity"), chi.URLParam(r, "id"),
		chi.URLParam(r, "kind"), rawFingerprint, authmiddleware.GetUserID(r))
	if err != nil {
		telemetry.Logf(r.Context(), "AdminHandler.DeleteMedia: %v", err)
		http.Error(w, "database error", 500)
		return
	}
	if !deleted {
		http.Error(w, "media changed or removed; refresh before deleting", http.StatusConflict)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(http.StatusNoContent)
}
