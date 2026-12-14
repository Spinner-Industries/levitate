package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// AdminList returns the latest version of every progression, all owners.
// ?marketplace=true|false narrows to published or unpublished ones.
func (h *ProgressionHandler) AdminList(w http.ResponseWriter, r *http.Request) {
	var marketplace *bool
	if v := r.URL.Query().Get("marketplace"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			http.Error(w, "marketplace must be true or false", http.StatusBadRequest)
			return
		}
		marketplace = &b
	}
	rows, err := h.store.ListAdmin(r.Context(), marketplace)
	if err != nil {
		telemetry.Logf(r.Context(), "ProgressionHandler.AdminList: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	if rows == nil {
		rows = []db.AdminProgression{}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(rows)
}

type adminProgressionWorkout struct {
	db.ProgressionWorkoutStatus
	// StructureName is the name saved in the progression, which the app shows
	// even when the workout itself is gone.
	StructureName string `json:"structure_name"`
}

type adminProgressionWeek struct {
	Week     int                       `json:"week"`
	Workouts []adminProgressionWorkout `json:"workouts"`
}

type adminProgressionDetail struct {
	db.AdminProgression
	Weeks          []adminProgressionWeek `json:"weeks"`
	StructureError *string                `json:"structure_error"`
}

type structureRef struct {
	WorkoutRootID string `json:"workoutRootId"`
	Name          string `json:"name"`
}

// parseStructureWeeks reads {"week1": [{workoutRootId, name}, …], …} into
// weeks ordered by number. Keys that aren't "weekN" are ignored.
func parseStructureWeeks(structure string) ([]int, map[int][]structureRef, error) {
	var raw map[string][]structureRef
	if err := json.Unmarshal([]byte(structure), &raw); err != nil {
		return nil, nil, err
	}
	byWeek := map[int][]structureRef{}
	var weeks []int
	for key, refs := range raw {
		n, err := strconv.Atoi(strings.TrimPrefix(key, "week"))
		if err != nil || !strings.HasPrefix(key, "week") {
			continue
		}
		byWeek[n] = refs
		weeks = append(weeks, n)
	}
	sort.Ints(weeks)
	return weeks, byWeek, nil
}

// AdminGet returns one progression with each week's workouts resolved to
// their live state, so broken references are visible before publishing.
func (h *ProgressionHandler) AdminGet(w http.ResponseWriter, r *http.Request) {
	p, err := h.store.GetAdmin(r.Context(), chi.URLParam(r, "id"))
	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if err != nil {
		telemetry.Logf(r.Context(), "ProgressionHandler.AdminGet: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	detail := adminProgressionDetail{AdminProgression: p, Weeks: []adminProgressionWeek{}}
	weeks, byWeek, perr := parseStructureWeeks(p.Structure)
	if perr != nil {
		msg := "structure is not valid JSON: " + perr.Error()
		detail.StructureError = &msg
	} else {
		var rootIDs []string
		for _, n := range weeks {
			for _, ref := range byWeek[n] {
				rootIDs = append(rootIDs, ref.WorkoutRootID)
			}
		}
		statuses, err := h.store.WorkoutStatuses(r.Context(), rootIDs)
		if err != nil {
			telemetry.Logf(r.Context(), "ProgressionHandler.AdminGet: %v", err)
			http.Error(w, "database error", http.StatusInternalServerError)
			return
		}
		for _, n := range weeks {
			week := adminProgressionWeek{Week: n, Workouts: []adminProgressionWorkout{}}
			for _, ref := range byWeek[n] {
				st, ok := statuses[ref.WorkoutRootID]
				if !ok {
					st = db.ProgressionWorkoutStatus{RootID: ref.WorkoutRootID, State: "missing"}
				}
				week.Workouts = append(week.Workouts, adminProgressionWorkout{ProgressionWorkoutStatus: st, StructureName: ref.Name})
			}
			detail.Weeks = append(detail.Weeks, week)
		}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(detail)
}

// AdminPatch publishes or unpublishes a progression in the Marketplace.
func (h *ProgressionHandler) AdminPatch(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req struct {
		IsMarketplace *bool `json:"is_marketplace"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.IsMarketplace == nil {
		http.Error(w, "is_marketplace is required", http.StatusBadRequest)
		return
	}
	if err := h.store.SetMarketplace(r.Context(), id, *req.IsMarketplace); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "ProgressionHandler.AdminPatch: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	p, err := h.store.GetAdmin(r.Context(), id)
	if err != nil {
		telemetry.Logf(r.Context(), "ProgressionHandler.AdminPatch: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(p)
}

// AdminDelete removes every version of a progression. Enrollments and their
// scheduled days cascade; a logged workout pointing at one of those days
// blocks the delete rather than losing history.
func (h *ProgressionHandler) AdminDelete(w http.ResponseWriter, r *http.Request) {
	err := h.store.DeleteAdmin(r.Context(), chi.URLParam(r, "id"))
	var pgErr *pgconn.PgError
	switch {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, pgx.ErrNoRows):
		http.Error(w, "not found", http.StatusNotFound)
	case errors.As(err, &pgErr) && pgErr.Code == "23503":
		http.Error(w, "a logged workout references this progression's schedule; unpublish it instead", http.StatusConflict)
	default:
		telemetry.Logf(r.Context(), "ProgressionHandler.AdminDelete: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
	}
}
