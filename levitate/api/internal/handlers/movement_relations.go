package handlers

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/jackc/pgx/v5"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
)

type MovementRelationHandler struct {
	store *db.MovementRelationStore
}

func NewMovementRelationHandler(store *db.MovementRelationStore) *MovementRelationHandler {
	return &MovementRelationHandler{store: store}
}

// List returns all relations for a movement. Public endpoint.
func (h *MovementRelationHandler) List(w http.ResponseWriter, r *http.Request) {
	movementID := chi.URLParam(r, "id")
	relations, err := h.store.List(r.Context(), movementID)
	if err != nil {
		telemetry.Logf(r.Context(), "MovementRelationHandler.List: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(relations)
}

// Create adds a relation with the URL movement as the parent. Admin only.
func (h *MovementRelationHandler) Create(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	parentMovementID := chi.URLParam(r, "id")

	var req struct {
		ChildMovementID string `json:"childMovementId"`
		Type            string `json:"type"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.ChildMovementID == "" {
		http.Error(w, "childMovementId is required", http.StatusBadRequest)
		return
	}
	validRelationTypes := map[string]bool{"variation": true, "regression": true, "progression": true}
	if !validRelationTypes[req.Type] {
		http.Error(w, "type must be one of: variation, regression, progression", http.StatusBadRequest)
		return
	}

	rel, err := h.store.Create(r.Context(), parentMovementID, req.ChildMovementID, req.Type, userID)
	if err != nil {
		telemetry.Logf(r.Context(), "MovementRelationHandler.Create: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(rel)
}

// Delete removes a relation. Only the original creator or an admin may delete.
func (h *MovementRelationHandler) Delete(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	movementID := chi.URLParam(r, "id")
	relationID := chi.URLParam(r, "relationId")

	err := h.store.Delete(r.Context(), relationID, movementID, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if errors.Is(err, db.ErrForbidden) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if err != nil {
		telemetry.Logf(r.Context(), "MovementRelationHandler.Delete: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
