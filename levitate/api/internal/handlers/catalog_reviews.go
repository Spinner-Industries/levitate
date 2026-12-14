package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/google/uuid"
)

type CatalogReviewHandler struct {
	store *db.CatalogReviewStore
}

func NewCatalogReviewHandler(store *db.CatalogReviewStore) *CatalogReviewHandler {
	return &CatalogReviewHandler{store: store}
}

// Queue returns the next catalog items due for a review.
// Accepts optional ?limit= (1-100, default 10) and ?reReviewAfterDays= (default 90).
func (h *CatalogReviewHandler) Queue(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	limit := 10
	if raw := query.Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 100 {
			http.Error(w, "limit must be an integer from 1 to 100", http.StatusBadRequest)
			return
		}
		limit = n
	}
	reReviewAfterDays := 90
	if raw := query.Get("reReviewAfterDays"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 {
			http.Error(w, "reReviewAfterDays must be a non-negative integer", http.StatusBadRequest)
			return
		}
		reReviewAfterDays = n
	}

	items, err := h.store.Queue(r.Context(), limit, reReviewAfterDays)
	if err != nil {
		telemetry.Logf(r.Context(), "CatalogReviewHandler.Queue: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(items)
}

// Recent lists the items of ?entity_type= (movement, exercise, workout,
// family, or a figure review: movement_figure or family_figure) reviewed
// within ?withinDays= (default 90), with their latest review.
func (h *CatalogReviewHandler) Recent(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	entityType := query.Get("entity_type")
	switch entityType {
	case "movement", "exercise", "workout", "family", "movement_figure", "family_figure":
	default:
		http.Error(w, "entity_type must be movement, exercise, workout, family, movement_figure, or family_figure", http.StatusBadRequest)
		return
	}
	withinDays := 90
	if raw := query.Get("withinDays"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 {
			http.Error(w, "withinDays must be a non-negative integer", http.StatusBadRequest)
			return
		}
		withinDays = n
	}
	recent, err := h.store.Recent(r.Context(), entityType, withinDays)
	if err != nil {
		telemetry.Logf(r.Context(), "CatalogReviewHandler.Recent: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(recent)
}

// Create records one review of a catalog item.
func (h *CatalogReviewHandler) Create(w http.ResponseWriter, r *http.Request) {
	var review db.CatalogReview
	if err := json.NewDecoder(r.Body).Decode(&review); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	switch review.EntityType {
	case "movement", "exercise", "workout", "family", "movement_figure", "family_figure":
	default:
		http.Error(w, "entity_type must be movement, exercise, workout, family, movement_figure, or family_figure", http.StatusBadRequest)
		return
	}
	// A figure review (#3261) records the figure pass's verdict; the others
	// record what the review pass did.
	figure := review.EntityType == "movement_figure" || review.EntityType == "family_figure"
	switch review.Outcome {
	case "no_change", "suggested", "dry_run":
		if figure {
			http.Error(w, "a figure review's outcome must be fits, no_figure, or needs_drawing", http.StatusBadRequest)
			return
		}
	case "fits", "no_figure", "needs_drawing":
		if !figure {
			http.Error(w, "outcome must be no_change, suggested, or dry_run", http.StatusBadRequest)
			return
		}
	default:
		http.Error(w, "outcome must be no_change, suggested, dry_run, fits, no_figure, or needs_drawing", http.StatusBadRequest)
		return
	}
	if review.Model == "" {
		http.Error(w, "model is required", http.StatusBadRequest)
		return
	}
	if _, err := uuid.Parse(review.EntityID); err != nil {
		http.Error(w, "entity_id must be a valid UUID", http.StatusBadRequest)
		return
	}
	if review.SuggestionID != nil {
		if _, err := uuid.Parse(*review.SuggestionID); err != nil {
			http.Error(w, "suggestion_id must be a valid UUID", http.StatusBadRequest)
			return
		}
	}

	created, err := h.store.Create(r.Context(), review)
	if errors.Is(err, db.ErrCatalogReviewEntityNotFound) || errors.Is(err, db.ErrCatalogReviewSuggestionMismatch) {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err != nil {
		telemetry.Logf(r.Context(), "CatalogReviewHandler.Create: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(created)
}
