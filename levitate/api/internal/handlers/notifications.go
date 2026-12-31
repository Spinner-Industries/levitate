package handlers

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
)

// deviceTokenPattern is an APNs device token as the app sends it: hex. Apple
// says not to assume its length, so this only bounds it.
var deviceTokenPattern = regexp.MustCompile(`^[0-9a-f]{32,200}$`)

type NotificationHandler struct {
	store *db.NotificationStore
}

func NewNotificationHandler(store *db.NotificationStore) *NotificationHandler {
	return &NotificationHandler{store: store}
}

// PutDevice handles PUT /devices/{token} with an optional {"environment":
// "sandbox"|"production", "bundle_id": "…"} (production and no bundle ID by
// default): registers the caller's APNs token, taking it over from any other
// account that had it, and returns it. The bundle ID is stored as given; the
// push sender decides whether to use it. A token that is not hex, or an unknown environment, is a 400.
func (h *NotificationHandler) PutDevice(w http.ResponseWriter, r *http.Request) {
	token := strings.ToLower(chi.URLParam(r, "token"))
	if !deviceTokenPattern.MatchString(token) {
		http.Error(w, "invalid device token", http.StatusBadRequest)
		return
	}
	var req struct {
		Environment string  `json:"environment"`
		BundleID    *string `json:"bundle_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	switch req.Environment {
	case "":
		req.Environment = db.DeviceEnvironmentProduction
	case db.DeviceEnvironmentProduction, db.DeviceEnvironmentSandbox:
	default:
		http.Error(w, "environment must be production or sandbox", http.StatusBadRequest)
		return
	}
	if req.BundleID != nil && *req.BundleID == "" {
		req.BundleID = nil
	}
	device, err := h.store.RegisterDevice(r.Context(), authmiddleware.GetUserID(r), token, req.Environment, req.BundleID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "profile not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "NotificationHandler.PutDevice: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(device)
}

// DeleteDevice handles DELETE /devices/{token}: forgets the caller's token,
// as on sign-out. A token the caller does not have is still a 204.
func (h *NotificationHandler) DeleteDevice(w http.ResponseWriter, r *http.Request) {
	token := strings.ToLower(chi.URLParam(r, "token"))
	if !deviceTokenPattern.MatchString(token) {
		http.Error(w, "invalid device token", http.StatusBadRequest)
		return
	}
	if err := h.store.UnregisterDevice(r.Context(), authmiddleware.GetUserID(r), token); err != nil {
		telemetry.Logf(r.Context(), "NotificationHandler.DeleteDevice: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// GetPrefs handles GET /me/notification-prefs: every preference group and
// whether it is on.
func (h *NotificationHandler) GetPrefs(w http.ResponseWriter, r *http.Request) {
	prefs, err := h.store.Prefs(r.Context(), authmiddleware.GetUserID(r))
	writePrefs(w, r, prefs, err)
}

// PatchPrefs handles PATCH /me/notification-prefs with any of the groups as
// booleans, e.g. {"comments": false}, and returns them all. An unknown group
// or a value that is not a boolean is a 400.
func (h *NotificationHandler) PatchPrefs(w http.ResponseWriter, r *http.Request) {
	var changes map[string]bool
	if err := json.NewDecoder(r.Body).Decode(&changes); err != nil {
		http.Error(w, "body must be an object of booleans", http.StatusBadRequest)
		return
	}
	prefs, err := h.store.UpdatePrefs(r.Context(), authmiddleware.GetUserID(r), changes)
	if errors.Is(err, db.ErrUnknownNotificationPref) {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	writePrefs(w, r, prefs, err)
}

func writePrefs(w http.ResponseWriter, r *http.Request, prefs map[string]bool, err error) {
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "profile not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "writePrefs: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(prefs)
}
