package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// ─── List (marketplace) ──────────────────────────────────────────────────────

func TestWorkouts_List(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	createTestProfessionalWorkout(t, pool, userID, "Pro Workout WRKT")

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/workouts", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /workouts: got %d, want 200", resp.StatusCode)
	}
	var workouts []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&workouts); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(workouts) < 1 {
		t.Errorf("got %d professional workouts, want at least 1", len(workouts))
	}
}

func TestWorkouts_List_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/workouts", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /workouts (no token): got %d, want 401", resp.StatusCode)
	}
}

// ─── Clone ───────────────────────────────────────────────────────────────────

func TestWorkouts_Clone(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	otherID := testutil.User(t, pool)
	workoutID := createTestProfessionalWorkout(t, pool, otherID, "Clone Source WRKT")

	resp := doRequest(t, "POST",
		srv.URL+"/levitate/v1/my-workouts/"+workoutID+"/clone",
		token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /my-workouts/%s/clone: got %d, want 201", workoutID, resp.StatusCode)
	}
	var detail map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&detail); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if detail["name"] != "Copy of Clone Source WRKT" {
		t.Errorf("name: got %v, want %q", detail["name"], "Copy of Clone Source WRKT")
	}
}

func TestWorkouts_Clone_OwnPersonal(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	workoutID := createTestWorkout(t, pool, userID, "My Own WRKT")

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/my-workouts/"+workoutID+"/clone", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /my-workouts/%s/clone (own): got %d, want 201", workoutID, resp.StatusCode)
	}
}

// Another user's personal workout is not the caller's to copy, by either route.
func TestWorkouts_Clone_OtherUsersPersonal(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	otherID := testutil.User(t, pool)
	workoutID := createTestWorkout(t, pool, otherID, "Private WRKT")

	for _, path := range []string{"/levitate/v1/workouts/", "/levitate/v1/my-workouts/"} {
		resp := doRequest(t, "POST", srv.URL+path+workoutID+"/clone", token, "")
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("POST %s%s/clone (other user's personal): got %d, want 404", path, workoutID, resp.StatusCode)
		}
	}

	var copies int
	if err := pool.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM workouts WHERE created_by = $1`, userID,
	).Scan(&copies); err != nil {
		t.Fatal(err)
	}
	if copies != 0 {
		t.Errorf("caller has %d workouts after refused clones, want 0", copies)
	}
}

func TestWorkouts_Clone_NotFound(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "POST",
		srv.URL+"/levitate/v1/my-workouts/00000000-0000-0000-0000-000000000000/clone",
		token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("POST /my-workouts/{id}/clone (not found): got %d, want 404", resp.StatusCode)
	}
}

func TestWorkouts_Clone_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "POST",
		srv.URL+"/levitate/v1/my-workouts/00000000-0000-0000-0000-000000000000/clone",
		"", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("POST /my-workouts/{id}/clone (no token): got %d, want 401", resp.StatusCode)
	}
}

// ─── LibraryList ─────────────────────────────────────────────────────────────

func TestWorkouts_LibraryList(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/my-professional-workouts", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /my-professional-workouts: got %d, want 200", resp.StatusCode)
	}
	var workouts []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&workouts); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(workouts) != 0 {
		t.Errorf("expected empty library, got %d entries", len(workouts))
	}
}

func TestWorkouts_LibraryList_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/my-professional-workouts", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /my-professional-workouts (no token): got %d, want 401", resp.StatusCode)
	}
}

// ─── LibraryAdd ──────────────────────────────────────────────────────────────

func TestWorkouts_LibraryAdd(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	proID := createTestProfessionalWorkout(t, pool, userID, "Pro Library Workout WRKT")

	body := fmt.Sprintf(`{"workout_id":%q}`, proID)
	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/my-professional-workouts", token, body)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /my-professional-workouts: got %d, want 201", resp.StatusCode)
	}
	var w map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&w); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if w["id"] != proID {
		t.Errorf("id: got %v, want %q", w["id"], proID)
	}
}

// Only an approved listing, or the caller's own, can be added: a library entry
// makes the workout visible, schedulable and clonable (#3237).
func TestWorkouts_LibraryAdd_UnapprovedOtherUsers(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "users")

	authorID := testutil.User(t, pool)
	authorToken := testutil.SignedToken(t, authorID, testSecret)
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	for _, status := range []string{"pending", "rejected", "private"} {
		proID := createTestProfessionalWorkout(t, pool, authorID, "Unapproved "+status+" WRKT")
		if _, err := pool.Exec(context.Background(),
			`UPDATE workouts SET catalog_status = $2 WHERE id = $1`, proID, status,
		); err != nil {
			t.Fatalf("set catalog_status: %v", err)
		}

		body := fmt.Sprintf(`{"workout_id":%q}`, proID)
		resp := doRequest(t, "POST", srv.URL+"/levitate/v1/my-professional-workouts", token, body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("POST /my-professional-workouts (other user's %s): got %d, want 404", status, resp.StatusCode)
		}

		resp = doRequest(t, "POST", srv.URL+"/levitate/v1/my-professional-workouts", authorToken, body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusCreated {
			t.Errorf("POST /my-professional-workouts (own %s): got %d, want 201", status, resp.StatusCode)
		}
	}

	var entries int
	if err := pool.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM user_workout_library WHERE user_id = $1`, userID,
	).Scan(&entries); err != nil {
		t.Fatal(err)
	}
	if entries != 0 {
		t.Errorf("caller has %d library entries after refused adds, want 0", entries)
	}
}

