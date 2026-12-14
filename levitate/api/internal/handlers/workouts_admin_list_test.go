package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// ─── AdminList (workouts) ─────────────────────────────────────────────────────

func TestWorkouts_AdminList_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/workouts", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /admin/workouts (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestWorkouts_AdminList_Forbidden(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	regularID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, regularID, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/workouts", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("GET /admin/workouts (non-admin): got %d, want 403", resp.StatusCode)
	}
}

func TestWorkouts_AdminList(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	if err := pool.QueryRow(context.Background(),
		`INSERT INTO workouts (name, workout_type, created_by, edit_permission, catalog_status)
		 VALUES ('Admin List Workout XQZT', 'professional', $1, 'full', 'pending') RETURNING id`,
		adminID,
	).Scan(new(string)); err != nil {
		t.Fatalf("insert workout: %v", err)
	}

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/workouts", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /admin/workouts: got %d, want 200", resp.StatusCode)
	}
	var workouts []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&workouts); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(workouts) < 1 {
		t.Errorf("expected at least 1 workout, got %d", len(workouts))
	}
}

func TestWorkouts_AdminList_FilterByCatalogStatus(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	var pendingID string
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO workouts (name, workout_type, created_by, edit_permission, catalog_status)
		 VALUES ('Pending Workout XQZT', 'professional', $1, 'full', 'pending') RETURNING id`,
		adminID,
	).Scan(&pendingID); err != nil {
		t.Fatalf("insert pending workout: %v", err)
	}
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO workouts (name, workout_type, created_by, edit_permission, catalog_status)
		 VALUES ('Approved Workout XQZT', 'professional', $1, 'full', 'approved') RETURNING id`,
		adminID,
	).Scan(new(string)); err != nil {
		t.Fatalf("insert approved workout: %v", err)
	}

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/workouts?catalog_status=pending", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /admin/workouts?catalog_status=pending: got %d, want 200", resp.StatusCode)
	}
	var workouts []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&workouts); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(workouts) != 1 {
		t.Errorf("expected 1 pending workout, got %d", len(workouts))
	}
	if len(workouts) > 0 && workouts[0]["id"] != pendingID {
		t.Errorf("id: got %v, want %s", workouts[0]["id"], pendingID)
	}
}

func TestWorkouts_AdminList_SourceFilter(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "user_profiles", "users")

	trainerBotID := testutil.UserWithProfile(t, pool, "admin")
	adminID := testutil.UserWithProfile(t, pool, "admin")

	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{
		TrainerBotUserID: trainerBotID,
	})

	adminToken := testutil.SignedToken(t, adminID, testSecret)

	var trainerWorkoutID string
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO workouts (name, workout_type, created_by, edit_permission, catalog_status)
		 VALUES ('Trainer Bot Workout XQZT', 'personalized', $1, 'full', 'pending') RETURNING id`,
		trainerBotID,
	).Scan(&trainerWorkoutID); err != nil {
		t.Fatalf("insert trainer bot workout: %v", err)
	}

	var adminWorkoutID string
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO workouts (name, workout_type, created_by, edit_permission, catalog_status)
		 VALUES ('Regular Admin Workout XQZT', 'professional', $1, 'full', 'pending') RETURNING id`,
		adminID,
	).Scan(&adminWorkoutID); err != nil {
		t.Fatalf("insert admin workout: %v", err)
	}

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/workouts?source=trainer-importer", adminToken, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /admin/workouts?source=trainer-importer: got %d, want 200", resp.StatusCode)
	}
	var workouts []map[string]any
	json.NewDecoder(resp.Body).Decode(&workouts)

	foundTrainer, foundAdmin := false, false
	for _, w := range workouts {
		if w["id"] == trainerWorkoutID {
			foundTrainer = true
		}
		if w["id"] == adminWorkoutID {
			foundAdmin = true
		}
	}
	if !foundTrainer {
		t.Error("source=trainer-importer: expected trainer bot workout, not found")
	}
	if foundAdmin {
		t.Error("source=trainer-importer: unexpected regular admin workout in results")
	}
}

func TestWorkouts_AdminList_CreatedAfterFilter(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	var workoutID string
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO workouts (name, workout_type, created_by, edit_permission)
		 VALUES ('CreatedAfter Test Workout XQZT', 'professional', $1, 'full') RETURNING id`,
		adminID,
	).Scan(&workoutID); err != nil {
		t.Fatalf("insert workout: %v", err)
	}

	past := time.Now().Add(-24 * time.Hour).UTC().Format(time.RFC3339)
	r2 := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/workouts?created_after="+past, token, "")
	defer r2.Body.Close()
	if r2.StatusCode != http.StatusOK {
		t.Fatalf("GET /admin/workouts?created_after=past: got %d, want 200", r2.StatusCode)
	}
	var pastResults []map[string]any
	json.NewDecoder(r2.Body).Decode(&pastResults)
	found := false
	for _, w := range pastResults {
		if w["id"] == workoutID {
			found = true
		}
	}
	if !found {
		t.Error("created_after=yesterday: workout not found in results")
	}

	future := time.Now().Add(24 * time.Hour).UTC().Format(time.RFC3339)
	r3 := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/workouts?created_after="+future, token, "")
	defer r3.Body.Close()
	if r3.StatusCode != http.StatusOK {
		t.Fatalf("GET /admin/workouts?created_after=future: got %d, want 200", r3.StatusCode)
	}
	var futureResults []map[string]any
	json.NewDecoder(r3.Body).Decode(&futureResults)
	for _, w := range futureResults {
		if w["id"] == workoutID {
			t.Error("created_after=tomorrow: workout should not appear")
		}
	}
}

func TestWorkouts_AdminList_CreatedAfterInvalidFormat(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/workouts?created_after=not-a-date", token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("GET /admin/workouts?created_after=bad: got %d, want 400", resp.StatusCode)
	}
}

func TestWorkouts_AdminList_Pagination(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	for i := range 3 {
		if err := pool.QueryRow(context.Background(),
			`INSERT INTO workouts (name, workout_type, created_by, edit_permission)
			 VALUES ($1, 'professional', $2, 'full') RETURNING id`,
			fmt.Sprintf("Pagination Workout %d XQZT", i), adminID,
		).Scan(new(string)); err != nil {
			t.Fatalf("insert workout %d: %v", i, err)
		}
	}

	r1 := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/workouts?limit=2&offset=0", token, "")
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusOK {
		t.Fatalf("GET /admin/workouts?limit=2&offset=0: got %d, want 200", r1.StatusCode)
	}
	var page1 []map[string]any
	json.NewDecoder(r1.Body).Decode(&page1)
	if len(page1) != 2 {
		t.Errorf("page 1: expected 2 workouts, got %d", len(page1))
	}

	r2 := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/workouts?limit=2&offset=2", token, "")
	defer r2.Body.Close()
	if r2.StatusCode != http.StatusOK {
		t.Fatalf("GET /admin/workouts?limit=2&offset=2: got %d, want 200", r2.StatusCode)
	}
	var page2 []map[string]any
	json.NewDecoder(r2.Body).Decode(&page2)
	if len(page2) != 1 {
		t.Errorf("page 2: expected 1 workout, got %d", len(page2))
	}
}
