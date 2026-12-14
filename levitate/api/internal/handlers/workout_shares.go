package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/ugc"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type WorkoutShareHandler struct {
	store    *db.WorkoutShareStore
	workouts *db.WorkoutStore
	filter   *ugc.Filter
}

func NewWorkoutShareHandler(store *db.WorkoutShareStore, workouts *db.WorkoutStore, filter *ugc.Filter) *WorkoutShareHandler {
	return &WorkoutShareHandler{store: store, workouts: workouts, filter: filter}
}

// Share handles POST /workouts/{id}/share with {"to_user_id": "...",
// "message": "..."}: 201 with the share, or 200 with the pending one when
// the caller already sent this workout to that person. A workout the caller
// may not see, or a recipient who does not exist or is hidden from them, is a
// 404; a recipient who does not follow the caller back, or a workout whose
// origin is shared (ADR 064) or together (ADR 063), is a 403. A missing or
// own to_user_id, or a message over 500 characters or rejected by the UGC
// filter, is a 400.
func (h *WorkoutShareHandler) Share(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	id := chi.URLParam(r, "id")
	if uuid.Validate(id) != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	var req struct {
		ToUserID string  `json:"to_user_id"`
		Message  *string `json:"message"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if uuid.Validate(req.ToUserID) != nil {
		http.Error(w, "to_user_id is required", http.StatusBadRequest)
		return
	}
	if req.ToUserID == userID {
		http.Error(w, "cannot send a workout to yourself", http.StatusBadRequest)
		return
	}
	var message *string
	if req.Message != nil {
		if trimmed := strings.TrimSpace(*req.Message); trimmed != "" {
			if utf8.RuneCountInString(trimmed) > db.ShareMessageMaxLen {
				http.Error(w, "message must be at most 500 characters", http.StatusBadRequest)
				return
			}
			if h.filter != nil && h.filter.Rejects(trimmed) {
				http.Error(w, "message contains prohibited content", http.StatusBadRequest)
				return
			}
			message = &trimmed
		}
	}

	workout, err := h.workouts.GetWithExercises(r.Context(), id, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "WorkoutShareHandler.Share: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	if err := db.PassOnRefused(workout.Origin); err != nil {
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}
	share, created, err := h.store.Create(r.Context(), userID, req.ToUserID, id, message)
	if err != nil {
		switch {
		case errors.Is(err, db.ErrShareNotConnected):
			http.Error(w, err.Error(), http.StatusForbidden)
		case errors.Is(err, pgx.ErrNoRows):
			http.Error(w, "not found", http.StatusNotFound)
		default:
			telemetry.Logf(r.Context(), "WorkoutShareHandler.Share: %v", err)
			http.Error(w, "database error", http.StatusInternalServerError)
		}
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if created {
		w.WriteHeader(http.StatusCreated)
	}
	json.NewEncoder(w).Encode(share)
}

// Inbox handles GET /shares/inbox: the shares waiting for the caller, newest
// first.
func (h *WorkoutShareHandler) Inbox(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	shares, err := h.store.Inbox(r.Context(), userID)
	if err != nil {
		telemetry.Logf(r.Context(), "WorkoutShareHandler.Inbox: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(shares)
}

// Accept handles POST /shares/{id}/accept: copies the shared workout into
// the caller's routines and returns the copy (201). A share that is not
// pending for the caller, or whose workout is gone, is a 404; when the
// caller already has workouts named both "<name>" and "Copy of <name>" it is
// a 409 and the share stays pending.
func (h *WorkoutShareHandler) Accept(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	id := chi.URLParam(r, "id")
	if uuid.Validate(id) != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	workout, err := h.store.Accept(r.Context(), userID, id)
	if err != nil {
		switch {
		case errors.Is(err, db.ErrDuplicateName):
			http.Error(w, "You already have a workout with that name in your routines.", http.StatusConflict)
		case errors.Is(err, pgx.ErrNoRows):
			http.Error(w, "not found", http.StatusNotFound)
		default:
			telemetry.Logf(r.Context(), "WorkoutShareHandler.Accept: %v", err)
			http.Error(w, "database error", http.StatusInternalServerError)
		}
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(workout)
}

// Dismiss handles POST /shares/{id}/dismiss: 204 once a share pending for
// the caller is dismissed; anything else is a 404.
func (h *WorkoutShareHandler) Dismiss(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	id := chi.URLParam(r, "id")
	if uuid.Validate(id) != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if err := h.store.Dismiss(r.Context(), userID, id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "WorkoutShareHandler.Dismiss: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
