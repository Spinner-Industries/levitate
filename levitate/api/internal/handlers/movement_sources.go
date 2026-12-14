package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"time"

	"github.com/go-chi/chi/v5"
	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/jackc/pgx/v5"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
)

type MovementSourceHandler struct {
	store *db.MovementSourceStore
}

func NewMovementSourceHandler(store *db.MovementSourceStore) *MovementSourceHandler {
	return &MovementSourceHandler{store: store}
}

// List returns all sources for a movement. Public endpoint.
func (h *MovementSourceHandler) List(w http.ResponseWriter, r *http.Request) {
	movementID := chi.URLParam(r, "id")
	sources, err := h.store.List(r.Context(), movementID)
	if err != nil {
		telemetry.Logf(r.Context(), "MovementSourceHandler.List: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(sources)
}

// Create adds a source to a movement. Admin only.
func (h *MovementSourceHandler) Create(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	movementID := chi.URLParam(r, "id")

	var req struct {
		Type        string  `json:"type"`
		Title       string  `json:"title"`
		Author      *string `json:"author"`
		URL         *string `json:"url"`
		Publisher   *string `json:"publisher"`
		PublishedAt *string `json:"published_at"` // YYYY-MM-DD
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.Type == "" {
		http.Error(w, "type is required", http.StatusBadRequest)
		return
	}
	if !validSourceTypes[req.Type] {
		http.Error(w, "invalid type", http.StatusBadRequest)
		return
	}
	if req.Title == "" {
		http.Error(w, "title is required", http.StatusBadRequest)
		return
	}

	if req.URL != nil && *req.URL == "" {
		req.URL = nil
	}
	if req.URL != nil && !isWebURL(*req.URL) {
		http.Error(w, "url must be an http or https URL", http.StatusBadRequest)
		return
	}

	var publishedAt *time.Time
	if req.PublishedAt != nil && *req.PublishedAt != "" {
		t, err := time.Parse("2006-01-02", *req.PublishedAt)
		if err != nil {
			http.Error(w, "published_at must be YYYY-MM-DD", http.StatusBadRequest)
			return
		}
		publishedAt = &t
	}

	src, err := h.store.Create(r.Context(), movementID, userID, req.Type, req.Title,
		req.Author, req.URL, req.Publisher, publishedAt)
	if err != nil {
		telemetry.Logf(r.Context(), "MovementSourceHandler.Create: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(src)
}

// validSourceTypes matches movement_sources' CHECK constraint: the web form's
// types plus the originals, which older rows may carry.
var validSourceTypes = map[string]bool{
	"website": true, "journal": true, "book": true, "video": true, "podcast": true, "other": true,
	"study": true, "article": true, "expert": true, "textbook": true,
}

// isWebURL reports whether raw is an absolute http or https URL: the public
// exercise page links to it, so no javascript: or data: scheme (#3388).
func isWebURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

// Delete removes a source. Only the original submitter or an admin may delete.
func (h *MovementSourceHandler) Delete(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	movementID := chi.URLParam(r, "id")
	sourceID := chi.URLParam(r, "sourceId")

	err := h.store.Delete(r.Context(), sourceID, movementID, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if errors.Is(err, db.ErrForbidden) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if err != nil {
		telemetry.Logf(r.Context(), "MovementSourceHandler.Delete: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Verify marks a source as verified. Admin only.
func (h *MovementSourceHandler) Verify(w http.ResponseWriter, r *http.Request) {
	movementID := chi.URLParam(r, "id")
	sourceID := chi.URLParam(r, "sourceId")

	src, err := h.store.Verify(r.Context(), sourceID, movementID)
	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if err != nil {
		telemetry.Logf(r.Context(), "MovementSourceHandler.Verify: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(src)
}
