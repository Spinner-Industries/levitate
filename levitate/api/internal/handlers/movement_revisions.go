package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type MovementRevisionHandler struct {
	store *db.MovementRevisionStore
}

func NewMovementRevisionHandler(store *db.MovementRevisionStore) *MovementRevisionHandler {
	return &MovementRevisionHandler{store: store}
}

// List returns the caller's own and approved revisions for a movement, newest
// first; an empty list for another user's custom movement.
// GET /movements/{id}/revisions
func (h *MovementRevisionHandler) List(w http.ResponseWriter, r *http.Request) {
	movementID := chi.URLParam(r, "id")
	if _, err := uuid.Parse(movementID); err != nil {
		http.Error(w, "movement not found", http.StatusNotFound)
		return
	}
	revisions, err := h.store.List(r.Context(), movementID, authmiddleware.GetUserID(r))
	if err != nil {
		telemetry.Logf(r.Context(), "MovementRevisionHandler.List: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(revisions)
}

// Create submits a new pending revision for a movement.
// POST /movements/{id}/revisions
func (h *MovementRevisionHandler) Create(w http.ResponseWriter, r *http.Request) {
	movementID := chi.URLParam(r, "id")
	userID := authmiddleware.GetUserID(r)
	if _, err := uuid.Parse(movementID); err != nil {
		http.Error(w, "movement not found", http.StatusNotFound)
		return
	}

	var req struct {
		Description    *string         `json:"description"`
		Instructions   json.RawMessage `json:"instructions"`
		CommonMistakes *string         `json:"common_mistakes"`
		Cues           *string         `json:"cues"`
		ChangeSummary  *string         `json:"change_summary"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	// The web form requires a summary; the admin reviewer relies on it.
	if req.ChangeSummary == nil || strings.TrimSpace(*req.ChangeSummary) == "" {
		http.Error(w, "change_summary is required", http.StatusBadRequest)
		return
	}
	summary := strings.TrimSpace(*req.ChangeSummary)
	req.ChangeSummary = &summary

	revision, err := h.store.Create(r.Context(), movementID, userID,
		req.Description, req.Instructions, req.CommonMistakes, req.Cues, req.ChangeSummary,
	)
	if errors.Is(err, pgx.ErrNoRows) { // no such movement to take the base from
		http.Error(w, "movement not found", http.StatusNotFound)
		return
	}
	if err != nil {
		telemetry.Logf(r.Context(), "MovementRevisionHandler.Create: movementID=%s userID=%s: %v", movementID, userID, err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(revision)
}

// revisionFieldLabels names revision fields the way the review page does.
var revisionFieldLabels = map[string]string{
	"description":     "Description",
	"instructions":    "Instructions",
	"common_mistakes": "Common Mistakes",
	"cues":            "Coaching Cues",
}

// Approve sets a revision to approved, applies the fields it changed onto the
// movement, and increments the submitter's contributor reputation. 409 when a
// field it changed was changed on the movement since it was submitted.
// PUT /movements/{id}/revisions/{revId}/approve
func (h *MovementRevisionHandler) Approve(w http.ResponseWriter, r *http.Request) {
	movementID := chi.URLParam(r, "id")
	revID := chi.URLParam(r, "revId")
	reviewerID := authmiddleware.GetUserID(r)

	revision, err := h.store.Approve(r.Context(), movementID, revID, reviewerID)
	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "revision not found or not pending", http.StatusNotFound)
		return
	}
	var conflict *db.RevisionConflictError
	if errors.As(err, &conflict) {
		labels := make([]string, len(conflict.Fields))
		for i, f := range conflict.Fields {
			labels[i] = revisionFieldLabels[f]
		}
		http.Error(w, "This revision is out of date: "+strings.Join(labels, ", ")+
			" changed on the movement after it was submitted. Reject it and ask for a fresh edit.",
			http.StatusConflict)
		return
	}
	if err != nil {
		telemetry.Logf(r.Context(), "MovementRevisionHandler.Approve: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(revision)
}

// ListPending returns all pending revisions across all movements, enriched with
// movement name/slug and submitter name. Admin-only.
// GET /admin/revisions
func (h *MovementRevisionHandler) ListPending(w http.ResponseWriter, r *http.Request) {
	revisions, err := h.store.ListPending(r.Context())
	if err != nil {
		telemetry.Logf(r.Context(), "MovementRevisionHandler.ListPending: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(revisions)
}

// GetDetail returns a single revision with full movement context for the diff view.
// Admin-only.
// GET /admin/revisions/{revId}
func (h *MovementRevisionHandler) GetDetail(w http.ResponseWriter, r *http.Request) {
	revID := chi.URLParam(r, "revId")
	detail, err := h.store.GetDetail(r.Context(), revID)
	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "revision not found", http.StatusNotFound)
		return
	}
	if err != nil {
		telemetry.Logf(r.Context(), "MovementRevisionHandler.GetDetail: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(detail)
}

// ListApproved returns approved revisions for a movement with submitter names. Public.
// GET /movements/{id}/revisions/approved
func (h *MovementRevisionHandler) ListApproved(w http.ResponseWriter, r *http.Request) {
	movementID := chi.URLParam(r, "id")
	revisions, err := h.store.ListApproved(r.Context(), movementID)
	if err != nil {
		telemetry.Logf(r.Context(), "MovementRevisionHandler.ListApproved: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(revisions)
}

// GetRevision returns a single approved revision of the movement by ID. Public.
// GET /movements/{id}/revisions/{revId}
func (h *MovementRevisionHandler) GetRevision(w http.ResponseWriter, r *http.Request) {
	movementID := chi.URLParam(r, "id")
	revID := chi.URLParam(r, "revId")
	revision, err := h.store.GetRevision(r.Context(), movementID, revID)
	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "revision not found", http.StatusNotFound)
		return
	}
	if err != nil {
		telemetry.Logf(r.Context(), "MovementRevisionHandler.GetRevision: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(revision)
}

// Reject sets a revision to rejected with a review note and decrements
// the submitter's contributor reputation.
// PUT /movements/{id}/revisions/{revId}/reject
func (h *MovementRevisionHandler) Reject(w http.ResponseWriter, r *http.Request) {
	movementID := chi.URLParam(r, "id")
	revID := chi.URLParam(r, "revId")
	reviewerID := authmiddleware.GetUserID(r)

	var req struct {
		Note string `json:"note"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	revision, err := h.store.Reject(r.Context(), movementID, revID, reviewerID, req.Note)
	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "revision not found or not pending", http.StatusNotFound)
		return
	}
	if err != nil {
		telemetry.Logf(r.Context(), "MovementRevisionHandler.Reject: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(revision)
}
