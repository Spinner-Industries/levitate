package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// ─── AddExercise ──────────────────────────────────────────────────────────────

func TestWorkouts_AddExercise(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	workoutID := createTestWorkout(t, pool, userID, "Exercise Workout WRKT")

	body := `{"exercise_name":"Squat","exercise_type":"set","section":"main"}`
	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/my-workouts/"+workoutID+"/exercises", token, body)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /my-workouts/%s/exercises: got %d, want 201", workoutID, resp.StatusCode)
	}
	var ex map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&ex); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if ex["exercise_name"] != "Squat" {
		t.Errorf("exercise_name: got %v, want Squat", ex["exercise_name"])
	}
	if ex["is_optional"] != false {
		t.Errorf("is_optional: got %v, want false", ex["is_optional"])
	}
	if ex["is_bilateral"] != true {
		t.Errorf("is_bilateral: got %v, want true when omitted", ex["is_bilateral"])
	}
}

func TestWorkouts_AddAndUpdateExercise_IsOptional(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "workout_exercises", "workout_supersets", "workouts", "users")
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	workoutID := createTestWorkout(t, pool, userID, "Optional Exercise WRKT")
	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/my-workouts/"+workoutID+"/exercises", token, `{"exercise_name":"Mobility","exercise_type":"set","section":"main","is_optional":true}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST: got %d", resp.StatusCode)
	}
	var ex map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&ex); err != nil {
		t.Fatal(err)
	}
	if ex["is_optional"] != true {
		t.Fatalf("created is_optional=%v", ex["is_optional"])
	}
	resp2 := doRequest(t, "PUT", srv.URL+"/levitate/v1/my-workouts/"+workoutID+"/exercises/"+ex["id"].(string), token, `{"exercise_name":"Mobility","exercise_type":"set","section":"main","is_optional":true}`)
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("PUT: got %d", resp2.StatusCode)
	}
	if err := json.NewDecoder(resp2.Body).Decode(&ex); err != nil {
		t.Fatal(err)
	}
	if ex["is_optional"] != true {
		t.Fatalf("updated is_optional=%v", ex["is_optional"])
	}
}

func TestWorkouts_AddExercise_WrongUser(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "users")

	ownerID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	token := testutil.SignedToken(t, otherID, testSecret)

	workoutID := createTestWorkout(t, pool, ownerID, "Owner Add Ex WRKT")

	body := `{"exercise_name":"Squat","exercise_type":"set","section":"main"}`
	resp := doRequest(t, "POST",
		srv.URL+"/levitate/v1/my-workouts/"+workoutID+"/exercises",
		token, body)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("POST /my-workouts/{id}/exercises (wrong user): got %d, want 404", resp.StatusCode)
	}
}

