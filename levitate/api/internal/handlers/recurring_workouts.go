package handlers

import (
	"encoding/json"
	"errors"
	"net/http"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
)

type RecurringWorkoutHandler struct {
	store *db.RecurringWorkoutStore
}

func NewRecurringWorkoutHandler(store *db.RecurringWorkoutStore) *RecurringWorkoutHandler {
	return &RecurringWorkoutHandler{store: store}
}

func (h *RecurringWorkoutHandler) List(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	items, err := h.store.List(r.Context(), userID)
	if err != nil {
		telemetry.Logf(r.Context(), "RecurringWorkoutHandler.List: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(items)
}

type recurringWorkoutRequest struct {
	WorkoutID    *string `json:"workout_id"`
	TimesPerWeek int     `json:"times_per_week"`
	SortOrder    int     `json:"sort_order"`
}

func (h *RecurringWorkoutHandler) Create(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	var req recurringWorkoutRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	if req.TimesPerWeek < 1 || req.TimesPerWeek > 7 {
		http.Error(w, "times_per_week must be between 1 and 7", http.StatusBadRequest)
		return
	}
	item, err := h.store.Create(r.Context(), userID, req.WorkoutID, req.TimesPerWeek, req.SortOrder)
	if err != nil {
		if writeWorkoutArchived(w, err) {
			return
		}
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "workout not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "RecurringWorkoutHandler.Create: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(item)
}

func (h *RecurringWorkoutHandler) Update(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	userID := authmiddleware.GetUserID(r)
	var req recurringWorkoutRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	if req.TimesPerWeek < 1 || req.TimesPerWeek > 7 {
		http.Error(w, "times_per_week must be between 1 and 7", http.StatusBadRequest)
		return
	}
	item, err := h.store.Update(r.Context(), id, userID, req.WorkoutID, req.TimesPerWeek, req.SortOrder)
	if err != nil {
		if writeWorkoutArchived(w, err) {
			return
		}
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "RecurringWorkoutHandler.Update: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(item)
}

func (h *RecurringWorkoutHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	userID := authmiddleware.GetUserID(r)
	if err := h.store.Archive(r.Context(), id, userID); err != nil {
		writeStoreError(w, r, err, "RecurringWorkoutHandler.Delete", "not found", id)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
