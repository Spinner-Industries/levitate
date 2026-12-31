package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type ExerciseHandler struct {
	store            *db.ExerciseStore
	trainerBotUserID string
}

func NewExerciseHandler(store *db.ExerciseStore, trainerBotUserID string) *ExerciseHandler {
	return &ExerciseHandler{store: store, trainerBotUserID: trainerBotUserID}
}

// List returns all approved exercises. Requires authentication.
func (h *ExerciseHandler) List(w http.ResponseWriter, r *http.Request) {
	exercises, err := h.store.ListApproved(r.Context())
	if err != nil {
		telemetry.Logf(r.Context(), "ExerciseHandler.List: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	if exercises == nil {
		exercises = []db.Exercise{}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(exercises)
}

// MyList returns all custom exercises created by the authenticated user.
func (h *ExerciseHandler) MyList(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	exercises, err := h.store.ListMine(r.Context(), userID)
	if err != nil {
		telemetry.Logf(r.Context(), "ExerciseHandler.MyList: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	if exercises == nil {
		exercises = []db.Exercise{}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(exercises)
}

type exerciseRequest struct {
	Name              string   `json:"name"`
	MovementID        *string  `json:"movement_id"`
	MovementName      string   `json:"movement_name"`
	ExerciseType      string   `json:"exercise_type"`
	SuggestedSets     *int     `json:"suggested_sets"`
	SuggestedReps     *int     `json:"suggested_reps"`
	ResistanceType    *string  `json:"resistance_type"`
	WeightType        *string  `json:"weight_type"`
	BandTypeID        *string  `json:"band_type_id"`
	MachineTypeID     *string  `json:"machine_type_id"`
	EquipmentID       *string  `json:"equipment_id"`
	IsBilateral       *bool    `json:"is_bilateral"`
	Laterality        *string  `json:"laterality"`
	SuggestedDuration *int     `json:"suggested_duration"`
	SuggestedDistance *float64 `json:"suggested_distance"`
	DistanceUnit      *string  `json:"distance_unit"`
	Notes             *string  `json:"notes"`
	CatalogStatus     *string  `json:"catalog_status"`
	// ExpectedUpdatedAt is the updated_at the admin form loaded; a full
	// update that names it is refused once the exercise has moved on.
	ExpectedUpdatedAt *time.Time `json:"expected_updated_at"`
}

// validExerciseLaterality reports whether an exercise definition may hold
// laterality. Only a workout exercise pins a side.
func validExerciseLaterality(laterality *string) bool {
	if laterality == nil {
		return true
	}
	switch *laterality {
	case "bilateral", "unilateral":
		return true
	}
	return false
}

const exerciseLateralityError = "laterality must be bilateral or unilateral"

func validateExerciseRequest(req *exerciseRequest) (int, string) {
	if req.Name == "" {
		return http.StatusBadRequest, "name is required"
	}
	switch req.ExerciseType {
	case "set", "timer", "distance":
	case "":
		req.ExerciseType = "set"
	default:
		return http.StatusBadRequest, "exercise_type must be set, timer, or distance"
	}
	if !validExerciseLaterality(req.Laterality) {
		return http.StatusBadRequest, exerciseLateralityError
	}
	if req.CatalogStatus != nil {
		switch *req.CatalogStatus {
		case "private", "pending", "approved", "rejected":
		default:
			return http.StatusBadRequest, "catalog_status must be private, pending, approved, or rejected"
		}
	}
	return 0, ""
}

// MyCreate creates a new private custom exercise for the authenticated user.
func (h *ExerciseHandler) MyCreate(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)

	var req exerciseRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if code, msg := validateExerciseRequest(&req); code != 0 {
		http.Error(w, msg, code)
		return
	}

	exercise, err := h.store.CreateMine(r.Context(), userID, req.Name,
		req.MovementID, req.MovementName, req.ExerciseType,
		req.SuggestedSets, req.SuggestedReps, req.ResistanceType, req.WeightType, req.BandTypeID, req.MachineTypeID, req.EquipmentID, db.ResolveLaterality(req.Laterality, req.IsBilateral, ""),
		req.SuggestedDuration, req.SuggestedDistance, req.DistanceUnit,
		"", req.Notes)
	if errors.Is(err, db.ErrDuplicateName) {
		http.Error(w, "You already have an exercise with that name.", http.StatusConflict)
		return
	}
	if err != nil {
		telemetry.Logf(r.Context(), "ExerciseHandler.MyCreate: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(exercise)
}

// MyUpdate edits the authenticated user's own custom exercise.
func (h *ExerciseHandler) MyUpdate(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	id := chi.URLParam(r, "id")

	var req exerciseRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if code, msg := validateExerciseRequest(&req); code != 0 {
		http.Error(w, msg, code)
		return
	}

	exercise, err := h.store.UpdateMine(r.Context(), id, userID, req.Name,
		req.MovementID, req.MovementName, req.ExerciseType,
		req.SuggestedSets, req.SuggestedReps, req.ResistanceType, req.WeightType, req.BandTypeID, req.MachineTypeID, req.EquipmentID, req.Laterality, req.IsBilateral,
		req.SuggestedDuration, req.SuggestedDistance, req.DistanceUnit,
		"", req.Notes)
	if errors.Is(err, db.ErrDuplicateName) {
		http.Error(w, "You already have an exercise with that name.", http.StatusConflict)
		return
	}
	if err != nil {
		writeStoreError(w, r, err, "ExerciseHandler.MyUpdate", "not found", id)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(exercise)
}

// Clone copies an exercise the authenticated user can see into their personal library.
func (h *ExerciseHandler) Clone(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	id := chi.URLParam(r, "id")

	exercise, err := h.store.CloneToMine(r.Context(), id, userID)
	if errors.Is(err, db.ErrDuplicateName) {
		http.Error(w, "You already have an exercise with that name in your library.", http.StatusConflict)
		return
	}
	if err != nil {
		writeStoreError(w, r, err, "ExerciseHandler.Clone", "not found", id)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(exercise)
}

// MySubmit submits the user's exercise for catalog review.
func (h *ExerciseHandler) MySubmit(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	id := chi.URLParam(r, "id")

	exercise, err := h.store.SubmitMine(r.Context(), id, userID)
	if err != nil {
		writeStoreError(w, r, err, "ExerciseHandler.MySubmit", "not found or already submitted", id)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(exercise)
}

// AdminList returns exercises with optional catalog_status, created_by, source, created_after, limit, and offset filters.
func (h *ExerciseHandler) AdminList(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	catalogStatus := q.Get("catalog_status")
	createdBy := q.Get("created_by")
	source := q.Get("source")
	createdAfterStr := q.Get("created_after")

	if source == "trainer-importer" {
		if h.trainerBotUserID == "" {
			telemetry.Logf(r.Context(), "ExerciseHandler.AdminList: TRAINER_BOT_USER_ID not configured")
			http.Error(w, "TRAINER_BOT_USER_ID not configured", http.StatusInternalServerError)
			return
		}
		createdBy = h.trainerBotUserID
	}

	var createdAfter *time.Time
	if createdAfterStr != "" {
		t, err := time.Parse(time.RFC3339, createdAfterStr)
		if err != nil {
			http.Error(w, "created_after must be an ISO-8601 timestamp", http.StatusBadRequest)
			return
		}
		createdAfter = &t
	}

	limit := 50
	if l, err := strconv.Atoi(q.Get("limit")); err == nil && l > 0 {
		limit = l
	}
	offset := 0
	if o, err := strconv.Atoi(q.Get("offset")); err == nil && o >= 0 {
		offset = o
	}

	deletedOnly := r.URL.Query().Get("deleted") == "only"
	exercises, err := h.store.AdminList(r.Context(), catalogStatus, createdBy, createdAfter, deletedOnly, limit, offset)
	if err != nil {
		telemetry.Logf(r.Context(), "ExerciseHandler.AdminList: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	if exercises == nil {
		exercises = []db.Exercise{}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(exercises)
}

// AdminCreate creates a new exercise. Requires admin role.
func (h *ExerciseHandler) AdminCreate(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)

	var req exerciseRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if code, msg := validateExerciseRequest(&req); code != 0 {
		http.Error(w, msg, code)
		return
	}

	catalogStatus := "approved"
	if req.CatalogStatus != nil {
		catalogStatus = *req.CatalogStatus
	}

	exercise, err := h.store.AdminCreate(r.Context(), userID, req.Name,
		req.MovementID, req.MovementName, req.ExerciseType,
		req.SuggestedSets, req.SuggestedReps, req.ResistanceType, req.WeightType, req.BandTypeID, req.MachineTypeID, req.EquipmentID, db.ResolveLaterality(req.Laterality, req.IsBilateral, ""),
		req.SuggestedDuration, req.SuggestedDistance, req.DistanceUnit,
		"", req.Notes, catalogStatus, nil)
	if errors.Is(err, db.ErrExerciseMovementInTrash) {
		http.Error(w, "that movement is in the trash", http.StatusConflict)
		return
	}
	if writeAliasConflict(w, err) {
		return
	}
	if err != nil {
		telemetry.Logf(r.Context(), "ExerciseHandler.AdminCreate: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(exercise)
}

// AdminUpdate modifies an existing exercise. Requires admin role.
func (h *ExerciseHandler) AdminUpdate(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if id == "" {
		http.Error(w, "missing id", http.StatusBadRequest)
		return
	}

	var req exerciseRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if code, msg := validateExerciseRequest(&req); code != 0 {
		http.Error(w, msg, code)
		return
	}

	movementID := req.MovementID
	if req.CatalogStatus != nil && *req.CatalogStatus == "approved" && (movementID == nil || *movementID == "") {
		existing, err := h.store.GetByID(r.Context(), id)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				http.Error(w, "not found", http.StatusNotFound)
				return
			}
			telemetry.Logf(r.Context(), "ExerciseHandler.AdminUpdate: %v", err)
			http.Error(w, "database error", http.StatusInternalServerError)
			return
		}
		if existing.MovementID == nil {
			http.Error(w, "movement_id is required when approving an exercise", http.StatusUnprocessableEntity)
			return
		}
		movementID = existing.MovementID
	}

	exercise, err := h.store.AdminUpdate(r.Context(), id, req.Name,
		movementID, req.MovementName, req.ExerciseType,
		req.SuggestedSets, req.SuggestedReps, req.ResistanceType, req.WeightType, req.BandTypeID, req.MachineTypeID, req.EquipmentID, req.Laterality, req.IsBilateral,
		req.SuggestedDuration, req.SuggestedDistance, req.DistanceUnit,
		"", req.Notes, req.CatalogStatus, nil, req.ExpectedUpdatedAt)
	if errors.Is(err, db.ErrExerciseMovementInTrash) {
		http.Error(w, "that movement is in the trash", http.StatusConflict)
		return
	}
	if writeAliasConflict(w, err) {
		return
	}
	if err != nil {
		if errors.Is(err, db.ErrStaleExercise) {
			http.Error(w, "This exercise was changed since you opened it. Reload to see the latest version, then make your change again.", http.StatusConflict)
			return
		}
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "ExerciseHandler.AdminUpdate: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(exercise)
}

// AdminDelete permanently deletes a soft-deleted exercise. Requires admin role.
func (h *ExerciseHandler) AdminDelete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if id == "" {
		http.Error(w, "missing id", http.StatusBadRequest)
		return
	}
	var req struct {
		ExpectedCounts *db.ExerciseDeletePreview `json:"expected_counts"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.ExpectedCounts == nil {
		http.Error(w, "expected_counts is required", http.StatusBadRequest)
		return
	}
	if err := h.store.AdminDelete(r.Context(), id, authmiddleware.GetUserID(r), *req.ExpectedCounts); err != nil {
		writeDeleteExecutionError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *ExerciseHandler) DeletePreview(w http.ResponseWriter, r *http.Request) {
	preview, err := h.store.DeletePreview(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeDeleteReadError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(preview)
}

func (h *ExerciseHandler) AdminSoftDelete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := h.store.AdminSoftDelete(r.Context(), id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "ExerciseHandler.AdminSoftDelete: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "deleted"})
}

func (h *ExerciseHandler) AdminRestore(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := h.store.AdminRestore(r.Context(), id); err != nil {
		var blocker *db.DeletedMovementError
		if errors.As(err, &blocker) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusConflict)
			json.NewEncoder(w).Encode(blocker)
			return
		}
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "ExerciseHandler.AdminRestore: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "active"})
}

// AdminGet returns a single exercise by ID. Requires admin role.
func (h *ExerciseHandler) AdminGet(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	exercise, err := h.store.GetByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "ExerciseHandler.AdminGet: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(exercise)
}

// AdminPatch performs a partial update on an exercise. Requires admin role.
func (h *ExerciseHandler) AdminPatch(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	var req struct {
		IsBilateral   *bool   `json:"is_bilateral"`
		Laterality    *string `json:"laterality"`
		MovementID    *string `json:"movement_id"`
		MovementName  *string `json:"movement_name"`
		ExerciseType  *string `json:"exercise_type"`
		CatalogStatus *string `json:"catalog_status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if !validExerciseLaterality(req.Laterality) {
		http.Error(w, exerciseLateralityError, http.StatusBadRequest)
		return
	}

	if req.CatalogStatus != nil {
		switch *req.CatalogStatus {
		case "pending", "approved", "rejected", "private":
		default:
			http.Error(w, "invalid catalog_status", http.StatusBadRequest)
			return
		}
		if *req.CatalogStatus == "approved" && (req.MovementID == nil || *req.MovementID == "") {
			existing, err := h.store.GetByID(r.Context(), id)
			if err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					http.Error(w, "not found", http.StatusNotFound)
					return
				}
				telemetry.Logf(r.Context(), "ExerciseHandler.AdminPatch: %v", err)
				http.Error(w, "database error", http.StatusInternalServerError)
				return
			}
			if existing.MovementID == nil {
				http.Error(w, "movement_id is required when approving an exercise", http.StatusUnprocessableEntity)
				return
			}
			// Normalize an explicit "" to nil so the store doesn't overwrite the existing movement_id.
			req.MovementID = nil
		}
	}

	exercise, err := h.store.AdminPatch(r.Context(), id, req.Laterality, req.IsBilateral,
		req.MovementID, req.MovementName, req.ExerciseType, nil, req.CatalogStatus)
	if err != nil {
		if writeAliasConflict(w, err) {
			return
		}
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		if errors.Is(err, db.ErrExerciseMovementInTrash) {
			http.Error(w, "that movement is in the trash", http.StatusConflict)
			return
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" && req.MovementID != nil {
			http.Error(w, "movement "+*req.MovementID+" no longer exists", http.StatusConflict)
			return
		}
		telemetry.Logf(r.Context(), "ExerciseHandler.AdminPatch: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(exercise)
}

// MyDelete deletes the authenticated user's own custom exercise.
func (h *ExerciseHandler) MyDelete(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	id := chi.URLParam(r, "id")

	if err := h.store.DeleteMine(r.Context(), id, userID); err != nil {
		writeStoreError(w, r, err, "ExerciseHandler.MyDelete", "not found", id)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type exerciseVariantRequest struct {
	ResistanceType *string `json:"resistance_type"`
	WeightType     *string `json:"weight_type"`
	BandTypeID     *string `json:"band_type_id"`
	MachineTypeID  *string `json:"machine_type_id"`
	EquipmentID    *string `json:"equipment_id"`
	IsBilateral    *bool   `json:"is_bilateral"`
	Laterality     *string `json:"laterality"`
}

// CreateVariant adds an equipment version of an exercise to its family:
// private to the caller, or approved catalog for an admin. 409 names the
// version that already has that equipment, so the client can select it.
func (h *ExerciseHandler) CreateVariant(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	id := chi.URLParam(r, "id")
	var req exerciseVariantRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.ResistanceType == nil || *req.ResistanceType == "" {
		http.Error(w, "resistance_type is required", http.StatusBadRequest)
		return
	}
	if *req.ResistanceType == "weight" && (req.WeightType == nil || *req.WeightType == "") {
		http.Error(w, "weight_type is required for weight resistance", http.StatusBadRequest)
		return
	}
	if !validExerciseLaterality(req.Laterality) {
		http.Error(w, exerciseLateralityError, http.StatusBadRequest)
		return
	}
	if uuid.Validate(id) != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	exercise, err := h.store.CreateVariant(r.Context(), id, userID, db.ExerciseVariantInput{
		ResistanceType: req.ResistanceType, WeightType: req.WeightType,
		BandTypeID: req.BandTypeID, MachineTypeID: req.MachineTypeID, EquipmentID: req.EquipmentID,
		Laterality: req.Laterality, IsBilateral: req.IsBilateral,
	})
	var exists *db.ExerciseVariantExistsError
	switch {
	case errors.As(err, &exists):
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "variant_exists", "exercise_id": exists.ExerciseID})
		return
	case errors.Is(err, db.ErrDuplicateName):
		http.Error(w, "an exercise with that name and equipment already exists", http.StatusConflict)
		return
	case errors.Is(err, db.ErrExerciseMovementInTrash):
		http.Error(w, "that movement is in the trash", http.StatusConflict)
		return
	case errors.Is(err, pgx.ErrNoRows):
		http.Error(w, "not found", http.StatusNotFound)
		return
	case err != nil:
		telemetry.Logf(r.Context(), "ExerciseHandler.CreateVariant: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(exercise)
}
