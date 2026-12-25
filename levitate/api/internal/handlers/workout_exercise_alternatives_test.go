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

// ─── Linked alternatives (#156) ──────────────────────────────────────────────

// createTestExercise inserts an exercise of movementID and returns its ID.
func createTestExercise(t *testing.T, db testutil.DBTX, movementID, name, weightType string, createdBy *string) string {
	t.Helper()
	var id string
	if err := db.QueryRow(context.Background(),
		`INSERT INTO exercises (name, movement_id, resistance_type, weight_type, is_custom, catalog_status, created_by)
		 VALUES ($1, $2, 'weight', $3, $4::uuid IS NOT NULL, CASE WHEN $4::uuid IS NULL THEN 'approved' ELSE 'private' END, $4::uuid)
		 RETURNING id`,
		name, movementID, weightType, createdBy,
	).Scan(&id); err != nil {
		t.Fatalf("createTestExercise(%q): %v", name, err)
	}
	return id
}

func TestWorkouts_SetAlternatives_LinkedExercises(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool,
		"workout_exercise_alternatives", "workout_exercise_sets",
		"workout_exercises", "workout_supersets", "workouts", "exercises", "movements", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	workoutID := createTestWorkout(t, pool, userID, "Linked Alternatives WRKT")
	exerciseID := createTestWorkoutExercise(t, pool, workoutID, "Barbell Bench Press")
	movementID := createTestMovement(t, pool, "Bench Press Linked")
	barbellID := createTestExercise(t, pool, movementID, "Close-Grip Bench Press", "barbell", nil)
	dumbbellID := createTestExercise(t, pool, movementID, "Dumbbell Bench Press", "dumbbell", nil)

	// Two alternatives share the movement; each takes its exercise's name.
	resp := doRequest(t, "PUT",
		fmt.Sprintf("%s/levitate/v1/my-workouts/%s/exercises/%s/alternatives", srv.URL, workoutID, exerciseID),
		token, fmt.Sprintf(`{"alternatives":[{"exercise_id":%q,"sort_order":0},{"exercise_id":%q,"sort_order":1}]}`, barbellID, dumbbellID))
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT linked alternatives: got %d, want 200", resp.StatusCode)
	}

	resp = doRequest(t, "GET", srv.URL+"/levitate/v1/my-workouts/"+workoutID, token, "")
	defer resp.Body.Close()
	var detail struct {
		Exercises []struct {
			Alternatives []struct {
				MovementID   string  `json:"movement_id"`
				MovementName string  `json:"movement_name"`
				ExerciseID   *string `json:"exercise_id"`
				Exercise     *struct {
					ExerciseID    string `json:"exercise_id"`
					EquipmentType string `json:"equipment_type"`
					Laterality    string `json:"laterality"`
				} `json:"exercise"`
			} `json:"alternatives"`
		} `json:"exercises"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&detail); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(detail.Exercises) != 1 || len(detail.Exercises[0].Alternatives) != 2 {
		t.Fatalf("got %+v, want one exercise with two alternatives", detail.Exercises)
	}
	for i, want := range []struct{ id, name, equipment string }{
		{barbellID, "Close-Grip Bench Press", "barbell"},
		{dumbbellID, "Dumbbell Bench Press", "dumbbell"},
	} {
		alt := detail.Exercises[0].Alternatives[i]
		if alt.MovementID != movementID || alt.MovementName != want.name || alt.ExerciseID == nil || *alt.ExerciseID != want.id {
			t.Errorf("alternatives[%d] = %s %q %v, want %s %q %s", i, alt.MovementID, alt.MovementName, alt.ExerciseID, movementID, want.name, want.id)
		}
		if alt.Exercise == nil || alt.Exercise.ExerciseID != want.id || alt.Exercise.EquipmentType != want.equipment || alt.Exercise.Laterality != "bilateral" {
			t.Errorf("alternatives[%d].exercise = %+v, want %s on %s", i, alt.Exercise, want.id, want.equipment)
		}
	}
}

func TestWorkouts_LinkedAlternative_RejectsAnExerciseTheUserCannotSee(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool,
		"workout_exercise_alternatives", "workout_exercise_sets",
		"workout_exercises", "workout_supersets", "workouts", "exercises", "movements", "users")

	userID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	workoutID := createTestWorkout(t, pool, userID, "Hidden Alternative WRKT")
	exerciseID := createTestWorkoutExercise(t, pool, workoutID, "Bench Press")
	movementID := createTestMovement(t, pool, "Bench Press Hidden")
	privateID := createTestExercise(t, pool, movementID, "Someone Else's Press", "dumbbell", &otherID)
	body := fmt.Sprintf(`{"alternatives":[{"exercise_id":%q,"sort_order":0}]}`, privateID)

	resp := doRequest(t, "PUT",
		fmt.Sprintf("%s/levitate/v1/my-workouts/%s/exercises/%s/alternatives", srv.URL, workoutID, exerciseID),
		token, body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("PUT another user's exercise: got %d, want 422", resp.StatusCode)
	}

	// Adding an exercise with it is refused before the exercise is created.
	resp = doRequest(t, "POST",
		fmt.Sprintf("%s/levitate/v1/my-workouts/%s/exercises", srv.URL, workoutID),
		token, fmt.Sprintf(`{"exercise_name":"Incline Press","exercise_type":"set","section":"main",
			"alternatives":[{"exercise_id":%q,"sort_order":0}]}`, privateID))
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("POST exercise with another user's exercise: got %d, want 422", resp.StatusCode)
	}
	var count int
	if err := pool.QueryRow(context.Background(),
		`SELECT count(*) FROM workout_exercises WHERE workout_id=$1`, workoutID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Errorf("workout has %d exercises, want the refused one not created", count)
	}
}

func TestWorkouts_UpdateExercise_RejectsAnAlternativeBeforeSavingTheEdit(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool,
		"workout_exercise_alternatives", "workout_exercise_sets",
		"workout_exercises", "workout_supersets", "workouts", "exercises", "movements", "users")

	userID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	workoutID := createTestWorkout(t, pool, userID, "Update Hidden Alternative WRKT")
	exerciseID := createTestWorkoutExercise(t, pool, workoutID, "Bench Press")
	movementID := createTestMovement(t, pool, "Bench Press Update Hidden")
	privateID := createTestExercise(t, pool, movementID, "Someone Else's Update Press", "dumbbell", &otherID)

	for name, alternatives := range map[string]string{
		"another user's exercise": fmt.Sprintf(`[{"exercise_id":%q,"sort_order":0}]`, privateID),
		"no movement or exercise": `[{"movement_name":"Floor Press","sort_order":0}]`,
	} {
		resp := doRequest(t, "PUT",
			fmt.Sprintf("%s/levitate/v1/my-workouts/%s/exercises/%s", srv.URL, workoutID, exerciseID),
			token, fmt.Sprintf(`{"exercise_name":"Renamed Press","exercise_type":"set","section":"main","alternatives":%s}`, alternatives))
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnprocessableEntity {
			t.Errorf("%s: PUT exercise got %d, want 422", name, resp.StatusCode)
		}
		var exerciseName string
		if err := pool.QueryRow(context.Background(),
			`SELECT exercise_name FROM workout_exercises WHERE id=$1`, exerciseID).Scan(&exerciseName); err != nil {
			t.Fatal(err)
		}
		if exerciseName != "Bench Press" {
			t.Errorf("%s: exercise_name = %q, want the refused edit not saved", name, exerciseName)
		}
	}
}

// #195: the workout editor saves its alternatives with the exercise's own
// PUT, as the app sends it (the movement and name from the pick, and the
// exercise_id). The response and the next read both carry the link, so a
// reopened editor lists the alternative by its exercise.
func TestWorkouts_UpdateExercise_KeepsALinkedAlternative(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool,
		"workout_exercise_alternatives", "workout_exercise_sets",
		"workout_exercises", "workout_supersets", "workouts", "exercises", "movements", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	workoutID := createTestWorkout(t, pool, userID, "Editor Linked Alternative WRKT")
	exerciseID := createTestWorkoutExercise(t, pool, workoutID, "Back Squat")
	movementID := createTestMovement(t, pool, "Horizontal Press Editor")
	dumbbellID := createTestExercise(t, pool, movementID, "Bench Press", "dumbbell", nil)

	type linked struct {
		Alternatives []struct {
			MovementName string  `json:"movement_name"`
			ExerciseID   *string `json:"exercise_id"`
			Exercise     *struct {
				ExerciseID    string `json:"exercise_id"`
				EquipmentType string `json:"equipment_type"`
			} `json:"exercise"`
		} `json:"alternatives"`
	}
	check := func(source string, got linked) {
		t.Helper()
		if len(got.Alternatives) != 1 {
			t.Fatalf("%s: got %d alternatives, want 1", source, len(got.Alternatives))
		}
		alt := got.Alternatives[0]
		if alt.MovementName != "Bench Press" || alt.ExerciseID == nil || *alt.ExerciseID != dumbbellID {
			t.Errorf("%s: alternative = %q %v, want Bench Press linked to %s", source, alt.MovementName, alt.ExerciseID, dumbbellID)
		}
		if alt.Exercise == nil || alt.Exercise.ExerciseID != dumbbellID || alt.Exercise.EquipmentType != "dumbbell" {
			t.Errorf("%s: exercise = %+v, want %s on dumbbell", source, alt.Exercise, dumbbellID)
		}
	}

	resp := doRequest(t, "PUT",
		fmt.Sprintf("%s/levitate/v1/my-workouts/%s/exercises/%s", srv.URL, workoutID, exerciseID),
		token, fmt.Sprintf(`{"movement_id":null,"movement_name":"Back Squat","exercise_name":"Back Squat",
			"exercise_type":"set","section":"main","suggested_sets":3,"suggested_reps":5,
			"resistance_type":"weight","weight_type":"barbell","laterality":"bilateral","is_bilateral":true,
			"is_optional":false,
			"alternatives":[{"movement_id":%q,"movement_name":"Bench Press","sort_order":0,"exercise_id":%q}]}`,
			movementID, dumbbellID))
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT exercise: got %d, want 200", resp.StatusCode)
	}
	var saved linked
	if err := json.NewDecoder(resp.Body).Decode(&saved); err != nil {
		t.Fatalf("decode PUT: %v", err)
	}
	check("PUT response", saved)

	resp = doRequest(t, "GET", srv.URL+"/levitate/v1/my-workouts/"+workoutID, token, "")
	defer resp.Body.Close()
	var detail struct {
		Exercises []linked `json:"exercises"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&detail); err != nil {
		t.Fatalf("decode GET: %v", err)
	}
	if len(detail.Exercises) != 1 {
		t.Fatalf("got %d exercises, want 1", len(detail.Exercises))
	}
	check("GET workout", detail.Exercises[0])
}
