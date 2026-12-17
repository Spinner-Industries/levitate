package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"time"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
)

type QueuedWorkoutHandler struct {
	store   *db.QueuedWorkoutStore
	swStore *db.ScheduledWorkoutStore
}

func NewQueuedWorkoutHandler(store *db.QueuedWorkoutStore, swStore *db.ScheduledWorkoutStore) *QueuedWorkoutHandler {
	return &QueuedWorkoutHandler{store: store, swStore: swStore}
}

// thisSunday returns the most recent Sunday in UTC (Sunday-anchored week start).
func thisSunday() time.Time {
	now := time.Now().UTC()
	wd := int(now.Weekday()) // time.Sunday == 0
	return now.AddDate(0, 0, -wd).Truncate(24 * time.Hour)
}

type queuedWorkoutCreateRequest struct {
	WorkoutID    *string `json:"workout_id"`
	WorkoutName  string  `json:"workout_name"`
	RepeatWeekly bool    `json:"repeat_weekly"`
	TimesPerWeek int     `json:"times_per_week"`
	Weekdays     []int   `json:"weekdays"`
}

type queuedWorkoutUpdateRequest struct {
	RepeatWeekly bool    `json:"repeat_weekly"`
	TimesPerWeek int     `json:"times_per_week"`
	SortOrder    int     `json:"sort_order"`
	Notes        *string `json:"notes"`
	// Weekdays left out keeps the entry's pinned days, so an app that does
	// not know them can't unpin it.
	Weekdays *[]int `json:"weekdays"`
}

// normalizeWeekdays sorts and de-duplicates pinned weekdays, each 0 (Sunday)
// to 6, never returning nil; ok is false for a day outside that range.
func normalizeWeekdays(days []int) (out []int, ok bool) {
	out = []int{}
	for _, d := range days {
		if d < 0 || d > 6 {
			return nil, false
		}
		if !slices.Contains(out, d) {
			out = append(out, d)
		}
	}
	slices.Sort(out)
	return out, true
}

func (h *QueuedWorkoutHandler) List(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	weekStart := thisSunday()
	if ws := r.URL.Query().Get("week_start"); ws != "" {
		if t, err := time.Parse("2006-01-02", ws); err == nil {
			weekStart = t
		}
	}
	items, err := h.store.List(r.Context(), userID, weekStart)
	if err != nil {
		telemetry.Logf(r.Context(), "QueuedWorkoutHandler.List: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(items)
}

func (h *QueuedWorkoutHandler) Create(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	var req queuedWorkoutCreateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.WorkoutName == "" {
		http.Error(w, "workout_name is required", http.StatusBadRequest)
		return
	}
	if req.TimesPerWeek <= 0 {
		req.TimesPerWeek = 1
	}
	weekdays, ok := normalizeWeekdays(req.Weekdays)
	if !ok {
		http.Error(w, "weekdays must be 0 (Sunday) to 6", http.StatusBadRequest)
		return
	}
	q, err := h.store.Create(r.Context(), userID, req.WorkoutID, req.WorkoutName, req.RepeatWeekly, req.TimesPerWeek, weekdays, thisSunday())
	if err != nil {
		if writeWorkoutArchived(w, err) {
			return
		}
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "workout not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "QueuedWorkoutHandler.Create: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(q)
}

func (h *QueuedWorkoutHandler) Update(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	userID := authmiddleware.GetUserID(r)
	var req queuedWorkoutUpdateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.TimesPerWeek <= 0 {
		req.TimesPerWeek = 1
	}
	var weekdays []int
	if req.Weekdays != nil {
		var ok bool
		if weekdays, ok = normalizeWeekdays(*req.Weekdays); !ok {
			http.Error(w, "weekdays must be 0 (Sunday) to 6", http.StatusBadRequest)
			return
		}
	}
	q, err := h.store.Update(r.Context(), id, userID, req.RepeatWeekly, req.TimesPerWeek, req.SortOrder, req.Notes, weekdays)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "QueuedWorkoutHandler.Update: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(q)
}

func (h *QueuedWorkoutHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	userID := authmiddleware.GetUserID(r)
	if err := h.store.Delete(r.Context(), id, userID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "QueuedWorkoutHandler.Delete: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type queuedWorkoutAssignRequest struct {
	Date string `json:"date"` // "YYYY-MM-DD"
}

// Assign promotes one session of a queued workout to a dated ScheduledWorkout.
// Decrements times_per_week by 1; deletes the queued item when it reaches 0.
func (h *QueuedWorkoutHandler) Assign(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	userID := authmiddleware.GetUserID(r)

	var req queuedWorkoutAssignRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	if req.Date == "" {
		http.Error(w, "date is required", http.StatusBadRequest)
		return
	}

	workoutID, err := h.store.AssignOne(r.Context(), id, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		if errors.Is(err, db.ErrQueuedWorkoutPinned) {
			http.Error(w, "pinned to weekdays: change its days instead", http.StatusConflict)
			return
		}
		if writeWorkoutArchived(w, err) {
			return
		}
		telemetry.Logf(r.Context(), "QueuedWorkoutHandler.Assign: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}

	sw, err := h.swStore.Create(r.Context(), userID, workoutID, req.Date, nil, nil)
	if err != nil {
		if writeWorkoutArchived(w, err) {
			return
		}
		telemetry.Logf(r.Context(), "QueuedWorkoutHandler.Assign: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(sw)
}

type queuedWorkoutSkipRequest struct {
	Weekday *int `json:"weekday"` // 0 (Sunday) to 6
}

// Skip skips one pinned weekday of this week's entry; its other
// pinned days stay to do.
func (h *QueuedWorkoutHandler) Skip(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	userID := authmiddleware.GetUserID(r)

	var req queuedWorkoutSkipRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	if req.Weekday == nil || *req.Weekday < 0 || *req.Weekday > 6 {
		http.Error(w, "weekday must be 0 (Sunday) to 6", http.StatusBadRequest)
		return
	}

	q, err := h.store.SkipDay(r.Context(), id, userID, *req.Weekday)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		if errors.Is(err, db.ErrWeekdayNotPinned) {
			http.Error(w, "not pinned to that weekday", http.StatusConflict)
			return
		}
		telemetry.Logf(r.Context(), "QueuedWorkoutHandler.Skip: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(q)
}
