package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
)

type HomeHandler struct {
	store      *db.HomeStore
	queueStore *db.QueuedWorkoutStore
}

func NewHomeHandler(store *db.HomeStore, queueStore *db.QueuedWorkoutStore) *HomeHandler {
	return &HomeHandler{
		store:      store,
		queueStore: queueStore,
	}
}

// Get returns the home feed for the authenticated user.
func (h *HomeHandler) Get(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	ctx := r.Context()

	now := time.Now().UTC()
	today := now.Truncate(24 * time.Hour)
	weekStart := thisMonday()
	nextMonday := weekStart.AddDate(0, 0, 7)

	thisWeek, err := h.queueStore.List(ctx, userID, thisSunday())
	if err != nil {
		telemetry.Logf(r.Context(), "HomeHandler.Get: QueuedWorkoutStore.List: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}

	todayScheduled, err := h.store.GetTodayScheduled(ctx, userID, today)
	if err != nil {
		telemetry.Logf(r.Context(), "HomeHandler.Get: GetTodayScheduled: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}

	unscheduled, err := h.store.GetUnscheduledWorkouts(ctx, userID, weekStart, nextMonday)
	if err != nil {
		telemetry.Logf(r.Context(), "HomeHandler.Get: GetUnscheduledWorkouts: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}

	message, err := h.store.GetDailyMessage(ctx, userID, today)
	if err != nil {
		telemetry.Logf(r.Context(), "HomeHandler.Get: GetDailyMessage: %v", err)
	}
	if message == "" {
		message = dailyMessage(thisWeek)
		if setErr := h.store.SetDailyMessage(ctx, userID, today, message); setErr != nil {
			telemetry.Logf(r.Context(), "HomeHandler.Get: SetDailyMessage: %v", setErr)
		}
	}

	feed := db.HomeFeed{
		ThisWeek:            thisWeek,
		TodayScheduled:      todayScheduled,
		UnscheduledWorkouts: unscheduled,
		DailyMessage:        message,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(feed)
}

// dailyMessage returns a short motivational message based on this week's queue.
func dailyMessage(queued []db.QueuedWorkout) string {
	if len(queued) == 0 {
		return "Every workout counts — let's make today great!"
	}
	if len(queued) == 1 {
		return "One workout queued this week — let's get it done!"
	}
	return fmt.Sprintf("%d workouts planned this week — stay focused and keep pushing!", len(queued))
}
