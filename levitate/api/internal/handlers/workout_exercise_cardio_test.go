package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// createTestCardioExercise inserts a cardio-type exercise and returns its ID.
func createTestCardioExercise(t *testing.T, db testutil.DBTX, workoutID, name string) string {
	t.Helper()
	sectionID := testWorkoutSectionID(t, db, workoutID, "main")
	var id string
	if err := db.QueryRow(context.Background(),
		`INSERT INTO workout_exercises (workout_id, exercise_name, exercise_type, section_id)
		 VALUES ($1, $2, 'cardio', $3) RETURNING id`,
		workoutID, name, sectionID,
	).Scan(&id); err != nil {
		t.Fatalf("createTestCardioExercise(%q): %v", name, err)
	}
	return id
}

// ─── SetExerciseCardio ────────────────────────────────────────────────────────

func TestWorkouts_SetCardio(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool,
		"workout_exercise_cardio", "workout_exercise_intervals", "workout_exercise_alternatives",
		"workout_exercise_sets", "workout_exercises", "workout_supersets", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	workoutID := createTestWorkout(t, pool, userID, "Cardio Workout WRKT")
	exerciseID := createTestCardioExercise(t, pool, workoutID, "Cardio of Choice")

	body := `{"modality":"any","notes":"90 sec easy pace"}`

	resp := doRequest(t, "PUT",
		fmt.Sprintf("%s/levitate/v1/my-workouts/%s/exercises/%s/cardio", srv.URL, workoutID, exerciseID),
		token, body)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT cardio: got %d, want 200", resp.StatusCode)
	}

	var c map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&c); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if c["modality"] != "any" {
		t.Errorf("modality: got %v, want any", c["modality"])
	}
	if c["notes"] != "90 sec easy pace" {
		t.Errorf("notes: got %v, want 90 sec easy pace", c["notes"])
	}
}

func TestWorkouts_SetCardio_SpecificModality(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool,
		"workout_exercise_cardio", "workout_exercise_intervals", "workout_exercise_alternatives",
		"workout_exercise_sets", "workout_exercises", "workout_supersets", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	workoutID := createTestWorkout(t, pool, userID, "Cardio Specific Workout WRKT")
	exerciseID := createTestCardioExercise(t, pool, workoutID, "Row")

	resp := doRequest(t, "PUT",
		fmt.Sprintf("%s/levitate/v1/my-workouts/%s/exercises/%s/cardio", srv.URL, workoutID, exerciseID),
		token, `{"modality":"row"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT cardio: got %d, want 200", resp.StatusCode)
	}
	var c map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&c); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if c["modality"] != "row" {
		t.Errorf("modality: got %v, want row", c["modality"])
	}
}

func TestWorkouts_SetCardio_Update(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool,
		"workout_exercise_cardio", "workout_exercise_intervals", "workout_exercise_alternatives",
		"workout_exercise_sets", "workout_exercises", "workout_supersets", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	workoutID := createTestWorkout(t, pool, userID, "Cardio Update Workout WRKT")
	exerciseID := createTestCardioExercise(t, pool, workoutID, "Cardio")

	doRequest(t, "PUT",
		fmt.Sprintf("%s/levitate/v1/my-workouts/%s/exercises/%s/cardio", srv.URL, workoutID, exerciseID),
		token, `{"modality":"any"}`)

	resp := doRequest(t, "PUT",
		fmt.Sprintf("%s/levitate/v1/my-workouts/%s/exercises/%s/cardio", srv.URL, workoutID, exerciseID),
		token, `{"modality":"bike","notes":"Echo Bike"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT cardio (update): got %d, want 200", resp.StatusCode)
	}
	var c map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&c); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if c["modality"] != "bike" {
		t.Errorf("modality after update: got %v, want bike", c["modality"])
	}
}

func TestWorkouts_SetCardio_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "PUT",
		fmt.Sprintf("%s/levitate/v1/my-workouts/00000000-0000-0000-0000-000000000000/exercises/00000000-0000-0000-0000-000000000001/cardio", srv.URL),
		"", `{"modality":"any"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("PUT cardio (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestWorkouts_SetCardio_WrongUser(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool,
		"workout_exercise_cardio", "workout_exercise_intervals", "workout_exercise_alternatives",
		"workout_exercise_sets", "workout_exercises", "workout_supersets", "workouts", "users")

	ownerID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	token := testutil.SignedToken(t, otherID, testSecret)

	workoutID := createTestWorkout(t, pool, ownerID, "Owner Cardio Workout WRKT")
	exerciseID := createTestCardioExercise(t, pool, workoutID, "Cardio")

	resp := doRequest(t, "PUT",
		fmt.Sprintf("%s/levitate/v1/my-workouts/%s/exercises/%s/cardio", srv.URL, workoutID, exerciseID),
		token, `{"modality":"any"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("PUT cardio (wrong user): got %d, want 404", resp.StatusCode)
	}
}

func TestWorkouts_SetCardio_InvalidBody(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "PUT",
		fmt.Sprintf("%s/levitate/v1/my-workouts/00000000-0000-0000-0000-000000000000/exercises/00000000-0000-0000-0000-000000000001/cardio", srv.URL),
		token, `not-json`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("PUT cardio (bad JSON): got %d, want 400", resp.StatusCode)
	}
}

// ─── GET /my-workouts/{id} includes cardio ────────────────────────────────────

func TestWorkouts_MyGet_IncludesCardio(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool,
		"workout_exercise_cardio", "workout_exercise_intervals", "workout_exercise_alternatives",
		"workout_exercise_sets", "workout_exercises", "workout_supersets", "workouts", "users")

	ctx := context.Background()
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	workoutID := createTestWorkout(t, pool, userID, "Get With Cardio WRKT")
	exerciseID := createTestCardioExercise(t, pool, workoutID, "Cardio of Choice")

	// Insert cardio directly via SQL.
	if _, err := pool.Exec(ctx,
		`INSERT INTO workout_exercise_cardio (workout_exercise_id, modality, notes)
		 VALUES ($1, 'any', 'easy pace')`,
		exerciseID,
	); err != nil {
		t.Fatalf("insert cardio: %v", err)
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

	c, ok := ex["cardio"].(map[string]any)
	if !ok || c == nil {
		t.Fatal("expected cardio to be an object")
	}
	if c["modality"] != "any" {
		t.Errorf("cardio.modality: got %v, want any", c["modality"])
	}
	if c["notes"] != "easy pace" {
		t.Errorf("cardio.notes: got %v, want easy pace", c["notes"])
	}
}

func TestWorkouts_MyGet_NullCardioWhenNone(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool,
		"workout_exercise_cardio", "workout_exercise_intervals", "workout_exercise_alternatives",
		"workout_exercise_sets", "workout_exercises", "workout_supersets", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	workoutID := createTestWorkout(t, pool, userID, "No Cardio Workout WRKT")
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

	// cardio should be null for a non-cardio exercise.
	if c, exists := ex["cardio"]; exists && c != nil {
		t.Errorf("expected cardio to be null, got %v", c)
	}
}
