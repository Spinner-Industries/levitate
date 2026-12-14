package handlers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// ─── workout test helpers ────────────────────────────────────────────────────

func testWorkoutSectionID(t *testing.T, db testutil.DBTX, workoutID, name string) string {
	t.Helper()
	if _, err := db.Exec(context.Background(), `
		INSERT INTO workout_sections (workout_id, name, sort_order)
		VALUES ($1, 'Warmup', 0), ($1, 'Main', 1), ($1, 'Cooldown', 2)
		ON CONFLICT (workout_id, lower(name)) DO NOTHING`, workoutID); err != nil {
		t.Fatalf("seed workout sections: %v", err)
	}
	var id string
	if err := db.QueryRow(context.Background(), `SELECT id FROM workout_sections WHERE workout_id=$1 AND lower(name)=lower($2)`, workoutID, name).Scan(&id); err != nil {
		t.Fatalf("find workout section %q: %v", name, err)
	}
	return id
}

func createTestWorkout(t *testing.T, db testutil.DBTX, userID, name string) string {
	t.Helper()
	var id string
	if err := db.QueryRow(context.Background(),
		`INSERT INTO workouts (name, workout_type, created_by, edit_permission)
		 VALUES ($1, 'personalized', $2, 'full') RETURNING id`,
		name, userID,
	).Scan(&id); err != nil {
		t.Fatalf("createTestWorkout(%q): %v", name, err)
	}
	testWorkoutSectionID(t, db, id, "main")
	return id
}

func createTestProfessionalWorkout(t *testing.T, db testutil.DBTX, userID, name string) string {
	t.Helper()
	var id string
	if err := db.QueryRow(context.Background(),
		`INSERT INTO workouts (name, workout_type, created_by, edit_permission)
		 VALUES ($1, 'professional', $2, 'full') RETURNING id`,
		name, userID,
	).Scan(&id); err != nil {
		t.Fatalf("createTestProfessionalWorkout(%q): %v", name, err)
	}
	testWorkoutSectionID(t, db, id, "main")
	return id
}

func createTestWorkoutExercise(t *testing.T, db testutil.DBTX, workoutID, name string) string {
	t.Helper()
	sectionID := testWorkoutSectionID(t, db, workoutID, "main")
	var id string
	if err := db.QueryRow(context.Background(),
		`INSERT INTO workout_exercises (workout_id, exercise_name, exercise_type, section_id)
		 VALUES ($1, $2, 'set', $3) RETURNING id`,
		workoutID, name, sectionID,
	).Scan(&id); err != nil {
		t.Fatalf("createTestWorkoutExercise(%q): %v", name, err)
	}
	return id
}

func TestWorkouts_GetExercisePhoto_RequiresAuthAndHonorsRestriction(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "workout_exercises", "content_access_restrictions", "workouts", "users")
	srv := testutil.NewServer(t, pool, testSecret)

	ownerID := testutil.User(t, pool)
	nonOwnerID := testutil.User(t, pool)
	workoutID := createTestWorkout(t, pool, ownerID, "Restricted Photo Workout WRKT")
	exerciseID := createTestWorkoutExercise(t, pool, workoutID, "Restricted Photo Exercise")

	if _, err := pool.Exec(context.Background(), `UPDATE workout_exercises SET photo=$1 WHERE id=$2`, []byte("photo"), exerciseID); err != nil {
		t.Fatalf("set exercise photo: %v", err)
	}
	if _, err := pool.Exec(context.Background(), `
		INSERT INTO content_access_restrictions (content_type, root_id, owner_user_id, provenance)
		SELECT 'workout', root_id, $1, 'test' FROM workouts WHERE id=$2`, ownerID, workoutID); err != nil {
		t.Fatalf("restrict workout: %v", err)
	}

	url := srv.URL + "/levitate/v1/workout-exercises/" + exerciseID + "/photo"
	// Verification must not bypass the separate owner-only content restriction.
	if _, err := pool.Exec(context.Background(), `INSERT INTO media_reviews (entity_type, entity_id, kind, fingerprint, status, reviewed_by)
		SELECT 'workout_exercise', id, 'photo', encode(sha256(photo), 'hex'), 'owner_created', $2::uuid
		FROM workout_exercises WHERE id=$1`, exerciseID, ownerID); err != nil {
		t.Fatal(err)
	}
	resp := doRequest(t, "GET", url, "", "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET exercise photo (no token): got %d, want 401", resp.StatusCode)
	}

	resp = doRequest(t, "GET", url, testutil.SignedToken(t, nonOwnerID, testSecret), "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("GET restricted exercise photo (non-owner): got %d, want 404", resp.StatusCode)
	}
	resp = doRequest(t, "GET", url, testutil.SignedToken(t, ownerID, testSecret), "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET verified restricted exercise photo (owner): got %d, want 200", resp.StatusCode)
	}
}

