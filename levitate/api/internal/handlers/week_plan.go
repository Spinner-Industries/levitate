package handlers

import (
	"encoding/json"
	"net/http"
	"time"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
)

type WeekPlanHandler struct {
	store *db.WeekPlanStore
}

func NewWeekPlanHandler(store *db.WeekPlanStore) *WeekPlanHandler {
	return &WeekPlanHandler{store: store}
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
	json.NewEncoder(w).Encode(plan)
}
