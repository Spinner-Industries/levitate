package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ADR 031: set-level effort is stored as both RPE and reps in reserve, and the
// API accepts and emits either vocabulary permanently.

func putExerciseSets(t *testing.T, srvURL, token, workoutID, exerciseID, body string) *http.Response {
	t.Helper()
	return doRequest(t, "PUT",
		fmt.Sprintf("%s/levitate/v1/my-workouts/%s/exercises/%s/sets", srvURL, workoutID, exerciseID),
		token, body)
}

func decodeSets(t *testing.T, resp *http.Response) []map[string]any {
	t.Helper()
	var sets []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&sets); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return sets
}

func assertEffort(t *testing.T, label string, got map[string]any, want map[string]any) {
	t.Helper()
	for k, v := range want {
		if v == nil {
			if got[k] != nil {
				t.Errorf("%s %s: got %v, want null", label, k, got[k])
			}
			continue
		}
		if got[k] != float64(v.(int)) {
			t.Errorf("%s %s: got %v, want %v", label, k, got[k], v)
		}
	}
}

func setupRIRWorkout(t *testing.T) (srvURL, token, workoutID, exerciseID string, pool *pgxpool.Pool) {
	t.Helper()
	pool = testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "workout_exercise_sets", "workout_exercises", "workout_supersets", "workouts", "users")
	userID := testutil.User(t, pool)
	token = testutil.SignedToken(t, userID, testSecret)
	workoutID = createTestWorkout(t, pool, userID, "RIR Workout WRKT")
	exerciseID = createTestWorkoutExercise(t, pool, workoutID, "Bench Press")
	return srv.URL, token, workoutID, exerciseID, pool
}

func TestRIR_Prescription_RPERangeInverts(t *testing.T) {
	srvURL, token, workoutID, exerciseID, _ := setupRIRWorkout(t)

	resp := putExerciseSets(t, srvURL, token, workoutID, exerciseID, `{"sets":[
		{"set_index":1,"set_type":"working","reps_lo":8,"target_rpe_lo":7,"target_rpe_hi":9}
	]}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT sets: got %d, want 200", resp.StatusCode)
	}
	sets := decodeSets(t, resp)
	assertEffort(t, "put", sets[0], map[string]any{
		"target_rpe_lo": 7, "target_rpe_hi": 9, "target_rir_lo": 1, "target_rir_hi": 3,
	})

	// The read path emits both vocabularies too.
	get := doRequest(t, "GET", srvURL+"/levitate/v1/my-workouts/"+workoutID, token, "")
	defer get.Body.Close()
	var detail map[string]any
	if err := json.NewDecoder(get.Body).Decode(&detail); err != nil {
		t.Fatalf("decode: %v", err)
	}
	exercises := detail["exercises"].([]any)
	got := exercises[0].(map[string]any)["sets"].([]any)[0].(map[string]any)
	assertEffort(t, "get", got, map[string]any{
		"target_rpe_lo": 7, "target_rpe_hi": 9, "target_rir_lo": 1, "target_rir_hi": 3,
	})
}

func TestRIR_Prescription_RPERampReadsBackAsRIRRamp(t *testing.T) {
	srvURL, token, workoutID, exerciseID, _ := setupRIRWorkout(t)

	resp := putExerciseSets(t, srvURL, token, workoutID, exerciseID, `{"sets":[
		{"set_index":1,"set_type":"working","reps_lo":10,"target_rpe_lo":7},
		{"set_index":2,"set_type":"working","reps_lo":10,"target_rpe_lo":8},
		{"set_index":3,"set_type":"working","reps_lo":10,"target_rpe_lo":9}
	]}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT sets: got %d, want 200", resp.StatusCode)
	}
	sets := decodeSets(t, resp)
	for i, want := range []int{3, 2, 1} {
		assertEffort(t, fmt.Sprintf("set %d", i+1), sets[i], map[string]any{
			"target_rir_hi": want, "target_rir_lo": nil, "target_rpe_hi": nil,
		})
	}
}

func TestRIR_Prescription_RIROnlyPopulatesRPE(t *testing.T) {
	srvURL, token, workoutID, exerciseID, _ := setupRIRWorkout(t)

	resp := putExerciseSets(t, srvURL, token, workoutID, exerciseID, `{"sets":[
		{"set_index":1,"set_type":"working","reps_lo":8,"target_rir_lo":1,"target_rir_hi":3}
	]}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT sets: got %d, want 200", resp.StatusCode)
	}
	assertEffort(t, "put", decodeSets(t, resp)[0], map[string]any{
		"target_rpe_lo": 7, "target_rpe_hi": 9, "target_rir_lo": 1, "target_rir_hi": 3,
	})
}

func TestRIR_Prescription_MatchingBothAccepted(t *testing.T) {
	srvURL, token, workoutID, exerciseID, _ := setupRIRWorkout(t)

	resp := putExerciseSets(t, srvURL, token, workoutID, exerciseID, `{"sets":[
		{"set_index":1,"set_type":"working","target_rpe_lo":7,"target_rpe_hi":9,"target_rir_lo":1,"target_rir_hi":3}
	]}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT sets: got %d, want 200", resp.StatusCode)
	}
}