// TestWorkouts_GetExercisePhoto_LimitedToVisibleWorkouts verifies another
// user's personal workout photo is not served to whoever holds the exercise id,
// while a professional workout's photo and one in the caller's library are.
func TestWorkouts_GetExercisePhoto_LimitedToVisibleWorkouts(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "user_workout_library", "media_reviews", "workout_exercises", "workouts", "users")
	srv := testutil.NewServer(t, pool, testSecret)

	ownerID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	ownerToken := testutil.SignedToken(t, ownerID, testSecret)
	otherToken := testutil.SignedToken(t, otherID, testSecret)

	withPhoto := func(workoutID string) string {
		t.Helper()
		exerciseID := createTestWorkoutExercise(t, pool, workoutID, "Photo Exercise")
		if _, err := pool.Exec(context.Background(), `UPDATE workout_exercises SET photo=$1 WHERE id=$2`, []byte("photo"), exerciseID); err != nil {
			t.Fatalf("set exercise photo: %v", err)
		}
		if _, err := pool.Exec(context.Background(), `INSERT INTO media_reviews (entity_type, entity_id, kind, fingerprint, status, reviewed_by)
			SELECT 'workout_exercise', id, 'photo', encode(sha256(photo), 'hex'), 'owner_created', $2::uuid
			FROM workout_exercises WHERE id=$1`, exerciseID, ownerID); err != nil {
			t.Fatalf("verify exercise photo: %v", err)
		}
		return exerciseID
	}
	get := func(exerciseID, token string, want int) {
		t.Helper()
		resp := doRequest(t, "GET", srv.URL+"/levitate/v1/workout-exercises/"+exerciseID+"/photo", token, "")
		resp.Body.Close()
		if resp.StatusCode != want {
			t.Fatalf("GET exercise %s photo: got %d, want %d", exerciseID, resp.StatusCode, want)
		}
	}

	personalID := createTestWorkout(t, pool, ownerID, "Personal Photo Workout WRKT")
	personal := withPhoto(personalID)
	professional := withPhoto(createTestProfessionalWorkout(t, pool, ownerID, "Professional Photo Workout WRKT"))

	get(personal, ownerToken, http.StatusOK)
	get(personal, otherToken, http.StatusNotFound)
	get(professional, otherToken, http.StatusOK)
	get("00000000-0000-0000-0000-000000000000", ownerToken, http.StatusNotFound)

	if _, err := pool.Exec(context.Background(), `INSERT INTO user_workout_library (user_id, workout_root_id)
		SELECT $1, root_id FROM workouts WHERE id=$2`, otherID, personalID); err != nil {
		t.Fatalf("add to library: %v", err)
	}
	get(personal, otherToken, http.StatusOK)
}

