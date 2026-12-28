package handlers

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type WorkoutHandler struct {
	store            *db.WorkoutStore
	trainerBotUserID string
}

type optionalString struct {
	set   bool
	value *string
}

func (o *optionalString) UnmarshalJSON(data []byte) error {
	o.set = true
	if string(data) == "null" {
		o.value = nil
		return nil
	}
	var value string
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	o.value = &value
	return nil
}

func NewWorkoutHandler(store *db.WorkoutStore, trainerBotUserID string) *WorkoutHandler {
	return &WorkoutHandler{store: store, trainerBotUserID: trainerBotUserID}
}

// List returns all professional (marketplace) workouts, optionally filtered by ?sport_id=.
func (h *WorkoutHandler) List(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	var sportID *string
	if s := r.URL.Query().Get("sport_id"); s != "" {
		sportID = &s
	}
	workouts, err := h.store.ListProfessional(r.Context(), userID, sportID)
	if err != nil {
		telemetry.Logf(r.Context(), "WorkoutHandler.List: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	if workouts == nil {
		workouts = []db.Workout{}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(workouts)
}

// AdminList returns workouts with optional filters and pagination. Requires admin role.
func (h *WorkoutHandler) AdminList(w http.ResponseWriter, r *http.Request) {
	catalogStatus := r.URL.Query().Get("catalog_status")

	createdBy := r.URL.Query().Get("created_by")
	if src := r.URL.Query().Get("source"); src == "trainer-importer" {
		if h.trainerBotUserID == "" {
			telemetry.Logf(r.Context(), "WorkoutHandler.AdminList: TRAINER_BOT_USER_ID not configured")
			http.Error(w, "TRAINER_BOT_USER_ID not configured", http.StatusInternalServerError)
			return
		}
		createdBy = h.trainerBotUserID
	}

	var createdAfter *time.Time
	if ca := r.URL.Query().Get("created_after"); ca != "" {
		t, err := time.Parse(time.RFC3339, ca)
		if err != nil {
			http.Error(w, "created_after must be an ISO-8601 timestamp", http.StatusBadRequest)
			return
		}
		createdAfter = &t
	}

	limit := 50
	if lStr := r.URL.Query().Get("limit"); lStr != "" {
		l, err := strconv.Atoi(lStr)
		if err != nil || l <= 0 {
			http.Error(w, "limit must be a positive integer", http.StatusBadRequest)
			return
		}
		limit = l
	}

	offset := 0
	if oStr := r.URL.Query().Get("offset"); oStr != "" {
		o, err := strconv.Atoi(oStr)
		if err != nil || o < 0 {
			http.Error(w, "offset must be a non-negative integer", http.StatusBadRequest)
			return
		}
		offset = o
	}

	deletedOnly := r.URL.Query().Get("deleted") == "only"
	workouts, err := h.store.AdminList(r.Context(), catalogStatus, createdBy, createdAfter, deletedOnly, limit, offset)
	if err != nil {
		telemetry.Logf(r.Context(), "WorkoutHandler.AdminList: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	if workouts == nil {
		workouts = []db.Workout{}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(workouts)
}

// AdminGet returns a single workout with all exercises. Requires admin role.
func (h *WorkoutHandler) AdminGet(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	detail, err := h.store.AdminGet(r.Context(), id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "WorkoutHandler.AdminGet: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(detail)
}

func (h *WorkoutHandler) AdminSoftDelete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := h.store.AdminSoftDelete(r.Context(), id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "WorkoutHandler.AdminSoftDelete: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "deleted"})
}

func (h *WorkoutHandler) AdminRestore(w http.ResponseWriter, r *http.Request) {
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
		telemetry.Logf(r.Context(), "WorkoutHandler.AdminRestore: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "active"})
}

func (h *WorkoutHandler) AdminDelete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req struct {
		ExpectedCounts *db.WorkoutDeletePreview `json:"expected_counts"`
		Confirmation   *string                  `json:"confirmation"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.ExpectedCounts == nil {
		http.Error(w, "expected_counts is required", http.StatusBadRequest)
		return
	}
	if req.ExpectedCounts.WorkoutLogs > 0 && (req.Confirmation == nil || *req.Confirmation != strconv.Itoa(req.ExpectedCounts.WorkoutLogs)) {
		http.Error(w, "confirmation must equal the workout_logs count", http.StatusBadRequest)
		return
	}
	if err := h.store.AdminDelete(r.Context(), id, authmiddleware.GetUserID(r), *req.ExpectedCounts); err != nil {
		writeDeleteExecutionError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *WorkoutHandler) DeletePreview(w http.ResponseWriter, r *http.Request) {
	preview, err := h.store.DeletePreview(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeDeleteReadError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(preview)
}

// AdminPatch performs a partial update on a catalog workout. Requires admin role.
func (h *WorkoutHandler) AdminPatch(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req struct {
		Name                *string        `json:"name"`
		WorkoutType         *string        `json:"workout_type"`
		DefaultSessionMode  *string        `json:"default_session_mode"`
		DefaultRestDuration *int           `json:"default_rest_duration"`
		SetupDuration       *int           `json:"setup_duration"`
		Notes               optionalString `json:"notes"`
		SportID             optionalString `json:"sport_id"`
		EditPermission      *string        `json:"edit_permission"`
		CatalogStatus       *string        `json:"catalog_status"`
		CatalogNote         optionalString `json:"catalog_note"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.CatalogStatus != nil {
		switch *req.CatalogStatus {
		case "pending", "approved", "rejected", "private":
		default:
			http.Error(w, "catalog_status must be pending, approved, rejected, or private", http.StatusBadRequest)
			return
		}
	}
	if req.WorkoutType != nil && *req.WorkoutType != "personalized" && *req.WorkoutType != "professional" {
		http.Error(w, "workout_type must be personalized or professional", http.StatusBadRequest)
		return
	}
	if req.DefaultSessionMode != nil && *req.DefaultSessionMode != "youLead" && *req.DefaultSessionMode != "appLeads" {
		http.Error(w, "default_session_mode must be youLead or appLeads", http.StatusBadRequest)
		return
	}
	if req.EditPermission != nil && *req.EditPermission != "full" && *req.EditPermission != "reorder" && *req.EditPermission != "skipOnly" {
		http.Error(w, "edit_permission must be full, reorder, or skipOnly", http.StatusBadRequest)
		return
	}
	if req.DefaultRestDuration != nil && *req.DefaultRestDuration < 0 {
		http.Error(w, "default_rest_duration must be zero or greater", http.StatusBadRequest)
		return
	}
	if req.SetupDuration != nil && *req.SetupDuration < 0 {
		http.Error(w, "setup_duration must be zero or greater", http.StatusBadRequest)
		return
	}
	workout, err := h.store.AdminPatch(r.Context(), id, db.AdminWorkoutPatch{
		Name: req.Name, WorkoutType: req.WorkoutType, DefaultSessionMode: req.DefaultSessionMode,
		DefaultRestDuration: req.DefaultRestDuration, SetupDuration: req.SetupDuration,
		Notes: req.Notes.value, NotesSet: req.Notes.set, SportID: req.SportID.value, SportIDSet: req.SportID.set,
		EditPermission: req.EditPermission, CatalogStatus: req.CatalogStatus,
		CatalogNote: req.CatalogNote.value, CatalogNoteSet: req.CatalogNote.set,
	})
	if err != nil {
		if errors.Is(err, db.ErrSharedWorkout) || errors.Is(err, db.ErrTogetherWorkout) {
			http.Error(w, err.Error(), http.StatusForbidden)
			return
		}
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "WorkoutHandler.AdminPatch: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(workout)
}

// AdminUpdate patches notes on a catalog workout. Requires admin role.
func (h *WorkoutHandler) AdminUpdate(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req struct {
		Notes *string `json:"notes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	workout, err := h.store.AdminUpdate(r.Context(), id, req.Notes)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "WorkoutHandler.AdminUpdate: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(workout)
}

// Get returns a single professional workout with all its exercises.
func (h *WorkoutHandler) Get(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	id := chi.URLParam(r, "id")
	detail, err := h.store.GetPublic(r.Context(), id, userID)
	if err != nil {
		writeStoreError(w, r, err, "WorkoutHandler.Get", "not found", id)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(detail)
}

// MyList returns all workouts created by the authenticated user.
//
// Optional query param: archived — "only" for archived workouts alone,
// "include" for both; archived workouts are left out by default.
func (h *WorkoutHandler) MyList(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	archived := db.ArchivedFilter(r.URL.Query().Get("archived"))
	if !archived.Valid() {
		http.Error(w, "archived must be only or include", http.StatusBadRequest)
		return
	}
	workouts, err := h.store.ListMine(r.Context(), userID, archived)
	if err != nil {
		telemetry.Logf(r.Context(), "WorkoutHandler.MyList: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	if workouts == nil {
		workouts = []db.Workout{}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(workouts)
}

// MyGet returns a single workout with all its exercises.
func (h *WorkoutHandler) MyGet(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	id := chi.URLParam(r, "id")

	detail, err := h.store.GetWithExercises(r.Context(), id, userID)
	if err != nil {
		writeStoreError(w, r, err, "WorkoutHandler.MyGet", "not found", id)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(detail)
}

type workoutRequest struct {
	Name               string `json:"name"`
	WorkoutType        string `json:"workout_type"`
	DefaultSessionMode string `json:"default_session_mode"`
	// Pointer so an explicit 0 ("no rest between sets", which the iOS stepper
	// allows) is distinguishable from an omitted field, which still defaults
	// to 60. A plain int made the two identical and silently rewrote 0 to 60.
	DefaultRestDuration *int    `json:"default_rest_duration"`
	SetupDuration       int     `json:"setup_duration"`
	EditPermission      string  `json:"edit_permission"`
	Notes               *string `json:"notes"`
	SportID             *string `json:"sport_id"`
}

// defaultRestSeconds is applied when a request omits default_rest_duration.
const defaultRestSeconds = 60

var errNegativeRest = errors.New("default_rest_duration must be zero or greater")

// resolveRestDuration resolves a requested rest duration, applying the default
// only when the field was genuinely omitted. 0 is a valid caller-chosen value
// meaning "no rest between sets"; a negative value is rejected so it can't
// reach the DB.
func resolveRestDuration(requested *int) (int, error) {
	if requested == nil {
		return defaultRestSeconds, nil
	}
	if *requested < 0 {
		return 0, errNegativeRest
	}
	return *requested, nil
}

// MyCreate creates a new personalized workout for the authenticated user.
func (h *WorkoutHandler) MyCreate(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)

	var req workoutRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.Name == "" {
		http.Error(w, "name is required", http.StatusBadRequest)
		return
	}
	if req.WorkoutType == "" {
		req.WorkoutType = "personalized"
	}
	if req.DefaultSessionMode == "" {
		req.DefaultSessionMode = "youLead"
	}
	restDuration, err := resolveRestDuration(req.DefaultRestDuration)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	switch req.EditPermission {
	case "full", "reorder", "skipOnly":
	default:
		req.EditPermission = "full"
	}

	workout, err := h.store.Create(r.Context(), userID, req.Name, req.WorkoutType,
		req.DefaultSessionMode, req.EditPermission, restDuration, req.SetupDuration, req.Notes, req.SportID)
	if errors.Is(err, db.ErrDuplicateName) {
		http.Error(w, "A workout with that name already exists in your routines.", http.StatusConflict)
		return
	}
	if err != nil {
		telemetry.Logf(r.Context(), "WorkoutHandler.MyCreate: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(workout)
}

// MyUpdate edits a workout owned by the authenticated user.
func (h *WorkoutHandler) MyUpdate(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	id := chi.URLParam(r, "id")

	var req workoutRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.Name == "" {
		http.Error(w, "name is required", http.StatusBadRequest)
		return
	}
	if req.DefaultSessionMode == "" {
		req.DefaultSessionMode = "youLead"
	}
	restDuration, err := resolveRestDuration(req.DefaultRestDuration)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	switch req.EditPermission {
	case "full", "reorder", "skipOnly":
	default:
		req.EditPermission = "full"
	}

	workout, err := h.store.Update(r.Context(), id, userID, req.Name,
		req.DefaultSessionMode, req.EditPermission, restDuration, req.SetupDuration, req.Notes, req.SportID)
	if errors.Is(err, db.ErrDuplicateName) {
		http.Error(w, "A workout with that name already exists in your routines.", http.StatusConflict)
		return
	}
	if writeStaleVersion(w, err) {
		return
	}
	if err != nil {
		writeStoreError(w, r, err, "WorkoutHandler.MyUpdate", "not found", id)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(workout)
}

// Clone copies a workout the user may see into their personal routines.
func (h *WorkoutHandler) Clone(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	id := chi.URLParam(r, "id")

	detail, err := h.store.Clone(r.Context(), id, userID)
	if errors.Is(err, db.ErrDuplicateName) {
		http.Error(w, "You already have a workout with that name in your routines.", http.StatusConflict)
		return
	}
	if err != nil {
		writeStoreError(w, r, err, "WorkoutHandler.Clone", "not found", id)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(detail)
}

type adaptiveRequest struct {
	Enabled           *bool `json:"enabled"`
	ConfirmDivergence bool  `json:"confirm_divergence"`
}

// SetAdaptive opts a workout in to (or out of) adaptive engine changes. On a
// marketplace or coach-assigned workout the change applies to the user's copy,
// which is created on first opt-in (201); the trainer's workout is never
// modified. Opting in a trainer's workout requires confirm_divergence.
func (h *WorkoutHandler) SetAdaptive(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	id := chi.URLParam(r, "id")
	if _, err := uuid.Parse(id); err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}

	var req adaptiveRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Enabled == nil {
		http.Error(w, "enabled is required", http.StatusBadRequest)
		return
	}

	detail, created, err := h.store.SetAdaptive(r.Context(), id, userID, *req.Enabled, req.ConfirmDivergence)
	switch {
	case errors.Is(err, db.ErrAdaptiveConfirmationRequired), errors.Is(err, db.ErrAdaptiveListing):
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	case errors.Is(err, db.ErrDuplicateName):
		http.Error(w, "You already have a workout with that name in your routines.", http.StatusConflict)
		return
	case errors.Is(err, pgx.ErrNoRows):
		http.Error(w, "not found", http.StatusNotFound)
		return
	case err != nil:
		telemetry.Logf(r.Context(), "WorkoutHandler.SetAdaptive: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if created {
		w.WriteHeader(http.StatusCreated)
	}
	json.NewEncoder(w).Encode(detail)
}

// Versions lists every version of a workout the user owns, newest first, with
// who made each one, why, and what changed from the version before.
func (h *WorkoutHandler) Versions(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	id := chi.URLParam(r, "id")
	if _, err := uuid.Parse(id); err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}

	versions, err := h.store.ListVersions(r.Context(), id, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if err != nil {
		telemetry.Logf(r.Context(), "WorkoutHandler.Versions: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(versions)
}

// Latest returns the id of the newest version of the workout's lineage. A
// client holding a version the engine has since superseded resolves it here
// before editing, since edits to a superseded version are refused with 409.
func (h *WorkoutHandler) Latest(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	id := chi.URLParam(r, "id")
	if _, err := uuid.Parse(id); err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}

	latestID, err := h.store.LatestVersionID(r.Context(), id, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if err != nil {
		telemetry.Logf(r.Context(), "WorkoutHandler.Latest: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"id": latestID})
}

// Revert makes an earlier version current again by appending a copy of it as
// a new version.
func (h *WorkoutHandler) Revert(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	id := chi.URLParam(r, "id")
	if _, err := uuid.Parse(id); err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	version, err := strconv.Atoi(chi.URLParam(r, "version"))
	if err != nil || version < 1 {
		http.Error(w, "invalid version", http.StatusBadRequest)
		return
	}

	workout, err := h.store.Revert(r.Context(), id, userID, version)
	switch {
	case errors.Is(err, db.ErrAlreadyLatestVersion):
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	case errors.Is(err, db.ErrDuplicateName):
		http.Error(w, "A workout with that name already exists in your routines.", http.StatusConflict)
		return
	case errors.Is(err, pgx.ErrNoRows):
		http.Error(w, "not found", http.StatusNotFound)
		return
	case err != nil:
		telemetry.Logf(r.Context(), "WorkoutHandler.Revert: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(workout)
}

// MyDelete removes a workout owned by the authenticated user.
func (h *WorkoutHandler) MyDelete(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	id := chi.URLParam(r, "id")

	if err := h.store.Delete(r.Context(), id, userID); err != nil {
		writeStoreError(w, r, err, "WorkoutHandler.MyDelete", "not found", id)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type workoutExerciseSetRequest struct {
	SetIndex         int      `json:"set_index"`
	SetType          string   `json:"set_type"`
	RepsLo           *int     `json:"reps_lo"`
	RepsHi           *int     `json:"reps_hi"`
	DurationSec      *int     `json:"duration_sec"`
	Tempo            *string  `json:"tempo"`
	TargetRpeLo      *int     `json:"target_rpe_lo"`
	TargetRpeHi      *int     `json:"target_rpe_hi"`
	TargetRirLo      *int     `json:"target_rir_lo"`
	TargetRirHi      *int     `json:"target_rir_hi"`
	TargetWeight     *float64 `json:"target_weight"`
	TargetWeightUnit *string  `json:"target_weight_unit"`
	WeightHint       *string  `json:"weight_hint"`
	RestAfterSec     *int     `json:"rest_after_sec"`
	Notes            *string  `json:"notes"`
	// Loads are a movement slot set's per-equipment target weights. Omitted
	// keeps the stored loads; [] clears them.
	Loads *[]db.WorkoutExerciseSetLoad `json:"loads"`
}

type workoutExerciseAlternativeRequest struct {
	MovementID   string  `json:"movement_id"`
	MovementName string  `json:"movement_name"`
	SortOrder    int     `json:"sort_order"`
	Notes        *string `json:"notes"`
	// ExerciseID links the alternative to an exercise, whose movement and
	// name it then takes.
	ExerciseID *string `json:"exercise_id"`
}

type workoutExerciseIntervalRequest struct {
	WorkDurationSec int     `json:"work_duration_sec"`
	RestDurationSec int     `json:"rest_duration_sec"`
	Rounds          int     `json:"rounds"`
	Notes           *string `json:"notes"`
}

type workoutExerciseCardioRequest struct {
	Modality string  `json:"modality"`
	Notes    *string `json:"notes"`
}

type workoutExerciseRequest struct {
	MovementID        *string                              `json:"movement_id"`
	MovementName      string                               `json:"movement_name"`
	ExerciseName      string                               `json:"exercise_name"`
	ExerciseType      string                               `json:"exercise_type"`
	Section           string                               `json:"section"`
	SectionID         *string                              `json:"section_id"`
	SuggestedSets     *int                                 `json:"suggested_sets"`
	SuggestedReps     *int                                 `json:"suggested_reps"`
	ResistanceType    *string                              `json:"resistance_type"`
	WeightType        *string                              `json:"weight_type"`
	IsBilateral       *bool                                `json:"is_bilateral"`
	Laterality        *string                              `json:"laterality"`
	SuggestedDuration *int                                 `json:"suggested_duration"`
	SuggestedDistance *float64                             `json:"suggested_distance"`
	DistanceUnit      *string                              `json:"distance_unit"`
	RestDuration      *int                                 `json:"rest_duration"`
	InterSideRestSec  *int                                 `json:"inter_side_rest_sec"`
	Notes             *string                              `json:"notes"`
	SupersetID        *string                              `json:"superset_id"`
	IsOptional        bool                                 `json:"is_optional"`
	Photo             *string                              `json:"photo"` // base64-encoded; nil = no change, "" = clear
	VideoURL          *string                              `json:"video_url"`
	Sets              *[]workoutExerciseSetRequest         `json:"sets"`
	Alternatives      *[]workoutExerciseAlternativeRequest `json:"alternatives"`
	Interval          *workoutExerciseIntervalRequest      `json:"interval"`
	Cardio            *workoutExerciseCardioRequest        `json:"cardio"`
	// Movement, family and body-area slot fields. On update an
	// omitted field keeps the stored value; a null default_exercise_id clears it.
	SlotKind            *string        `json:"slot_kind"`
	FamilyID            *string        `json:"family_id"`
	MuscleGroups        *[]string      `json:"muscle_groups"`
	DefaultExerciseID   optionalString `json:"default_exercise_id"`
	ExcludedExerciseIDs *[]string      `json:"excluded_exercise_ids"`
}

// decodeExercisePhoto extracts photo bytes from a base64 request field.
// Returns (bytes, updatePhoto, error). updatePhoto is true when the field was present.
func decodeExercisePhoto(photo *string) ([]byte, bool, error) {
	if photo == nil {
		return nil, false, nil // absent — leave existing photo unchanged
	}
	if *photo == "" {
		return nil, true, nil // explicit clear
	}
	decoded, err := base64.StdEncoding.DecodeString(*photo)
	if err != nil {
		return nil, true, err
	}
	return decoded, true, nil
}

// GetExercisePhoto serves a workout exercise photo to an authenticated user.
func (h *WorkoutHandler) GetExercisePhoto(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	userID := authmiddleware.GetUserID(r)
	exerciseID := chi.URLParam(r, "exerciseId")
	photo, err := h.store.GetExercisePhoto(r.Context(), exerciseID, userID)
	if err != nil || len(photo) == 0 {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", http.DetectContentType(photo))
	w.Write(photo)
}

// SuggestSlotExercise is Shuffle: the next suggestion for a
// movement or body-area slot, leaving out every exercise id in ?exclude=
// (comma-separated) until none are left.
func (h *WorkoutHandler) SuggestSlotExercise(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	exerciseID := chi.URLParam(r, "exerciseId")
	var exclude []string
	if raw := r.URL.Query().Get("exclude"); raw != "" {
		exclude = strings.Split(raw, ",")
	}
	for _, id := range append([]string{exerciseID}, exclude...) {
		if uuid.Validate(id) != nil {
			http.Error(w, "exercise id and exclude must be UUIDs", http.StatusBadRequest)
			return
		}
	}
	selected, err := h.store.SuggestSlotExercise(r.Context(), exerciseID, userID, exclude)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		http.Error(w, "not found", http.StatusNotFound)
		return
	case errors.Is(err, db.ErrNotSuggestSlot):
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	case err != nil:
		telemetry.Logf(r.Context(), "WorkoutHandler.SuggestSlotExercise: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]*string{"selected_exercise_id": selected})
}

func validateWorkoutExerciseRequest(req *workoutExerciseRequest) (int, string) {
	switch req.ExerciseType {
	case "set", "timer", "distance", "interval", "cardio":
	case "":
		req.ExerciseType = "set"
	default:
		return http.StatusBadRequest, "exercise_type must be set, timer, distance, interval, or cardio"
	}
	if req.Laterality != nil {
		switch *req.Laterality {
		case "bilateral", "unilateral", "left", "right":
		default:
			return http.StatusBadRequest, "laterality must be bilateral, unilateral, left or right"
		}
	}
	if req.Sets != nil {
		if err := normalizeSetInputs(convertSetRequests(*req.Sets)); err != nil {
			return http.StatusUnprocessableEntity, err.Error()
		}
	}
	if req.SlotKind != nil {
		switch *req.SlotKind {
		case "exercise":
		case "movement", "family", "body_area":
			if req.Alternatives != nil && len(*req.Alternatives) > 0 {
				return http.StatusUnprocessableEntity, "a " + *req.SlotKind + " slot cannot have alternatives"
			}
		default:
			return http.StatusUnprocessableEntity, "slot_kind must be exercise, movement, family or body_area"
		}
	}
	return 0, ""
}

// slotInput maps the request's slot fields to the store input. A
// create without slot_kind makes a plain exercise.
func (req *workoutExerciseRequest) slotInput(creating bool) db.SlotInput {
	in := db.SlotInput{
		Kind:                req.SlotKind,
		SetDefault:          req.DefaultExerciseID.set,
		DefaultExerciseID:   req.DefaultExerciseID.value,
		ExcludedExerciseIDs: req.ExcludedExerciseIDs,
		FamilyID:            req.FamilyID,
		MuscleGroups:        req.MuscleGroups,
	}
	if creating && in.Kind == nil {
		kind := "exercise"
		in.Kind = &kind
	}
	return in
}

// setInputs converts the request's sets, or returns nil when none were sent.
func (req *workoutExerciseRequest) setInputs() *[]db.WorkoutExerciseSetInput {
	if req.Sets == nil {
		return nil
	}
	sets := convertSetRequests(*req.Sets)
	return &sets
}

// writeSlotRuleError answers a write that broke a slot rule with 422.
func writeSlotRuleError(w http.ResponseWriter, err error) bool {
	var rule *db.SlotRuleError
	if !errors.As(err, &rule) {
		return false
	}
	http.Error(w, rule.Error(), http.StatusUnprocessableEntity)
	return true
}

// AddExercise adds an exercise to a workout owned by the authenticated user.
func (h *WorkoutHandler) AddExercise(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	workoutID := chi.URLParam(r, "id")

	var req workoutExerciseRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if code, msg := validateWorkoutExerciseRequest(&req); code != 0 {
		http.Error(w, msg, code)
		return
	}
	if req.Section == "" && req.SectionID == nil {
		req.Section = "main"
	}

	photoBytes, _, err := decodeExercisePhoto(req.Photo)
	if err != nil {
		http.Error(w, "invalid photo encoding", http.StatusBadRequest)
		return
	}

	if req.Alternatives != nil {
		if err := h.store.CheckAlternatives(r.Context(), userID, convertAlternativeRequests(*req.Alternatives)); writeSlotRuleError(w, err) {
			return
		}
	}

	exercise, err := h.store.AddExerciseWithSlot(r.Context(), workoutID, userID,
		req.MovementID, req.MovementName, req.ExerciseName, req.ExerciseType, req.Section, req.SectionID,
		req.SuggestedSets, req.SuggestedReps, req.ResistanceType, req.WeightType, db.ResolveLaterality(req.Laterality, req.IsBilateral, ""),
		req.SuggestedDuration, req.SuggestedDistance, req.DistanceUnit,
		req.RestDuration, req.InterSideRestSec, req.Notes, req.SupersetID, req.IsOptional,
		photoBytes, req.VideoURL, req.slotInput(true), req.setInputs())
	if writeStaleVersion(w, err) || writeSlotRuleError(w, err) {
		return
	}
	if err != nil {
		if errors.Is(err, db.ErrChoiceGroupOptionalExercise) {
			http.Error(w, err.Error(), http.StatusBadRequest)
		} else {
			writeStoreError(w, r, err, "WorkoutHandler.AddExercise", "not found", workoutID)
		}
		return
	}

	if exercise.Sets == nil {
		exercise.Sets = []db.WorkoutExerciseSet{}
	}

	if req.Alternatives != nil {
		alts := convertAlternativeRequests(*req.Alternatives)
		inserted, err := h.store.SetExerciseAlternatives(r.Context(), exercise.ID, workoutID, userID, alts)
		if err != nil {
			telemetry.Logf(r.Context(), "SetExerciseAlternatives after AddExercise failed: exerciseID=%s err=%v", exercise.ID, err)
			exercise.Alternatives = []db.WorkoutExerciseAlternative{}
		} else {
			exercise.Alternatives = inserted
		}
	} else {
		exercise.Alternatives = []db.WorkoutExerciseAlternative{}
	}

	if req.Interval != nil {
		input := db.WorkoutExerciseIntervalInput{
			WorkDurationSec: req.Interval.WorkDurationSec,
			RestDurationSec: req.Interval.RestDurationSec,
			Rounds:          req.Interval.Rounds,
			Notes:           req.Interval.Notes,
		}
		iv, err := h.store.SetExerciseInterval(r.Context(), exercise.ID, workoutID, userID, input)
		if err != nil {
			telemetry.Logf(r.Context(), "SetExerciseInterval after AddExercise failed: exerciseID=%s err=%v", exercise.ID, err)
		} else {
			exercise.Interval = iv
		}
	}

	if req.Cardio != nil {
		input := db.WorkoutExerciseCardioInput{
			Modality: req.Cardio.Modality,
			Notes:    req.Cardio.Notes,
		}
		c, err := h.store.SetExerciseCardio(r.Context(), exercise.ID, workoutID, userID, input)
		if err != nil {
			telemetry.Logf(r.Context(), "SetExerciseCardio after AddExercise failed: exerciseID=%s err=%v", exercise.ID, err)
		} else {
			exercise.Cardio = c
		}
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(exercise)
}

// UpdateExercise edits an exercise within a workout owned by the authenticated user.
func (h *WorkoutHandler) UpdateExercise(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	workoutID := chi.URLParam(r, "id")
	exerciseID := chi.URLParam(r, "exerciseId")

	var req workoutExerciseRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if code, msg := validateWorkoutExerciseRequest(&req); code != 0 {
		http.Error(w, msg, code)
		return
	}

	photoBytes, updatePhoto, err := decodeExercisePhoto(req.Photo)
	if err != nil {
		http.Error(w, "invalid photo encoding", http.StatusBadRequest)
		return
	}

	if req.Alternatives != nil {
		if err := h.store.CheckAlternatives(r.Context(), userID, convertAlternativeRequests(*req.Alternatives)); writeSlotRuleError(w, err) {
			return
		}
	}

	exercise, err := h.store.UpdateExerciseWithSlot(r.Context(), exerciseID, workoutID, userID,
		req.MovementID, req.MovementName, req.ExerciseName, req.ExerciseType, req.Section, req.SectionID,
		req.SuggestedSets, req.SuggestedReps, req.ResistanceType, req.WeightType, req.Laterality, req.IsBilateral,
		req.SuggestedDuration, req.SuggestedDistance, req.DistanceUnit,
		req.RestDuration, req.InterSideRestSec, req.Notes, req.SupersetID, req.IsOptional,
		updatePhoto, photoBytes, req.VideoURL, req.slotInput(false), req.setInputs())
	if err != nil {
		telemetry.Logf(r.Context(), "UpdateExercise failed: workoutID=%s exerciseID=%s userID=%s err=%v", workoutID, exerciseID, userID, err)
		if writeStaleVersion(w, err) || writeSlotRuleError(w, err) {
			return
		}
		if errors.Is(err, db.ErrChoiceGroupInvariant) || errors.Is(err, db.ErrChoiceGroupOptionalExercise) {
			http.Error(w, err.Error(), http.StatusBadRequest)
		} else {
			writeStoreError(w, r, err, "WorkoutHandler.UpdateExercise", "not found", workoutID, exerciseID)
		}
		return
	}

	if exercise.Sets == nil {
		exercise.Sets = []db.WorkoutExerciseSet{}
	}

	if req.Alternatives != nil {
		alts := convertAlternativeRequests(*req.Alternatives)
		inserted, err := h.store.SetExerciseAlternatives(r.Context(), exercise.ID, workoutID, userID, alts)
		if writeSlotRuleError(w, err) {
			return
		}
		if err != nil {
			telemetry.Logf(r.Context(), "SetExerciseAlternatives after UpdateExercise failed: exerciseID=%s err=%v", exercise.ID, err)
			exercise.Alternatives = []db.WorkoutExerciseAlternative{}
		} else {
			exercise.Alternatives = inserted
		}
	} else {
		exercise.Alternatives = []db.WorkoutExerciseAlternative{}
	}

	if req.Interval != nil {
		input := db.WorkoutExerciseIntervalInput{
			WorkDurationSec: req.Interval.WorkDurationSec,
			RestDurationSec: req.Interval.RestDurationSec,
			Rounds:          req.Interval.Rounds,
			Notes:           req.Interval.Notes,
		}
		iv, err := h.store.SetExerciseInterval(r.Context(), exercise.ID, workoutID, userID, input)
		if err != nil {
			telemetry.Logf(r.Context(), "SetExerciseInterval after UpdateExercise failed: exerciseID=%s err=%v", exercise.ID, err)
		} else {
			exercise.Interval = iv
		}
	}

	if req.Cardio != nil {
		input := db.WorkoutExerciseCardioInput{
			Modality: req.Cardio.Modality,
			Notes:    req.Cardio.Notes,
		}
		c, err := h.store.SetExerciseCardio(r.Context(), exercise.ID, workoutID, userID, input)
		if err != nil {
			telemetry.Logf(r.Context(), "SetExerciseCardio after UpdateExercise failed: exerciseID=%s err=%v", exercise.ID, err)
		} else {
			exercise.Cardio = c
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(exercise)
}

// ReorderExercises sets sort_order for a list of exercises based on their position in the request array.
func (h *WorkoutHandler) ReorderExercises(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	workoutID := chi.URLParam(r, "id")

	var req struct {
		ExerciseIDs []string `json:"exercise_ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.ExerciseIDs) == 0 {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	exercises, err := h.store.ReorderExercises(r.Context(), workoutID, userID, req.ExerciseIDs)
	if err != nil {
		telemetry.Logf(r.Context(), "ReorderExercises failed: workoutID=%s userID=%s err=%v", workoutID, userID, err)
		if writeStaleVersion(w, err) {
			return
		}
		writeStoreError(w, r, err, "WorkoutHandler.ReorderExercises", "not found", workoutID)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(exercises)
}

// DeleteExercise removes an exercise from a workout owned by the authenticated user.
func (h *WorkoutHandler) DeleteExercise(w http.ResponseWriter, r *http.Request) {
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

	if err := h.store.DeleteExercise(r.Context(), exerciseID, workoutID, userID); err != nil {
		if writeStaleVersion(w, err) {
			return
		}
		switch {
		case errors.Is(err, db.ErrChoiceGroupInvariant):
			http.Error(w, err.Error(), http.StatusBadRequest)
		case errors.Is(err, pgx.ErrNoRows):
			http.Error(w, "not found", http.StatusNotFound)
		default:
			telemetry.Logf(r.Context(), "WorkoutHandler.DeleteExercise: %v", err)
			http.Error(w, "database error", http.StatusInternalServerError)
		}
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type supersetRequest struct {
	Name                    string  `json:"name"`
	Section                 string  `json:"section"`
	SectionID               *string `json:"section_id"`
	GroupKind               string  `json:"group_kind"`
	Rounds                  int     `json:"rounds"`
	IsOptional              bool    `json:"is_optional"`
	RestBetweenExercisesSec int     `json:"rest_between_exercises_sec"`
	RestAfterRoundSec       int     `json:"rest_after_round_sec"`
	// SetupSec is optional so a build that predates it keeps the stored value
	// on update instead of clearing it.
	SetupSec *int `json:"setup_sec"`
	// SideOrder is optional for the same reason.
	SideOrder *string `json:"side_order"`
}

// maxSupersetSetupSec caps a group's setup countdown at ten minutes.
const maxSupersetSetupSec = 600

func validSupersetSetupSec(setupSec *int) bool {
	return setupSec == nil || (*setupSec >= 0 && *setupSec <= maxSupersetSetupSec)
}

func validSupersetSideOrder(sideOrder *string) bool {
	return sideOrder == nil || *sideOrder == "per_exercise" || *sideOrder == "per_side"
}

func stringOrEmpty(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

func valueOrZero(v *int) int {
	if v == nil {
		return 0
	}
	return *v
}

func validateGroupKind(groupKind *string) bool {
	if *groupKind == "" {
		*groupKind = "superset"
	}
	return *groupKind == "superset" || *groupKind == "choice"
}

// writeStaleVersion answers 409 when an edit targets a workout version the
// engine (or another edit) has already superseded, and reports whether it did.
func writeStaleVersion(w http.ResponseWriter, err error) bool {
	if !errors.Is(err, db.ErrStaleWorkoutVersion) {
		return false
	}
	http.Error(w, "This workout has changed since you opened it. Reload it and try again.", http.StatusConflict)
	return true
}

func writeSupersetMutationError(w http.ResponseWriter, r *http.Request, err error, op string, ids ...string) {
	if writeStaleVersion(w, err) || writeSlotRuleError(w, err) {
		return
	}
	if errors.Is(err, db.ErrChoiceGroupInvariant) || errors.Is(err, db.ErrChoiceGroupOptionalExercise) {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if errors.Is(err, db.ErrChoiceGroupPerSide) {
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}
	writeStoreError(w, r, err, op, "not found", ids...)
}

// CreateSuperset adds a new superset to a workout owned by the authenticated user.
func (h *WorkoutHandler) CreateSuperset(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	workoutID := chi.URLParam(r, "id")

	var req supersetRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.Section == "" && req.SectionID == nil {
		req.Section = "main"
	}
	if req.Rounds <= 0 {
		req.Rounds = 1
	}
	if !validateGroupKind(&req.GroupKind) {
		http.Error(w, "group_kind must be superset or choice", http.StatusBadRequest)
		return
	}
	if req.GroupKind == "choice" {
		req.Rounds = 1
	}
	if !validSupersetSetupSec(req.SetupSec) {
		http.Error(w, "setup_sec must be between 0 and 600", http.StatusBadRequest)
		return
	}
	if !validSupersetSideOrder(req.SideOrder) {
		http.Error(w, "side_order must be per_exercise or per_side", http.StatusBadRequest)
		return
	}

	superset, err := h.store.CreateSupersetWithSectionAndKind(r.Context(), workoutID, userID, req.Name, req.Section, req.SectionID, req.GroupKind, req.Rounds, req.IsOptional, req.RestBetweenExercisesSec, req.RestAfterRoundSec, valueOrZero(req.SetupSec), stringOrEmpty(req.SideOrder))
	if err != nil {
		writeSupersetMutationError(w, r, err, "WorkoutHandler.CreateSuperset", workoutID)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(superset)
}

// UpdateSuperset edits name, rounds, is_optional, and rest timer values for a superset
// owned by the authenticated user.
func (h *WorkoutHandler) UpdateSuperset(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	workoutID := chi.URLParam(r, "id")
	supersetID := chi.URLParam(r, "supersetId")

	var req supersetRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.Rounds <= 0 {
		req.Rounds = 1
	}
	if !validateGroupKind(&req.GroupKind) {
		http.Error(w, "group_kind must be superset or choice", http.StatusBadRequest)
		return
	}
	if req.GroupKind == "choice" {
		req.Rounds = 1
	}
	if !validSupersetSetupSec(req.SetupSec) {
		http.Error(w, "setup_sec must be between 0 and 600", http.StatusBadRequest)
		return
	}
	if !validSupersetSideOrder(req.SideOrder) {
		http.Error(w, "side_order must be per_exercise or per_side", http.StatusBadRequest)
		return
	}

	superset, err := h.store.UpdateSupersetWithSectionAndKind(r.Context(), supersetID, workoutID, userID, req.Name, req.Section, req.SectionID, req.GroupKind, req.Rounds, req.IsOptional, req.RestBetweenExercisesSec, req.RestAfterRoundSec, req.SetupSec, req.SideOrder)
	if err != nil {
		writeSupersetMutationError(w, r, err, "WorkoutHandler.UpdateSuperset", workoutID, supersetID)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(superset)
}

// CreateSupersetWithExercises creates a new superset and assigns the given exercises
// to it atomically. Returns the full updated WorkoutDetail.
func (h *WorkoutHandler) CreateSupersetWithExercises(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	workoutID := chi.URLParam(r, "id")

	var req struct {
		Name                    string   `json:"name"`
		Section                 string   `json:"section"`
		SectionID               *string  `json:"section_id"`
		GroupKind               string   `json:"group_kind"`
		Rounds                  int      `json:"rounds"`
		IsOptional              bool     `json:"is_optional"`
		RestBetweenExercisesSec int      `json:"rest_between_exercises_sec"`
		RestAfterRoundSec       int      `json:"rest_after_round_sec"`
		SetupSec                *int     `json:"setup_sec"`
		SideOrder               *string  `json:"side_order"`
		ExerciseIDs             []string `json:"exercise_ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.Section == "" && req.SectionID == nil {
		req.Section = "main"
	}
	if req.Rounds <= 0 {
		req.Rounds = 1
	}
	if !validateGroupKind(&req.GroupKind) {
		http.Error(w, "group_kind must be superset or choice", http.StatusBadRequest)
		return
	}
	if req.GroupKind == "choice" {
		req.Rounds = 1
	}
	if len(req.ExerciseIDs) < 2 {
		http.Error(w, "at least 2 exercise_ids are required", http.StatusBadRequest)
		return
	}
	if !validSupersetSetupSec(req.SetupSec) {
		http.Error(w, "setup_sec must be between 0 and 600", http.StatusBadRequest)
		return
	}
	if !validSupersetSideOrder(req.SideOrder) {
		http.Error(w, "side_order must be per_exercise or per_side", http.StatusBadRequest)
		return
	}

	detail, err := h.store.CreateSupersetWithExercisesSectionAndKind(r.Context(), workoutID, userID, req.Name, req.Section, req.SectionID, req.GroupKind, req.Rounds, req.IsOptional, req.RestBetweenExercisesSec, req.RestAfterRoundSec, valueOrZero(req.SetupSec), stringOrEmpty(req.SideOrder), req.ExerciseIDs)
	if err != nil {
		writeSupersetMutationError(w, r, err, "WorkoutHandler.CreateSupersetWithExercises", workoutID)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(detail)
}

// DeleteSuperset removes a superset from a workout owned by the authenticated user.
// Exercises in the superset become standalone (superset_id set to NULL).
func (h *WorkoutHandler) DeleteSuperset(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	workoutID := chi.URLParam(r, "id")
	supersetID := chi.URLParam(r, "supersetId")

	if err := h.store.DeleteSuperset(r.Context(), supersetID, workoutID, userID); err != nil {
		if writeStaleVersion(w, err) {
			return
		}
		writeStoreError(w, r, err, "WorkoutHandler.DeleteSuperset", "not found", workoutID, supersetID)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type sectionRequest struct {
	Name        string         `json:"name"`
	IsOptional  bool           `json:"is_optional"`
	SessionMode optionalString `json:"session_mode"`
}

func validSectionSessionMode(mode optionalString) bool {
	return mode.value == nil || *mode.value == "youLead" || *mode.value == "appLeads"
}

func (h *WorkoutHandler) CreateSection(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	workoutID := chi.URLParam(r, "id")
	var req sectionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Name) == "" {
		http.Error(w, "name is required", http.StatusBadRequest)
		return
	}
	if !validSectionSessionMode(req.SessionMode) {
		http.Error(w, "session_mode must be youLead, appLeads or null", http.StatusBadRequest)
		return
	}
	section, err := h.store.CreateSectionWithOptional(r.Context(), workoutID, userID, req.Name, req.IsOptional, req.SessionMode.value)
	if errors.Is(err, db.ErrSectionNameTaken) {
		http.Error(w, "A section with that name already exists.", http.StatusConflict)
		return
	}
	if writeStaleVersion(w, err) {
		return
	}
	if err != nil {
		writeStoreError(w, r, err, "WorkoutHandler.CreateSection", "not found", workoutID)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(section)
}

func (h *WorkoutHandler) UpdateSection(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	workoutID := chi.URLParam(r, "id")
	sectionID := chi.URLParam(r, "sectionId")
	var req sectionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Name) == "" {
		http.Error(w, "name is required", http.StatusBadRequest)
		return
	}
	if !validSectionSessionMode(req.SessionMode) {
		http.Error(w, "session_mode must be youLead, appLeads or null", http.StatusBadRequest)
		return
	}
	section, err := h.store.UpdateSectionWithOptional(r.Context(), sectionID, workoutID, userID, req.Name, req.IsOptional, req.SessionMode.value, req.SessionMode.set)
	if errors.Is(err, db.ErrSectionNameTaken) {
		http.Error(w, "A section with that name already exists.", http.StatusConflict)
		return
	}
	if writeStaleVersion(w, err) {
		return
	}
	if err != nil {
		writeStoreError(w, r, err, "WorkoutHandler.UpdateSection", "not found", workoutID, sectionID)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(section)
}

func (h *WorkoutHandler) DeleteSection(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	workoutID := chi.URLParam(r, "id")
	sectionID := chi.URLParam(r, "sectionId")
	// contents=delete removes the section's exercises and groups with it;
	// without it a section that still holds any is refused.
	contents := r.URL.Query().Get("contents")
	if contents != "" && contents != "delete" {
		http.Error(w, "contents must be delete", http.StatusBadRequest)
		return
	}
	err := h.store.DeleteSection(r.Context(), sectionID, workoutID, userID, contents == "delete")
	if errors.Is(err, db.ErrSectionNotEmpty) {
		http.Error(w, "section is not empty", http.StatusConflict)
		return
	}
	if writeStaleVersion(w, err) {
		return
	}
	if err != nil {
		writeStoreError(w, r, err, "WorkoutHandler.DeleteSection", "not found", workoutID, sectionID)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *WorkoutHandler) ReorderSections(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	workoutID := chi.URLParam(r, "id")
	var req struct {
		SectionIDs []string `json:"section_ids"`
	}
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil || req.SectionIDs == nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	sections, err := h.store.ReorderSections(r.Context(), workoutID, userID, req.SectionIDs)
	if errors.Is(err, db.ErrInvalidSectionOrder) {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if writeStaleVersion(w, err) {
		return
	}
	if err != nil {
		writeStoreError(w, r, err, "WorkoutHandler.ReorderSections", "not found", workoutID)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(sections)
}

// SetExerciseAlternatives atomically replaces alternative movements for an exercise.
// PUT /my-workouts/{id}/exercises/{exerciseId}/alternatives
func (h *WorkoutHandler) SetExerciseAlternatives(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	workoutID := chi.URLParam(r, "id")
	exerciseID := chi.URLParam(r, "exerciseId")

	var req struct {
		Alternatives []workoutExerciseAlternativeRequest `json:"alternatives"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	alts := convertAlternativeRequests(req.Alternatives)
	result, err := h.store.SetExerciseAlternatives(r.Context(), exerciseID, workoutID, userID, alts)
	if writeStaleVersion(w, err) || writeSlotRuleError(w, err) {
		return
	}
	if err != nil {
		writeStoreError(w, r, err, "WorkoutHandler.SetExerciseAlternatives", "not found", workoutID, exerciseID)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}

// convertAlternativeRequests maps handler request DTOs to store input types.
func convertAlternativeRequests(reqs []workoutExerciseAlternativeRequest) []db.WorkoutExerciseAlternativeInput {
	out := make([]db.WorkoutExerciseAlternativeInput, len(reqs))
	for i, r := range reqs {
		out[i] = db.WorkoutExerciseAlternativeInput{
			MovementID:   r.MovementID,
			MovementName: r.MovementName,
			SortOrder:    r.SortOrder,
			Notes:        r.Notes,
			ExerciseID:   r.ExerciseID,
		}
	}
	return out
}

// convertSetRequests maps handler request DTOs to store input types.
func convertSetRequests(reqs []workoutExerciseSetRequest) []db.WorkoutExerciseSetInput {
	out := make([]db.WorkoutExerciseSetInput, len(reqs))
	for i, r := range reqs {
		out[i] = db.WorkoutExerciseSetInput{
			SetIndex:         r.SetIndex,
			SetType:          r.SetType,
			RepsLo:           r.RepsLo,
			RepsHi:           r.RepsHi,
			DurationSec:      r.DurationSec,
			Tempo:            r.Tempo,
			TargetRpeLo:      r.TargetRpeLo,
			TargetRpeHi:      r.TargetRpeHi,
			TargetRirLo:      r.TargetRirLo,
			TargetRirHi:      r.TargetRirHi,
			TargetWeight:     r.TargetWeight,
			TargetWeightUnit: r.TargetWeightUnit,
			WeightHint:       r.WeightHint,
			RestAfterSec:     r.RestAfterSec,
			Notes:            r.Notes,
		}
		if r.Loads != nil {
			out[i].Loads = append([]db.WorkoutExerciseSetLoad{}, *r.Loads...)
		}
	}
	return out
}

// normalizeSetInputs fills both effort vocabularies and the target-load unit on
// every prescription row, rejecting the whole request if any row is invalid.
func normalizeSetInputs(sets []db.WorkoutExerciseSetInput) error {
	for i := range sets {
		if err := sets[i].NormalizeEffort(); err != nil {
			return err
		}
		if err := sets[i].NormalizeTargetWeight(); err != nil {
			return err
		}
		if err := sets[i].NormalizeLoads(); err != nil {
			return err
		}
	}
	return nil
}

// SetExerciseSets atomically replaces per-set prescription rows for an exercise.
// PUT /my-workouts/{id}/exercises/{exerciseId}/sets
func (h *WorkoutHandler) SetExerciseSets(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	workoutID := chi.URLParam(r, "id")
	exerciseID := chi.URLParam(r, "exerciseId")

	var req struct {
		Sets []workoutExerciseSetRequest `json:"sets"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	sets := convertSetRequests(req.Sets)
	if err := normalizeSetInputs(sets); err != nil {
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}
	result, err := h.store.SetExerciseSets(r.Context(), exerciseID, workoutID, userID, sets)
	if writeStaleVersion(w, err) || writeSlotRuleError(w, err) {
		return
	}
	if err != nil {
		writeStoreError(w, r, err, "WorkoutHandler.SetExerciseSets", "not found", workoutID, exerciseID)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}

// SetExerciseInterval upserts the interval prescription for an exercise.
// PUT /my-workouts/{id}/exercises/{exerciseId}/interval
func (h *WorkoutHandler) SetExerciseInterval(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	workoutID := chi.URLParam(r, "id")
	exerciseID := chi.URLParam(r, "exerciseId")

	var req workoutExerciseIntervalRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.WorkDurationSec <= 0 || req.RestDurationSec <= 0 {
		http.Error(w, "work_duration_sec and rest_duration_sec must be positive", http.StatusBadRequest)
		return
	}

	input := db.WorkoutExerciseIntervalInput{
		WorkDurationSec: req.WorkDurationSec,
		RestDurationSec: req.RestDurationSec,
		Rounds:          req.Rounds,
		Notes:           req.Notes,
	}
	iv, err := h.store.SetExerciseInterval(r.Context(), exerciseID, workoutID, userID, input)
	if writeStaleVersion(w, err) {
		return
	}
	if err != nil {
		writeStoreError(w, r, err, "WorkoutHandler.SetExerciseInterval", "not found", workoutID, exerciseID)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(iv)
}

// SetExerciseCardio upserts the cardio-of-choice prescription for an exercise.
// PUT /my-workouts/{id}/exercises/{exerciseId}/cardio
func (h *WorkoutHandler) SetExerciseCardio(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	workoutID := chi.URLParam(r, "id")
	exerciseID := chi.URLParam(r, "exerciseId")

	var req workoutExerciseCardioRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	input := db.WorkoutExerciseCardioInput{
		Modality: req.Modality,
		Notes:    req.Notes,
	}
	c, err := h.store.SetExerciseCardio(r.Context(), exerciseID, workoutID, userID, input)
	if writeStaleVersion(w, err) {
		return
	}
	if err != nil {
		writeStoreError(w, r, err, "WorkoutHandler.SetExerciseCardio", "not found", workoutID, exerciseID)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(c)
}

// PrependRotatorCuffWarmup inserts the built-in Rotator Cuff Warm-Up template
// at the start of the workout's warmup section. Returns the full WorkoutDetail.
func (h *WorkoutHandler) PrependRotatorCuffWarmup(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	workoutID := chi.URLParam(r, "id")

	detail, err := h.store.PrependRotatorCuffWarmup(r.Context(), workoutID, userID)
	if writeStaleVersion(w, err) {
		return
	}
	if err != nil {
		writeStoreError(w, r, err, "WorkoutHandler.PrependRotatorCuffWarmup", "not found", workoutID)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(detail)
}

// ── Professional workout library ─────────────────────────────────────────────

// LibraryList returns all professional workouts in the authenticated user's library.
func (h *WorkoutHandler) LibraryList(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	workouts, err := h.store.ListLibrary(r.Context(), userID)
	if err != nil {
		telemetry.Logf(r.Context(), "WorkoutHandler.LibraryList: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	if workouts == nil {
		workouts = []db.Workout{}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(workouts)
}

// LibraryAdd adds a professional workout to the authenticated user's library.
// Body: {"workout_id": "<uuid>"}
func (h *WorkoutHandler) LibraryAdd(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)

	var req struct {
		WorkoutID string `json:"workout_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.WorkoutID == "" {
		http.Error(w, "workout_id is required", http.StatusBadRequest)
		return
	}

	workout, err := h.store.AddToLibrary(r.Context(), userID, req.WorkoutID)
	if errors.Is(err, db.ErrAlreadyInLibrary) {
		http.Error(w, "Workout is already in your library.", http.StatusConflict)
		return
	}
	if err != nil {
		writeStoreError(w, r, err, "WorkoutHandler.LibraryAdd", "not found", req.WorkoutID)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(workout)
}

// LibraryRemove removes a workout from the authenticated user's library.
func (h *WorkoutHandler) LibraryRemove(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	workoutID := chi.URLParam(r, "workoutId")

	if err := h.store.RemoveFromLibrary(r.Context(), userID, workoutID); err != nil {
		writeStoreError(w, r, err, "WorkoutHandler.LibraryRemove", "not found", workoutID)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
