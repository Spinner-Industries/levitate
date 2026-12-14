package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strconv"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/adaptive"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
)

var uuidRE = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

type WorkoutLogHandler struct {
	store   *db.WorkoutLogStore
	records *db.PersonalRecordStore
	engine  *adaptive.Engine
	badges  BadgeEvaluator
	hub     *TogetherHub
}

// BadgeEvaluator records the badge tiers a saved workout log crossed and
// returns the ones it newly earned (ADR 052); *db.BadgeStore in production.
type BadgeEvaluator interface {
	Evaluate(ctx context.Context, userID, logID string) ([]db.EarnedBadge, error)
}

func NewWorkoutLogHandler(store *db.WorkoutLogStore, records *db.PersonalRecordStore) *WorkoutLogHandler {
	return &WorkoutLogHandler{store: store, records: records}
}

// WithAdaptiveEngine runs the adaptive engine after each logged workout, so
// the next fetch of an opted-in workout already carries its adjustments and
// any deload a fatigue signal calls for is already offered.
func (h *WorkoutLogHandler) WithAdaptiveEngine(engine *adaptive.Engine) *WorkoutLogHandler {
	h.engine = engine
	return h
}

// WithTogetherHub tells a together session's open streams when a log saved
// from it finishes someone (ADR 063).
func (h *WorkoutLogHandler) WithTogetherHub(hub *TogetherHub) *WorkoutLogHandler {
	h.hub = hub
	return h
}

// WithBadges evaluates badges after each logged workout and returns the newly
// earned ones as badges_earned on the create response.
func (h *WorkoutLogHandler) WithBadges(badges BadgeEvaluator) *WorkoutLogHandler {
	h.badges = badges
	return h
}

type createWorkoutLogRequest struct {
	WorkoutID          *string                `json:"workout_id"`
	ScheduledWorkoutID *string                `json:"scheduled_workout_id"`
	GymID              *string                `json:"gym_id"`
	TogetherSessionID  *string                `json:"together_session_id"`
	DurationSeconds    int                    `json:"duration_seconds"`
	SessionMode        string                 `json:"session_mode"`
	Notes              *string                `json:"notes"`
	SessionRPE         *int                   `json:"session_rpe"`
	Sets               []db.SetLogInput       `json:"sets"`
	ExerciseNotes      []db.ExerciseNoteInput `json:"exercise_notes"`
	// ClientLogID is the app's id for this save, the same on every retry of
	// it, so a retry after a lost response stores no second log (#3102).
	ClientLogID *string `json:"client_log_id"`
	// LocalWeekday is the device's weekday, 0 (Sunday) to 6, so a This Week
	// entry pinned to weekdays settles the day it was done on (#3464).
	LocalWeekday *int `json:"local_weekday"`
	db.Readiness
}

// createWorkoutLogResponse is the saved log plus the workout's newest version
// id. The engine may write new versions while the log is saved, so the client
// needs that id to keep editing the workout it just finished.
type createWorkoutLogResponse struct {
	db.WorkoutLog
	LatestWorkoutID *string `json:"latest_workout_id,omitempty"`
	// BadgesEarned is the badge tiers this log newly crossed; never null.
	BadgesEarned []db.EarnedBadge `json:"badges_earned"`
}

