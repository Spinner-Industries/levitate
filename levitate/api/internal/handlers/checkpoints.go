package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type CheckpointHandler struct {
	store *db.CheckpointStore
}

func NewCheckpointHandler(store *db.CheckpointStore) *CheckpointHandler {
	return &CheckpointHandler{store: store}
}

func writeCheckpointError(w http.ResponseWriter, r *http.Request, err error) {
	var conditions *db.CheckpointConditionsError
	switch {
	case errors.As(err, &conditions):
		// Nothing was recorded; the client shows the warnings and may resend
		// with acknowledge_warnings to keep the result as not comparable.
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnprocessableEntity)
		json.NewEncoder(w).Encode(map[string]any{"error": err.Error(), "warnings": conditions.Warnings})
	case errors.Is(err, db.ErrInvalidCheckpointSlot), errors.Is(err, db.ErrInvalidCheckpointMovement),
		errors.Is(err, db.ErrInvalidCheckpointLoad), errors.Is(err, db.ErrInvalidCheckpointUnit),
		errors.Is(err, db.ErrInvalidCheckpointDate), errors.Is(err, db.ErrInvalidCheckpointReps),
		errors.Is(err, db.ErrInvalidCheckpointMinute), errors.Is(err, db.ErrCheckpointProtocolChanged):
		http.Error(w, err.Error(), http.StatusBadRequest)
	case errors.Is(err, db.ErrCheckpointTooSoon), errors.Is(err, db.ErrCheckpointAlreadyScheduled):
		http.Error(w, err.Error(), http.StatusConflict)
	case errors.Is(err, pgx.ErrNoRows):
		http.Error(w, "not found", http.StatusNotFound)
	default:
		telemetry.Logf(r.Context(), "writeCheckpointError: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
	}
}

// List returns every slot's scheduled checkpoint, history and offer state.
func (h *CheckpointHandler) List(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	checkpoints, err := h.store.List(r.Context(), userID)
	if err != nil {
		telemetry.Logf(r.Context(), "CheckpointHandler.List: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(db.BuildCheckpointSlots(checkpoints, time.Now()))
}

func (h *CheckpointHandler) Schedule(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	var req db.CheckpointRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	c, err := h.store.Schedule(r.Context(), userID, req)
	if err != nil {
		writeCheckpointError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(c)
}

func (h *CheckpointHandler) Record(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	userID := authmiddleware.GetUserID(r)
	if _, err := uuid.Parse(id); err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	var req db.CheckpointResult
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	c, err := h.store.Record(r.Context(), id, userID, req)
	if err != nil {
		writeCheckpointError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(c)
}

func (h *CheckpointHandler) Cancel(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	userID := authmiddleware.GetUserID(r)
	if _, err := uuid.Parse(id); err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if err := h.store.Cancel(r.Context(), id, userID); err != nil {
		writeCheckpointError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