func TestWorkouts_LibraryAdd_MissingWorkoutID(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/my-professional-workouts", token, `{"workout_id":""}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("POST /my-professional-workouts (empty workout_id): got %d, want 400", resp.StatusCode)
	}
}

func TestWorkouts_LibraryAdd_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/my-professional-workouts",
		"", `{"workout_id":"00000000-0000-0000-0000-000000000000"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("POST /my-professional-workouts (no token): got %d, want 401", resp.StatusCode)
	}
}

// ─── LibraryRemove ───────────────────────────────────────────────────────────

func TestWorkouts_LibraryRemove(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	proID := createTestProfessionalWorkout(t, pool, userID, "Library Remove Workout WRKT")

	if _, err := pool.Exec(context.Background(),
		`INSERT INTO user_workout_library (user_id, workout_root_id, source)
		 VALUES ($1, (SELECT root_id FROM workouts WHERE id=$2), 'marketplace')`,
		userID, proID,
	); err != nil {
		t.Fatalf("insert library entry: %v", err)
	}

	resp := doRequest(t, "DELETE",
		srv.URL+"/levitate/v1/my-professional-workouts/"+proID,
		token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE /my-professional-workouts/%s: got %d, want 204", proID, resp.StatusCode)
	}
}

func TestWorkouts_LibraryRemove_NotFound(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "DELETE",
		srv.URL+"/levitate/v1/my-professional-workouts/00000000-0000-0000-0000-000000000000",
		token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("DELETE /my-professional-workouts/{id} (not found): got %d, want 404", resp.StatusCode)
	}
}

func TestWorkouts_LibraryRemove_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "DELETE",
		srv.URL+"/levitate/v1/my-professional-workouts/00000000-0000-0000-0000-000000000000",
		"", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("DELETE /my-professional-workouts/{id} (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestWorkouts_List_ExcludesRejected(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	adminToken := testutil.SignedToken(t, adminID, testSecret)

	// Insert an approved professional workout.
	var approvedID string
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO workouts (name, workout_type, created_by, edit_permission, catalog_status)
		 VALUES ('Approved Pro XQZT', 'professional', $1, 'full', 'approved') RETURNING id`,
		adminID,
	).Scan(&approvedID); err != nil {
		t.Fatalf("insert approved workout: %v", err)
	}

	// Insert a professional workout and reject it via the admin endpoint.
	var toRejectID string
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO workouts (name, workout_type, created_by, edit_permission, catalog_status)
		 VALUES ('Rejected Pro XQZT', 'professional', $1, 'full', 'approved') RETURNING id`,
		adminID,
	).Scan(&toRejectID); err != nil {
		t.Fatalf("insert workout to reject: %v", err)
	}

	r1 := doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/workouts/"+toRejectID+"/reject", adminToken,
		`{"catalog_note":"test rejection"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusOK {
		t.Fatalf("reject workout: got %d", r1.StatusCode)
	}

	userID := testutil.User(t, pool)
	userToken := testutil.SignedToken(t, userID, testSecret)

	// User-facing GET /workouts must exclude the rejected workout.
	r2 := doRequest(t, "GET", srv.URL+"/levitate/v1/workouts", userToken, "")
	defer r2.Body.Close()
	if r2.StatusCode != http.StatusOK {
		t.Fatalf("GET /workouts: got %d, want 200", r2.StatusCode)
	}
	var userList []map[string]any
	json.NewDecoder(r2.Body).Decode(&userList)
	for _, w := range userList {
		if w["id"] == toRejectID {
			t.Errorf("GET /workouts returned rejected workout — should be excluded")
		}
	}
	foundApproved := false
	for _, w := range userList {
		if w["id"] == approvedID {
			foundApproved = true
		}
	}
	if !foundApproved {
		t.Errorf("GET /workouts did not return approved workout %s", approvedID)
	}

	// Admin list must include the rejected workout.
	r3 := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/workouts", adminToken, "")
	defer r3.Body.Close()
	if r3.StatusCode != http.StatusOK {
		t.Fatalf("GET /admin/workouts: got %d, want 200", r3.StatusCode)
	}
	var adminList []map[string]any
	json.NewDecoder(r3.Body).Decode(&adminList)
	foundRejected := false
	for _, w := range adminList {
		if w["id"] == toRejectID {
			foundRejected = true
		}
	}
	if !foundRejected {
		t.Errorf("GET /admin/workouts did not return rejected workout %s", toRejectID)
	}
}
