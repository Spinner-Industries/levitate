package handlers

import (
	"encoding/json"
	"errors"
	"net/http"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/adaptive"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// DeloadHandler serves the deloads the adaptive engine offers (ADR 031 Task 17).
type DeloadHandler struct {
	engine *adaptive.Engine
}

func NewDeloadHandler(engine *adaptive.Engine) *DeloadHandler {
	return &DeloadHandler{engine: engine}
}

// List returns the user's deloads, newest first, each with its signal, the
// sentence explaining it, its dates, and its disposition and status.
func (h *DeloadHandler) List(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	deloads, err := h.engine.Deloads(r.Context(), userID)
	if err != nil {
		telemetry.Logf(r.Context(), "list deloads: userID=%s err=%v", userID, err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(deloads)
}

func (h *DeloadHandler) Accept(w http.ResponseWriter, r *http.Request) {
	h.decide(w, r, true)
}

func (h *DeloadHandler) Dismiss(w http.ResponseWriter, r *http.Request) {
	h.decide(w, r, false)
}

func (h *DeloadHandler) decide(w http.ResponseWriter, r *http.Request, accept bool) {
	id := chi.URLParam(r, "id")
	userID := authmiddleware.GetUserID(r)
	if _, err := uuid.Parse(id); err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	d, err := h.engine.DecideDeload(r.Context(), userID, id, accept)
	switch {
	case err != nil && d.ID != "":
		// The answer is recorded; only its telemetry row or a workout cut
		// failed. Checked first: a failed cut may wrap pgx.ErrNoRows.
		telemetry.Logf(r.Context(), "deload %s: after decision: userID=%s err=%v", id, userID, err)
	case errors.Is(err, pgx.ErrNoRows):
		http.Error(w, "not found", http.StatusNotFound)
		return
	case errors.Is(err, db.ErrDeloadDecided):
		http.Error(w, err.Error(), http.StatusConflict)
		return
	case err != nil:
		telemetry.Logf(r.Context(), "DeloadHandler.decide: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(d)
}
