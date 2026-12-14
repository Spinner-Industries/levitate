package handlers

import (
	"encoding/json"
	"net/http"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
)

type E1RMHandler struct {
	store *db.E1RMStore
}

func NewE1RMHandler(store *db.E1RMStore) *E1RMHandler {
	return &E1RMHandler{store: store}
}

// ByMovement returns each movement's per-session RIR-corrected e1RM. ?unit=
// picks lb (the default, like a logged set's weight_unit) or kg.
func (h *E1RMHandler) ByMovement(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	unit := r.URL.Query().Get("unit")
	if unit == "" {
		unit = "lb"
	}
	if unit != "lb" && unit != "kg" {
		http.Error(w, "unit must be lb or kg", http.StatusBadRequest)
		return
	}
	movements, err := h.store.ByMovement(r.Context(), userID, unit)
	if err != nil {
		telemetry.Logf(r.Context(), "E1RMHandler.ByMovement: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(movements)
}
