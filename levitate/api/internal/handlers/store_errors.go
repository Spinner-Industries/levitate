package handlers

import (
	"errors"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
)

// writeStoreError answers a failed store call: 404 with notFound when the row
// is missing, otherwise the cause is logged under op and the answer is a 500.
// ids are the row ids the request named; one that is not a UUID names no row,
// so it is a 404 too rather than the database's complaint about its syntax.
func writeStoreError(w http.ResponseWriter, r *http.Request, err error, op, notFound string, ids ...string) {
	missing := errors.Is(err, pgx.ErrNoRows)
	for _, id := range ids {
		missing = missing || uuid.Validate(id) != nil
	}
	if missing {
		http.Error(w, notFound, http.StatusNotFound)
		return
	}
	telemetry.Logf(r.Context(), "%s: %v", op, err)
	http.Error(w, "database error", http.StatusInternalServerError)
}
