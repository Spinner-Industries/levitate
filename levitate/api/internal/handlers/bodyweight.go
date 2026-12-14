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

type BodyweightHandler struct {
	store *db.BodyweightStore
}

func NewBodyweightHandler(store *db.BodyweightStore) *BodyweightHandler {
	return &BodyweightHandler{store: store}
}

type bodyweightRequest struct {
	Weight     float64    `json:"weight"`
	Unit       string     `json:"unit"`
	MeasuredAt *time.Time `json:"measured_at"`
}

func decodeBodyweightRequest(w http.ResponseWriter, r *http.Request) (bodyweightRequest, bool) {
	var req bodyweightRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return req, false
	}
	return req, true
}

func writeBodyweightError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, db.ErrInvalidBodyweight), errors.Is(err, db.ErrInvalidBodyweightUnit):
		http.Error(w, err.Error(), http.StatusBadRequest)
	case errors.Is(err, pgx.ErrNoRows):
		http.Error(w, "not found", http.StatusNotFound)
	default:
		telemetry.Logf(r.Context(), "writeBodyweightError: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
	}
}

func (h *BodyweightHandler) List(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	entries, err := h.store.List(r.Context(), userID)
	if err != nil {
		telemetry.Logf(r.Context(), "BodyweightHandler.List: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(entries)
}

func (h *BodyweightHandler) Create(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	req, ok := decodeBodyweightRequest(w, r)
	if !ok {
		return
	}
	e, err := h.store.Create(r.Context(), userID, req.MeasuredAt, req.Weight, req.Unit)
	if err != nil {
		writeBodyweightError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(e)
}

func (h *BodyweightHandler) Update(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	userID := authmiddleware.GetUserID(r)
	if _, err := uuid.Parse(id); err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	req, ok := decodeBodyweightRequest(w, r)
	if !ok {
		return
	}
	e, err := h.store.Update(r.Context(), id, userID, req.MeasuredAt, req.Weight, req.Unit)
	if err != nil {
		writeBodyweightError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(e)
}

func (h *BodyweightHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	userID := authmiddleware.GetUserID(r)
	if _, err := uuid.Parse(id); err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if err := h.store.Delete(r.Context(), id, userID); err != nil {
		writeBodyweightError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
