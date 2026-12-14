package handlers_test

import (
	"math"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// ADR 031 Task 10: the server-side, RIR-corrected e1RM. Each estimate is the
// best qualifying set of one session, per side, with its qualifying set count.

func postE1RMLog(t *testing.T, srvURL, token, setsJSON string) {
	t.Helper()
	resp := doRequest(t, "POST", srvURL+"/levitate/v1/workout-logs", token,
		`{"session_mode":"youLead","duration_seconds":600,"sets":`+setsJSON+`}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /workout-logs: got %d, want 201", resp.StatusCode)
	}
}

func TestE1RM_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/e1rm", "", "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("GET /e1rm without token: got %d, want 401", resp.StatusCode)
	}
}

func TestE1RM_InvalidUnit(t *testing.T) {
	srvURL, token, _ := setupRIRLogs(t)

	resp := doRequest(t, "GET", srvURL+"/levitate/v1/e1rm?unit=stone", token, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("GET /e1rm?unit=stone: got %d, want 400", resp.StatusCode)
	}
}

func TestE1RM_EmptyHistoryIsEmptyArray(t *testing.T) {
	srvURL, token, _ := setupRIRLogs(t)

	var movements []map[string]any
	getJSON(t, srvURL+"/levitate/v1/e1rm", token, &movements)
	if movements == nil || len(movements) != 0 {
		t.Errorf("got %v, want []", movements)
	}
}

func TestE1RM_BestQualifyingSetPerSessionInRequestedUnit(t *testing.T) {
	srvURL, token, _ := setupRIRLogs(t)

	postE1RMLog(t, srvURL, token, `[
		{"movement_name":"Squat","set_number":1,"weight":100,"weight_unit":"kg","reps":5,"rir":2},
		{"movement_name":"Squat","set_number":2,"weight":242.5,"weight_unit":"lb","reps":3,"rir":1},
		{"movement_name":"Squat","set_number":3,"weight":140,"weight_unit":"kg","reps":2},
		{"movement_name":"Squat","set_number":4,"weight":150,"weight_unit":"kg","reps":5,"rir":0,"set_type":"warmup"},
		{"movement_name":"Curl","set_number":5,"weight":10,"weight_unit":"kg","reps":20,"rir":0}
	]`)

	var movements []map[string]any
	getJSON(t, srvURL+"/levitate/v1/e1rm?unit=kg", token, &movements)
	// Curl's only set is 20 effective reps: excluded, so the movement is absent.
	if len(movements) != 1 || movements[0]["movement_name"] != "Squat" || movements[0]["unit"] != "kg" {
		t.Fatalf("got %v, want only Squat in kg", movements)
	}
	sessions, _ := movements[0]["sessions"].([]any)
	if len(sessions) != 1 {
		t.Fatalf("sessions = %v, want one", sessions)
	}
	s := sessions[0].(map[string]any)
	// 242.5 lb = 109.996 kg; × (1 + 4/30) beats 100 × (1 + 7/30).
	want := 242.5 * 0.45359237 * (1 + 4.0/30)
	if math.Abs(s["e1rm"].(float64)-want) > 1e-6 || s["qualifying_sets"] != float64(2) || s["side"] != "both" {
		t.Errorf("session = %v, want e1rm %.3f from 2 qualifying sets", s, want)
	}
	if s["workout_log_id"] == "" || s["date"] == nil {
		t.Errorf("session missing workout_log_id/date: %v", s)
	}
}

func TestE1RM_UnilateralPerSide(t *testing.T) {
	srvURL, token, _ := setupRIRLogs(t)

	postE1RMLog(t, srvURL, token, `[
		{"movement_name":"Split Squat","set_number":1,"weight":30,"weight_unit":"lb","reps":8,"rir":1,
		 "weight_right":30,"reps_right":6,"rir_right":1}
	]`)

	var movements []map[string]any
	getJSON(t, srvURL+"/levitate/v1/e1rm", token, &movements)
	if len(movements) != 1 || movements[0]["unit"] != "lb" {
		t.Fatalf("got %v, want one movement in lb (the default)", movements)
	}
	sessions := movements[0]["sessions"].([]any)
	if len(sessions) != 2 {
		t.Fatalf("sessions = %v, want left and right", sessions)
	}
	left, right := sessions[0].(map[string]any), sessions[1].(map[string]any)
	if left["side"] != "left" || math.Abs(left["e1rm"].(float64)-39) > 1e-9 {
		t.Errorf("left = %v, want 30 × (1 + 9/30) = 39", left)
	}
	if right["side"] != "right" || math.Abs(right["e1rm"].(float64)-37) > 1e-9 {
		t.Errorf("right = %v, want 30 × (1 + 7/30) = 37", right)
	}
}

func TestWorkoutLogs_InvalidSetTypeReturns422(t *testing.T) {
	srvURL, token, _ := setupRIRLogs(t)

	resp := doRequest(t, "POST", srvURL+"/levitate/v1/workout-logs", token,
		`{"session_mode":"youLead","duration_seconds":600,"sets":[{"movement_name":"Squat","set_number":1,"reps":5,"set_type":"dropset"}]}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("POST with set_type dropset: got %d, want 422", resp.StatusCode)
	}
}
