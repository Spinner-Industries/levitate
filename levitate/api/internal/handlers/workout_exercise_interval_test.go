package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// createTestIntervalExercise inserts an interval-type exercise and returns its ID.
func createTestIntervalExercise(t *testing.T, db testutil.DBTX, workoutID, name string) string {
	t.Helper()
	sectionID := testWorkoutSectionID(t, db, workoutID, "main")
	var id string
	if err := db.QueryRow(context.Background(),
		`INSERT INTO workout_exercises (workout_id, exercise_name, exercise_type, section_id)
		 VALUES ($1, $2, 'interval', $3) RETURNING id`,
		workoutID, name, sectionID,
	).Scan(&id); err != nil {
		t.Fatalf("createTestIntervalExercise(%q): %v", name, err)
	}
	return id
}

// ─── SetExerciseInterval ─────────────────────────────────────────────────────

func TestWorkouts_SetInterval(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool,
		"workout_exercise_intervals", "workout_exercise_alternatives", "workout_exercise_sets",
		"workout_exercises", "workout_supersets", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	workoutID := createTestWorkout(t, pool, userID, "Interval Workout WRKT")
	exerciseID := createTestIntervalExercise(t, pool, workoutID, "Zone 2 Intervals")

	body := `{"work_duration_sec":30,"rest_duration_sec":30,"rounds":10,"notes":"Zone 2 steady state"}`

	resp := doRequest(t, "PUT",
		fmt.Sprintf("%s/levitate/v1/my-workouts/%s/exercises/%s/interval", srv.URL, workoutID, exerciseID),
		token, body)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT interval: got %d, want 200", resp.StatusCode)
	}

	var iv map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&iv); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if iv["work_duration_sec"] != float64(30) {
		t.Errorf("work_duration_sec: got %v, want 30", iv["work_duration_sec"])
	}
	if iv["rest_duration_sec"] != float64(30) {
		t.Errorf("rest_duration_sec: got %v, want 30", iv["rest_duration_sec"])
	}
	if iv["rounds"] != float64(10) {
		t.Errorf("rounds: got %v, want 10", iv["rounds"])
	}
	if iv["notes"] != "Zone 2 steady state" {
		t.Errorf("notes: got %v, want Zone 2 steady state", iv["notes"])
	}
}