// List serves the user's logs, newest first. ?workout_root_id= keeps every
// version of one workout's logs and ?limit= the newest N (ADR 057, #2355);
// without them it lists everything, as before.
func (h *WorkoutLogHandler) List(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	query := r.URL.Query()
	var filter db.WorkoutLogFilter
	if query.Has("workout_root_id") {
		filter.WorkoutRootID = query.Get("workout_root_id")
		if !uuidRE.MatchString(filter.WorkoutRootID) {
			http.Error(w, "workout_root_id must be a UUID", http.StatusBadRequest)
			return
		}
	}
	if query.Has("limit") {
		limit, err := strconv.Atoi(query.Get("limit"))
		if err != nil || limit < 1 {
			http.Error(w, "limit must be a positive integer", http.StatusBadRequest)
			return
		}
		filter.Limit = limit
	}
	logs, err := h.store.ListFiltered(r.Context(), userID, filter)
	if err != nil {
		telemetry.Logf(r.Context(), "WorkoutLogHandler.List: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(logs)
}

func (h *WorkoutLogHandler) GetDetail(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	id := chi.URLParam(r, "id")
	detail, err := h.store.GetDetail(r.Context(), id, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
		} else {
			telemetry.Logf(r.Context(), "WorkoutLogHandler.GetDetail: %v", err)
			http.Error(w, "database error", http.StatusInternalServerError)
		}
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(detail)
}

func (h *WorkoutLogHandler) ListForWorkout(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	workoutID := chi.URLParam(r, "id")
	history, err := h.store.ListForWorkout(r.Context(), workoutID, userID)
	if err != nil {
		telemetry.Logf(r.Context(), "WorkoutLogHandler.ListForWorkout: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(history)
}

func (h *WorkoutLogHandler) LatestSetsPerExercise(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	// The {id} in the route is no longer used to scope the lookup: history is
	// per-user across every workout (#768). The path is kept as-is so existing
	// clients need no change, and this same handler is mounted at the
	// workout-less /latest-sets for free-form sessions, which have no workout
	// id to put in the path.
	sets, err := h.store.LatestSetsPerExercise(r.Context(), userID)
	if err != nil {
		telemetry.Logf(r.Context(), "WorkoutLogHandler.LatestSetsPerExercise: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(sets)
}

func (h *WorkoutLogHandler) BestSetsPerExercise(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	sets, err := h.store.BestSetsPerExercise(r.Context(), userID)
	if err != nil {
		telemetry.Logf(r.Context(), "WorkoutLogHandler.BestSetsPerExercise: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(sets)
}

// Records serves the per-exercise record snapshot (ADR 052). Like best-sets it
// is mounted both at /records and under /my-workouts/{id}, whose id is unused.
func (h *WorkoutLogHandler) Records(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	records, err := h.records.ByExercise(r.Context(), userID)
	if err != nil {
		telemetry.Logf(r.Context(), "WorkoutLogHandler.Records: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(records)
}

func (h *WorkoutLogHandler) Create(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)

	var req createWorkoutLogRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.SessionMode == "" {
		req.SessionMode = "youLead"
	}
	if req.WorkoutID != nil && *req.WorkoutID != "" && !uuidRE.MatchString(*req.WorkoutID) {
		http.Error(w, "invalid workout_id: must be a valid UUID", http.StatusBadRequest)
		return
	}
	if req.GymID != nil && *req.GymID != "" && !uuidRE.MatchString(*req.GymID) {
		http.Error(w, "invalid gym_id: must be a valid UUID", http.StatusBadRequest)
		return
	}
	if req.ScheduledWorkoutID != nil && *req.ScheduledWorkoutID != "" && !uuidRE.MatchString(*req.ScheduledWorkoutID) {
		http.Error(w, "invalid scheduled_workout_id: must be a valid UUID", http.StatusBadRequest)
		return
	}
	if req.TogetherSessionID != nil && *req.TogetherSessionID == "" {
		req.TogetherSessionID = nil
	}
	if req.TogetherSessionID != nil && !uuidRE.MatchString(*req.TogetherSessionID) {
		http.Error(w, "invalid together_session_id: must be a valid UUID", http.StatusBadRequest)
		return
	}
	if req.ClientLogID != nil && *req.ClientLogID == "" {
		req.ClientLogID = nil
	}
	if req.ClientLogID != nil && !uuidRE.MatchString(*req.ClientLogID) {
		http.Error(w, "invalid client_log_id: must be a valid UUID", http.StatusBadRequest)
		return
	}
	if req.LocalWeekday != nil && (*req.LocalWeekday < 0 || *req.LocalWeekday > 6) {
		req.LocalWeekday = nil
	}
	if err := db.ValidateSessionRPE(req.SessionRPE); err != nil {
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}
	if err := req.Readiness.Validate(); err != nil {
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}
	for i := range req.Sets {
		if err := req.Sets[i].NormalizeEffort(); err != nil {
			http.Error(w, err.Error(), http.StatusUnprocessableEntity)
			return
		}
		if err := req.Sets[i].ValidateTerminationReason(); err != nil {
			http.Error(w, err.Error(), http.StatusUnprocessableEntity)
			return
		}
		if err := req.Sets[i].ValidateSetType(); err != nil {
			http.Error(w, err.Error(), http.StatusUnprocessableEntity)
			return
		}
		if c := req.Sets[i].ChosenExerciseID; c != nil && !uuidRE.MatchString(*c) {
			http.Error(w, db.ErrChosenExerciseNotOption.Error(), http.StatusUnprocessableEntity)
			return
		}
	}

	result, created, err := h.store.CreateOnce(r.Context(), req.ClientLogID, req.TogetherSessionID, req.WorkoutID, userID,
		req.SessionMode, req.DurationSeconds, req.Notes, req.SessionRPE, req.Readiness, req.ScheduledWorkoutID, req.GymID, req.Sets, req.ExerciseNotes, req.LocalWeekday)
	if err != nil {
		if errors.Is(err, db.ErrTogetherNotParticipant) {
			http.Error(w, err.Error(), http.StatusForbidden)
			return
		}
		if errors.Is(err, db.ErrGymNotAccessible) {
			http.Error(w, "gym_id is not accessible", http.StatusBadRequest)
			return
		}
		if errors.Is(err, db.ErrWorkoutNotAccessible) {
			http.Error(w, "workout not found", http.StatusNotFound)
			return
		}
		if errors.Is(err, db.ErrScheduledWorkoutNotOwned) {
			http.Error(w, "scheduled_workout_id is not accessible", http.StatusBadRequest)
			return
		}
		if errors.Is(err, db.ErrChosenExerciseNotOption) {
			http.Error(w, err.Error(), http.StatusUnprocessableEntity)
			return
		}
		var wid string
		if req.WorkoutID != nil {
			wid = *req.WorkoutID
		}
		telemetry.Logf(r.Context(), "CreateWorkoutLog failed: workoutID=%s userID=%s sets=%d err=%v", wid, userID, len(req.Sets), err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	if !created {
		// A retry of a save that already committed: the engine and badges ran
		// for it then, so answer with the stored log and change nothing.
		resp := createWorkoutLogResponse{WorkoutLog: result, BadgesEarned: []db.EarnedBadge{}}
		resp.LatestWorkoutID = h.latestWorkoutID(r.Context(), userID, req.WorkoutID)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
		return
	}
	if h.hub != nil && result.TogetherSessionID != nil {
		h.hub.Refresh(r.Context(), *result.TogetherSessionID)
	}
	if h.engine != nil && req.WorkoutID != nil && *req.WorkoutID != "" {
		// The log is saved either way; an engine failure only means no adjustment this time.
		if _, err := h.engine.AfterWorkoutLogged(r.Context(), userID, *req.WorkoutID); err != nil {
			telemetry.Logf(r.Context(), "adaptive engine: workoutID=%s userID=%s err=%v", *req.WorkoutID, userID, err)
		}
	}
	if h.engine != nil {
		if _, err := h.engine.AfterSessionLogged(r.Context(), userID, result.ID); err != nil {
			telemetry.Logf(r.Context(), "adaptive engine: deload check: logID=%s userID=%s err=%v", result.ID, userID, err)
		}
		if _, err := h.engine.AfterPainReported(r.Context(), userID, result.ID); err != nil {
			telemetry.Logf(r.Context(), "adaptive engine: pain check: logID=%s userID=%s err=%v", result.ID, userID, err)
		}
	}
	resp := createWorkoutLogResponse{WorkoutLog: result, BadgesEarned: []db.EarnedBadge{}}
	if h.badges != nil {
		// The log is saved either way; a badge failure only means no badges this time.
		if earned, err := h.badges.Evaluate(r.Context(), userID, result.ID); err != nil {
			telemetry.Logf(r.Context(), "badges: logID=%s userID=%s err=%v", result.ID, userID, err)
		} else {
			resp.BadgesEarned = earned
		}
	}
	resp.LatestWorkoutID = h.latestWorkoutID(r.Context(), userID, req.WorkoutID)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(resp)
}

// latestWorkoutID is the newest version of workoutID, or nil when there is no
// engine, no workout, or no version to report.
func (h *WorkoutLogHandler) latestWorkoutID(ctx context.Context, userID string, workoutID *string) *string {
	if h.engine == nil || workoutID == nil || *workoutID == "" {
		return nil
	}
	latestID, err := h.engine.LatestVersionID(ctx, userID, *workoutID)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			telemetry.Logf(ctx, "adaptive engine: latest version: workoutID=%s userID=%s err=%v", *workoutID, userID, err)
		}
		return nil
	}
	return &latestID
}
