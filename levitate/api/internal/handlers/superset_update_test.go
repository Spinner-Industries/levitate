package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// createTestSuperset inserts a superset for a workout and returns its ID.
func createTestSuperset(t *testing.T, db testutil.DBTX, workoutID, name string) string {
	t.Helper()
	sectionID := testWorkoutSectionID(t, db, workoutID, "main")
	var id string
	if err := db.QueryRow(context.Background(),
		`INSERT INTO workout_supersets (workout_id, name, section, section_id, sort_order, rounds)
		 VALUES ($1, $2, 'main', $3, 0, 3) RETURNING id`,
		workoutID, name, sectionID,
	).Scan(&id); err != nil {
		t.Fatalf("createTestSuperset(%q): %v", name, err)
	}
	return id
}

// ─── UpdateSuperset ───────────────────────────────────────────────────────────

func TestWorkouts_UpdateSuperset(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "workout_exercises", "workout_supersets", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	workoutID := createTestWorkout(t, pool, userID, "Update Superset Workout WRKT")
	supersetID := createTestSuperset(t, pool, workoutID, "Push Pull")

	body := `{"rounds":4,"is_optional":true,"rest_between_exercises_sec":30,"rest_after_round_sec":90}`
	resp := doRequest(t, "PUT",
		fmt.Sprintf("%s/levitate/v1/my-workouts/%s/supersets/%s", srv.URL, workoutID, supersetID),
		token, body)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT superset: got %d, want 200", resp.StatusCode)
	}
	var ss map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&ss); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if ss["rounds"] != float64(4) {
		t.Errorf("rounds: got %v, want 4", ss["rounds"])
	}
	if ss["is_optional"] != true {
		t.Errorf("is_optional: got %v, want true", ss["is_optional"])
	}
	if ss["rest_between_exercises_sec"] != float64(30) {
		t.Errorf("rest_between_exercises_sec: got %v, want 30", ss["rest_between_exercises_sec"])
	}
	if ss["rest_after_round_sec"] != float64(90) {
		t.Errorf("rest_after_round_sec: got %v, want 90", ss["rest_after_round_sec"])
	}
}

func TestWorkouts_UpdateSuperset_FlipsToChoice(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "workout_exercises", "workout_supersets", "workouts", "users")
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	workoutID := createTestWorkout(t, pool, userID, "Convert Choice WRKT")
	supersetID := createTestSuperset(t, pool, workoutID, "Either")
	for _, name := range []string{"Bike", "Row"} {
		exerciseID := createTestWorkoutExercise(t, pool, workoutID, name)
		if _, err := pool.Exec(context.Background(), `UPDATE workout_exercises SET superset_id=$1 WHERE id=$2`, supersetID, exerciseID); err != nil {
			t.Fatal(err)
		}
	}
	resp := doRequest(t, "PUT", fmt.Sprintf("%s/levitate/v1/my-workouts/%s/supersets/%s", srv.URL, workoutID, supersetID), token, `{"group_kind":"choice","rounds":4}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT choice: got %d", resp.StatusCode)
	}
	var ss map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&ss); err != nil {
		t.Fatal(err)
	}
	if ss["group_kind"] != "choice" || ss["rounds"] != float64(1) {
		t.Fatalf("response: %+v", ss)
	}
}

func TestWorkouts_UpdateSuperset_ChoiceRequiresTwoMembers(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "workout_exercises", "workout_supersets", "workouts", "users")
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	workoutID := createTestWorkout(t, pool, userID, "Invalid Convert Choice WRKT")
	supersetID := createTestSuperset(t, pool, workoutID, "Only one")
	exerciseID := createTestWorkoutExercise(t, pool, workoutID, "Bike")
	if _, err := pool.Exec(context.Background(), `UPDATE workout_exercises SET superset_id=$1 WHERE id=$2`, supersetID, exerciseID); err != nil {
		t.Fatal(err)
	}
	resp := doRequest(t, "PUT", fmt.Sprintf("%s/levitate/v1/my-workouts/%s/supersets/%s", srv.URL, workoutID, supersetID), token, `{"group_kind":"choice"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("PUT invalid choice: got %d, want 400", resp.StatusCode)
	}
}

