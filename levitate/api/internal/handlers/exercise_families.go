package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// ExerciseFamilyHandler serves exercise families (ADR 040): an exercise and
// its equipment versions.
type ExerciseFamilyHandler struct {
	store *db.ExerciseFamilyStore
}

func NewExerciseFamilyHandler(store *db.ExerciseFamilyStore) *ExerciseFamilyHandler {
	return &ExerciseFamilyHandler{store: store}
}

// List returns the families the caller can see, each with the versions they
// can see, optionally only one movement's (?movement_id=).
func (h *ExerciseFamilyHandler) List(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	var movementID *string
	if v := r.URL.Query().Get("movement_id"); v != "" {
		if uuid.Validate(v) != nil {
			http.Error(w, "movement_id must be a UUID", http.StatusBadRequest)
			return
		}
		movementID = &v
	}
	families, err := h.store.List(r.Context(), userID, movementID)
	if err != nil {
		telemetry.Logf(r.Context(), "ExerciseFamilyHandler.List: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(families)
}

// Get returns one family the caller can see, with the versions they can see.
func (h *ExerciseFamilyHandler) Get(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	id := chi.URLParam(r, "id")
	if uuid.Validate(id) != nil {
		http.Error(w, "id must be a UUID", http.StatusBadRequest)
		return
	}
	family, err := h.store.Get(r.Context(), id, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if err != nil {
		telemetry.Logf(r.Context(), "ExerciseFamilyHandler.Get: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(family)
}

type exerciseFamilyPatchRequest struct {
	Name         *string   `json:"name"`
	MovementID   *string   `json:"movement_id"`
	Notes        *string   `json:"notes"`
	Instructions *string   `json:"instructions"`
	Aliases      *[]string `json:"aliases"`
	AddAliases   []string  `json:"add_aliases"`
}

// writeAliasConflict answers a *db.FamilyAliasConflictError with a 409 naming
// the family that already has the name or alias (ADR 068), and reports
// whether err was one.
func writeAliasConflict(w http.ResponseWriter, err error) bool {
	var conflict *db.FamilyAliasConflictError
	if !errors.As(err, &conflict) {
		return false
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusConflict)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": "alias_conflict", "family_id": conflict.FamilyID, "name": conflict.Name})
	return true
}

// AdminPatch edits a family; omitted fields keep their stored values. A
// movement change moves the family's exercises with it. aliases replaces a
// catalog family's aliases and add_aliases adds to them (ADR 068). Requires
// admin role.
func (h *ExerciseFamilyHandler) AdminPatch(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	id := chi.URLParam(r, "id")
	var req exerciseFamilyPatchRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.Name != nil && strings.TrimSpace(*req.Name) == "" {
		http.Error(w, "name must not be empty", http.StatusBadRequest)
		return
	}
	if uuid.Validate(id) != nil || (req.MovementID != nil && uuid.Validate(*req.MovementID) != nil) {
		http.Error(w, "id and movement_id must be UUIDs", http.StatusBadRequest)
		return
	}
	family, err := h.store.AdminUpdate(r.Context(), id, userID, db.ExerciseFamilyUpdate{
		Name: req.Name, MovementID: req.MovementID, Notes: req.Notes, Instructions: req.Instructions,
		Aliases: req.Aliases, AddAliases: req.AddAliases,
	})
	var conflict *db.ExerciseFamilyConflictError
	var invalidAlias *db.InvalidAliasError
	switch {
	case writeAliasConflict(w, err):
		return
	case errors.As(err, &invalidAlias):
		http.Error(w, invalidAlias.Error(), http.StatusBadRequest)
		return
	case errors.Is(err, db.ErrAliasNotCatalog):
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	case errors.As(err, &conflict):
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "family_exists", "family_id": conflict.FamilyID})
		return
	case errors.Is(err, db.ErrDuplicateName):
		http.Error(w, "an exercise with that name and equipment already exists", http.StatusConflict)
		return
	case errors.Is(err, db.ErrFamilyMovementNotFound):
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	case errors.Is(err, pgx.ErrNoRows):
		http.Error(w, "not found", http.StatusNotFound)
		return
	case err != nil:
		telemetry.Logf(r.Context(), "ExerciseFamilyHandler.AdminPatch: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(family)
}
