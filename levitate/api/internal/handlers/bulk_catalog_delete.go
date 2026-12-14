package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type BulkCatalogDeleteHandler struct {
	exercises *db.ExerciseStore
	movements *db.MovementStore
	workouts  *db.WorkoutStore
}

func NewBulkCatalogDeleteHandler(exercises *db.ExerciseStore, movements *db.MovementStore, workouts *db.WorkoutStore) *BulkCatalogDeleteHandler {
	return &BulkCatalogDeleteHandler{exercises: exercises, movements: movements, workouts: workouts}
}

func (h *BulkCatalogDeleteHandler) Preview(w http.ResponseWriter, r *http.Request) {
	h.preview(w, r, chi.URLParam(r, "entity"))
}

func (h *BulkCatalogDeleteHandler) PreviewEntity(entity string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { h.preview(w, r, entity) }
}

func (h *BulkCatalogDeleteHandler) preview(w http.ResponseWriter, r *http.Request, entity string) {
	var request struct {
		IDs []string `json:"ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil || request.IDs == nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if entity != "exercises" && entity != "movements" && entity != "workouts" {
		http.Error(w, "invalid catalog entity", http.StatusBadRequest)
		return
	}
	result := map[string]any{}
	for _, id := range request.IDs {
		var preview any
		var err error
		switch entity {
		case "exercises":
			preview, err = h.exercises.DeletePreview(r.Context(), id)
		case "movements":
			preview, err = h.movements.DeletePreview(r.Context(), id)
		case "workouts":
			preview, err = h.workouts.DeletePreview(r.Context(), id)
		default:
			http.Error(w, "invalid catalog entity", http.StatusBadRequest)
			return
		}
		if err != nil {
			result[id] = bulkDeleteFailure(err)
		} else {
			result[id] = preview
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(result)
}

func (h *BulkCatalogDeleteHandler) Execute(w http.ResponseWriter, r *http.Request) {
	h.execute(w, r, chi.URLParam(r, "entity"))
}

func (h *BulkCatalogDeleteHandler) ExecuteEntity(entity string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { h.execute(w, r, entity) }
}

func (h *BulkCatalogDeleteHandler) execute(w http.ResponseWriter, r *http.Request, entity string) {
	deleted := []string{}
	failures := map[string]any{}
	actorID := authmiddleware.GetUserID(r)
	switch entity {
	case "exercises":
		var items []struct {
			ID             string                    `json:"id"`
			ExpectedCounts *db.ExerciseDeletePreview `json:"expected_counts"`
		}
		if err := json.NewDecoder(r.Body).Decode(&items); err != nil {
			http.Error(w, "invalid request body", http.StatusBadRequest)
			return
		}
		for _, item := range items {
			if item.ID == "" || item.ExpectedCounts == nil {
				failures[item.ID] = map[string]any{"error": "invalid_request"}
				continue
			}
			if err := h.exercises.AdminDelete(r.Context(), item.ID, actorID, *item.ExpectedCounts); err != nil {
				failures[item.ID] = bulkDeleteFailure(err)
			} else {
				deleted = append(deleted, item.ID)
			}
		}
	case "movements":
		var items []struct {
			ID             string                       `json:"id"`
			ExpectedCounts *db.MovementDeletePreview    `json:"expected_counts"`
			Resolution     *db.MovementDeleteResolution `json:"resolution"`
		}
		if err := json.NewDecoder(r.Body).Decode(&items); err != nil {
			http.Error(w, "invalid request body", http.StatusBadRequest)
			return
		}
		for _, item := range items {
			if item.ID == "" || item.ExpectedCounts == nil {
				failures[item.ID] = map[string]any{"error": "invalid_request"}
				continue
			}
			references := item.ExpectedCounts.Exercises.Total + item.ExpectedCounts.WorkoutExercises.Total + item.ExpectedCounts.WorkoutExerciseAlternatives.Total
			if references == 0 && item.Resolution != nil {
				failures[item.ID] = map[string]any{"error": "invalid_movement_resolution", "reason": "resolution_not_required"}
				continue
			}
			if references > 0 && (item.Resolution == nil || (item.Resolution.ReassignTo == nil && !item.Resolution.Cascade)) {
				failures[item.ID] = map[string]any{"error": "invalid_movement_resolution", "reason": "resolution_required"}
				continue
			}
			if item.Resolution != nil && item.Resolution.ReassignTo != nil && (item.Resolution.Cascade || *item.Resolution.ReassignTo == "" || *item.Resolution.ReassignTo == item.ID) {
				failures[item.ID] = map[string]any{"error": "invalid_movement_resolution", "reason": "invalid_resolution"}
				continue
			}
			if err := h.movements.Delete(r.Context(), item.ID, actorID, *item.ExpectedCounts, item.Resolution); err != nil {
				failures[item.ID] = bulkDeleteFailure(err)
			} else {
				deleted = append(deleted, item.ID)
			}
		}
	case "workouts":
		var items []struct {
			ID             string                   `json:"id"`
			ExpectedCounts *db.WorkoutDeletePreview `json:"expected_counts"`
			Confirmation   *string                  `json:"confirmation"`
		}
		if err := json.NewDecoder(r.Body).Decode(&items); err != nil {
			http.Error(w, "invalid request body", http.StatusBadRequest)
			return
		}
		for _, item := range items {
			if item.ID == "" || item.ExpectedCounts == nil {
				failures[item.ID] = map[string]any{"error": "invalid_request"}
				continue
			}
			if item.ExpectedCounts.WorkoutLogs > 0 && (item.Confirmation == nil || *item.Confirmation != strconv.Itoa(item.ExpectedCounts.WorkoutLogs)) {
				failures[item.ID] = map[string]any{"error": "invalid_confirmation"}
				continue
			}
			if err := h.workouts.AdminDelete(r.Context(), item.ID, actorID, *item.ExpectedCounts); err != nil {
				failures[item.ID] = bulkDeleteFailure(err)
			} else {
				deleted = append(deleted, item.ID)
			}
		}
	default:
		http.Error(w, "invalid catalog entity", http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"deleted": deleted, "failures": failures})
}

func bulkDeleteFailure(err error) map[string]any {
	var stale *db.StaleDeletePreviewError
	if errors.As(err, &stale) {
		return map[string]any{"error": "stale_delete_preview", "preview": stale.Preview}
	}
	var resolution *db.InvalidMovementResolutionError
	if errors.As(err, &resolution) {
		return map[string]any{"error": "invalid_movement_resolution", "reason": resolution.Reason}
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return map[string]any{"error": "not_found"}
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23503" {
		return map[string]any{"error": "foreign_key_conflict", "blocker": pgErr.ConstraintName}
	}
	return map[string]any{"error": "database_error"}
}
