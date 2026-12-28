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
)

const goalDateLayout = "2006-01-02"

// ── FitnessGoalHandler ────────────────────────────────────────────────────────

type FitnessGoalHandler struct {
	store *db.FitnessGoalStore
}

func NewFitnessGoalHandler(store *db.FitnessGoalStore) *FitnessGoalHandler {
	return &FitnessGoalHandler{store: store}
}

type fitnessGoalRequest struct {
	Title      string  `json:"title"`
	Category   string  `json:"category"`
	TargetDate string  `json:"target_date"`
	Notes      *string `json:"notes"`
}

func (h *FitnessGoalHandler) List(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	goals, err := h.store.List(r.Context(), userID)
	if err != nil {
		telemetry.Logf(r.Context(), "FitnessGoalHandler.List: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(goals)
}

func (h *FitnessGoalHandler) Create(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)

	var req fitnessGoalRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.Title == "" {
		http.Error(w, "title is required", http.StatusBadRequest)
		return
	}
	if req.Category == "" {
		http.Error(w, "category is required", http.StatusBadRequest)
		return
	}
	if req.TargetDate == "" {
		http.Error(w, "target_date is required", http.StatusBadRequest)
		return
	}

	targetDate, err := time.Parse(goalDateLayout, req.TargetDate)
	if err != nil {
		http.Error(w, "invalid target_date, expected YYYY-MM-DD", http.StatusBadRequest)
		return
	}

	notes := ""
	if req.Notes != nil {
		notes = *req.Notes
	}
	goal, err := h.store.Create(r.Context(), userID, req.Title, req.Category, notes, targetDate)
	if err != nil {
		if errors.Is(err, db.ErrInvalidCategory) {
			http.Error(w, "invalid category", http.StatusBadRequest)
			return
		}
		telemetry.Logf(r.Context(), "FitnessGoalHandler.Create: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(goal)
}

func (h *FitnessGoalHandler) Update(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	userID := authmiddleware.GetUserID(r)

	var req fitnessGoalRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.Title == "" {
		http.Error(w, "title is required", http.StatusBadRequest)
		return
	}
	if req.Category == "" {
		http.Error(w, "category is required", http.StatusBadRequest)
		return
	}
	if req.TargetDate == "" {
		http.Error(w, "target_date is required", http.StatusBadRequest)
		return
	}

	targetDate, err := time.Parse(goalDateLayout, req.TargetDate)
	if err != nil {
		http.Error(w, "invalid target_date, expected YYYY-MM-DD", http.StatusBadRequest)
		return
	}

	notes := ""
	if req.Notes != nil {
		notes = *req.Notes
	}
	goal, err := h.store.Update(r.Context(), id, userID, req.Title, req.Category, notes, targetDate)
	if err != nil {
		writeStoreError(w, r, err, "FitnessGoalHandler.Update", "not found", id)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(goal)
}

func (h *FitnessGoalHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	userID := authmiddleware.GetUserID(r)

	if err := h.store.Delete(r.Context(), id, userID); err != nil {
		writeStoreError(w, r, err, "FitnessGoalHandler.Delete", "not found", id)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *FitnessGoalHandler) Complete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	userID := authmiddleware.GetUserID(r)

	goal, err := h.store.Complete(r.Context(), id, userID)
	if err != nil {
		writeStoreError(w, r, err, "FitnessGoalHandler.Complete", "not found", id)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(goal)
}

func (h *FitnessGoalHandler) Abandon(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	userID := authmiddleware.GetUserID(r)

	goal, err := h.store.Abandon(r.Context(), id, userID)
	if err != nil {
		writeStoreError(w, r, err, "FitnessGoalHandler.Abandon", "not found", id)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(goal)
}
