package handlers

import (
	"encoding/json"
	"errors"
	"net/http"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type moveRequest struct {
	TargetWorkoutID string  `json:"target_workout_id"`
	SectionID       *string `json:"section_id"`
	Section         string  `json:"section"`
	// SupersetID is the group an exercise joins; null leaves it standalone.
	SupersetID *string `json:"superset_id"`
	Position   int     `json:"position"`
	Copy       bool    `json:"copy"`
}

// decodeMove reads a move request, answering 400 and returning false when
// it is malformed.
func decodeMove(w http.ResponseWriter, r *http.Request) (db.MoveTarget, bool) {
	var req moveRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return db.MoveTarget{}, false
	}
	if _, err := uuid.Parse(req.TargetWorkoutID); err != nil {
		http.Error(w, "target_workout_id is required", http.StatusBadRequest)
		return db.MoveTarget{}, false
	}
	for _, id := range []*string{req.SectionID, req.SupersetID} {
		if id == nil {
			continue
		}
		if _, err := uuid.Parse(*id); err != nil {
			http.Error(w, "section_id and superset_id must be ids", http.StatusBadRequest)
			return db.MoveTarget{}, false
		}
	}
	if req.Position < 0 {
		http.Error(w, "position must be 1 or more", http.StatusBadRequest)
		return db.MoveTarget{}, false
	}
	return db.MoveTarget{
		WorkoutID:  req.TargetWorkoutID,
		Section:    req.Section,
		SectionID:  req.SectionID,
		SupersetID: req.SupersetID,
		Position:   req.Position,
		Copy:       req.Copy,
	}, true
}

func writeMoveError(w http.ResponseWriter, r *http.Request, op string, err error) {
	if writeStaleVersion(w, err) {
		return
	}
	switch {
	case errors.Is(err, db.ErrMoveSectionNotFound), errors.Is(err, db.ErrMoveGroupNotFound),
		errors.Is(err, db.ErrChoiceGroupInvariant), errors.Is(err, db.ErrChoiceGroupOptionalExercise):
		http.Error(w, err.Error(), http.StatusBadRequest)
	case errors.Is(err, pgx.ErrNoRows):
		http.Error(w, "not found", http.StatusNotFound)
	default:
		telemetry.Logf(r.Context(), "WorkoutHandler.%s: %v", op, err)
		http.Error(w, "database error", http.StatusInternalServerError)
	}
}

// MoveExercise moves an exercise to another place in its workout or to
// another of the caller's workouts, keeping its row, or copies it there. It
// returns both workouts.
func (h *WorkoutHandler) MoveExercise(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	workoutID := chi.URLParam(r, "id")
	exerciseID := chi.URLParam(r, "exerciseId")
	if _, err := uuid.Parse(workoutID); err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if _, err := uuid.Parse(exerciseID); err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	to, ok := decodeMove(w, r)
	if !ok {
		return
	}
	res, err := h.store.MoveExercise(r.Context(), exerciseID, workoutID, userID, to)
	if err != nil {
		writeMoveError(w, r, "MoveExercise", err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(res)
}

// MoveSuperset moves a group with its members, in order, like MoveExercise.
func (h *WorkoutHandler) MoveSuperset(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	workoutID := chi.URLParam(r, "id")
	supersetID := chi.URLParam(r, "supersetId")
	if _, err := uuid.Parse(workoutID); err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if _, err := uuid.Parse(supersetID); err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	to, ok := decodeMove(w, r)
	if !ok {
		return
	}
	to.SupersetID = nil
	res, err := h.store.MoveSuperset(r.Context(), supersetID, workoutID, userID, to)
	if err != nil {
		writeMoveError(w, r, "MoveSuperset", err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(res)
}

// PatchExercise changes only an exercise's optional flag: {"is_optional": bool}.
// Unlike PUT, it needs nothing else from the row, so it can never clear a
// field the client does not hold.
func (h *WorkoutHandler) PatchExercise(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	workoutID := chi.URLParam(r, "id")
	exerciseID := chi.URLParam(r, "exerciseId")
	if _, err := uuid.Parse(workoutID); err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if _, err := uuid.Parse(exerciseID); err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	var req struct {
		IsOptional *bool `json:"is_optional"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.IsOptional == nil {
		http.Error(w, "is_optional is required", http.StatusBadRequest)
		return
	}
	if err := h.store.SetExerciseOptional(r.Context(), exerciseID, workoutID, userID, *req.IsOptional); err != nil {
		writeMoveError(w, r, "PatchExercise", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
