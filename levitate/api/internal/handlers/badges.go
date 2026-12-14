package handlers

import (
	"encoding/json"
	"net/http"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
)

type BadgeHandler struct {
	store *db.BadgeStore
}

func NewBadgeHandler(store *db.BadgeStore) *BadgeHandler {
	return &BadgeHandler{store: store}
}

type badgesResponse struct {
	Earned   []db.EarnedBadge   `json:"earned"`
	Progress []db.BadgeProgress `json:"progress"`
}

// List serves the Records & Badges screen (ADR 052): every earned tier, and
// progress toward each family's next one.
func (h *BadgeHandler) List(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	earned, err := h.store.Earned(r.Context(), userID)
	if err != nil {
		telemetry.Logf(r.Context(), "BadgeHandler.List: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	progress, err := h.store.Progress(r.Context(), userID)
	if err != nil {
		telemetry.Logf(r.Context(), "BadgeHandler.List: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(badgesResponse{Earned: earned, Progress: progress})
}
