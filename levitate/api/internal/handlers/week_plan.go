package handlers

import (
	"encoding/json"
	"net/http"
	"time"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/estimate"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/weekstats"
)

type WeekPlanHandler struct {
	store *db.WeekPlanStore
}

func NewWeekPlanHandler(store *db.WeekPlanStore) *WeekPlanHandler {
	return &WeekPlanHandler{store: store}
}

// weekPlanResponse is a db.WeekPlan with each entry's estimate, the week's
// totals and its warnings.
type weekPlanResponse struct {
	WeekStart string              `json:"week_start"`
	Entries   []weekPlanEntry     `json:"entries"`
	Orphans   []db.WeekPlanOrphan `json:"orphans"`
	Totals    weekPlanTotals      `json:"totals"`
	Warnings  []weekstats.Warning `json:"warnings"`
	// Targets are the user's weekly training targets against this week.
	Targets []weekstats.TargetResult `json:"targets"`
	// Activities are the week's activities, oldest first; totals count them
	// under done_outside.
	Activities []db.WeekPlanActivity `json:"activities"`
}

type weekPlanEntry struct {
	db.WeekPlanEntry
	Estimate estimate.Estimate `json:"estimate"`
}

// weekPlanTotals count a workout once per day it is scheduled and once per
// session still unscheduled.
type weekPlanTotals struct {
	RequiredSec     int `json:"required_sec"`
	WithOptionalSec int `json:"with_optional_sec"`
	weekstats.Totals
}

// estimateWeekPlan estimates every entry of plan, totals the week and lists
// its warnings.
func estimateWeekPlan(plan db.WeekPlan) weekPlanResponse {
	resp := weekPlanResponse{WeekStart: plan.WeekStart, Entries: []weekPlanEntry{}, Orphans: plan.Orphans, Activities: plan.Activities}
	if resp.Activities == nil {
		resp.Activities = []db.WeekPlanActivity{}
	}
	resp.Totals.Totals, resp.Warnings = weekstats.Compute(plan)
	resp.Targets = weekstats.EvaluateTargets(plan, plan.Targets)
	for _, e := range plan.Entries {
		est := estimate.Workout(e.Workout)
		times := len(e.Days) + e.UnscheduledCount
		resp.Totals.RequiredSec += est.RequiredSec * times
		resp.Totals.WithOptionalSec += est.WithOptionalSec * times
		resp.Entries = append(resp.Entries, weekPlanEntry{WeekPlanEntry: e, Estimate: est})
	}
	return resp
}

// Get returns the caller's week plan. Optional query param: week_start, a
// Monday ("YYYY-MM-DD"); defaults to this week.
func (h *WeekPlanHandler) Get(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	weekStart := thisMonday()
	if ws := r.URL.Query().Get("week_start"); ws != "" {
		t, err := time.Parse("2006-01-02", ws)
		if err != nil {
			http.Error(w, "week_start must be a date (YYYY-MM-DD)", http.StatusBadRequest)
			return
		}
		if t.Weekday() != time.Monday {
			http.Error(w, "week_start must be a Monday", http.StatusBadRequest)
			return
		}
		weekStart = t
	}
	plan, err := h.store.Get(r.Context(), userID, weekStart)
	if err != nil {
		telemetry.Logf(r.Context(), "WeekPlanHandler.Get: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(estimateWeekPlan(plan))
}
