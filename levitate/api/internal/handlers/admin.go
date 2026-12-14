package handlers

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
)

type AdminHandler struct {
	adminStore   *db.AdminStore
	movements    *db.MovementStore
	exercises    *db.ExerciseStore
	workouts     *db.WorkoutStore
	bandTypes    *db.BandTypeStore
	machineTypes *db.MachineTypeStore
	flags        *db.CatalogFlagStore
}

func NewAdminHandler(
	adminStore *db.AdminStore,
	movements *db.MovementStore,
	exercises *db.ExerciseStore,
	workouts *db.WorkoutStore,
	bandTypes *db.BandTypeStore,
	machineTypes *db.MachineTypeStore,
	flags *db.CatalogFlagStore,
) *AdminHandler {
	return &AdminHandler{
		adminStore:   adminStore,
		movements:    movements,
		exercises:    exercises,
		workouts:     workouts,
		bandTypes:    bandTypes,
		machineTypes: machineTypes,
		flags:        flags,
	}
}

// ListCatalogSubmissions returns all pending items across movements, band_types, and machine_types.
func (h *AdminHandler) ListCatalogSubmissions(w http.ResponseWriter, r *http.Request) {
	submissions, err := h.adminStore.ListCatalogSubmissions(r.Context())
	if err != nil {
		telemetry.Logf(r.Context(), "AdminHandler.ListCatalogSubmissions: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(submissions)
}

// ApproveMovement sets a movement's catalog_status to 'approved' and is_custom to false.
func (h *AdminHandler) ApproveMovement(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	movement, err := h.movements.AdminApprove(r.Context(), id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "AdminHandler.ApproveMovement: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(movement)
}

// RejectMovement sets a movement's catalog_status to 'rejected' with a note.
func (h *AdminHandler) RejectMovement(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req struct {
		Note string `json:"note"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	movement, err := h.movements.AdminReject(r.Context(), id, req.Note)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "AdminHandler.RejectMovement: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(movement)
}

// ApproveExercise sets an exercise's catalog_status to 'approved' and is_custom to false.
func (h *AdminHandler) ApproveExercise(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	existing, err := h.exercises.GetByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "AdminHandler.ApproveExercise: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	if existing.MovementID == nil {
		http.Error(w, "movement_id is required to approve an exercise", http.StatusUnprocessableEntity)
		return
	}
	exercise, err := h.exercises.AdminApprove(r.Context(), id)
	if err != nil {
		if writeAliasConflict(w, err) {
			return
		}
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "AdminHandler.ApproveExercise: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(exercise)
}

// RejectExercise sets an exercise's catalog_status to 'rejected' with a note.
func (h *AdminHandler) RejectExercise(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req struct {
		CatalogNote string `json:"catalog_note"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	exercise, err := h.exercises.AdminReject(r.Context(), id, req.CatalogNote)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "AdminHandler.RejectExercise: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(exercise)
}

// ApproveWorkout sets a workout's catalog_status to 'approved'.
func (h *AdminHandler) ApproveWorkout(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	workout, err := h.workouts.AdminApprove(r.Context(), id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		if errors.Is(err, db.ErrDuplicateName) {
			http.Error(w, "A catalog workout with that name already exists.", http.StatusConflict)
			return
		}
		telemetry.Logf(r.Context(), "AdminHandler.ApproveWorkout: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(workout)
}

// RejectWorkout sets a workout's catalog_status to 'rejected' with a note.
func (h *AdminHandler) RejectWorkout(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req struct {
		CatalogNote string `json:"catalog_note"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	workout, err := h.workouts.AdminReject(r.Context(), id, req.CatalogNote)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "AdminHandler.RejectWorkout: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(workout)
}

// ApproveBandType sets a band type's catalog_status to 'approved' and is_custom to false.
func (h *AdminHandler) ApproveBandType(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	item, err := h.bandTypes.AdminApprove(r.Context(), id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "AdminHandler.ApproveBandType: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(item)
}

// RejectBandType sets a band type's catalog_status to 'rejected' with a note.
func (h *AdminHandler) RejectBandType(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req struct {
		Note string `json:"note"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	item, err := h.bandTypes.AdminReject(r.Context(), id, req.Note)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "AdminHandler.RejectBandType: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(item)
}

// ApproveMachineType sets a machine type's catalog_status to 'approved' and is_custom to false.
func (h *AdminHandler) ApproveMachineType(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	item, err := h.machineTypes.AdminApprove(r.Context(), id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "AdminHandler.ApproveMachineType: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(item)
}

// RejectMachineType sets a machine type's catalog_status to 'rejected' with a note.
func (h *AdminHandler) RejectMachineType(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req struct {
		Note string `json:"note"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	item, err := h.machineTypes.AdminReject(r.Context(), id, req.Note)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "AdminHandler.RejectMachineType: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(item)
}

// ListCatalogFlags returns open catalog flags. Optional ?item_type= filters to
// one type; with none it returns movement, band and machine flags only, so a
// shipped iOS admin queue never meets an exercise flag.
func (h *AdminHandler) ListCatalogFlags(w http.ResponseWriter, r *http.Request) {
	itemType := r.URL.Query().Get("item_type")
	switch itemType {
	case "", "movement", "band_type", "machine_type", "exercise":
	default:
		http.Error(w, "item_type must be movement, band_type, machine_type, or exercise", http.StatusBadRequest)
		return
	}
	flags, err := h.flags.ListOpen(r.Context(), itemType)
	if err != nil {
		telemetry.Logf(r.Context(), "AdminHandler.ListCatalogFlags: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	if flags == nil {
		flags = []db.CatalogFlagDetail{}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(flags)
}

// ListExerciseFlags returns the open flags on one exercise.
func (h *AdminHandler) ListExerciseFlags(w http.ResponseWriter, r *http.Request) {
	flags, err := h.flags.ListOpenForExercise(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		telemetry.Logf(r.Context(), "AdminHandler.ListExerciseFlags: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	if flags == nil {
		flags = []db.CatalogFlagDetail{}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(flags)
}

// ResolveExerciseFlags resolves every open flag on one exercise.
// Body: {"action": "none"|"edit"}. Responds {"resolved": <count>}.
func (h *AdminHandler) ResolveExerciseFlags(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Action string `json:"action"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	switch req.Action {
	case "none", "edit":
	default:
		http.Error(w, "action must be none or edit", http.StatusBadRequest)
		return
	}
	n, err := h.flags.ResolveAllForExercise(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		telemetry.Logf(r.Context(), "AdminHandler.ResolveExerciseFlags: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]int64{"resolved": n})
}

// ResolveCatalogFlag resolves a flag. Body: {"action": "none"|"edit"|"remove"}.
// "remove" additionally sets is_custom=true on the flagged item; it answers
// 400 for an exercise flag.
func (h *AdminHandler) ResolveCatalogFlag(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req struct {
		Action string `json:"action"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	switch req.Action {
	case "none", "edit", "remove":
	default:
		http.Error(w, "action must be none, edit, or remove", http.StatusBadRequest)
		return
	}
	flag, err := h.flags.Resolve(r.Context(), id, req.Action)
	if err != nil {
		if errors.Is(err, db.ErrRemoveExercise) {
			http.Error(w, "remove is not supported for exercise flags; archive or delete the exercise instead", http.StatusBadRequest)
			return
		}
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "AdminHandler.ResolveCatalogFlag: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(flag)
}
