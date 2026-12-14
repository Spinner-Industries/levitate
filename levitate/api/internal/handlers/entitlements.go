package handlers

import (
	"encoding/json"
	"net/http"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
)

// EntitlementHandler serves GET /user-entitlements for the 1.2 and 1.3 apps
// only. They hide features unless this route says the user may have them, so
// it answers coach — the top level, which holds Plus — for everyone, now that
// every feature is free (ADR 069). The 1.4 app never calls it. Delete it once
// APP_CONFIG_MIN_SUPPORTED_VERSION is at least 1.4.0.
type EntitlementHandler struct {
	store *db.EntitlementStore
}

func NewEntitlementHandler(store *db.EntitlementStore) *EntitlementHandler {
	return &EntitlementHandler{store: store}
}

// List answers {level, entitlements} with ?include=level (the 1.3 app) and
// the bare array without (the 1.2 app).
func (h *EntitlementHandler) List(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	entitlements, err := h.store.ListEntitlements(r.Context(), userID)
	if err != nil {
		telemetry.Logf(r.Context(), "EntitlementHandler.List: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if r.URL.Query().Get("include") != "level" {
		json.NewEncoder(w).Encode(entitlements)
		return
	}
	json.NewEncoder(w).Encode(struct {
		Level        string           `json:"level"`
		Entitlements []db.Entitlement `json:"entitlements"`
	}{"coach", entitlements})
}
