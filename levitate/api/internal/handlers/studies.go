package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// StudyHandler serves the public Science library: published studies only.
type StudyHandler struct {
	store *db.StudyStore
}

func NewStudyHandler(store *db.StudyStore) *StudyHandler {
	return &StudyHandler{store: store}
}

// List returns a page of published studies (?q=, ?tag=, ?cursor=, ?limit=).
func (h *StudyHandler) List(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	tag := query.Get("tag")
	if tag != "" && !db.IsStudyTag(tag) {
		http.Error(w, "unknown tag", http.StatusBadRequest)
		return
	}
	limit := 20
	if raw := query.Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 50 {
			http.Error(w, "limit must be between 1 and 50", http.StatusBadRequest)
			return
		}
		limit = n
	}
	page, err := h.store.List(r.Context(), db.StudyQuery{
		Status: db.StudyStatusPublished,
		Tag:    tag,
		Q:      strings.TrimSpace(query.Get("q")),
		Cursor: query.Get("cursor"),
		Limit:  limit,
	})
	if errors.Is(err, db.ErrInvalidStudyCursor) {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err != nil {
		telemetry.Logf(r.Context(), "StudyHandler.List: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(page)
}

// Get returns one published study; drafts and archived studies are 404.
func (h *StudyHandler) Get(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if uuid.Validate(id) != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	study, err := h.store.GetPublished(r.Context(), id)
	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if err != nil {
		telemetry.Logf(r.Context(), "StudyHandler.Get: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(study)
}

// ListTags returns the fixed tag taxonomy, for filter chips.
func (h *StudyHandler) ListTags(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(db.StudyTags)
}