// TestWorkouts_MyGet verifies the happy-path: GET /my-workouts/{id} returns 200
// and the workout JSON for the owning user.
// A professional workout created through POST /my-workouts is pending review:
// GET /workouts/{id} serves it to its author and to no one else.
func TestWorkouts_Get_PendingProfessionalOwnerOnly(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "users")

	authorID := testutil.User(t, pool)
	authorToken := testutil.SignedToken(t, authorID, testSecret)
	otherToken := testutil.SignedToken(t, testutil.User(t, pool), testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/my-workouts", authorToken, `{"name":"Unreviewed WRKT","workout_type":"professional"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /my-workouts: got %d, want 201", resp.StatusCode)
	}
	var created struct {
		ID            string `json:"id"`
		CatalogStatus string `json:"catalog_status"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&created); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if created.CatalogStatus != "pending" {
		t.Fatalf("catalog_status: got %q, want pending", created.CatalogStatus)
	}
	createTestWorkoutExercise(t, pool, created.ID, "Unreviewed Exercise WRKT")

	other := doRequest(t, "GET", srv.URL+"/levitate/v1/workouts/"+created.ID, otherToken, "")
	other.Body.Close()
	if other.StatusCode != http.StatusNotFound {
		t.Errorf("GET /workouts/%s (other user): got %d, want 404", created.ID, other.StatusCode)
	}
	author := doRequest(t, "GET", srv.URL+"/levitate/v1/workouts/"+created.ID, authorToken, "")
	author.Body.Close()
	if author.StatusCode != http.StatusOK {
		t.Errorf("GET /workouts/%s (author): got %d, want 200", created.ID, author.StatusCode)
	}

	if _, err := pool.Exec(context.Background(), `UPDATE workouts SET catalog_status='approved' WHERE id=$1`, created.ID); err != nil {
		t.Fatal(err)
	}
	approved := doRequest(t, "GET", srv.URL+"/levitate/v1/workouts/"+created.ID, otherToken, "")
	approved.Body.Close()
	if approved.StatusCode != http.StatusOK {
		t.Errorf("GET /workouts/%s (other user, approved): got %d, want 200", created.ID, approved.StatusCode)
	}
}

func TestWorkouts_Get_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "workout_exercises", "workout_supersets", "workouts", "users")

	workoutID := createTestProfessionalWorkout(t, pool, testutil.User(t, pool), "Listed WRKT")
	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/workouts/"+workoutID, "", "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("GET /workouts/%s (no token): got %d, want 401", workoutID, resp.StatusCode)
	}
}

func TestWorkouts_MyGet(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	workoutID := createTestWorkout(t, pool, userID, "My Get Workout WRKT")

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/my-workouts/"+workoutID, token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /my-workouts/%s: got %d, want 200", workoutID, resp.StatusCode)
	}
	var detail map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&detail); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if detail["id"] != workoutID {
		t.Errorf("id: got %v, want %q", detail["id"], workoutID)
	}
	if detail["name"] != "My Get Workout WRKT" {
		t.Errorf("name: got %v, want My Get Workout WRKT", detail["name"])
	}
}

// TestWorkouts_MyGet_CatalogExerciseID verifies that GET /my-workouts/{id} returns
// catalog_exercise_id for exercises that have a matching entry in the exercises table.
func TestWorkouts_MyGet_CatalogExerciseID(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "workout_exercises", "workouts", "exercises", "users")

	ctx := context.Background()
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	// Insert a catalog exercise
	var exerciseID string
	if err := pool.QueryRow(ctx,
		`INSERT INTO exercises (name, movement_name) VALUES ('Catalog Squat', 'Squat') RETURNING id`,
	).Scan(&exerciseID); err != nil {
		t.Fatalf("insert exercise: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM exercises WHERE id=$1`, exerciseID)
	})

	// Create a workout owned by the user
	var workoutID string
	if err := pool.QueryRow(ctx,
		`INSERT INTO workouts (name, workout_type, created_by, edit_permission)
		 VALUES ('Test Workout', 'personalized', $1, 'full') RETURNING id`,
		userID,
	).Scan(&workoutID); err != nil {
		t.Fatalf("insert workout: %v", err)
	}
	mainSectionID := testWorkoutSectionID(t, pool, workoutID, "Main")

	// Insert a workout exercise with the same name as the catalog exercise
	if _, err := pool.Exec(ctx,
		`INSERT INTO workout_exercises (workout_id, exercise_name, exercise_type, section_id)
		 VALUES ($1, 'Catalog Squat', 'set', $2)`,
		workoutID, mainSectionID,
	); err != nil {
		t.Fatalf("insert workout_exercise: %v", err)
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
		t.Fatal("expected at least one exercise in response")
	}

	ex, ok := exercises[0].(map[string]any)
	if !ok {
		t.Fatal("exercise is not an object")
	}

	catalogID, ok := ex["catalog_exercise_id"].(string)
	if !ok || catalogID == "" {
		t.Errorf("catalog_exercise_id: got %v, want %q", ex["catalog_exercise_id"], exerciseID)
	}
	if catalogID != exerciseID {
		t.Errorf("catalog_exercise_id: got %q, want %q", catalogID, exerciseID)
	}
}

