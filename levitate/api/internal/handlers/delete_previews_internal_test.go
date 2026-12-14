package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestWriteDeleteExecutionError_ForeignKeyConflict(t *testing.T) {
	w := httptest.NewRecorder()
	writeDeleteExecutionError(w, httptest.NewRequest(http.MethodDelete, "/", nil), &pgconn.PgError{
		Code:           "23503",
		ConstraintName: "workout_logs_workout_id_fkey",
	})

	if w.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409", w.Code)
	}
	var body map[string]string
	if err := json.NewDecoder(w.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body["error"] != "foreign_key_conflict" || body["blocker"] != "workout_logs_workout_id_fkey" {
		t.Errorf("body = %#v", body)
	}
}