func countPrescriptionRows(t *testing.T, pool *pgxpool.Pool, exerciseID string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM workout_exercise_sets WHERE workout_exercise_id = $1`, exerciseID,
	).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	return n
}

func TestRIR_Prescription_ConflictsReturn422AndChangeNothing(t *testing.T) {
	srvURL, token, workoutID, exerciseID, pool := setupRIRWorkout(t)

	seed := putExerciseSets(t, srvURL, token, workoutID, exerciseID, `{"sets":[
		{"set_index":1,"set_type":"working","target_rpe_lo":8}
	]}`)
	seed.Body.Close()
	if seed.StatusCode != http.StatusOK {
		t.Fatalf("seed PUT: got %d, want 200", seed.StatusCode)
	}

	for name, body := range map[string]string{
		// Un-inverted bounds: rir_lo must come from rpe_hi.
		"lo bound":     `{"sets":[{"set_index":1,"target_rpe_lo":7,"target_rpe_hi":9,"target_rir_lo":3,"target_rir_hi":1}]}`,
		"hi bound":     `{"sets":[{"set_index":1,"target_rpe_lo":7,"target_rir_hi":2}]}`,
		"later row":    `{"sets":[{"set_index":1,"target_rpe_lo":6},{"set_index":2,"target_rpe_hi":9,"target_rir_lo":2}]}`,
		"out of range": `{"sets":[{"set_index":1,"target_rir_hi":6}]}`,
	} {
		resp := putExerciseSets(t, srvURL, token, workoutID, exerciseID, body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnprocessableEntity {
			t.Errorf("%s: got %d, want 422", name, resp.StatusCode)
		}
	}

	var rpeLo, rirHi *int
	if err := pool.QueryRow(context.Background(),
		`SELECT target_rpe_lo, target_rir_hi FROM workout_exercise_sets WHERE workout_exercise_id = $1`, exerciseID,
	).Scan(&rpeLo, &rirHi); err != nil {
		t.Fatalf("query: %v", err)
	}
	if rpeLo == nil || *rpeLo != 8 || rirHi == nil || *rirHi != 2 {
		t.Errorf("prescription changed after rejected requests: rpe_lo=%v rir_hi=%v", rpeLo, rirHi)
	}
	if n := countPrescriptionRows(t, pool, exerciseID); n != 1 {
		t.Errorf("rows: got %d, want 1", n)
	}
}

func TestRIR_AddExercise_ConflictingSetsReturn422AndCreateNothing(t *testing.T) {
	srvURL, token, workoutID, _, pool := setupRIRWorkout(t)

	resp := doRequest(t, "POST", srvURL+"/levitate/v1/my-workouts/"+workoutID+"/exercises", token, `{
		"exercise_name":"Front Squat","exercise_type":"set","section":"main",
		"sets":[{"set_index":1,"set_type":"working","target_rpe_lo":8,"target_rir_hi":3}]
	}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("POST exercise: got %d, want 422", resp.StatusCode)
	}
	var n int
	if err := pool.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM workout_exercises WHERE workout_id = $1 AND exercise_name = 'Front Squat'`, workoutID,
	).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	if n != 0 {
		t.Errorf("exercise created despite 422: %d rows", n)
	}
}

func TestRIR_Prescription_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := putExerciseSets(t, srv.URL, "",
		"00000000-0000-0000-0000-000000000000", "00000000-0000-0000-0000-000000000001",
		`{"sets":[{"set_index":1,"target_rir_lo":1}]}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("PUT sets (no token): got %d, want 401", resp.StatusCode)
	}
}

// ─── Logged sets ─────────────────────────────────────────────────────────────

func setupRIRLogs(t *testing.T) (srvURL, token string, pool *pgxpool.Pool) {
	t.Helper()
	pool = testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercise_log_notes", "set_logs", "workout_logs", "workout_exercises", "workouts", "users")
	userID := testutil.User(t, pool)
	return srv.URL, testutil.SignedToken(t, userID, testSecret), pool
}

