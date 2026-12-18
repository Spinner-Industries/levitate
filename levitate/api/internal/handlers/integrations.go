package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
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
		s := integrationStatus{Provider: p.Name, Name: p.Label, Available: p.Available}
		for _, c := range connections {
			if c.Provider == p.Name {
				status := c.Status
				s.Connected, s.Status, s.AccountName, s.LastSyncAt, s.LastError = true, &status, c.ExternalAccountName, c.LastSyncAt, c.LastError
				s.Importing = c.Status == "connected" && c.LastSyncAt == nil && c.LastError == nil
				s.ImportedCount = c.ImportedCount
			}
		}
		out = append(out, s)
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(out)
}

// Disconnect removes the caller's connection to the provider, revoking it
// with the provider when it can.
func (h *IntegrationHandler) Disconnect(w http.ResponseWriter, r *http.Request) {
	provider := chi.URLParam(r, "provider")
	if _, ok := h.registry.Get(provider); !ok {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	err := h.registry.Disconnect(r.Context(), h.store, authmiddleware.GetUserID(r), provider)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		http.Error(w, "not connected", http.StatusNotFound)
	case err != nil:
		telemetry.Logf(r.Context(), "IntegrationHandler.Disconnect: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
