package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// createTestMovement inserts a minimal movement and returns its ID.
func createTestMovement(t *testing.T, db testutil.DBTX, name string) string {
	t.Helper()
	var id string
	if err := db.QueryRow(context.Background(),
		`INSERT INTO movements (name) VALUES ($1) RETURNING id`,
		name,
	).Scan(&id); err != nil {
		t.Fatalf("createTestMovement(%q): %v", name, err)
	}
	return id
}

// ─── SetExerciseAlternatives ─────────────────────────────────────────────────

func TestWorkouts_SetAlternatives(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool,
		"workout_exercise_alternatives", "workout_exercise_sets",
		"workout_exercises", "workout_supersets", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	workoutID := createTestWorkout(t, pool, userID, "Alternatives Workout WRKT")
	exerciseID := createTestWorkoutExercise(t, pool, workoutID, "Lat Pulldown")
	movementID := createTestMovement(t, pool, "Strict Pull Up Alt")

	body := fmt.Sprintf(`{
		"alternatives": [
			{"movement_id": %q, "movement_name": "Strict Pull Up Alt", "sort_order": 0, "notes": "use band if needed"}
		]
	}`, movementID)

	resp := doRequest(t, "PUT",
		fmt.Sprintf("%s/levitate/v1/my-workouts/%s/exercises/%s/alternatives", srv.URL, workoutID, exerciseID),
		token, body)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT alternatives: got %d, want 200", resp.StatusCode)
	}

	var alts []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&alts); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(alts) != 1 {
		t.Fatalf("got %d alternatives, want 1", len(alts))
	}
	if alts[0]["movement_name"] != "Strict Pull Up Alt" {
		t.Errorf("movement_name: got %v, want Strict Pull Up Alt", alts[0]["movement_name"])
	}
	if alts[0]["notes"] != "use band if needed" {
		t.Errorf("notes: got %v, want 'use band if needed'", alts[0]["notes"])
	}
}

func TestWorkouts_SetAlternatives_Clear(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool,
		"workout_exercise_alternatives", "workout_exercise_sets",
		"workout_exercises", "workout_supersets", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	workoutID := createTestWorkout(t, pool, userID, "Clear Alternatives Workout WRKT")
	exerciseID := createTestWorkoutExercise(t, pool, workoutID, "Pulldown")
	movementID := createTestMovement(t, pool, "Pull Up Clear Test")

	// Add an alternative first.
	doRequest(t, "PUT",
		fmt.Sprintf("%s/levitate/v1/my-workouts/%s/exercises/%s/alternatives", srv.URL, workoutID, exerciseID),
		token, fmt.Sprintf(`{"alternatives":[{"movement_id":%q,"movement_name":"Pull Up Clear Test","sort_order":0}]}`, movementID))

	// Clear by passing empty array.
	resp := doRequest(t, "PUT",
		fmt.Sprintf("%s/levitate/v1/my-workouts/%s/exercises/%s/alternatives", srv.URL, workoutID, exerciseID),
		token, `{"alternatives":[]}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT alternatives (clear): got %d, want 200", resp.StatusCode)
	}
	var alts []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&alts); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(alts) != 0 {
		t.Errorf("after clear: got %d alternatives, want 0", len(alts))
	}
}

func TestWorkouts_SetAlternatives_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "PUT",
		fmt.Sprintf("%s/levitate/v1/my-workouts/00000000-0000-0000-0000-000000000000/exercises/00000000-0000-0000-0000-000000000001/alternatives", srv.URL),
		"", `{"alternatives":[]}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("PUT alternatives (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestWorkouts_SetAlternatives_WrongUser(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool,
		"workout_exercise_alternatives", "workout_exercise_sets",
		"workout_exercises", "workout_supersets", "workouts", "users")

	ownerID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	token := testutil.SignedToken(t, otherID, testSecret)

	workoutID := createTestWorkout(t, pool, ownerID, "Owner Alternatives Workout WRKT")
	exerciseID := createTestWorkoutExercise(t, pool, workoutID, "Squat")

	resp := doRequest(t, "PUT",
		fmt.Sprintf("%s/levitate/v1/my-workouts/%s/exercises/%s/alternatives", srv.URL, workoutID, exerciseID),
		token, `{"alternatives":[]}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("PUT alternatives (wrong user): got %d, want 404", resp.StatusCode)
	}
}

func TestWorkouts_SetAlternatives_InvalidBody(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "PUT",
		fmt.Sprintf("%s/levitate/v1/my-workouts/00000000-0000-0000-0000-000000000000/exercises/00000000-0000-0000-0000-000000000001/alternatives", srv.URL),
		token, `not-json`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("PUT alternatives (bad JSON): got %d, want 400", resp.StatusCode)
	}
}

// ─── GET /my-workouts/{id} includes alternatives ─────────────────────────────

func TestWorkouts_MyGet_IncludesAlternatives(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool,
		"workout_exercise_alternatives", "workout_exercise_sets",
		"workout_exercises", "workout_supersets", "workouts", "users")

	ctx := context.Background()
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	workoutID := createTestWorkout(t, pool, userID, "Get With Alternatives WRKT")
	exerciseID := createTestWorkoutExercise(t, pool, workoutID, "Supinated Lat Pulldown")
	movementID := createTestMovement(t, pool, "Supinated Strict Pull Up")

	// Insert an alternative directly via SQL.
	if _, err := pool.Exec(ctx,
		`INSERT INTO workout_exercise_alternatives (workout_exercise_id, movement_id, movement_name, sort_order)
		 VALUES ($1, $2, 'Supinated Strict Pull Up', 0)`,
		exerciseID, movementID,
	); err != nil {
		t.Fatalf("insert alternative: %v", err)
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

	alts, ok := ex["alternatives"].([]any)
	if !ok {
		t.Fatal("expected alternatives to be array")
	}
	if len(alts) != 1 {
		t.Fatalf("expected 1 alternative, got %d", len(alts))
	}

	alt := alts[0].(map[string]any)
	if alt["movement_name"] != "Supinated Strict Pull Up" {
		t.Errorf("alternatives[0].movement_name: got %v, want Supinated Strict Pull Up", alt["movement_name"])
	}
}

func TestWorkouts_MyGet_AlternativesEmptyArrayWhenNone(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool,
		"workout_exercise_alternatives", "workout_exercise_sets",
		"workout_exercises", "workout_supersets", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	workoutID := createTestWorkout(t, pool, userID, "No Alternatives Workout WRKT")
	createTestWorkoutExercise(t, pool, workoutID, "Bench Press")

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

	alts, ok := ex["alternatives"].([]any)
	if !ok || alts == nil {
		t.Fatal("alternatives should be a (possibly empty) JSON array, got nil or missing")
	}
	if len(alts) != 0 {
		t.Errorf("expected empty alternatives array, got %d entries", len(alts))
	}
}
