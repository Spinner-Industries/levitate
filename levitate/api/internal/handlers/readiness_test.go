package handlers_test

import (
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// ADR 031 Task 9: an optional pre-session readiness check-in stored on the
// workout log. Every field is nullable; skipping it changes nothing else.

var readinessKeys = []string{"readiness_sleep", "readiness_soreness", "readiness_energy"}

func TestReadiness_RoundTripsOnCreateAndDetail(t *testing.T) {
	srvURL, token, _ := setupRIRLogs(t)

	status, created := postSessionLog(t, srvURL, token,
		`,"readiness_sleep":4,"readiness_soreness":2,"readiness_energy":5`)
	if status != http.StatusCreated {
		t.Fatalf("POST: got %d, want 201", status)
	}
	want := map[string]float64{"readiness_sleep": 4, "readiness_soreness": 2, "readiness_energy": 5}
	var detail map[string]any
	getJSON(t, srvURL+"/levitate/v1/workout-logs/"+created["id"].(string), token, &detail)
	for key, v := range want {
		if created[key] != v {
			t.Errorf("create: %s = %v, want %v", key, created[key], v)
		}
		if detail[key] != v {
			t.Errorf("detail: %s = %v, want %v", key, detail[key], v)
		}
	}
}

func TestReadiness_PartialAnswersKeepOthersNull(t *testing.T) {
	srvURL, token, _ := setupRIRLogs(t)

	status, created := postSessionLog(t, srvURL, token, `,"readiness_energy":3`)
	if status != http.StatusCreated {
		t.Fatalf("POST: got %d, want 201", status)
	}
	if created["readiness_energy"] != float64(3) {
		t.Errorf("readiness_energy = %v, want 3", created["readiness_energy"])
	}
	for _, key := range []string{"readiness_sleep", "readiness_soreness"} {
		if v, ok := created[key]; !ok || v != nil {
			t.Errorf("%s = %v (present %v), want null", key, v, ok)
		}
	}
}

func TestReadiness_SkippedIsNullAndChangesNothingElse(t *testing.T) {
	srvURL, token, _ := setupRIRLogs(t)

	status, skipped := postSessionLog(t, srvURL, token, `,"session_rpe":7`)
	if status != http.StatusCreated {
		t.Fatalf("POST: got %d, want 201", status)
	}
	var detail map[string]any
	getJSON(t, srvURL+"/levitate/v1/workout-logs/"+skipped["id"].(string), token, &detail)
	for _, key := range readinessKeys {
		if v, ok := detail[key]; !ok || v != nil {
			t.Errorf("detail: %s = %v (present %v), want null", key, v, ok)
		}
	}
	// No penalty: the derived session load is the same as with a check-in.
	_, answered := postSessionLog(t, srvURL, token,
		`,"session_rpe":7,"readiness_sleep":1,"readiness_soreness":5,"readiness_energy":1`)
	if skipped["session_load"] != answered["session_load"] {
		t.Errorf("session_load skipped = %v, answered = %v, want equal", skipped["session_load"], answered["session_load"])
	}
}

func TestReadiness_OutOfRangeReturns422(t *testing.T) {
	srvURL, token, _ := setupRIRLogs(t)

	for _, extra := range []string{`,"readiness_sleep":0`, `,"readiness_soreness":6`, `,"readiness_energy":-1`} {
		if status, _ := postSessionLog(t, srvURL, token, extra); status != http.StatusUnprocessableEntity {
			t.Errorf("POST %s: got %d, want 422", extra, status)
		}
	}
}

func TestReadiness_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/workout-logs", "",
		`{"session_mode":"youLead","duration_seconds":600,"readiness_energy":3,"sets":[]}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("POST (no token): got %d, want 401", resp.StatusCode)
	}
}
