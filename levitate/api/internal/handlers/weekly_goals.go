package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
)

type WeeklyGoalHandler struct {
	store *db.WeeklyGoalStore
}

func NewWeeklyGoalHandler(store *db.WeeklyGoalStore) *WeeklyGoalHandler {
	return &WeeklyGoalHandler{store: store}
}

func thisMonday() time.Time {
	now := time.Now().UTC()
	// ISO week: Monday = 1. Shift Sunday (0) to 7 before subtracting.
	wd := int(now.Weekday())
	if wd == 0 {
		wd = 7
	}
	return now.AddDate(0, 0, -(wd - 1)).Truncate(24 * time.Hour)
}

type weeklyGoalCreateRequest struct {
	Name          string  `json:"name"`
	WorkoutID     *string `json:"workout_id"`
	GoalType      string  `json:"goal_type"`
	TargetMinutes *int    `json:"target_minutes"`
}

type weeklyGoalUpdateRequest struct {
	Name      string  `json:"name"`
	WorkoutID *string `json:"workout_id"`
	SortOrder int     `json:"sort_order"`
}

type weeklyGoalCompleteRequest struct {
	RolledOver bool `json:"rolled_over"`
}

type logProgressRequest struct {
	Minutes int `json:"minutes"`
}

func (h *WeeklyGoalHandler) List(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	weekStart := thisMonday()
	if ws := r.URL.Query().Get("week_start"); ws != "" {
		if t, err := time.Parse("2006-01-02", ws); err == nil {
			weekStart = t
		}
	}
	goals, err := h.store.List(r.Context(), userID, weekStart)
	if err != nil {
		telemetry.Logf(r.Context(), "WeeklyGoalHandler.List: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(goals)
}

func (h *WeeklyGoalHandler) Create(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	var req weeklyGoalCreateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.Name == "" {
		http.Error(w, "name is required", http.StatusBadRequest)
		return
	}
	if req.GoalType == "progress" && (req.TargetMinutes == nil || *req.TargetMinutes <= 0) {
		http.Error(w, "target_minutes must be positive for progress goals", http.StatusBadRequest)
		return
	}
	goal, err := h.store.Create(r.Context(), userID, req.Name, req.WorkoutID, req.GoalType, req.TargetMinutes, thisMonday())
	if err != nil {
		telemetry.Logf(r.Context(), "WeeklyGoalHandler.Create: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(goal)
}

func (h *WeeklyGoalHandler) Update(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	userID := authmiddleware.GetUserID(r)
	var req weeklyGoalUpdateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.Name == "" {
		http.Error(w, "name is required", http.StatusBadRequest)
		return
	}
	goal, err := h.store.Update(r.Context(), id, userID, req.Name, req.WorkoutID, req.SortOrder)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "WeeklyGoalHandler.Update: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(goal)
}

func (h *WeeklyGoalHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	userID := authmiddleware.GetUserID(r)
	if err := h.store.Archive(r.Context(), id, userID); err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *WeeklyGoalHandler) Complete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	userID := authmiddleware.GetUserID(r)
	var req weeklyGoalCompleteRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if _, err := h.store.Complete(r.Context(), id, userID, thisMonday(), req.RolledOver); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "WeeklyGoalHandler.Complete: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *WeeklyGoalHandler) Uncomplete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	userID := authmiddleware.GetUserID(r)
	if _, err := h.store.Uncomplete(r.Context(), id, userID, thisMonday()); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "WeeklyGoalHandler.Uncomplete: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *WeeklyGoalHandler) LogProgress(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	userID := authmiddleware.GetUserID(r)
	var req logProgressRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Minutes <= 0 {
		http.Error(w, "minutes must be a positive integer", http.StatusBadRequest)
		return
	}
	log, err := h.store.LogProgress(r.Context(), id, userID, thisMonday(), req.Minutes)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found or goal is not a progress goal", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "WeeklyGoalHandler.LogProgress: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(log)
}

func (h *WeeklyGoalHandler) History(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	userID := authmiddleware.GetUserID(r)
	limit := 12
	if l := r.URL.Query().Get("limit"); l != "" {
		if n, err := strconv.Atoi(l); err == nil && n > 0 {
			limit = n
		}
	}
	history, err := h.store.History(r.Context(), id, userID, limit)
	if err != nil {
		telemetry.Logf(r.Context(), "WeeklyGoalHandler.History: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(history)
}
