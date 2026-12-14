package handlers_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// ADR 031 Task 6: each logged set may record why it ended.

func TestTermination_EveryReasonRoundTrips(t *testing.T) {
	srvURL, token, _ := setupRIRLogs(t)

	sets := ""
	for i, reason := range db.TerminationReasons {
		if i > 0 {
			sets += ","
		}
		sets += fmt.Sprintf(`{"movement_name":"Squat","set_number":%d,"reps":5,"termination_reason":%q}`, i+1, reason)
	}
	status, got := postLogSets(t, srvURL, token, "["+sets+"]")
	if status != http.StatusCreated {
		t.Fatalf("POST: got %d, want 201", status)
	}
	for i, reason := range db.TerminationReasons {
		if got[i]["termination_reason"] != reason {
			t.Errorf("set %d: termination_reason = %v, want %s", i+1, got[i]["termination_reason"], reason)
		}
	}
}

func TestTermination_OmittedReasonIsNull(t *testing.T) {
	srvURL, token, _ := setupRIRLogs(t)

	status, got := postLogSets(t, srvURL, token, `[{"movement_name":"Squat","set_number":1,"reps":5}]`)
	if status != http.StatusCreated {
		t.Fatalf("POST: got %d, want 201", status)
	}
	if got[0]["termination_reason"] != nil {
		t.Errorf("termination_reason = %v, want null", got[0]["termination_reason"])
	}
}

func TestTermination_UnknownReasonReturns422AndPersistsNothing(t *testing.T) {
	srvURL, token, pool := setupRIRLogs(t)

	status, _ := postLogSets(t, srvURL, token, `[
		{"movement_name":"Squat","set_number":1,"reps":5,"termination_reason":"hit_target"},
		{"movement_name":"Squat","set_number":2,"reps":3,"termination_reason":"tired"}
	]`)
	if status != http.StatusUnprocessableEntity {
		t.Fatalf("POST: got %d, want 422", status)
	}
	var n int
	if err := pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM set_logs`).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	if n != 0 {
		t.Errorf("set_logs rows after 422: %d", n)
	}
}

func TestTermination_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/workout-logs", "",
		`{"session_mode":"youLead","sets":[{"movement_name":"Squat","set_number":1,"termination_reason":"pain"}]}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("POST (no token): got %d, want 401", resp.StatusCode)
	}
}
