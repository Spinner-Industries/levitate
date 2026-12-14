package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// ADR 031 Task 5: prescriptions carry a numeric target load, and every logged
// set snapshots the prescription shown when it was logged.

func TestTargets_PrescriptionTargetWeightDefaultsToPounds(t *testing.T) {
	srvURL, token, workoutID, exerciseID, _ := setupRIRWorkout(t)

	resp := putExerciseSets(t, srvURL, token, workoutID, exerciseID, `{"sets":[
		{"set_index":1,"set_type":"working","reps_lo":5,"target_weight":135,"weight_hint":"belt on"},
		{"set_index":2,"set_type":"working","reps_lo":5,"target_weight":60,"target_weight_unit":"kg"},
		{"set_index":3,"set_type":"working","reps_lo":5}
	]}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT sets: got %d, want 200", resp.StatusCode)
	}
	sets := decodeSets(t, resp)
	if sets[0]["target_weight"] != float64(135) || sets[0]["target_weight_unit"] != "lb" || sets[0]["weight_hint"] != "belt on" {
		t.Errorf("set 1: got %v %v %v, want 135 lb with hint", sets[0]["target_weight"], sets[0]["target_weight_unit"], sets[0]["weight_hint"])
	}
	if sets[1]["target_weight"] != float64(60) || sets[1]["target_weight_unit"] != "kg" {
		t.Errorf("set 2: got %v %v, want 60 kg", sets[1]["target_weight"], sets[1]["target_weight_unit"])
	}
	if sets[2]["target_weight"] != nil || sets[2]["target_weight_unit"] != nil {
		t.Errorf("set 3: got %v %v, want nulls", sets[2]["target_weight"], sets[2]["target_weight_unit"])
	}

	get := doRequest(t, "GET", srvURL+"/levitate/v1/my-workouts/"+workoutID, token, "")
	defer get.Body.Close()
	var detail map[string]any
	if err := json.NewDecoder(get.Body).Decode(&detail); err != nil {
		t.Fatalf("decode: %v", err)
	}
	got := detail["exercises"].([]any)[0].(map[string]any)["sets"].([]any)[1].(map[string]any)
	if got["target_weight"] != float64(60) || got["target_weight_unit"] != "kg" {
		t.Errorf("GET set 2: got %v %v, want 60 kg", got["target_weight"], got["target_weight_unit"])
	}
}

func TestTargets_PrescriptionInvalidTargetWeightReturns422(t *testing.T) {
	srvURL, token, workoutID, exerciseID, pool := setupRIRWorkout(t)

	for name, body := range map[string]string{
		"unit":     `{"sets":[{"set_index":1,"target_weight":10,"target_weight_unit":"stone"}]}`,
		"negative": `{"sets":[{"set_index":1,"target_weight":-5}]}`,
	} {
		resp := putExerciseSets(t, srvURL, token, workoutID, exerciseID, body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnprocessableEntity {
			t.Errorf("%s: got %d, want 422", name, resp.StatusCode)
		}
	}
	if n := countPrescriptionRows(t, pool, exerciseID); n != 0 {
		t.Errorf("rows: got %d, want 0", n)
	}
}

// createLogWithTargets logs one set against workoutID (or free-form when it is
// empty) carrying a target snapshot, and returns the set read back from detail.
func createLogWithTargets(t *testing.T, srvURL, token, workoutID, extraSetFields string) (int, map[string]any) {
	t.Helper()
	workoutField := ""
	if workoutID != "" {
		workoutField = fmt.Sprintf(`"workout_id":%q,`, workoutID)
	}
	resp := doRequest(t, "POST", srvURL+"/levitate/v1/workout-logs", token, fmt.Sprintf(`{
		%s"session_mode":"youLead","duration_seconds":600,
		"sets":[{"movement_name":"Bench Press","set_number":1,"weight":140,"weight_unit":"lb","reps":5%s}]
	}`, workoutField, extraSetFields))
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		return resp.StatusCode, nil
	}
	var created map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&created); err != nil {
		t.Fatalf("decode: %v", err)
	}
	detail := doRequest(t, "GET", srvURL+"/levitate/v1/workout-logs/"+created["id"].(string), token, "")
	defer detail.Body.Close()
	var d struct {
		Sets []map[string]any `json:"sets"`
	}
	if err := json.NewDecoder(detail.Body).Decode(&d); err != nil {
		t.Fatalf("decode detail: %v", err)
	}
	return resp.StatusCode, d.Sets[0]
}

const targetFields = `,"target_weight":135,"target_reps_lo":5,"target_reps_hi":8,"target_rir_lo":1,"target_rir_hi":3`

func TestTargets_LoggedSetSnapshotSurvivesWorkoutEdit(t *testing.T) {
	srvURL, token, workoutID, exerciseID, pool := setupRIRWorkout(t)
	testutil.Truncate(t, pool, "exercise_log_notes", "set_logs", "workout_logs")

	seed := putExerciseSets(t, srvURL, token, workoutID, exerciseID, `{"sets":[
		{"set_index":1,"set_type":"working","reps_lo":5,"reps_hi":8,"target_rir_lo":1,"target_rir_hi":3,"target_weight":135}
	]}`)
	seed.Body.Close()

	status, set := createLogWithTargets(t, srvURL, token, workoutID, targetFields)
	if status != http.StatusCreated {
		t.Fatalf("POST: got %d, want 201", status)
	}
	assertEffort(t, "logged", set, map[string]any{"target_reps_lo": 5, "target_reps_hi": 8, "target_rir_lo": 1, "target_rir_hi": 3})
	if set["target_weight"] != float64(135) {
		t.Errorf("target_weight: got %v, want 135", set["target_weight"])
	}

	// Editing the prescription afterwards must not rewrite the logged snapshot.
	edit := putExerciseSets(t, srvURL, token, workoutID, exerciseID, `{"sets":[
		{"set_index":1,"set_type":"working","reps_lo":3,"reps_hi":3,"target_rir_lo":0,"target_rir_hi":0,"target_weight":185}
	]}`)
	edit.Body.Close()
	if edit.StatusCode != http.StatusOK {
		t.Fatalf("edit PUT: got %d, want 200", edit.StatusCode)
	}

	var weight float64
	var repsLo, repsHi, rirLo, rirHi int
	if err := pool.QueryRow(context.Background(),
		`SELECT target_weight, target_reps_lo, target_reps_hi, target_rir_lo, target_rir_hi FROM set_logs`,
	).Scan(&weight, &repsLo, &repsHi, &rirLo, &rirHi); err != nil {
		t.Fatalf("query: %v", err)
	}
	if weight != 135 || repsLo != 5 || repsHi != 8 || rirLo != 1 || rirHi != 3 {
		t.Errorf("snapshot changed after edit: %v %d–%d RIR %d–%d", weight, repsLo, repsHi, rirLo, rirHi)
	}
}

func TestTargets_OldClientWithoutTargetsLeavesNulls(t *testing.T) {
	srvURL, token, workoutID, _, pool := setupRIRWorkout(t)
	testutil.Truncate(t, pool, "exercise_log_notes", "set_logs", "workout_logs")

	status, set := createLogWithTargets(t, srvURL, token, workoutID, "")
	if status != http.StatusCreated {
		t.Fatalf("POST: got %d, want 201", status)
	}
	assertEffort(t, "no targets", set, map[string]any{
		"target_weight": nil, "target_reps_lo": nil, "target_reps_hi": nil, "target_rir_lo": nil, "target_rir_hi": nil,
	})
}

func TestTargets_FreeFormSetsLeaveTargetsNull(t *testing.T) {
	srvURL, token, _ := setupRIRLogs(t)

	status, set := createLogWithTargets(t, srvURL, token, "", targetFields)
	if status != http.StatusCreated {
		t.Fatalf("POST free-form: got %d, want 201", status)
	}
	assertEffort(t, "free-form", set, map[string]any{
		"target_weight": nil, "target_reps_lo": nil, "target_reps_hi": nil, "target_rir_lo": nil, "target_rir_hi": nil,
	})
}

func TestTargets_LoggedSetTargetRIROutOfRangeReturns422(t *testing.T) {
	srvURL, token, workoutID, _, pool := setupRIRWorkout(t)
	testutil.Truncate(t, pool, "exercise_log_notes", "set_logs", "workout_logs")

	if status, _ := createLogWithTargets(t, srvURL, token, workoutID, `,"target_rir_hi":6`); status != http.StatusUnprocessableEntity {
		t.Errorf("got %d, want 422", status)
	}
}

func TestTargets_CreateLogUnauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/workout-logs", "",
		`{"session_mode":"youLead","sets":[{"movement_name":"Bench Press","set_number":1`+targetFields+`}]}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("POST (no token): got %d, want 401", resp.StatusCode)
	}
}
