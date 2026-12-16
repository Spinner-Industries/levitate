package handlers

import (
	"encoding/json"
	"errors"
	"net/http"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Archive archives one of the caller's workouts, every version of it. A
// workout still planned is 409 with the plans that hold it, unless
// ?unschedule=true, which removes them and archives in one go.
func (h *WorkoutHandler) Archive(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	id := chi.URLParam(r, "id")
	if _, err := uuid.Parse(id); err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	unschedule := r.URL.Query().Get("unschedule") == "true"
	workout, err := h.store.Archive(r.Context(), id, userID, unschedule)
	var blocked *db.ArchiveBlockedError
	switch {
	case errors.As(err, &blocked):
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		json.NewEncoder(w).Encode(map[string]any{
			"error":    "This workout is still planned. Remove it from your plans first, or archive with unschedule=true.",
			"blockers": blocked.Blockers,
		})
		return
	case errors.Is(err, pgx.ErrNoRows):
		http.Error(w, "not found", http.StatusNotFound)
		return
	case err != nil:
		telemetry.Logf(r.Context(), "WorkoutHandler.Archive: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(workout)
}

// Unarchive restores one of the caller's archived workouts.
func (h *WorkoutHandler) Unarchive(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	id := chi.URLParam(r, "id")
	if _, err := uuid.Parse(id); err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	workout, err := h.store.Unarchive(r.Context(), id, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if err != nil {
		telemetry.Logf(r.Context(), "WorkoutHandler.Unarchive: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(workout)
}

// writeWorkoutArchived answers 409 for a plan of an archived workout, and
// reports whether it did.
func writeWorkoutArchived(w http.ResponseWriter, err error) bool {
	if !errors.Is(err, db.ErrWorkoutArchived) {
		return false
	}
	http.Error(w, "This workout is archived. Restore it first.", http.StatusConflict)
	return true
}
