package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// ─── SetExerciseSets ─────────────────────────────────────────────────────────

func TestWorkouts_SetExerciseSets(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "workout_exercise_sets", "workout_exercises", "workout_supersets", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	workoutID := createTestWorkout(t, pool, userID, "Sets Endpoint Workout WRKT")
	exerciseID := createTestWorkoutExercise(t, pool, workoutID, "Box Squat")

	body := `{
		"sets": [
			{"set_index":1,"set_type":"warmup","reps_lo":10,"tempo":"21X1"},
			{"set_index":2,"set_type":"working","reps_lo":10,"tempo":"21X1","target_rpe_lo":7},
			{"set_index":3,"set_type":"working","reps_lo":10,"tempo":"21X1","target_rpe_lo":8},
			{"set_index":4,"set_type":"working","reps_lo":10,"tempo":"21X1","target_rpe_lo":9}
		]
	}`

	resp := doRequest(t, "PUT",
		fmt.Sprintf("%s/levitate/v1/my-workouts/%s/exercises/%s/sets", srv.URL, workoutID, exerciseID),
		token, body)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT sets: got %d, want 200", resp.StatusCode)
	}

	var sets []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&sets); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(sets) != 4 {
		t.Fatalf("got %d sets, want 4", len(sets))
	}

	// Verify the warm-up set
	if sets[0]["set_type"] != "warmup" {
		t.Errorf("sets[0].set_type: got %v, want warmup", sets[0]["set_type"])
	}
	if sets[0]["tempo"] != "21X1" {
		t.Errorf("sets[0].tempo: got %v, want 21X1", sets[0]["tempo"])
	}

	// Verify RPE ramp on set 4
	rpe, _ := sets[3]["target_rpe_lo"].(float64)
	if int(rpe) != 9 {
		t.Errorf("sets[3].target_rpe_lo: got %v, want 9", sets[3]["target_rpe_lo"])
	}
}

func TestWorkouts_SetExerciseSets_Clear(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "workout_exercise_sets", "workout_exercises", "workout_supersets", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	workoutID := createTestWorkout(t, pool, userID, "Clear Sets Workout WRKT")
	exerciseID := createTestWorkoutExercise(t, pool, workoutID, "Squat")

	// Add sets first.
	doRequest(t, "PUT",
		fmt.Sprintf("%s/levitate/v1/my-workouts/%s/exercises/%s/sets", srv.URL, workoutID, exerciseID),
		token, `{"sets":[{"set_index":1,"set_type":"working","reps_lo":5}]}`)

	// Clear by passing empty array.
	resp := doRequest(t, "PUT",
		fmt.Sprintf("%s/levitate/v1/my-workouts/%s/exercises/%s/sets", srv.URL, workoutID, exerciseID),
		token, `{"sets":[]}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT sets (clear): got %d, want 200", resp.StatusCode)
	}
	var sets []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&sets); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(sets) != 0 {
		t.Errorf("after clear: got %d sets, want 0", len(sets))
	}
}

func TestWorkouts_SetExerciseSets_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "PUT",
		fmt.Sprintf("%s/levitate/v1/my-workouts/00000000-0000-0000-0000-000000000000/exercises/00000000-0000-0000-0000-000000000001/sets", srv.URL),
		"", `{"sets":[]}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("PUT sets (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestWorkouts_SetExerciseSets_WrongUser(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "workout_exercise_sets", "workout_exercises", "workout_supersets", "workouts", "users")

	ownerID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	token := testutil.SignedToken(t, otherID, testSecret)

	workoutID := createTestWorkout(t, pool, ownerID, "Owner Sets Workout WRKT")
	exerciseID := createTestWorkoutExercise(t, pool, workoutID, "Deadlift")

	resp := doRequest(t, "PUT",
		fmt.Sprintf("%s/levitate/v1/my-workouts/%s/exercises/%s/sets", srv.URL, workoutID, exerciseID),
		token, `{"sets":[{"set_index":1,"set_type":"working","reps_lo":5}]}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("PUT sets (wrong user): got %d, want 404", resp.StatusCode)
	}
}

func TestWorkouts_SetExerciseSets_InvalidBody(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "PUT",
		fmt.Sprintf("%s/levitate/v1/my-workouts/00000000-0000-0000-0000-000000000000/exercises/00000000-0000-0000-0000-000000000001/sets", srv.URL),
		token, `not-json`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("PUT sets (bad JSON): got %d, want 400", resp.StatusCode)
	}
}

// ─── GET /my-workouts/{id} includes sets ─────────────────────────────────────

func TestWorkouts_MyGet_IncludesSets(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "workout_exercise_sets", "workout_exercises", "workout_supersets", "workouts", "users")

	ctx := context.Background()
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	workoutID := createTestWorkout(t, pool, userID, "Get With Sets WRKT")
	exerciseID := createTestWorkoutExercise(t, pool, workoutID, "Box Squat")

	// Insert per-set rows directly via SQL.
	if _, err := pool.Exec(ctx,
		`INSERT INTO workout_exercise_sets (workout_exercise_id, set_index, set_type, reps_lo, target_rpe_lo)
		 VALUES ($1, 1, 'warmup', 10, NULL), ($1, 2, 'working', 10, 7), ($1, 3, 'working', 10, 8)`,
		exerciseID,
	); err != nil {
		t.Fatalf("insert sets: %v", err)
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

	sets, ok := ex["sets"].([]any)
	if !ok {
		t.Fatal("expected sets to be array")
	}
	if len(sets) != 3 {
		t.Fatalf("expected 3 sets, got %d", len(sets))
	}

	s0 := sets[0].(map[string]any)
	if s0["set_type"] != "warmup" {
		t.Errorf("sets[0].set_type: got %v, want warmup", s0["set_type"])
	}
}

func TestWorkouts_MyGet_SetsEmptyArrayWhenNone(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "workout_exercise_sets", "workout_exercises", "workout_supersets", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	workoutID := createTestWorkout(t, pool, userID, "No Sets Workout WRKT")
	createTestWorkoutExercise(t, pool, workoutID, "Pull-up")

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

	sets, ok := ex["sets"].([]any)
	if !ok || sets == nil {
		t.Fatal("sets should be a (possibly empty) JSON array, got nil or missing")
	}
	if len(sets) != 0 {
		t.Errorf("expected empty sets array, got %d entries", len(sets))
	}
}

// ─── AddExercise with inline sets ────────────────────────────────────────────

func TestWorkouts_AddExercise_WithSets(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "workout_exercise_sets", "workout_exercises", "workout_supersets", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	workoutID := createTestWorkout(t, pool, userID, "Add With Sets WRKT")

	body := `{
		"exercise_name":"Front Squat",
		"exercise_type":"set",
		"section":"main",
		"sets":[
			{"set_index":1,"set_type":"warmup","reps_lo":5},
			{"set_index":2,"set_type":"working","reps_lo":5,"target_rpe_lo":8}
		]
	}`

	resp := doRequest(t, "POST",
		srv.URL+"/levitate/v1/my-workouts/"+workoutID+"/exercises",
		token, body)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST exercises with sets: got %d, want 201", resp.StatusCode)
	}
	var ex map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&ex); err != nil {
		t.Fatalf("decode: %v", err)
	}

	sets, ok := ex["sets"].([]any)
	if !ok {
		t.Fatal("expected sets in response")
	}
	if len(sets) != 2 {
		t.Fatalf("expected 2 sets in response, got %d", len(sets))
	}
}
