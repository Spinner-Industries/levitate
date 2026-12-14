package handlers

import (
	"encoding/json"
	"net/http"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/go-chi/chi/v5"
)

type MovementVoteHandler struct {
	store *db.MovementVoteStore
}

func NewMovementVoteHandler(store *db.MovementVoteStore) *MovementVoteHandler {
	return &MovementVoteHandler{store: store}
}

// Vote upserts a user's vote for a movement and returns the new aggregate score.
func (h *MovementVoteHandler) Vote(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	movementID := chi.URLParam(r, "id")

	var req struct {
		Value int `json:"value"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.Value != 1 && req.Value != -1 {
		http.Error(w, "value must be 1 or -1", http.StatusBadRequest)
		return
	}

	result, err := h.store.Upsert(r.Context(), movementID, userID, req.Value)
	if err != nil {
		telemetry.Logf(r.Context(), "MovementVoteHandler.Vote: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}
