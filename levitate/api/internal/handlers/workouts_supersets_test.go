package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// ─── CreateSuperset ──────────────────────────────────────────────────────────

func TestWorkouts_CreateSuperset(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	workoutID := createTestWorkout(t, pool, userID, "Superset Workout WRKT")

	resp := doRequest(t, "POST",
		srv.URL+"/levitate/v1/my-workouts/"+workoutID+"/supersets",
		token, `{"name":"Push Pull","section":"main"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /my-workouts/%s/supersets: got %d, want 201", workoutID, resp.StatusCode)
	}
	var ss map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&ss); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if ss["name"] != "Push Pull" {
		t.Errorf("name: got %v, want Push Pull", ss["name"])
	}
	if ss["section"] != "main" {
		t.Errorf("section: got %v, want main", ss["section"])
	}
	if ss["group_kind"] != "superset" {
		t.Errorf("group_kind: got %v, want superset", ss["group_kind"])
	}
}

func TestWorkouts_CreateChoiceWithExercises(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "workout_exercises", "workout_supersets", "workouts", "users")
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	workoutID := createTestWorkout(t, pool, userID, "Choice Workout WRKT")
	a := createTestWorkoutExercise(t, pool, workoutID, "Bike")
	b := createTestWorkoutExercise(t, pool, workoutID, "Row")
	body := fmt.Sprintf(`{"name":"Cardio choice","group_kind":"choice","rounds":5,"exercise_ids":[%q,%q]}`, a, b)
	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/my-workouts/"+workoutID+"/supersets/with-exercises", token, body)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST choice: got %d, want 201", resp.StatusCode)
	}
	var detail struct {
		Supersets []db.Superset `json:"supersets"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&detail); err != nil {
		t.Fatal(err)
	}
	if len(detail.Supersets) != 1 || detail.Supersets[0].GroupKind != "choice" || detail.Supersets[0].Rounds != 1 {
		t.Fatalf("choice response: %+v", detail.Supersets)
	}
}

func TestWorkouts_CreateChoiceRequiresTwoMembers(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "workout_exercises", "workout_supersets", "workouts", "users")
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	workoutID := createTestWorkout(t, pool, userID, "Invalid Choice WRKT")
	for _, tc := range []struct{ path, body string }{
		{"/supersets", `{"name":"Empty","group_kind":"choice"}`},
		{"/supersets/with-exercises", `{"name":"One","group_kind":"choice","exercise_ids":["00000000-0000-0000-0000-000000000001"]}`},
	} {
		resp := doRequest(t, "POST", srv.URL+"/levitate/v1/my-workouts/"+workoutID+tc.path, token, tc.body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("POST %s: got %d, want 400", tc.path, resp.StatusCode)
		}
	}
}

func TestWorkouts_CreateSuperset_WrongUser(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "users")

	ownerID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	token := testutil.SignedToken(t, otherID, testSecret)

	workoutID := createTestWorkout(t, pool, ownerID, "Owner Superset Create WRKT")

	resp := doRequest(t, "POST",
		srv.URL+"/levitate/v1/my-workouts/"+workoutID+"/supersets",
		token, `{"name":"Hacked Superset","section":"main"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("POST /my-workouts/{id}/supersets (wrong user): got %d, want 404", resp.StatusCode)
	}
}

func TestWorkouts_CreateSuperset_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "POST",
		srv.URL+"/levitate/v1/my-workouts/00000000-0000-0000-0000-000000000000/supersets",
		"", `{"name":"X"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("POST /my-workouts/{id}/supersets (no token): got %d, want 401", resp.StatusCode)
	}
}

// ─── DeleteSuperset ──────────────────────────────────────────────────────────

func TestWorkouts_DeleteSuperset(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	workoutID := createTestWorkout(t, pool, userID, "Delete Superset WRKT")
	mainSectionID := testWorkoutSectionID(t, pool, workoutID, "Main")

	var supersetID string
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO workout_supersets (workout_id, name, section, section_id, sort_order)
		 VALUES ($1, 'A+B', 'main', $2, 0) RETURNING id`,
		workoutID, mainSectionID,
	).Scan(&supersetID); err != nil {
		t.Fatalf("insert superset: %v", err)
	}

	resp := doRequest(t, "DELETE",
		srv.URL+"/levitate/v1/my-workouts/"+workoutID+"/supersets/"+supersetID,
		token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE /my-workouts/%s/supersets/%s: got %d, want 204", workoutID, supersetID, resp.StatusCode)
	}
}

func TestWorkouts_DeleteSuperset_WrongUser(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "users")

	ownerID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	token := testutil.SignedToken(t, otherID, testSecret)

	workoutID := createTestWorkout(t, pool, ownerID, "Owner Superset WRKT")
	mainSectionID := testWorkoutSectionID(t, pool, workoutID, "Main")

	var supersetID string
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO workout_supersets (workout_id, name, section, section_id, sort_order)
		 VALUES ($1, 'X+Y', 'main', $2, 0) RETURNING id`,
		workoutID, mainSectionID,
	).Scan(&supersetID); err != nil {
		t.Fatalf("insert superset: %v", err)
	}

	resp := doRequest(t, "DELETE",
		srv.URL+"/levitate/v1/my-workouts/"+workoutID+"/supersets/"+supersetID,
		token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("DELETE /my-workouts/{id}/supersets/{ssId} (wrong user): got %d, want 404", resp.StatusCode)
	}
}