func TestWorkouts_AddExercise_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "POST",
		srv.URL+"/levitate/v1/my-workouts/00000000-0000-0000-0000-000000000000/exercises",
		"", `{"exercise_name":"Squat"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("POST /my-workouts/{id}/exercises (no token): got %d, want 401", resp.StatusCode)
	}
}

// ─── UpdateExercise ──────────────────────────────────────────────────────────

func TestWorkouts_UpdateExercise(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	workoutID := createTestWorkout(t, pool, userID, "Update Exercise WRKT")
	exerciseID := createTestWorkoutExercise(t, pool, workoutID, "Squat")

	body := `{"exercise_name":"Deadlift","exercise_type":"set","section":"main","is_bilateral":false}`
	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/my-workouts/"+workoutID+"/exercises/"+exerciseID,
		token, body)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /my-workouts/%s/exercises/%s: got %d, want 200", workoutID, exerciseID, resp.StatusCode)
	}
	var ex map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&ex); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if ex["exercise_name"] != "Deadlift" {
		t.Errorf("exercise_name: got %v, want Deadlift", ex["exercise_name"])
	}
	if ex["is_optional"] != false {
		t.Errorf("is_optional: got %v, want false", ex["is_optional"])
	}
	if ex["is_bilateral"] != false {
		t.Errorf("is_bilateral: got %v, want false", ex["is_bilateral"])
	}

	resp2 := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/my-workouts/"+workoutID+"/exercises/"+exerciseID,
		token, `{"exercise_name":"Deadlift","exercise_type":"set","section":"main"}`)
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("PUT without is_bilateral: got %d, want 200", resp2.StatusCode)
	}
	if err := json.NewDecoder(resp2.Body).Decode(&ex); err != nil {
		t.Fatalf("decode omitted is_bilateral update: %v", err)
	}
	if ex["is_bilateral"] != false || ex["laterality"] != "unilateral" {
		t.Errorf("is_bilateral, laterality: got %v, %v, want false, unilateral kept when omitted from full update", ex["is_bilateral"], ex["laterality"])
	}
}

func TestWorkouts_UpdateExercise_RejectsOptionalChoiceMember(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "workout_exercises", "workout_supersets", "workouts", "users")
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	workoutID := createTestWorkout(t, pool, userID, "Optional Choice Member WRKT")
	sectionID := testWorkoutSectionID(t, pool, workoutID, "main")
	var groupID, exerciseID string
	if err := pool.QueryRow(context.Background(), `INSERT INTO workout_supersets (workout_id,name,section,section_id,group_kind) VALUES ($1,'Either','main',$2,'choice') RETURNING id`, workoutID, sectionID).Scan(&groupID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(context.Background(), `INSERT INTO workout_exercises (workout_id,exercise_name,section,section_id,superset_id) VALUES ($1,'Bike','main',$2,$3),($1,'Row','main',$2,$3)`, workoutID, sectionID, groupID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(context.Background(), `INSERT INTO workout_exercises (workout_id,exercise_name,section,section_id,superset_id) VALUES ($1,'Optional','main',$2,$3) RETURNING id`, workoutID, sectionID, groupID).Scan(&exerciseID); err != nil {
		t.Fatal(err)
	}
	resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/my-workouts/"+workoutID+"/exercises/"+exerciseID, token, fmt.Sprintf(`{"exercise_name":"Optional","exercise_type":"set","section":"main","superset_id":%q,"is_optional":true}`, groupID))
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("PUT optional choice member: got %d, want 400", resp.StatusCode)
	}
	var isOptional bool
	if err := pool.QueryRow(context.Background(), `SELECT is_optional FROM workout_exercises WHERE id=$1`, exerciseID).Scan(&isOptional); err != nil {
		t.Fatal(err)
	}
	if isOptional {
		t.Fatal("rejected update changed exercise to optional")
	}
}

func TestWorkouts_UpdateExercise_OmittedSectionPreservesAssignment(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	workoutID := createTestWorkout(t, pool, userID, "Preserve Exercise Section WRKT")

	var sectionID string
	if err := pool.QueryRow(context.Background(), `
		INSERT INTO workout_sections (workout_id, name, sort_order)
		VALUES ($1, 'Finisher', 3) RETURNING id`, workoutID,
	).Scan(&sectionID); err != nil {
		t.Fatalf("create custom section: %v", err)
	}
	var exerciseID string
	if err := pool.QueryRow(context.Background(), `
		INSERT INTO workout_exercises (workout_id, exercise_name, exercise_type, section, section_id)
		VALUES ($1, 'Burpees', 'set', 'finisher', $2) RETURNING id`, workoutID, sectionID,
	).Scan(&exerciseID); err != nil {
		t.Fatalf("create exercise: %v", err)
	}

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/my-workouts/"+workoutID+"/exercises/"+exerciseID,
		token, `{"exercise_name":"Burpees Updated","exercise_type":"set"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT exercise without section: got %d, want 200", resp.StatusCode)
	}
	var ex struct {
		Section   string  `json:"section"`
		SectionID *string `json:"section_id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&ex); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if ex.Section != "finisher" || ex.SectionID == nil || *ex.SectionID != sectionID {
		t.Errorf("section assignment = (%q, %v), want (finisher, %s)", ex.Section, ex.SectionID, sectionID)
	}
}

func TestWorkouts_UpdateExercise_WrongUser(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "users")

	ownerID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	token := testutil.SignedToken(t, otherID, testSecret)

	workoutID := createTestWorkout(t, pool, ownerID, "Owner Update Ex WRKT")
	exerciseID := createTestWorkoutExercise(t, pool, workoutID, "Squat")

	body := `{"exercise_name":"Hacked","exercise_type":"set","section":"main"}`
	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/my-workouts/"+workoutID+"/exercises/"+exerciseID,
		token, body)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("PUT /my-workouts/{id}/exercises/{exId} (wrong user): got %d, want 404", resp.StatusCode)
	}
}

func TestWorkouts_UpdateExercise_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/my-workouts/00000000-0000-0000-0000-000000000000/exercises/00000000-0000-0000-0000-000000000001",
		"", `{"exercise_name":"X","exercise_type":"set","section":"main"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("PUT /my-workouts/{id}/exercises/{exId} (no token): got %d, want 401", resp.StatusCode)
	}
}

// ─── DeleteExercise ──────────────────────────────────────────────────────────

func TestWorkouts_DeleteExercise(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	workoutID := createTestWorkout(t, pool, userID, "Delete Exercise WRKT")
	exerciseID := createTestWorkoutExercise(t, pool, workoutID, "Bench Press")

	resp := doRequest(t, "DELETE",
		srv.URL+"/levitate/v1/my-workouts/"+workoutID+"/exercises/"+exerciseID,
		token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE /my-workouts/%s/exercises/%s: got %d, want 204", workoutID, exerciseID, resp.StatusCode)
	}
}

