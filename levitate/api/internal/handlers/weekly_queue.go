package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
)

type WeeklyQueueHandler struct {
	store   *db.WeeklyQueueStore
	swStore *db.ScheduledWorkoutStore
}

func NewWeeklyQueueHandler(store *db.WeeklyQueueStore, swStore *db.ScheduledWorkoutStore) *WeeklyQueueHandler {
	return &WeeklyQueueHandler{store: store, swStore: swStore}
}

// List returns queue items for the authenticated user for the current week (or ?week_start=YYYY-MM-DD).
// Auto-populates from recurring workouts if this is the first request for the week.
func (h *WeeklyQueueHandler) List(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	weekStart := thisMonday()
	if ws := r.URL.Query().Get("week_start"); ws != "" {
		if t, err := time.Parse("2006-01-02", ws); err == nil {
			weekStart = t
		}
	}
	items, err := h.store.ListForWeek(r.Context(), userID, weekStart)
	if err != nil {
		telemetry.Logf(r.Context(), "WeeklyQueueHandler.List: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(items)
}

type weeklyQueueAddRequest struct {
	WorkoutID *string `json:"workout_id"`
}

// Add inserts a workout into this week's queue.
func (h *WeeklyQueueHandler) Add(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	var req weeklyQueueAddRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	item, err := h.store.Add(r.Context(), userID, req.WorkoutID, thisMonday())
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "workout not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "WeeklyQueueHandler.Add: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(item)
}

// Remove deletes a queue item owned by the authenticated user.
func (h *WeeklyQueueHandler) Remove(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	userID := authmiddleware.GetUserID(r)
	if err := h.store.Remove(r.Context(), id, userID); err != nil {
		writeStoreError(w, r, err, "WeeklyQueueHandler.Remove", "not found", id)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type weeklyQueueAssignRequest struct {
	Date string `json:"date"` // "YYYY-MM-DD"
}

// AssignDate promotes a queue item to a dated ScheduledWorkout and removes it from the queue.
func (h *WeeklyQueueHandler) AssignDate(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	userID := authmiddleware.GetUserID(r)

	var req weeklyQueueAssignRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	if req.Date == "" {
		http.Error(w, "date is required", http.StatusBadRequest)
		return
	}
	date, ok := parseDay(req.Date)
	if !ok {
		http.Error(w, "date must be YYYY-MM-DD", http.StatusBadRequest)
		return
	}

	workoutID, err := h.store.GetWorkoutID(r.Context(), id, userID)
	if err != nil {
		writeStoreError(w, r, err, "WeeklyQueueHandler.AssignDate", "not found", id)
		return
	}

	sw, err := h.swStore.Create(r.Context(), userID, workoutID, date, nil, nil)
	if err != nil {
		if writeWorkoutArchived(w, err) {
			return
		}
		telemetry.Logf(r.Context(), "WeeklyQueueHandler.AssignDate: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}

	if err := h.store.Remove(r.Context(), id, userID); err != nil {
		// Scheduled workout was created; log the remove failure but do not roll back.
		// The item will be orphaned in the queue which is better than losing the scheduled workout.
		telemetry.Logf(r.Context(), "WeeklyQueueHandler.AssignDate: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(sw)
}