// TestWorkouts_MyGet_CatalogExerciseID_MatchesImplement verifies that when two
// catalog exercises share a name ("Row" with dumbbells, "Row" with a barbell), a
// workout exercise links to the one whose implement matches its own.
func TestWorkouts_MyGet_CatalogExerciseID_MatchesImplement(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "workout_exercises", "workouts", "exercises", "users")

	ctx := context.Background()
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	ids := map[string]string{}
	for _, wt := range []string{"barbell", "dumbbell"} {
		var id string
		if err := pool.QueryRow(ctx,
			`INSERT INTO exercises (name, movement_name, resistance_type, weight_type)
			 VALUES ('Row', 'Horizontal Pull', 'weight', $1) RETURNING id`, wt,
		).Scan(&id); err != nil {
			t.Fatalf("insert %s row: %v", wt, err)
		}
		ids[wt] = id
	}

	var workoutID string
	if err := pool.QueryRow(ctx,
		`INSERT INTO workouts (name, workout_type, created_by, edit_permission)
		 VALUES ('Test Workout', 'personalized', $1, 'full') RETURNING id`,
		userID,
	).Scan(&workoutID); err != nil {
		t.Fatalf("insert workout: %v", err)
	}
	mainSectionID := testWorkoutSectionID(t, pool, workoutID, "Main")

	if _, err := pool.Exec(ctx,
		`INSERT INTO workout_exercises (workout_id, exercise_name, exercise_type, section_id, resistance_type, weight_type)
		 VALUES ($1, 'Row', 'set', $2, 'weight', 'dumbbell')`,
		workoutID, mainSectionID,
	); err != nil {
		t.Fatalf("insert workout_exercise: %v", err)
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
		t.Fatal("expected at least one exercise in response")
	}
	ex := exercises[0].(map[string]any)
	if got := ex["catalog_exercise_id"]; got != ids["dumbbell"] {
		t.Errorf("catalog_exercise_id: got %v, want the dumbbell row %q", got, ids["dumbbell"])
	}
}

// TestWorkouts_MyGet_CatalogExerciseID_Null verifies that catalog_exercise_id is null
// for exercises with no matching catalog entry.
func TestWorkouts_MyGet_CatalogExerciseID_Null(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "workout_exercises", "workouts", "exercises", "users")

	ctx := context.Background()
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	var workoutID string
	if err := pool.QueryRow(ctx,
		`INSERT INTO workouts (name, workout_type, created_by, edit_permission)
		 VALUES ('Test Workout', 'personalized', $1, 'full') RETURNING id`,
		userID,
	).Scan(&workoutID); err != nil {
		t.Fatalf("insert workout: %v", err)
	}
	mainSectionID := testWorkoutSectionID(t, pool, workoutID, "Main")

	if _, err := pool.Exec(ctx,
		`INSERT INTO workout_exercises (workout_id, exercise_name, exercise_type, section_id)
		 VALUES ($1, 'No Such Catalog Exercise', 'set', $2)`,
		workoutID, mainSectionID,
	); err != nil {
		t.Fatalf("insert workout_exercise: %v", err)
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
		t.Fatal("expected at least one exercise in response")
	}

	ex := exercises[0].(map[string]any)
	if catalogID, exists := ex["catalog_exercise_id"]; exists && catalogID != nil {
		t.Errorf("expected catalog_exercise_id to be null, got %v", catalogID)
	}
}