func TestWorkouts_UpdateSuperset_OmittedSectionPreservesAssignment(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "workout_exercises", "workout_supersets", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	workoutID := createTestWorkout(t, pool, userID, "Preserve Superset Section WRKT")
	sectionID := testWorkoutSectionID(t, pool, workoutID, "warmup")
	var supersetID string
	if err := pool.QueryRow(context.Background(), `
		INSERT INTO workout_supersets (workout_id, name, section, section_id, sort_order, rounds)
		VALUES ($1, 'Warmup Pair', 'warmup', $2, 0, 3) RETURNING id`, workoutID, sectionID,
	).Scan(&supersetID); err != nil {
		t.Fatalf("create warmup superset: %v", err)
	}

	resp := doRequest(t, "PUT",
		fmt.Sprintf("%s/levitate/v1/my-workouts/%s/supersets/%s", srv.URL, workoutID, supersetID),
		token, `{"rounds":4,"is_optional":true}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT superset: got %d, want 200", resp.StatusCode)
	}

	var section string
	var gotSectionID string
	if err := pool.QueryRow(context.Background(), `
		SELECT section, section_id FROM workout_supersets WHERE id=$1`, supersetID,
	).Scan(&section, &gotSectionID); err != nil {
		t.Fatalf("query updated superset: %v", err)
	}
	if section != "warmup" || gotSectionID != sectionID {
		t.Errorf("section assignment = (%q, %q), want (warmup, %q)", section, gotSectionID, sectionID)
	}
}

func TestWorkouts_UpdateSuperset_ZeroRoundsDefaultsToOne(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "workout_exercises", "workout_supersets", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	workoutID := createTestWorkout(t, pool, userID, "Default Rounds Superset WRKT")
	supersetID := createTestSuperset(t, pool, workoutID, "Circuit")

	body := `{"rounds":0,"rest_between_exercises_sec":15,"rest_after_round_sec":60}`
	resp := doRequest(t, "PUT",
		fmt.Sprintf("%s/levitate/v1/my-workouts/%s/supersets/%s", srv.URL, workoutID, supersetID),
		token, body)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT superset (zero rounds): got %d, want 200", resp.StatusCode)
	}
	var ss map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&ss); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if ss["rounds"] != float64(1) {
		t.Errorf("rounds: got %v, want 1 (default when 0 sent)", ss["rounds"])
	}
}

func TestWorkouts_UpdateSuperset_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/my-workouts/00000000-0000-0000-0000-000000000000/supersets/00000000-0000-0000-0000-000000000001",
		"", `{"rounds":2}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("PUT superset (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestWorkouts_UpdateSuperset_WrongUser(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "workout_exercises", "workout_supersets", "workouts", "users")

	ownerID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	token := testutil.SignedToken(t, otherID, testSecret)
	workoutID := createTestWorkout(t, pool, ownerID, "Wrong User Superset WRKT")
	supersetID := createTestSuperset(t, pool, workoutID, "A+B")

	resp := doRequest(t, "PUT",
		fmt.Sprintf("%s/levitate/v1/my-workouts/%s/supersets/%s", srv.URL, workoutID, supersetID),
		token, `{"rounds":2}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("PUT superset (wrong user): got %d, want 404", resp.StatusCode)
	}
}

func TestWorkouts_UpdateSuperset_NotFound(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "workout_exercises", "workout_supersets", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	workoutID := createTestWorkout(t, pool, userID, "Not Found Superset WRKT")

	resp := doRequest(t, "PUT",
		fmt.Sprintf("%s/levitate/v1/my-workouts/%s/supersets/00000000-0000-0000-0000-000000000000", srv.URL, workoutID),
		token, `{"rounds":2}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("PUT superset (not found): got %d, want 404", resp.StatusCode)
	}
}

// TestWorkouts_UpdateSuperset_NameUpdated verifies that the name field is
// persisted by UpdateSuperset.
func TestWorkouts_UpdateSuperset_NameUpdated(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "workout_exercises", "workout_supersets", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	workoutID := createTestWorkout(t, pool, userID, "Name Update Superset WRKT")
	supersetID := createTestSuperset(t, pool, workoutID, "Old Name")

	body := `{"name":"New Name","rounds":2,"is_optional":false,"rest_between_exercises_sec":15,"rest_after_round_sec":45}`
	resp := doRequest(t, "PUT",
		fmt.Sprintf("%s/levitate/v1/my-workouts/%s/supersets/%s", srv.URL, workoutID, supersetID),
		token, body)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT superset: got %d, want 200", resp.StatusCode)
	}
	var ss map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&ss); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if ss["name"] != "New Name" {
		t.Errorf("name: got %v, want \"New Name\"", ss["name"])
	}
	if ss["rounds"] != float64(2) {
		t.Errorf("rounds: got %v, want 2", ss["rounds"])
	}
}

// TestWorkouts_UpdateSuperset_NameClearedToEmpty verifies that sending an empty
// name stores "" (the UI displays this as "Superset").
func TestWorkouts_UpdateSuperset_NameClearedToEmpty(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "workout_exercises", "workout_supersets", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	workoutID := createTestWorkout(t, pool, userID, "Clear Name Superset WRKT")
	supersetID := createTestSuperset(t, pool, workoutID, "Has A Name")

	body := `{"name":"","rounds":1,"is_optional":false,"rest_between_exercises_sec":0,"rest_after_round_sec":0}`
	resp := doRequest(t, "PUT",
		fmt.Sprintf("%s/levitate/v1/my-workouts/%s/supersets/%s", srv.URL, workoutID, supersetID),
		token, body)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT superset (clear name): got %d, want 200", resp.StatusCode)
	}
	var ss map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&ss); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if ss["name"] != "" {
		t.Errorf("name: got %v, want \"\"", ss["name"])
	}
}

// TestWorkouts_CreateSuperset_RestFields verifies that rest timer fields are
// persisted and returned when creating a superset.
func TestWorkouts_CreateSuperset_RestFields(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "workout_exercises", "workout_supersets", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	workoutID := createTestWorkout(t, pool, userID, "Rest Fields Superset WRKT")

	body := `{"name":"A+B","section":"main","rounds":3,"rest_between_exercises_sec":20,"rest_after_round_sec":60}`
	resp := doRequest(t, "POST",
		fmt.Sprintf("%s/levitate/v1/my-workouts/%s/supersets", srv.URL, workoutID),
		token, body)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST superset: got %d, want 201", resp.StatusCode)
	}
	var ss map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&ss); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if ss["rest_between_exercises_sec"] != float64(20) {
		t.Errorf("rest_between_exercises_sec: got %v, want 20", ss["rest_between_exercises_sec"])
	}
	if ss["rest_after_round_sec"] != float64(60) {
		t.Errorf("rest_after_round_sec: got %v, want 60", ss["rest_after_round_sec"])
	}
}
