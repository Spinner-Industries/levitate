package handlers

import (
	"encoding/json"
	"net/http"
	"time"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/adaptive"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
)

// ScheduleSuggestionHandler serves the adherence-driven schedule suggestion
// (ADR 031 Task 20). It stores nothing: the client passes when it last showed
// a suggestion as ?previous_at=, and the server applies the suppression.
type ScheduleSuggestionHandler struct {
	store   *db.QueuedWorkoutStore
	cfg     adaptive.ScheduleConfig
	enabled bool
}

func NewScheduleSuggestionHandler(store *db.QueuedWorkoutStore, cfg adaptive.Config) *ScheduleSuggestionHandler {
	return &ScheduleSuggestionHandler{store: store, cfg: cfg.Schedule, enabled: cfg.Enabled(adaptive.RuleScheduleReshaping)}
}

func (h *ScheduleSuggestionHandler) Get(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	var previous *time.Time
	if v := r.URL.Query().Get("previous_at"); v != "" {
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			http.Error(w, "previous_at must be an RFC 3339 timestamp", http.StatusBadRequest)
			return
		}
		previous = &t
	}
	a, err := h.store.ScheduleAdherence(r.Context(), userID, h.cfg.Weeks())
	if err != nil {
		telemetry.Logf(r.Context(), "ScheduleSuggestionHandler.Get: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	ev := h.cfg.Evaluate(adaptive.ScheduleInput{
		HistoryStart: a.HistoryStart, WindowStart: a.WindowStart, WindowEnd: a.WindowStart.AddDate(0, 0, 7*h.cfg.Weeks()),
		Completed: a.Completed, Scheduled: a.Scheduled, Previous: previous, Now: time.Now(),
	})
	if !h.enabled {
		ev.Suggest, ev.SuggestedTimesPerWeek, ev.Message = false, nil, nil
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(ev)
}