// TestWorkouts_MyGet_Unauthorized verifies that unauthenticated requests are rejected.
func TestWorkouts_MyGet_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET",
		srv.URL+"/levitate/v1/my-workouts/00000000-0000-0000-0000-000000000000", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /my-workouts/{id} without token: got %d, want 401", resp.StatusCode)
	}
}

// TestWorkouts_MyGet_WrongUser verifies that fetching another user's workout returns 404.
func TestWorkouts_MyGet_WrongUser(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "users")

	ownerID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	token := testutil.SignedToken(t, otherID, testSecret)

	workoutID := createTestWorkout(t, pool, ownerID, "Owner Workout WRKT")

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/my-workouts/"+workoutID, token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("GET /my-workouts/{id} (wrong user): got %d, want 404", resp.StatusCode)
	}
}

// ─── Enrollment-gated access ─────────────────────────────────────────────────

func createTestScheduledWorkout(t *testing.T, db testutil.DBTX, userID, workoutID string) string {
	t.Helper()
	var id string
	if err := db.QueryRow(context.Background(),
		`INSERT INTO scheduled_workouts (user_id, workout_id, date)
		 VALUES ($1, $2, CURRENT_DATE) RETURNING id`,
		userID, workoutID,
	).Scan(&id); err != nil {
		t.Fatalf("createTestScheduledWorkout: %v", err)
	}
	return id
}

// TestWorkouts_MyGet_ScheduledGrant verifies that a client can read a coach's
// workout via /my-workouts/{id} once it has been scheduled for them.
func TestWorkouts_MyGet_ScheduledGrant(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "scheduled_workouts", "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "coach_client_relationships", "user_profiles", "users")

	coachID := testutil.UserWithProfile(t, pool, "user")
	clientID := testutil.UserWithProfile(t, pool, "user")
	clientToken := testutil.SignedToken(t, clientID, testSecret)
	seedActiveCCR(t, pool, coachID, clientID)

	workoutID := createTestWorkout(t, pool, coachID, "Coach Workout Grant")
	createTestScheduledWorkout(t, pool, clientID, workoutID)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/my-workouts/"+workoutID, clientToken, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("scheduled client GET /my-workouts/%s: got %d, want 200", workoutID, resp.StatusCode)
	}
	var detail map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&detail); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if detail["id"] != workoutID {
		t.Errorf("id: got %v, want %q", detail["id"], workoutID)
	}
}

// TestWorkouts_MyGet_NotScheduled verifies that a client cannot read a coach's
// workout that has not been scheduled for them (returns 404).
func TestWorkouts_MyGet_NotScheduled(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "scheduled_workouts", "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "users")

	coachID := testutil.User(t, pool)
	clientID := testutil.User(t, pool)
	clientToken := testutil.SignedToken(t, clientID, testSecret)

	workoutID := createTestWorkout(t, pool, coachID, "Coach Workout Not Scheduled")

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/my-workouts/"+workoutID, clientToken, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("non-scheduled client GET /my-workouts/%s: got %d, want 404", workoutID, resp.StatusCode)
	}
}

