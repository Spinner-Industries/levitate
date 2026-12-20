package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"time"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/mountainproject"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type ActivityHandler struct {
	store *db.ActivityStore
}

func NewActivityHandler(store *db.ActivityStore) *ActivityHandler {
	return &ActivityHandler{store: store}
}

// activityCreateRequest has no source or external fields: a client only
// makes manual entries, and anything else it sends is ignored. ClientID, a
// UUID the client chose, makes a retried create return the row it made.
type activityCreateRequest struct {
	ClientID            *string   `json:"client_id"`
	Sport               string    `json:"sport"`
	Name                string    `json:"name"`
	StartedAt           time.Time `json:"started_at"`
	LocalDate           string    `json:"local_date"`
	DurationSeconds     *int      `json:"duration_seconds"`
	MovingSeconds       *int      `json:"moving_seconds"`
	DistanceMeters      *float64  `json:"distance_meters"`
	ElevationGainMeters *float64  `json:"elevation_gain_meters"`
	Notes               *string   `json:"notes"`
}

type activityPatchRequest struct {
	Name            *string `json:"name"`
	Notes           *string `json:"notes"`
	DurationSeconds *int    `json:"duration_seconds"`
	Sport           *string `json:"sport"`
}

func writeActivityError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, db.ErrActivityNameRequired), errors.Is(err, db.ErrActivityStartRequired),
		errors.Is(err, db.ErrInvalidActivitySport), errors.Is(err, db.ErrInvalidActivityDate),
		errors.Is(err, db.ErrInvalidActivityMetric), errors.Is(err, db.ErrAppleHealthBatchTooLarge),
		errors.Is(err, db.ErrActivityExternalIDRequired), errors.Is(err, db.ErrActivityEndsBeforeStart):
		http.Error(w, err.Error(), http.StatusBadRequest)
	case errors.Is(err, pgx.ErrNoRows):
		http.Error(w, "not found", http.StatusNotFound)
	default:
		telemetry.Logf(r.Context(), "writeActivityError: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
	}
}

// activityID is the URL's id; one that is not a UUID is a 404.
func activityID(w http.ResponseWriter, r *http.Request) (string, bool) {
	id := chi.URLParam(r, "id")
	if _, err := uuid.Parse(id); err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return "", false
	}
	return id, true
}

func parseActivityDate(w http.ResponseWriter, r *http.Request, param string) (*time.Time, bool) {
	raw := r.URL.Query().Get(param)
	if raw == "" {
		return nil, true
	}
	t, err := time.Parse(time.DateOnly, raw)
	if err != nil {
		http.Error(w, param+" must be YYYY-MM-DD", http.StatusBadRequest)
		return nil, false
	}
	return &t, true
}

func (h *ActivityHandler) List(w http.ResponseWriter, r *http.Request) {
	from, ok := parseActivityDate(w, r, "from")
	if !ok {
		return
	}
	to, ok := parseActivityDate(w, r, "to")
	if !ok {
		return
	}
	if from != nil && to != nil && to.Before(*from) {
		http.Error(w, "to must not be before from", http.StatusBadRequest)
		return
	}
	limit, offset, ok := messagePagination(w, r)
	if !ok {
		return
	}
	activities, err := h.store.List(r.Context(), authmiddleware.GetUserID(r), db.ActivityFilter{
		From: from, To: to, Sport: r.URL.Query().Get("sport"), Limit: limit, Offset: offset,
	})
	if err != nil {
		writeActivityError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(activities)
}

func (h *ActivityHandler) Get(w http.ResponseWriter, r *http.Request) {
	id, ok := activityID(w, r)
	if !ok {
		return
	}
	a, err := h.store.Get(r.Context(), id, authmiddleware.GetUserID(r))
	if err != nil {
		writeActivityError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(a)
}

func (h *ActivityHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req activityCreateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.ClientID != nil {
		if _, err := uuid.Parse(*req.ClientID); err != nil {
			http.Error(w, "client_id must be a UUID", http.StatusBadRequest)
			return
		}
	}
	a, err := h.store.Create(r.Context(), authmiddleware.GetUserID(r), db.ActivityInput{
		Sport: req.Sport, Name: req.Name, StartedAt: req.StartedAt, LocalDate: req.LocalDate,
		DurationSeconds: req.DurationSeconds, MovingSeconds: req.MovingSeconds,
		DistanceMeters: req.DistanceMeters, ElevationGainMeters: req.ElevationGainMeters, Notes: req.Notes,
		ClientID: req.ClientID,
	})
	if err != nil {
		writeActivityError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(a)
}

func (h *ActivityHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, ok := activityID(w, r)
	if !ok {
		return
	}
	var req activityPatchRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	a, err := h.store.Update(r.Context(), id, authmiddleware.GetUserID(r), db.ActivityPatch{
		Name: req.Name, Notes: req.Notes, DurationSeconds: req.DurationSeconds, Sport: req.Sport,
	})
	if err != nil {
		writeActivityError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(a)
}

func (h *ActivityHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, ok := activityID(w, r)
	if !ok {
		return
	}
	if err := h.store.Delete(r.Context(), id, authmiddleware.GetUserID(r)); err != nil {
		writeActivityError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// MountainProjectImportMaxFile caps a Mountain Project tick export; the
// route's body limit allows it plus the multipart form around it.
const MountainProjectImportMaxFile = 2 << 20

const mountainProjectImportMaxBody = MountainProjectImportMaxFile + 64<<10

// ImportMountainProject imports a Mountain Project tick export, sent as the
// multipart form file "file": one climbing activity per day and top-level
// area, its ticks as climbs. A re-import adds only the days and climbs it has
// not seen. dry_run=true reports what it would import and writes nothing.
func (h *ActivityHandler) ImportMountainProject(w http.ResponseWriter, r *http.Request) {
	dryRun := false
	if raw := r.URL.Query().Get("dry_run"); raw != "" {
		v, err := strconv.ParseBool(raw)
		if err != nil {
			http.Error(w, "dry_run must be true or false", http.StatusBadRequest)
			return
		}
		dryRun = v
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			http.Error(w, "the tick export must be at most 2 MB", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "send the Mountain Project tick export (a CSV file) as the multipart form field \"file\"", http.StatusBadRequest)
		return
	}
	defer file.Close()
	if header.Size > MountainProjectImportMaxFile {
		http.Error(w, "the tick export must be at most 2 MB", http.StatusRequestEntityTooLarge)
		return
	}
	export, err := mountainproject.Parse(file)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	result, err := h.store.Import(r.Context(), authmiddleware.GetUserID(r), mountainproject.Source, export.Days, dryRun)
	if err != nil {
		writeActivityError(w, r, err)
		return
	}
	if export.From != "" {
		result.From, result.To = &export.From, &export.To
	}
	result.Skipped = append(export.Skipped, result.Skipped...)
	slices.SortStableFunc(result.Skipped, func(a, b db.ImportSkip) int { return a.Row - b.Row })
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}

// ImportAppleHealth applies a batch of Apple Health workouts the app read:
// at most 200 workouts to upsert and 200 ids Health deleted. A workout a
// direct source (Strava) already has, or one the user deleted here, is
// skipped. The first batch marks Apple Health connected.
func (h *ActivityHandler) ImportAppleHealth(w http.ResponseWriter, r *http.Request) {
	var batch db.AppleHealthBatch
	if err := json.NewDecoder(r.Body).Decode(&batch); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	result, err := h.store.ImportAppleHealth(r.Context(), authmiddleware.GetUserID(r), batch)
	if err != nil {
		writeActivityError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}