func TestWorkouts_DeleteExercise_WrongUser(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "users")

	ownerID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	token := testutil.SignedToken(t, otherID, testSecret)

	workoutID := createTestWorkout(t, pool, ownerID, "Owner Delete Ex WRKT")
	exerciseID := createTestWorkoutExercise(t, pool, workoutID, "Squat")

	resp := doRequest(t, "DELETE",
		srv.URL+"/levitate/v1/my-workouts/"+workoutID+"/exercises/"+exerciseID,
		token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("DELETE /my-workouts/{id}/exercises/{exId} (wrong user): got %d, want 404", resp.StatusCode)
	}
}

func TestWorkouts_DeleteExercise_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "DELETE",
		srv.URL+"/levitate/v1/my-workouts/00000000-0000-0000-0000-000000000000/exercises/00000000-0000-0000-0000-000000000001",
		"", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("DELETE /my-workouts/{id}/exercises/{exId} (no token): got %d, want 401", resp.StatusCode)
	}
}

// ─── InterSideRestSec ────────────────────────────────────────────────────────

func TestWorkouts_AddExercise_InterSideRestSec(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	workoutID := createTestWorkout(t, pool, userID, "InterSideRest Add WRKT")

	body := `{"exercise_name":"Curl","exercise_type":"timer","section":"main","is_bilateral":true,"inter_side_rest_sec":20}`
	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/my-workouts/"+workoutID+"/exercises", token, body)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST exercises: got %d, want 201", resp.StatusCode)
	}
	var ex map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&ex); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got, _ := ex["inter_side_rest_sec"].(float64); int(got) != 20 {
		t.Errorf("inter_side_rest_sec: got %v, want 20", ex["inter_side_rest_sec"])
	}
}

func TestWorkouts_UpdateExercise_InterSideRestSec(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	workoutID := createTestWorkout(t, pool, userID, "InterSideRest Update WRKT")
	exerciseID := createTestWorkoutExercise(t, pool, workoutID, "Curl")

	body := `{"exercise_name":"Curl","exercise_type":"timer","section":"main","is_bilateral":true,"inter_side_rest_sec":30}`
	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/my-workouts/"+workoutID+"/exercises/"+exerciseID,
		token, body)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT exercise: got %d, want 200", resp.StatusCode)
	}
	var ex map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&ex); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got, _ := ex["inter_side_rest_sec"].(float64); int(got) != 30 {
		t.Errorf("inter_side_rest_sec: got %v, want 30", ex["inter_side_rest_sec"])
	}
}

func TestWorkouts_UpdateExercise_InterSideRestSec_Nil(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	workoutID := createTestWorkout(t, pool, userID, "InterSideRest Nil WRKT")
	exerciseID := createTestWorkoutExercise(t, pool, workoutID, "Curl")

	body := `{"exercise_name":"Curl","exercise_type":"timer","section":"main","is_bilateral":true}`
	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/my-workouts/"+workoutID+"/exercises/"+exerciseID,
		token, body)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT exercise (no inter_side_rest_sec): got %d, want 200", resp.StatusCode)
	}
	var ex map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&ex); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if v := ex["inter_side_rest_sec"]; v != nil {
		t.Errorf("inter_side_rest_sec: got %v, want nil", v)
	}
}

// ─── ReorderExercises ────────────────────────────────────────────────────────

func TestWorkouts_ReorderExercises(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	workoutID := createTestWorkout(t, pool, userID, "Reorder Workout WRKT")
	ex1 := createTestWorkoutExercise(t, pool, workoutID, "A")
	ex2 := createTestWorkoutExercise(t, pool, workoutID, "B")

	body := fmt.Sprintf(`{"exercise_ids":[%q,%q]}`, ex2, ex1)
	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/my-workouts/"+workoutID+"/exercises/reorder",
		token, body)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /my-workouts/%s/exercises/reorder: got %d, want 200", workoutID, resp.StatusCode)
	}
	var exercises []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&exercises); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(exercises) != 2 {
		t.Errorf("got %d exercises, want 2", len(exercises))
	}
}

func TestWorkouts_ReorderExercises_WrongUser(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "users")

	ownerID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	token := testutil.SignedToken(t, otherID, testSecret)

	workoutID := createTestWorkout(t, pool, ownerID, "Owner Reorder WRKT")
	ex1 := createTestWorkoutExercise(t, pool, workoutID, "A")

	body := fmt.Sprintf(`{"exercise_ids":[%q]}`, ex1)
	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/my-workouts/"+workoutID+"/exercises/reorder",
		token, body)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("PUT /my-workouts/{id}/exercises/reorder (wrong user): got %d, want 404", resp.StatusCode)
	}
}

func TestWorkouts_ReorderExercises_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/my-workouts/00000000-0000-0000-0000-000000000000/exercises/reorder",
		"", `{"exercise_ids":["00000000-0000-0000-0000-000000000001"]}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("PUT /my-workouts/{id}/exercises/reorder (no token): got %d, want 401", resp.StatusCode)
	}
}