func TestWorkouts_SetInterval_Update(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool,
		"workout_exercise_intervals", "workout_exercise_alternatives", "workout_exercise_sets",
		"workout_exercises", "workout_supersets", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	workoutID := createTestWorkout(t, pool, userID, "Interval Update Workout WRKT")
	exerciseID := createTestIntervalExercise(t, pool, workoutID, "Tabata")

	// Set initial interval.
	doRequest(t, "PUT",
		fmt.Sprintf("%s/levitate/v1/my-workouts/%s/exercises/%s/interval", srv.URL, workoutID, exerciseID),
		token, `{"work_duration_sec":20,"rest_duration_sec":10,"rounds":8}`)

	// Update it.
	resp := doRequest(t, "PUT",
		fmt.Sprintf("%s/levitate/v1/my-workouts/%s/exercises/%s/interval", srv.URL, workoutID, exerciseID),
		token, `{"work_duration_sec":40,"rest_duration_sec":20,"rounds":6}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT interval (update): got %d, want 200", resp.StatusCode)
	}
	var iv map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&iv); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if iv["work_duration_sec"] != float64(40) {
		t.Errorf("work_duration_sec after update: got %v, want 40", iv["work_duration_sec"])
	}
	if iv["rounds"] != float64(6) {
		t.Errorf("rounds after update: got %v, want 6", iv["rounds"])
	}
}

func TestWorkouts_SetInterval_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "PUT",
		fmt.Sprintf("%s/levitate/v1/my-workouts/00000000-0000-0000-0000-000000000000/exercises/00000000-0000-0000-0000-000000000001/interval", srv.URL),
		"", `{"work_duration_sec":30,"rest_duration_sec":30,"rounds":10}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("PUT interval (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestWorkouts_SetInterval_WrongUser(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool,
		"workout_exercise_intervals", "workout_exercise_alternatives", "workout_exercise_sets",
		"workout_exercises", "workout_supersets", "workouts", "users")

	ownerID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	token := testutil.SignedToken(t, otherID, testSecret)

	workoutID := createTestWorkout(t, pool, ownerID, "Owner Interval Workout WRKT")
	exerciseID := createTestIntervalExercise(t, pool, workoutID, "Intervals")

	resp := doRequest(t, "PUT",
		fmt.Sprintf("%s/levitate/v1/my-workouts/%s/exercises/%s/interval", srv.URL, workoutID, exerciseID),
		token, `{"work_duration_sec":30,"rest_duration_sec":30,"rounds":10}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("PUT interval (wrong user): got %d, want 404", resp.StatusCode)
	}
}

func TestWorkouts_SetInterval_InvalidBody(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "PUT",
		fmt.Sprintf("%s/levitate/v1/my-workouts/00000000-0000-0000-0000-000000000000/exercises/00000000-0000-0000-0000-000000000001/interval", srv.URL),
		token, `not-json`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("PUT interval (bad JSON): got %d, want 400", resp.StatusCode)
	}
}

func TestWorkouts_SetInterval_InvalidDuration(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "PUT",
		fmt.Sprintf("%s/levitate/v1/my-workouts/00000000-0000-0000-0000-000000000000/exercises/00000000-0000-0000-0000-000000000001/interval", srv.URL),
		token, `{"work_duration_sec":0,"rest_duration_sec":30,"rounds":10}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("PUT interval (zero duration): got %d, want 400", resp.StatusCode)
	}
}

// ─── GET /my-workouts/{id} includes interval ──────────────────────────────────

func TestWorkouts_MyGet_IncludesInterval(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool,
		"workout_exercise_intervals", "workout_exercise_alternatives", "workout_exercise_sets",
		"workout_exercises", "workout_supersets", "workouts", "users")

	ctx := context.Background()
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	workoutID := createTestWorkout(t, pool, userID, "Get With Interval WRKT")
	exerciseID := createTestIntervalExercise(t, pool, workoutID, "EMOM Row")

	// Insert interval directly via SQL.
	if _, err := pool.Exec(ctx,
		`INSERT INTO workout_exercise_intervals (workout_exercise_id, work_duration_sec, rest_duration_sec, rounds)
		 VALUES ($1, 60, 0, 12)`,
		exerciseID,
	); err != nil {
		t.Fatalf("insert interval: %v", err)
	}

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/my-workouts/"+workoutID, token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /my-workouts/%s: got %d, want 200", workoutID, resp.StatusCode)
	}
	var detail map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&detail); err != nil {
		t.Fatalf("decode: %v", err)
	}

	exercises, ok := detail["exercises"].([]any)
	if !ok || len(exercises) == 0 {
		t.Fatal("expected at least one exercise")
	}
	ex := exercises[0].(map[string]any)

	iv, ok := ex["interval"].(map[string]any)
	if !ok || iv == nil {
		t.Fatal("expected interval to be an object")
	}
	if iv["work_duration_sec"] != float64(60) {
		t.Errorf("interval.work_duration_sec: got %v, want 60", iv["work_duration_sec"])
	}
	if iv["rounds"] != float64(12) {
		t.Errorf("interval.rounds: got %v, want 12", iv["rounds"])
	}
}

func TestWorkouts_MyGet_NullIntervalWhenNone(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool,
		"workout_exercise_intervals", "workout_exercise_alternatives", "workout_exercise_sets",
		"workout_exercises", "workout_supersets", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	workoutID := createTestWorkout(t, pool, userID, "No Interval Workout WRKT")
	createTestWorkoutExercise(t, pool, workoutID, "Back Squat")

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/my-workouts/"+workoutID, token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /my-workouts/%s: got %d, want 200", workoutID, resp.StatusCode)
	}
	var detail map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&detail); err != nil {
		t.Fatalf("decode: %v", err)
	}

	exercises, _ := detail["exercises"].([]any)
	if len(exercises) == 0 {
		t.Fatal("expected at least one exercise")
	}
	ex := exercises[0].(map[string]any)

	// interval should be null (not present or explicitly null) for a non-interval exercise.
	if iv, exists := ex["interval"]; exists && iv != nil {
		t.Errorf("expected interval to be null, got %v", iv)
	}
}