// TestWorkouts_MyGet_ScheduledDeleted verifies that after the scheduled_workouts row
// is removed, the client can no longer read the workout (returns 404).
func TestWorkouts_MyGet_ScheduledDeleted(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "scheduled_workouts", "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "coach_client_relationships", "user_profiles", "users")

	coachID := testutil.UserWithProfile(t, pool, "user")
	clientID := testutil.UserWithProfile(t, pool, "user")
	clientToken := testutil.SignedToken(t, clientID, testSecret)
	seedActiveCCR(t, pool, coachID, clientID)

	workoutID := createTestWorkout(t, pool, coachID, "Coach Workout Delete Schedule")
	scheduledID := createTestScheduledWorkout(t, pool, clientID, workoutID)

	resp1 := doRequest(t, "GET", srv.URL+"/levitate/v1/my-workouts/"+workoutID, clientToken, "")
	resp1.Body.Close()
	if resp1.StatusCode != http.StatusOK {
		t.Fatalf("before delete: got %d, want 200", resp1.StatusCode)
	}

	if _, err := pool.Exec(context.Background(), `DELETE FROM scheduled_workouts WHERE id=$1`, scheduledID); err != nil {
		t.Fatalf("delete scheduled_workout: %v", err)
	}

	resp2 := doRequest(t, "GET", srv.URL+"/levitate/v1/my-workouts/"+workoutID, clientToken, "")
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusNotFound {
		t.Fatalf("after delete: got %d, want 404", resp2.StatusCode)
	}
}

// TestWorkouts_MyGet_StrayScheduledRowRefused verifies that a scheduled row
// naming another user's workout, when that user is not the caller's coach,
// grants neither read nor clone (404).
func TestWorkouts_MyGet_StrayScheduledRowRefused(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "scheduled_workouts", "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "users")

	ownerID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	otherToken := testutil.SignedToken(t, otherID, testSecret)

	workoutID := createTestWorkout(t, pool, ownerID, "Private Workout Stray Row")
	createTestScheduledWorkout(t, pool, otherID, workoutID)

	for _, req := range []struct{ method, path string }{
		{"GET", "/levitate/v1/my-workouts/" + workoutID},
		{"POST", "/levitate/v1/my-workouts/" + workoutID + "/clone"},
		{"POST", "/levitate/v1/workouts/" + workoutID + "/clone"},
	} {
		resp := doRequest(t, req.method, srv.URL+req.path, otherToken, "")
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("%s %s with a stray scheduled row: got %d, want 404", req.method, req.path, resp.StatusCode)
		}
	}
}

// TestWorkouts_MyList_SharedWorkoutNotListed verifies that a workout shared with
// the caller via scheduled_workouts is NOT returned by /my-workouts — the caller
// doesn't own it, so it belongs only in their schedule. Access to its detail is
// still granted via /my-workouts/{id} (TestWorkouts_MyGet_ScheduledGrant).
func TestWorkouts_MyList_SharedWorkoutNotListed(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "scheduled_workouts", "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "users")

	coachID := testutil.User(t, pool)
	clientID := testutil.User(t, pool)
	clientToken := testutil.SignedToken(t, clientID, testSecret)

	coachWorkoutID := createTestWorkout(t, pool, coachID, "Coach Shared Workout List")
	ownWorkoutID := createTestWorkout(t, pool, clientID, "Client Own Workout List")
	createTestScheduledWorkout(t, pool, clientID, coachWorkoutID)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/my-workouts", clientToken, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /my-workouts: got %d, want 200", resp.StatusCode)
	}
	var workouts []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&workouts); err != nil {
		t.Fatalf("decode: %v", err)
	}

	ids := make(map[string]bool)
	for _, w := range workouts {
		ids[w["id"].(string)] = true
	}
	if !ids[ownWorkoutID] {
		t.Errorf("expected own workout %s in list", ownWorkoutID)
	}
	if ids[coachWorkoutID] {
		t.Errorf("shared workout %s should NOT be in /my-workouts", coachWorkoutID)
	}
}
