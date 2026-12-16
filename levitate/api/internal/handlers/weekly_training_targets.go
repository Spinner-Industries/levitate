package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/weekstats"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type WeeklyTrainingTargetHandler struct {
	store *db.WeeklyTrainingTargetStore
}

func NewWeeklyTrainingTargetHandler(store *db.WeeklyTrainingTargetStore) *WeeklyTrainingTargetHandler {
	return &WeeklyTrainingTargetHandler{store: store}
}

// validateTrainingTarget is why in cannot be stored, or "" when it can:
// a known kind and unit, exactly the subject for its kind (a body area one
// of the totals' areas), and a minimum, a maximum or both, not negative,
// the minimum no more than the maximum.
func validateTrainingTarget(in *db.WeeklyTrainingTargetInput) string {
	set := func(s *string) bool { return s != nil && strings.TrimSpace(*s) != "" }
	subjects := map[string]*string{"movement": in.MovementID, "family": in.FamilyID, "body_area": in.BodyArea, "muscle_group": in.MuscleGroup}
	subject, ok := subjects[in.Kind]
	if !ok {
		return "kind must be movement, family, body_area or muscle_group"
	}
	for kind, ref := range subjects {
		if kind != in.Kind && ref != nil {
			return "a " + in.Kind + " target names only its " + in.Kind
		}
	}
	if !set(subject) {
		return "a " + in.Kind + " target needs its " + in.Kind
	}
	switch in.Kind {
	case "movement", "family":
		if _, err := uuid.Parse(*subject); err != nil {
			return in.Kind + "_id must be an id"
		}
	case "body_area":
		if !weekstats.IsBodyArea(*subject) {
			return "body_area must be one of " + strings.Join(weekstats.BodyAreas, ", ")
		}
	case "muscle_group":
		trimmed := strings.TrimSpace(*subject)
		in.MuscleGroup = &trimmed
	}
	if in.Unit != "sessions" && in.Unit != "sets" {
		return "unit must be sessions or sets"
	}
	if in.MinPerWeek == nil && in.MaxPerWeek == nil {
		return "set min_per_week, max_per_week or both"
	}
	if (in.MinPerWeek != nil && *in.MinPerWeek < 0) || (in.MaxPerWeek != nil && *in.MaxPerWeek < 0) {
		return "min_per_week and max_per_week cannot be negative"
	}
	if in.MinPerWeek != nil && in.MaxPerWeek != nil && *in.MinPerWeek > *in.MaxPerWeek {
		return "min_per_week cannot be more than max_per_week"
	}
	return ""
}

// decodeTrainingTarget reads and validates a target, answering 400 and
// returning false when it is not one.
func decodeTrainingTarget(w http.ResponseWriter, r *http.Request) (db.WeeklyTrainingTargetInput, bool) {
	var in db.WeeklyTrainingTargetInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return in, false
	}
	if msg := validateTrainingTarget(&in); msg != "" {
		http.Error(w, msg, http.StatusBadRequest)
		return in, false
	}
	return in, true
}

func writeTrainingTargetError(w http.ResponseWriter, r *http.Request, op string, err error) {
	switch {
	case errors.Is(err, db.ErrTargetDuplicate):
		http.Error(w, err.Error(), http.StatusConflict)
	case errors.Is(err, db.ErrTargetSubjectNotFound):
		http.Error(w, err.Error(), http.StatusBadRequest)
	case errors.Is(err, pgx.ErrNoRows):
		http.Error(w, "not found", http.StatusNotFound)
	default:
		telemetry.Logf(r.Context(), "WeeklyTrainingTargetHandler.%s: %v", op, err)
		http.Error(w, "database error", http.StatusInternalServerError)
	}
}

// List returns the caller's weekly training targets.
func (h *WeeklyTrainingTargetHandler) List(w http.ResponseWriter, r *http.Request) {
	targets, err := h.store.List(r.Context(), authmiddleware.GetUserID(r))
	if err != nil {
		writeTrainingTargetError(w, r, "List", err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(targets)
}

// Create adds a weekly training target for the caller.
func (h *WeeklyTrainingTargetHandler) Create(w http.ResponseWriter, r *http.Request) {
	in, ok := decodeTrainingTarget(w, r)
	if !ok {
		return
	}
	target, err := h.store.Create(r.Context(), authmiddleware.GetUserID(r), in)
	if err != nil {
		writeTrainingTargetError(w, r, "Create", err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(target)
}

// Update replaces one of the caller's weekly training targets.
func (h *WeeklyTrainingTargetHandler) Update(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if _, err := uuid.Parse(id); err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	in, ok := decodeTrainingTarget(w, r)
	if !ok {
		return
	}
	target, err := h.store.Update(r.Context(), id, authmiddleware.GetUserID(r), in)
	if err != nil {
		writeTrainingTargetError(w, r, "Update", err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(target)
}

// Delete removes one of the caller's weekly training targets.
func (h *WeeklyTrainingTargetHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if _, err := uuid.Parse(id); err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if err := h.store.Delete(r.Context(), id, authmiddleware.GetUserID(r)); err != nil {
		writeTrainingTargetError(w, r, "Delete", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
