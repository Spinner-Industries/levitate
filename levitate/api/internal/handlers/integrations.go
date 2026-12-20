package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/integrations"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
)

type IntegrationHandler struct {
	store    *db.IntegrationConnectionStore
	registry *integrations.Registry
}

func NewIntegrationHandler(store *db.IntegrationConnectionStore, registry *integrations.Registry) *IntegrationHandler {
	return &IntegrationHandler{store: store, registry: registry}
}

// integrationStatus is one provider as the caller sees it. It never carries a
// token.
type integrationStatus struct {
	Provider    string     `json:"provider"`
	Kind        string     `json:"kind"`
	Name        string     `json:"name"`
	Available   bool       `json:"available"`
	Connected   bool       `json:"connected"`
	Status      *string    `json:"status"`
	AccountName *string    `json:"account_name"`
	LastSyncAt  *time.Time `json:"last_sync_at"`
	LastError   *string    `json:"last_error"`
	// Importing is true while a new connection's first import runs: it is
	// connected, has not synced, and has no error. ImportedCount is how
	// many activities came from the provider so far.
	Importing     bool `json:"importing"`
	ImportedCount int  `json:"imported_count"`
}

// List returns every known provider, with the caller's connection to it.
func (h *IntegrationHandler) List(w http.ResponseWriter, r *http.Request) {
	connections, err := h.store.List(r.Context(), authmiddleware.GetUserID(r))
	if err != nil {
		telemetry.Logf(r.Context(), "IntegrationHandler.List: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	out := []integrationStatus{}
	for _, p := range h.registry.Providers() {
		var connection *db.IntegrationConnection
		for i := range connections {
			if connections[i].Provider == p.Name {
				connection = &connections[i]
			}
		}
		out = append(out, statusOf(p, connection))
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(out)
}

// statusOf is provider p with the caller's connection to it, nil when there
// is none.
func statusOf(p integrations.Provider, c *db.IntegrationConnection) integrationStatus {
	s := integrationStatus{Provider: p.Name, Kind: p.Kind, Name: p.Label, Available: p.Available}
	if c != nil {
		status := c.Status
		s.Connected, s.Status, s.AccountName, s.LastSyncAt, s.LastError = true, &status, c.ExternalAccountName, c.LastSyncAt, c.LastError
		s.Importing = c.Status == "connected" && c.LastSyncAt == nil && c.LastError == nil
		s.ImportedCount = c.ImportedCount
	}
	return s
}

// Disconnect removes the caller's connection to the provider, revoking it
// with the provider when it can. With ?delete_calendar=true it first deletes
// the calendar the integration made (Google Calendar's Levitate calendar).
// With ?delete_activities=true it also deletes the activities that came from
// the provider, whichever it is (Apple Health's workouts, Strava's rides),
// without tombstones. It deletes them before the connection, so a retry after
// a failure finds the connection still there.
func (h *IntegrationHandler) Disconnect(w http.ResponseWriter, r *http.Request) {
	provider := chi.URLParam(r, "provider")
	if _, ok := h.registry.Get(provider); !ok {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	deleteCalendar := false
	if raw := r.URL.Query().Get("delete_calendar"); raw != "" {
		var err error
		if deleteCalendar, err = strconv.ParseBool(raw); err != nil {
			http.Error(w, "delete_calendar must be true or false", http.StatusBadRequest)
			return
		}
	}
	deleteActivities := false
	if raw := r.URL.Query().Get("delete_activities"); raw != "" {
		var err error
		if deleteActivities, err = strconv.ParseBool(raw); err != nil {
			http.Error(w, "delete_activities must be true or false", http.StatusBadRequest)
			return
		}
	}
	if deleteCalendar && deleteActivities {
		http.Error(w, "delete_calendar and delete_activities cannot be combined", http.StatusBadRequest)
		return
	}
	userID := authmiddleware.GetUserID(r)
	var err error
	if deleteActivities {
		if _, err = h.store.Get(r.Context(), userID, provider); err == nil {
			err = h.store.DeleteActivities(r.Context(), userID, provider)
		}
	}
	if err == nil {
		err = h.registry.Disconnect(r.Context(), h.store, userID, provider, deleteCalendar)
	}
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		http.Error(w, "not connected", http.StatusNotFound)
	case errors.Is(err, integrations.ErrNoDataToRemove):
		http.Error(w, "this provider has no calendar to delete", http.StatusBadRequest)
	case errors.Is(err, integrations.ErrRemoveData):
		telemetry.Logf(r.Context(), "IntegrationHandler.Disconnect: provider=%s %v", provider, err)
		http.Error(w, "could not delete the calendar; still connected", http.StatusBadGateway)
	case err != nil:
		telemetry.Logf(r.Context(), "IntegrationHandler.Disconnect: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