// postLogSets creates a free-form log with the given sets JSON and returns the
// response status and, on success, the sets read back from the detail endpoint.
func postLogSets(t *testing.T, srvURL, token, setsJSON string) (int, []map[string]any) {
	t.Helper()
	resp := doRequest(t, "POST", srvURL+"/levitate/v1/workout-logs", token,
		`{"session_mode":"youLead","duration_seconds":600,"sets":`+setsJSON+`}`)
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
	return resp.StatusCode, d.Sets
}

func TestRIR_SetLog_RPEOnlyPopulatesRIR(t *testing.T) {
	srvURL, token, _ := setupRIRLogs(t)

	status, sets := postLogSets(t, srvURL, token, `[
		{"movement_name":"Squat","set_number":1,"reps":5,"rpe":8},
		{"movement_name":"Squat","set_number":2,"reps":5,"rpe":3}
	]`)
	if status != http.StatusCreated {
		t.Fatalf("POST: got %d, want 201", status)
	}
	assertEffort(t, "rpe 8", sets[0], map[string]any{"rpe": 8, "rir": 2, "rpe_right": nil, "rir_right": nil})
	assertEffort(t, "rpe 3 clamps", sets[1], map[string]any{"rpe": 3, "rir": 5})
}

func TestRIR_SetLog_RIROnlyPopulatesRPE(t *testing.T) {
	srvURL, token, _ := setupRIRLogs(t)

	status, sets := postLogSets(t, srvURL, token, `[
		{"movement_name":"Lunge","set_number":1,"reps":10,"reps_right":10,"rir":2,"rir_right":5}
	]`)
	if status != http.StatusCreated {
		t.Fatalf("POST: got %d, want 201", status)
	}
	// rir 5 ("5+") writes RPE 5: the reverse conversion is lossy at the easy end.
	assertEffort(t, "rir", sets[0], map[string]any{"rpe": 8, "rir": 2, "rpe_right": 5, "rir_right": 5})
}

func TestRIR_SetLog_UnilateralRPEPopulatesBothSides(t *testing.T) {
	srvURL, token, _ := setupRIRLogs(t)

	status, sets := postLogSets(t, srvURL, token, `[
		{"movement_name":"Single Arm Row","set_number":1,"reps":10,"reps_right":10,"rpe":8,"rpe_right":9}
	]`)
	if status != http.StatusCreated {
		t.Fatalf("POST: got %d, want 201", status)
	}
	assertEffort(t, "unilateral", sets[0], map[string]any{"rpe": 8, "rir": 2, "rpe_right": 9, "rir_right": 1})
}

func TestRIR_SetLog_MatchingBothAccepted(t *testing.T) {
	srvURL, token, _ := setupRIRLogs(t)

	status, sets := postLogSets(t, srvURL, token, `[
		{"movement_name":"Squat","set_number":1,"reps":5,"rpe":4,"rir":5,"rpe_right":9,"rir_right":1}
	]`)
	if status != http.StatusCreated {
		t.Fatalf("POST: got %d, want 201", status)
	}
	// Supplied RPE round-trips exactly even though it clamps on conversion.
	assertEffort(t, "both", sets[0], map[string]any{"rpe": 4, "rir": 5, "rpe_right": 9, "rir_right": 1})
}

func TestRIR_SetLog_ConflictsReturn422AndPersistNothing(t *testing.T) {
	srvURL, token, pool := setupRIRLogs(t)

	for name, sets := range map[string]string{
		"left":         `[{"movement_name":"Squat","set_number":1,"rpe":8,"rir":3}]`,
		"right":        `[{"movement_name":"Lunge","set_number":1,"rpe":8,"rir":2,"rpe_right":8,"rir_right":1}]`,
		"later set":    `[{"movement_name":"Squat","set_number":1,"rpe":8},{"movement_name":"Squat","set_number":2,"rpe":9,"rir":2}]`,
		"out of range": `[{"movement_name":"Squat","set_number":1,"rir":6}]`,
	} {
		if status, _ := postLogSets(t, srvURL, token, sets); status != http.StatusUnprocessableEntity {
			t.Errorf("%s: got %d, want 422", name, status)
		}
	}

	var logs, setLogs int
	if err := pool.QueryRow(context.Background(),
		`SELECT (SELECT COUNT(*) FROM workout_logs), (SELECT COUNT(*) FROM set_logs)`,
	).Scan(&logs, &setLogs); err != nil {
		t.Fatalf("count: %v", err)
	}
	if logs != 0 || setLogs != 0 {
		t.Errorf("rows persisted after 422: workout_logs=%d set_logs=%d", logs, setLogs)
	}
}
