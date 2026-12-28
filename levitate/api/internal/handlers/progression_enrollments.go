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

type ProgressionEnrollmentHandler struct {
	store          *db.ProgressionEnrollmentStore
	scheduledStore *db.ScheduledWorkoutStore
	ugcValidator   *db.UGCContentValidator
}

func NewProgressionEnrollmentHandler(store *db.ProgressionEnrollmentStore, scheduledStore *db.ScheduledWorkoutStore, validators ...*db.UGCContentValidator) *ProgressionEnrollmentHandler {
	h := &ProgressionEnrollmentHandler{store: store, scheduledStore: scheduledStore}
	if len(validators) > 0 {
		h.ugcValidator = validators[0]
	}
	return h
}

func (h *ProgressionEnrollmentHandler) List(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	items, err := h.store.List(r.Context(), userID)
	if err != nil {
		telemetry.Logf(r.Context(), "ProgressionEnrollmentHandler.List: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(items)
}

type enrollmentCreateRequest struct {
	ProgressionID string `json:"progression_id"`
	StartDate     string `json:"start_date"` // "YYYY-MM-DD"
}

func (h *ProgressionEnrollmentHandler) Create(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	var req enrollmentCreateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	if req.ProgressionID == "" {
		http.Error(w, "progression_id is required", http.StatusBadRequest)
		return
	}
	if req.StartDate == "" {
		http.Error(w, "start_date is required", http.StatusBadRequest)
		return
	}
	startDate, ok := parseDay(req.StartDate)
	if !ok {
		http.Error(w, "start_date must be YYYY-MM-DD", http.StatusBadRequest)
		return
	}
	if h.ugcValidator != nil {
		if err := h.ugcValidator.ValidateProgression(r.Context(), req.ProgressionID); err != nil {
			if errors.Is(err, db.ErrObjectionableUGC) {
				http.Error(w, err.Error(), http.StatusUnprocessableEntity)
			} else {
				telemetry.Logf(r.Context(), "ProgressionEnrollmentHandler.Create: %v", err)
				http.Error(w, "database error", http.StatusInternalServerError)
			}
			return
		}
	}

	e, created, err := h.store.Create(r.Context(), userID, req.ProgressionID, startDate)
	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "progression not found", http.StatusNotFound)
		return
	}
	if err != nil {
		telemetry.Logf(r.Context(), "ProgressionEnrollmentHandler.Create: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if created {
		w.WriteHeader(http.StatusCreated)
	}
	json.NewEncoder(w).Encode(e)
}

type enrollmentUpdateRequest struct {
	Status            string `json:"status"`
	LastScheduledWeek int    `json:"last_scheduled_week"`
}

func (h *ProgressionEnrollmentHandler) Update(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	userID := authmiddleware.GetUserID(r)
	var req enrollmentUpdateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	if req.Status == "" {
		req.Status = "active"
	}

	e, err := h.store.Update(r.Context(), id, userID, req.Status, req.LastScheduledWeek)
	if err != nil {
		writeStoreError(w, r, err, "ProgressionEnrollmentHandler.Update", "not found", id)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(e)
}

func (h *ProgressionEnrollmentHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	userID := authmiddleware.GetUserID(r)
	if err := h.store.Delete(r.Context(), id, userID); err != nil {
		writeStoreError(w, r, err, "ProgressionEnrollmentHandler.Delete", "not found", id)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type weekAssignment struct {
	WorkoutRootID string `json:"workout_root_id"`
	Version       int    `json:"version"`
	DayInWeek     int    `json:"day_in_week"`
	Date          string `json:"date"` // "YYYY-MM-DD"
}

type scheduleWeekRequest struct {
	WeekNumber  int              `json:"week_number"`
	Assignments []weekAssignment `json:"assignments"`
}

// maxWeekAssignments caps a schedule-week request at one workout a day.
const maxWeekAssignments = 7

// weekAssignments checks a schedule-week request's assignments and converts
// them for the store. A non-empty message is the 400 to send instead.
// An absent day_in_week (0) is the assignment's position, which the cap keeps
// within 1–7.
func weekAssignments(in []weekAssignment) ([]db.WeekAssignment, string) {
	if len(in) == 0 {
		return nil, "assignments must not be empty"
	}
	if len(in) > maxWeekAssignments {
		return nil, "a week takes at most 7 assignments"
	}
	out := make([]db.WeekAssignment, len(in))
	for i, a := range in {
		if a.WorkoutRootID == "" || a.Date == "" {
			return nil, "each assignment must have workout_root_id and date"
		}
		if _, err := time.Parse("2006-01-02", a.Date); err != nil {
			return nil, "date must be a valid YYYY-MM-DD date"
		}
		if a.DayInWeek < 0 || a.DayInWeek > 7 {
			return nil, "day_in_week must be between 1 and 7"
		}
		v := a.Version
		if v < 1 {
			v = 1
		}
		out[i] = db.WeekAssignment{
			WorkoutRootID: a.WorkoutRootID,
			Version:       v,
			DayInWeek:     a.DayInWeek,
			Date:          a.Date,
		}
	}
	return out, ""
}

type scheduleWeekResponse struct {
	ScheduledWorkouts []db.ScheduledWorkout    `json:"scheduled_workouts"`
	Enrollment        db.ProgressionEnrollment `json:"enrollment"`
}

func (h *ProgressionEnrollmentHandler) ScheduleWeek(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	userID := authmiddleware.GetUserID(r)

	var req scheduleWeekRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	if req.WeekNumber < 1 {
		http.Error(w, "week_number must be >= 1", http.StatusBadRequest)
		return
	}
	dbAssignments, msg := weekAssignments(req.Assignments)
	if msg != "" {
		http.Error(w, msg, http.StatusBadRequest)
		return
	}
	if h.ugcValidator != nil {
		if err := h.ugcValidator.ValidateEnrollment(r.Context(), id); err != nil {
			if errors.Is(err, db.ErrObjectionableUGC) {
				http.Error(w, err.Error(), http.StatusUnprocessableEntity)
			} else {
				telemetry.Logf(r.Context(), "ProgressionEnrollmentHandler.ScheduleWeek: %v", err)
				http.Error(w, "database error", http.StatusInternalServerError)
			}
			return
		}
	}

	for _, a := range req.Assignments {
		if h.ugcValidator != nil {
			if err := h.ugcValidator.ValidateWorkout(r.Context(), a.WorkoutRootID); err != nil {
				if errors.Is(err, db.ErrObjectionableUGC) {
					http.Error(w, err.Error(), http.StatusUnprocessableEntity)
				} else {
					telemetry.Logf(r.Context(), "ProgressionEnrollmentHandler.ScheduleWeek: %v", err)
					http.Error(w, "database error", http.StatusInternalServerError)
				}
				return
			}
		}
	}

	scheduled, err := h.scheduledStore.ScheduleWeek(r.Context(), userID, id, req.WeekNumber, dbAssignments)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "workout not found", http.StatusUnprocessableEntity)
			return
		}
		telemetry.Logf(r.Context(), "ProgressionEnrollmentHandler.ScheduleWeek: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}

	enrollment, err := h.store.Get(r.Context(), id, userID)
	if err != nil {
		writeStoreError(w, r, err, "ProgressionEnrollmentHandler.ScheduleWeek", "not found", id)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(scheduleWeekResponse{
		ScheduledWorkouts: scheduled,
		Enrollment:        enrollment,
	})
}
