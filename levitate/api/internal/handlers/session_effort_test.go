package handlers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// ADR 031 Task 7: one whole-session effort rating, and a session load the API
// derives from it (session_rpe × duration_seconds / 60), never stores.

// postSessionLog creates a free-form 45:30 log with the given extra top-level
// JSON fields and returns the status and decoded create response.
func postSessionLog(t *testing.T, srvURL, token, extra string) (int, map[string]any) {
	t.Helper()
	resp := doRequest(t, "POST", srvURL+"/levitate/v1/workout-logs", token,
		`{"session_mode":"youLead","duration_seconds":2730`+extra+`,"sets":[{"movement_name":"Squat","set_number":1,"reps":5}]}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		return resp.StatusCode, nil
	}
	var created map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&created); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return resp.StatusCode, created
}

func getJSON(t *testing.T, url, token string, into any) {
	t.Helper()
	resp := doRequest(t, "GET", url, token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET %s: got %d, want 200", url, resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(into); err != nil {
		t.Fatalf("decode %s: %v", url, err)
	}
}

func TestSessionEffort_LoadIsDerivedOnEveryRead(t *testing.T) {
	srvURL, token, _ := setupRIRLogs(t)

	status, created := postSessionLog(t, srvURL, token, `,"session_rpe":7`)
	if status != http.StatusCreated {
		t.Fatalf("POST: got %d, want 201", status)
	}
	// 7 × 2730 s / 60 = 318.5
	if created["session_rpe"] != float64(7) || created["session_load"] != 318.5 {
		t.Errorf("create: session_rpe = %v, session_load = %v, want 7, 318.5", created["session_rpe"], created["session_load"])
	}

	var detail map[string]any
	getJSON(t, srvURL+"/levitate/v1/workout-logs/"+created["id"].(string), token, &detail)
	if detail["session_rpe"] != float64(7) || detail["session_load"] != 318.5 {
		t.Errorf("detail: session_rpe = %v, session_load = %v, want 7, 318.5", detail["session_rpe"], detail["session_load"])
	}

	var list []map[string]any
	getJSON(t, srvURL+"/levitate/v1/workout-logs", token, &list)
	if len(list) != 1 || list[0]["session_rpe"] != float64(7) || list[0]["session_load"] != 318.5 {
		t.Errorf("list: %v, want one log with session_rpe 7, session_load 318.5", list)
	}
}

func TestSessionEffort_ZeroIsARatingNotAbsence(t *testing.T) {
	srvURL, token, _ := setupRIRLogs(t)

	status, created := postSessionLog(t, srvURL, token, `,"session_rpe":0`)
	if status != http.StatusCreated {
		t.Fatalf("POST: got %d, want 201", status)
	}
	if created["session_rpe"] != float64(0) || created["session_load"] != float64(0) {
		t.Errorf("session_rpe = %v, session_load = %v, want 0, 0", created["session_rpe"], created["session_load"])
	}
}

func TestSessionEffort_SkippedEffortHasNullLoad(t *testing.T) {
	srvURL, token, _ := setupRIRLogs(t)

	status, created := postSessionLog(t, srvURL, token, "")
	if status != http.StatusCreated {
		t.Fatalf("POST: got %d, want 201", status)
	}
	for _, key := range []string{"session_rpe", "session_load"} {
		if v, ok := created[key]; !ok || v != nil {
			t.Errorf("create: %s = %v (present %v), want null", key, v, ok)
		}
	}

	var detail map[string]any
	getJSON(t, srvURL+"/levitate/v1/workout-logs/"+created["id"].(string), token, &detail)
	if v, ok := detail["session_load"]; !ok || v != nil {
		t.Errorf("detail: session_load = %v (present %v), want null", v, ok)
	}
}

func TestSessionEffort_OutOfRangeReturns422AndPersistsNothing(t *testing.T) {
	srvURL, token, pool := setupRIRLogs(t)

	for _, extra := range []string{`,"session_rpe":11`, `,"session_rpe":-1`} {
		if status, _ := postSessionLog(t, srvURL, token, extra); status != http.StatusUnprocessableEntity {
			t.Errorf("POST %s: got %d, want 422", extra, status)
		}
	}
	var n int
	if err := pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM workout_logs`).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	if n != 0 {
		t.Errorf("workout_logs rows after 422: %d", n)
	}
}

func TestSessionEffort_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/workout-logs", "",
		`{"session_mode":"youLead","duration_seconds":600,"session_rpe":5,"sets":[]}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("POST (no token): got %d, want 401", resp.StatusCode)
	}
}
