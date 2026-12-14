package handlers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// ─── MyList ───────────────────────────────────────────────────────────────────

func TestWorkouts_MyList(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	createTestWorkout(t, pool, userID, "My Test Workout WRKT")

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/my-workouts", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /my-workouts: got %d, want 200", resp.StatusCode)
	}
	var workouts []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&workouts); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(workouts) != 1 {
		t.Errorf("got %d workouts, want 1", len(workouts))
	}
}

func TestWorkouts_MyList_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/my-workouts", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /my-workouts (no token): got %d, want 401", resp.StatusCode)
	}
}

// ─── MyCreate ────────────────────────────────────────────────────────────────

func TestWorkouts_MyCreate(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/my-workouts", token, `{"name":"New Workout WRKT"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /my-workouts: got %d, want 201", resp.StatusCode)
	}
	var w map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&w); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if w["name"] != "New Workout WRKT" {
		t.Errorf("name: got %v, want New Workout WRKT", w["name"])
	}
}

func TestWorkouts_MyCreate_MissingName(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/my-workouts", token, `{"name":""}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("POST /my-workouts (empty name): got %d, want 400", resp.StatusCode)
	}
}

func TestWorkouts_MyCreate_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/my-workouts", "", `{"name":"X"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("POST /my-workouts (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestWorkouts_MyCreate_ProfessionalStartsPending(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "user_entitlements", "users")

	userID := levelUser(t, pool, "coaching", "4")
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/my-workouts", token,
		`{"name":"Pending Pro Workout WRKT","workout_type":"professional"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /my-workouts (professional): got %d, want 201", resp.StatusCode)
	}
	var w map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&w); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if w["catalog_status"] != "pending" {
		t.Errorf("catalog_status: got %v, want pending", w["catalog_status"])
	}
}

func TestWorkouts_List_ExcludesPending(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	// Insert an approved workout (visible) and a pending one (hidden) via raw SQL.
	var approvedID string
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO workouts (name, workout_type, created_by, edit_permission, catalog_status)
		 VALUES ('Approved Pro WRKT', 'professional', $1, 'full', 'approved') RETURNING id`,
		userID,
	).Scan(&approvedID); err != nil {
		t.Fatalf("insert approved workout: %v", err)
	}
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO workouts (name, workout_type, created_by, edit_permission, catalog_status)
		 VALUES ('Pending Pro WRKT', 'professional', $1, 'full', 'pending') RETURNING id`,
		userID,
	).Scan(new(string)); err != nil {
		t.Fatalf("insert pending workout: %v", err)
	}

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/workouts", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /workouts: got %d, want 200", resp.StatusCode)
	}
	var workouts []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&workouts); err != nil {
		t.Fatalf("decode: %v", err)
	}
	for _, w := range workouts {
		if w["name"] == "Pending Pro WRKT" {
			t.Errorf("GET /workouts returned pending workout — should be excluded")
		}
	}
	found := false
	for _, w := range workouts {
		if w["id"] == approvedID {
			found = true
		}
	}
	if !found {
		t.Errorf("GET /workouts did not return approved workout %s", approvedID)
	}
}

// ─── MyUpdate ────────────────────────────────────────────────────────────────

func TestWorkouts_MyUpdate(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	workoutID := createTestWorkout(t, pool, userID, "Original Name WRKT")

	resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/my-workouts/"+workoutID, token, `{"name":"Updated Name WRKT"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /my-workouts/%s: got %d, want 200", workoutID, resp.StatusCode)
	}
	var w map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&w); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if w["name"] != "Updated Name WRKT" {
		t.Errorf("name: got %v, want Updated Name WRKT", w["name"])
	}
}

