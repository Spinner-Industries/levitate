package handlers

import (
	"encoding/json"
	"errors"
	"net/http"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
)

// ExerciseSidesHandler serves the sides a user chose for each exercise.
type ExerciseSidesHandler struct {
	store *db.ExerciseSidesStore
}

func NewExerciseSidesHandler(store *db.ExerciseSidesStore) *ExerciseSidesHandler {
	return &ExerciseSidesHandler{store: store}
}

func (h *ExerciseSidesHandler) List(w http.ResponseWriter, r *http.Request) {
	sides, err := h.store.List(r.Context(), authmiddleware.GetUserID(r))
	if err != nil {
		telemetry.Logf(r.Context(), "ExerciseSidesHandler.List: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(sides)
}

func (h *ExerciseSidesHandler) Set(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ExerciseName   string `json:"exercise_name"`
		ResistanceType string `json:"resistance_type"`
		WeightType     string `json:"weight_type"`
		Laterality     string `json:"laterality"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	saved, err := h.store.Set(r.Context(), authmiddleware.GetUserID(r), db.ExerciseSides{
		ExerciseName: req.ExerciseName, ResistanceType: req.ResistanceType,
		WeightType: req.WeightType, Laterality: req.Laterality,
	})
	switch {
	case errors.Is(err, db.ErrExerciseSidesName), errors.Is(err, db.ErrExerciseSidesLaterality):
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	case err != nil:
		telemetry.Logf(r.Context(), "ExerciseSidesHandler.Set: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(saved)
}
