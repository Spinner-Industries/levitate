package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/jackc/pgx/v5"
)

type gettingStartedStep struct {
	Key       string   `json:"key"`
	Done      bool     `json:"done"`
	Providers []string `json:"providers,omitempty"`
}

type gettingStartedResponse struct {
	Steps       []gettingStartedStep `json:"steps"`
	Complete    bool                 `json:"complete"`
	DismissedAt *time.Time           `json:"dismissed_at"`
}

// gettingStarted works the checklist out from userID's rows. The
// connect_integration step counts the providers that import activities and
// are available, and is left out when there are none.
func (h *UserProfileHandler) gettingStarted(ctx context.Context, userID string) (gettingStartedResponse, error) {
	var providers []string
	for _, p := range h.integrations.Providers() {
		if p.ImportsActivities && p.Available {
			providers = append(providers, p.Name)
		}
	}
	g, err := h.store.GettingStarted(ctx, userID, providers)
	if err != nil {
		return gettingStartedResponse{}, err
	}
	steps := []gettingStartedStep{
		{Key: "schedule_workout", Done: g.ScheduledWorkout},
		{Key: "finish_session", Done: g.FinishedSession},
		{Key: "add_activity", Done: g.AddedActivity},
	}
	if len(providers) > 0 {
		steps = append(steps, gettingStartedStep{Key: "connect_integration", Done: g.ConnectedIntegration, Providers: providers})
	}
	complete := true
	for _, s := range steps {
		complete = complete && s.Done
	}
	return gettingStartedResponse{Steps: steps, Complete: complete, DismissedAt: g.DismissedAt}, nil
}

// GetGettingStarted handles GET /user-profile/getting-started: the caller's
// getting started checklist. A read that finds every step done dismisses the
// card for good, so deleting a step's rows later does not bring it back.
func (h *UserProfileHandler) GetGettingStarted(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)

	resp, err := h.gettingStarted(r.Context(), userID)
	if err != nil {
		telemetry.Logf(r.Context(), "UserProfileHandler.GetGettingStarted: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	if resp.Complete && resp.DismissedAt == nil {
		at, err := h.store.DismissGettingStarted(r.Context(), userID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			telemetry.Logf(r.Context(), "UserProfileHandler.GetGettingStarted: %v", err)
			http.Error(w, "database error", http.StatusInternalServerError)
			return
		}
		if err == nil {
			resp.DismissedAt = &at
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

// DismissGettingStarted handles POST /user-profile/getting-started/dismiss:
// it records that the caller dismissed the card, keeping the first time, and
// responds with the checklist.
func (h *UserProfileHandler) DismissGettingStarted(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)

	if _, err := h.store.DismissGettingStarted(r.Context(), userID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "profile not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "UserProfileHandler.DismissGettingStarted: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	resp, err := h.gettingStarted(r.Context(), userID)
	if err != nil {
		telemetry.Logf(r.Context(), "UserProfileHandler.DismissGettingStarted: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}