// TestWorkouts_MyUpdate_ZeroRestDuration is the regression test for #750: a
// default_rest_duration of 0 ("no rest between sets") must persist rather than
// being silently coerced back to the 60s default.
func TestWorkouts_MyUpdate_ZeroRestDuration(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	workoutID := createTestWorkout(t, pool, userID, "Zero Rest WRKT")

	resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/my-workouts/"+workoutID, token,
		`{"name":"Zero Rest WRKT","default_rest_duration":0}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /my-workouts/%s: got %d, want 200", workoutID, resp.StatusCode)
	}
	var w map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&w); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got := w["default_rest_duration"]; got != float64(0) {
		t.Errorf("default_rest_duration in response: got %v, want 0", got)
	}

	// Re-fetch so we prove it was persisted, not just echoed back.
	get := doRequest(t, "GET", srv.URL+"/levitate/v1/my-workouts/"+w["id"].(string), token, "")
	defer get.Body.Close()
	var detail map[string]any
	if err := json.NewDecoder(get.Body).Decode(&detail); err != nil {
		t.Fatalf("decode detail: %v", err)
	}
	if got := detail["default_rest_duration"]; got != float64(0) {
		t.Errorf("persisted default_rest_duration: got %v, want 0", got)
	}
}

// TestWorkouts_MyUpdate_OmittedRestDuration pins the defaulting behaviour that
// the #750 fix must preserve: an absent field still yields 60.
func TestWorkouts_MyUpdate_OmittedRestDuration(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	workoutID := createTestWorkout(t, pool, userID, "Omitted Rest WRKT")

	resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/my-workouts/"+workoutID, token,
		`{"name":"Omitted Rest WRKT"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /my-workouts/%s: got %d, want 200", workoutID, resp.StatusCode)
	}
	var w map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&w); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got := w["default_rest_duration"]; got != float64(60) {
		t.Errorf("default_rest_duration: got %v, want 60", got)
	}
}

// TestWorkouts_MyUpdate_NegativeRestDuration verifies a negative value is
// rejected rather than reaching the DB.
func TestWorkouts_MyUpdate_NegativeRestDuration(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	workoutID := createTestWorkout(t, pool, userID, "Negative Rest WRKT")

	resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/my-workouts/"+workoutID, token,
		`{"name":"Negative Rest WRKT","default_rest_duration":-5}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("PUT with negative rest: got %d, want 400", resp.StatusCode)
	}
}

// TestWorkouts_MyCreate_ZeroRestDuration covers the create path, which shared
// the same coercion bug as MyUpdate (#750).
func TestWorkouts_MyCreate_ZeroRestDuration(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/my-workouts", token,
		`{"name":"Created Zero Rest WRKT","default_rest_duration":0}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /my-workouts: got %d, want 201", resp.StatusCode)
	}
	var w map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&w); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got := w["default_rest_duration"]; got != float64(0) {
		t.Errorf("default_rest_duration: got %v, want 0", got)
	}
}

func TestWorkouts_MyUpdate_WrongUser(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "users")

	ownerID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	token := testutil.SignedToken(t, otherID, testSecret)

	workoutID := createTestWorkout(t, pool, ownerID, "Owner Workout WRKT2")

	resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/my-workouts/"+workoutID, token, `{"name":"Hacked"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("PUT /my-workouts/{id} (wrong user): got %d, want 404", resp.StatusCode)
	}
}

func TestWorkouts_MyUpdate_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/my-workouts/00000000-0000-0000-0000-000000000000",
		"", `{"name":"X"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("PUT /my-workouts/{id} (no token): got %d, want 401", resp.StatusCode)
	}
}

// ─── MyDelete ────────────────────────────────────────────────────────────────

func TestWorkouts_MyDelete(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	workoutID := createTestWorkout(t, pool, userID, "Delete Me WRKT")

	resp := doRequest(t, "DELETE", srv.URL+"/levitate/v1/my-workouts/"+workoutID, token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE /my-workouts/%s: got %d, want 204", workoutID, resp.StatusCode)
	}
}

func TestWorkouts_MyDelete_WrongUser(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "users")

	ownerID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	token := testutil.SignedToken(t, otherID, testSecret)

	workoutID := createTestWorkout(t, pool, ownerID, "Owner Delete WRKT")

	resp := doRequest(t, "DELETE", srv.URL+"/levitate/v1/my-workouts/"+workoutID, token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("DELETE /my-workouts/{id} (wrong user): got %d, want 404", resp.StatusCode)
	}
}

func TestWorkouts_MyDelete_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "DELETE",
		srv.URL+"/levitate/v1/my-workouts/00000000-0000-0000-0000-000000000000", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("DELETE /my-workouts/{id} (no token): got %d, want 401", resp.StatusCode)
	}
}
