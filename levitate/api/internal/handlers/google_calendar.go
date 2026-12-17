package handlers

import (
	"encoding/json"
	"errors"
	"net/http"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/integrations"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/integrations/googlecalendar"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
)

// GoogleCalendarHandler is Google Calendar's connect flow. Signing in with
// Google is a different OAuth client and grants no calendar access.
type GoogleCalendarHandler struct {
	registry *integrations.Registry
	states   *integrations.States
	calendar *googlecalendar.Service
}

func NewGoogleCalendarHandler(registry *integrations.Registry, states *integrations.States, calendar *googlecalendar.Service) *GoogleCalendarHandler {
	return &GoogleCalendarHandler{registry: registry, states: states, calendar: calendar}
}

func (h *GoogleCalendarHandler) provider(w http.ResponseWriter) (integrations.Provider, bool) {
	p, ok := h.registry.Get(googlecalendar.Provider)
	if !ok || !p.Available {
		http.Error(w, "Google Calendar is not available", http.StatusNotFound)
		return p, false
	}
	return p, true
}

// Connect returns the URL of Google's consent page, carrying a signed state
// for the caller. The client opens it; Google sends the browser back to the
// redirect URI with the code and state for Callback.
func (h *GoogleCalendarHandler) Connect(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.provider(w); !ok {
		return
	}
	state, err := h.states.Issue(authmiddleware.GetUserID(r), googlecalendar.Provider)
	if err != nil {
		telemetry.Logf(r.Context(), "GoogleCalendarHandler.Connect: %v", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"url": h.calendar.AuthURL(state)})
}

// Callback finishes the connect with Google's answer: code and state, or
// error when the user declined. It makes the Levitate calendar (or keeps the
// one already there) and returns the connection.
func (h *GoogleCalendarHandler) Callback(w http.ResponseWriter, r *http.Request) {
	p, ok := h.provider(w)
	if !ok {
		return
	}
	ctx, userID, q := r.Context(), authmiddleware.GetUserID(r), r.URL.Query()
	err := h.states.Consume(ctx, q.Get("state"), userID, googlecalendar.Provider)
	switch {
	case errors.Is(err, integrations.ErrStateInvalid), errors.Is(err, integrations.ErrStateExpired), errors.Is(err, integrations.ErrStateUsed):
		http.Error(w, "the connect link is invalid or expired; start again", http.StatusBadRequest)
		return
	case err != nil:
		telemetry.Logf(ctx, "GoogleCalendarHandler.Callback: state: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	if q.Get("error") != "" {
		http.Error(w, "Google Calendar access was not granted", http.StatusBadRequest)
		return
	}
	if q.Get("code") == "" {
		http.Error(w, "code is required", http.StatusBadRequest)
		return
	}

	connection, err := h.calendar.Connect(ctx, userID, q.Get("code"))
	switch {
	case errors.Is(err, googlecalendar.ErrDenied):
		http.Error(w, "Google Calendar access was not granted", http.StatusBadRequest)
		return
	case errors.Is(err, googlecalendar.ErrInvalidGrant):
		http.Error(w, "Google refused the code; start again", http.StatusBadRequest)
		return
	case err != nil:
		telemetry.Logf(ctx, "GoogleCalendarHandler.Callback: connect userID=%s: %v", userID, err)
		http.Error(w, "could not connect Google Calendar", http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(statusOf(p, &connection))
}

// Notify is Google's notification that a watched calendar changed. It is
// public: it trusts nothing in the request but the channel id and token,
// which must match a channel this API opened (404 when no channel has the
// id, 403 when the token is wrong). It queues the connection's sync and
// answers at once.
func (h *GoogleCalendarHandler) Notify(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.provider(w); !ok {
		return
	}
	err := h.calendar.Notified(r.Context(), r.Header.Get("X-Goog-Channel-ID"), r.Header.Get("X-Goog-Channel-Token"))
	switch {
	case errors.Is(err, googlecalendar.ErrUnknownChannel):
		http.Error(w, "unknown channel", http.StatusNotFound)
	case errors.Is(err, googlecalendar.ErrForgedChannel):
		http.Error(w, "forbidden", http.StatusForbidden)
	case err != nil:
		telemetry.Logf(r.Context(), "GoogleCalendarHandler.Notify: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
	default:
		w.WriteHeader(http.StatusOK)
	}
}
