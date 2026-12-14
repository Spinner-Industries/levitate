package handlers

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func writeDeleteReadError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	telemetry.Logf(r.Context(), "writeDeleteReadError: %v", err)
	http.Error(w, "database error", http.StatusInternalServerError)
}

func writeDeleteExecutionError(w http.ResponseWriter, r *http.Request, err error) {
	var stale *db.StaleDeletePreviewError
	if errors.As(err, &stale) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"error":   "stale_delete_preview",
			"preview": stale.Preview,
		})
		return
	}
	var invalidResolution *db.InvalidMovementResolutionError
	if errors.As(err, &invalidResolution) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"error":  "invalid_movement_resolution",
			"reason": invalidResolution.Reason,
		})
		return
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23503" {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"error":   "foreign_key_conflict",
			"blocker": pgErr.ConstraintName,
		})
		return
	}
	writeDeleteReadError(w, r, err)
}