func TestWorkouts_DeleteSuperset_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "DELETE",
		srv.URL+"/levitate/v1/my-workouts/00000000-0000-0000-0000-000000000000/supersets/00000000-0000-0000-0000-000000000001",
		"", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("DELETE /my-workouts/{id}/supersets/{ssId} (no token): got %d, want 401", resp.StatusCode)
	}
}

// ─── Superset rounds + is_optional ──────────────────────────────────────────

func TestWorkouts_CreateSuperset_WithRounds(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	workoutID := createTestWorkout(t, pool, userID, "Rounds Superset WRKT")

	resp := doRequest(t, "POST",
		srv.URL+"/levitate/v1/my-workouts/"+workoutID+"/supersets",
		token, `{"name":"Warmup Circuit","section":"warmup","rounds":3,"is_optional":false}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /my-workouts/{id}/supersets: got %d, want 201", resp.StatusCode)
	}
	var ss map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&ss); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if ss["rounds"] != float64(3) {
		t.Errorf("rounds: got %v, want 3", ss["rounds"])
	}
	if ss["is_optional"] != false {
		t.Errorf("is_optional: got %v, want false", ss["is_optional"])
	}
}

func TestWorkouts_CreateSuperset_IsOptional(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	workoutID := createTestWorkout(t, pool, userID, "Optional Superset WRKT")

	resp := doRequest(t, "POST",
		srv.URL+"/levitate/v1/my-workouts/"+workoutID+"/supersets",
		token, `{"name":"Finisher","section":"main","is_optional":true}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /my-workouts/{id}/supersets: got %d, want 201", resp.StatusCode)
	}
	var ss map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&ss); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if ss["is_optional"] != true {
		t.Errorf("is_optional: got %v, want true", ss["is_optional"])
	}
	// rounds not specified — should default to 1
	if ss["rounds"] != float64(1) {
		t.Errorf("rounds: got %v, want 1 (default)", ss["rounds"])
	}
}

func TestWorkouts_CreateSuperset_DefaultRounds(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	workoutID := createTestWorkout(t, pool, userID, "Default Rounds WRKT")

	resp := doRequest(t, "POST",
		srv.URL+"/levitate/v1/my-workouts/"+workoutID+"/supersets",
		token, `{"name":"Push Pull","section":"main"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /my-workouts/{id}/supersets: got %d, want 201", resp.StatusCode)
	}
	var ss map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&ss); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if ss["rounds"] != float64(1) {
		t.Errorf("rounds: got %v, want 1 (default)", ss["rounds"])
	}
	if ss["is_optional"] != false {
		t.Errorf("is_optional: got %v, want false (default)", ss["is_optional"])
	}
}

// ─── Superset contract (#223) ────────────────────────────────────────────────

// TestWorkouts_Superset_Contract documents the #223 Option-A contract:
// exercises inside a superset carry suggested_sets=null; the superset's
// rounds field is the authoritative set count.
func TestWorkouts_Superset_Contract(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	workoutID := createTestWorkout(t, pool, userID, "Contract Test WRKT")

	// Create a superset with 3 rounds.
	resp := doRequest(t, "POST",
		srv.URL+"/levitate/v1/my-workouts/"+workoutID+"/supersets",
		token, `{"name":"Push Pull","section":"main","rounds":3}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST supersets: got %d, want 201", resp.StatusCode)
	}
	var ss map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&ss); err != nil {
		t.Fatalf("decode superset: %v", err)
	}
	supersetID := ss["id"].(string)

	// Add two exercises to the superset with suggested_sets=null (per contract).
	for _, name := range []string{"Bench Press", "T-Bar Row"} {
		body := fmt.Sprintf(
			`{"exercise_name":%q,"exercise_type":"set","section":"main","superset_id":%q}`,
			name, supersetID,
		)
		r := doRequest(t, "POST",
			srv.URL+"/levitate/v1/my-workouts/"+workoutID+"/exercises",
			token, body)
		defer r.Body.Close()
		if r.StatusCode != http.StatusCreated {
			t.Fatalf("POST exercise %q: got %d, want 201", name, r.StatusCode)
		}
	}

	// GET the workout and verify the contract.
	resp2 := doRequest(t, "GET", srv.URL+"/levitate/v1/my-workouts/"+workoutID, token, "")
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("GET workout: got %d, want 200", resp2.StatusCode)
	}
	var detail map[string]any
	if err := json.NewDecoder(resp2.Body).Decode(&detail); err != nil {
		t.Fatalf("decode detail: %v", err)
	}

	// Superset must report rounds=3.
	supersets, _ := detail["supersets"].([]any)
	if len(supersets) != 1 {
		t.Fatalf("want 1 superset, got %d", len(supersets))
	}
	ssGot, _ := supersets[0].(map[string]any)
	if ssGot["rounds"] != float64(3) {
		t.Errorf("superset.rounds: got %v, want 3", ssGot["rounds"])
	}

	// Exercises inside the superset must have suggested_sets=null.
	exercises, _ := detail["exercises"].([]any)
	for _, ex := range exercises {
		exMap, _ := ex.(map[string]any)
		if exMap["superset_id"] == supersetID {
			if v, ok := exMap["suggested_sets"]; ok && v != nil {
				t.Errorf("exercise %q: suggested_sets should be null inside superset, got %v",
					exMap["exercise_name"], v)
			}
		}
	}
}
