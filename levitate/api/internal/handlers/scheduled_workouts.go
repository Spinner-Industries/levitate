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

type ScheduledWorkoutHandler struct {
	store        *db.ScheduledWorkoutStore
	ugcValidator *db.UGCContentValidator
}

func NewScheduledWorkoutHandler(store *db.ScheduledWorkoutStore, validators ...*db.UGCContentValidator) *ScheduledWorkoutHandler {
	h := &ScheduledWorkoutHandler{store: store}
	if len(validators) > 0 {
		h.ugcValidator = validators[0]
	}
	return h
}

// List returns scheduled workouts for the authenticated user.
// Optional query param: enrollment_id — filters to workouts belonging to that enrollment.
func (h *ScheduledWorkoutHandler) List(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)

	var items []db.ScheduledWorkout
	var err error
	if enrollmentID := r.URL.Query().Get("enrollment_id"); enrollmentID != "" {
		items, err = h.store.ListByEnrollment(r.Context(), enrollmentID, userID)
	} else {
		items, err = h.store.List(r.Context(), userID)
	}
	if err != nil {
		telemetry.Logf(r.Context(), "ScheduledWorkoutHandler.List: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(items)
}

type scheduledWorkoutRequest struct {
	WorkoutID string `json:"workout_id"`
	Date      string `json:"date"` // "YYYY-MM-DD"
	// StartTime is "HH:MM", or null for the day as a whole. Left out of an
	// update it is unchanged.
	StartTime  optionalString `json:"start_time"`
	Notes      *string        `json:"notes"`
	FlagReason *string        `json:"flag_reason"`
	FlagNote   *string        `json:"flag_note"`
}

// parseDay returns the day s names as "YYYY-MM-DD", false when it is not a
// date. It also takes a full timestamp, whose own day it is: the API returns a
// scheduled workout's date that way, and the app sends it back when flagging one.
func parseDay(s string) (string, bool) {
	for _, layout := range []string{"2006-01-02", time.RFC3339} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.Format("2006-01-02"), true
		}
	}
	return "", false
}

// startTime returns the request's start time as "HH:MM", false when it is
// not a time of day.
func (req scheduledWorkoutRequest) startTime() (*string, bool) {
	if req.StartTime.value == nil {
		return nil, true
	}
	t, err := time.Parse("15:04", *req.StartTime.value)
	if err != nil {
		return nil, false
	}
	formatted := t.Format("15:04")
	return &formatted, true
}

// Create schedules a workout for the authenticated user on the given date.
func (h *ScheduledWorkoutHandler) Create(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)

	var req scheduledWorkoutRequest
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
	startTime, ok := req.startTime()
	if !ok {
		http.Error(w, "start_time must be HH:MM", http.StatusBadRequest)
		return
	}

	var workoutID *string
	if req.WorkoutID != "" {
		workoutID = &req.WorkoutID
		if h.ugcValidator != nil {
			if err := h.ugcValidator.ValidateWorkout(r.Context(), req.WorkoutID); err != nil {
				if errors.Is(err, db.ErrObjectionableUGC) {
					http.Error(w, err.Error(), http.StatusUnprocessableEntity)
				} else {
					telemetry.Logf(r.Context(), "ScheduledWorkoutHandler.Create: %v", err)
					http.Error(w, "database error", http.StatusInternalServerError)
				}
				return
			}
		}
	}
	item, err := h.store.Create(r.Context(), userID, workoutID, date, startTime, req.Notes)
	if err != nil {
		if writeWorkoutArchived(w, err) {
			return
		}
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "workout not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "ScheduledWorkoutHandler.Create: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(item)
}

// Update changes the date, start time and/or notes of an existing scheduled workout.
func (h *ScheduledWorkoutHandler) Update(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	userID := authmiddleware.GetUserID(r)

	var req scheduledWorkoutRequest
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
	startTime, ok := req.startTime()
	if !ok {
		http.Error(w, "start_time must be HH:MM", http.StatusBadRequest)
		return
	}

	if req.FlagReason != nil {
		switch *req.FlagReason {
		case "wrong_sets_reps", "wrong_exercise", "missing_info", "other":
		default:
			http.Error(w, "flag_reason must be one of: wrong_sets_reps, wrong_exercise, missing_info, other", http.StatusBadRequest)
			return
		}
	}

	item, err := h.store.Update(r.Context(), id, userID, date, db.StartTimeChange{Set: req.StartTime.set, Value: startTime}, req.Notes, req.FlagReason, req.FlagNote)
	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if err != nil {
		telemetry.Logf(r.Context(), "ScheduledWorkoutHandler.Update: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(item)
}

// Delete removes a scheduled workout owned by the authenticated user.
func (h *ScheduledWorkoutHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	userID := authmiddleware.GetUserID(r)

	if err := h.store.Delete(r.Context(), id, userID); err != nil {
		writeStoreError(w, r, err, "ScheduledWorkoutHandler.Delete", "not found", id)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
