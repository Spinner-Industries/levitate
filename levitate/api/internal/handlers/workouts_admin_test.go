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

func TestWorkouts_DeletedScopesAndDeletedRequiredMovement(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "workout_exercises", "workout_sections", "workouts", "movements", "user_profiles", "users")
	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)
	activeID := createTestProfessionalWorkout(t, pool, adminID, "active workout")
	deletedID := createTestProfessionalWorkout(t, pool, adminID, "deleted workout")
	orphanedID := createTestProfessionalWorkout(t, pool, adminID, "orphaned workout")
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `UPDATE workouts SET catalog_status='approved'`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE workouts SET deleted_at=now() WHERE id=$1`, deletedID); err != nil {
		t.Fatal(err)
	}
	var movementID string
	if err := pool.QueryRow(ctx, `INSERT INTO movements (name, catalog_status, deleted_at) VALUES ('deleted required movement','approved',now()) RETURNING id`).Scan(&movementID); err != nil {
		t.Fatal(err)
	}
	sectionID := testWorkoutSectionID(t, pool, orphanedID, "main")
	if _, err := pool.Exec(ctx, `INSERT INTO workout_exercises (workout_id,movement_id,movement_name,exercise_name,exercise_type,section_id) VALUES ($1,$2,'deleted required movement','exercise','set',$3)`, orphanedID, movementID, sectionID); err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{"/levitate/v1/workouts", "/levitate/v1/admin/workouts"} {
		resp := doRequest(t, "GET", srv.URL+path, token, "")
		var got []struct {
			ID string `json:"id"`
		}
		json.NewDecoder(resp.Body).Decode(&got)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK || len(got) != 1 || got[0].ID != activeID {
			t.Fatalf("GET %s: status=%d body=%#v", path, resp.StatusCode, got)
		}
	}

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/workouts?deleted=only", token, "")
	defer resp.Body.Close()
	var got []struct {
		ID string `json:"id"`
	}
	json.NewDecoder(resp.Body).Decode(&got)
	if resp.StatusCode != http.StatusOK || len(got) != 1 || got[0].ID != deletedID {
		t.Fatalf("deleted-only admin list: status=%d body=%#v", resp.StatusCode, got)
	}
}

func TestWorkouts_AdminLifecycle(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "catalog_deletions", "deleted_workouts", "workout_exercises", "workout_sections", "workouts", "movements", "user_profiles", "users")
	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)
	ctx := context.Background()
	workoutID := createTestProfessionalWorkout(t, pool, adminID, "lifecycle workout")
	var movementID string
	if err := pool.QueryRow(ctx, `INSERT INTO movements (name,catalog_status) VALUES ('workout lifecycle movement','approved') RETURNING id`).Scan(&movementID); err != nil {
		t.Fatal(err)
	}
	sectionID := testWorkoutSectionID(t, pool, workoutID, "main")
	if _, err := pool.Exec(ctx, `INSERT INTO workout_exercises (workout_id,movement_id,movement_name,exercise_name,exercise_type,section_id) VALUES ($1,$2,'workout lifecycle movement','exercise','set',$3)`, workoutID, movementID, sectionID); err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{
		"/levitate/v1/admin/workouts/" + workoutID + "/soft-delete",
		"/levitate/v1/admin/workouts/" + workoutID + "/restore",
	} {
		resp := doRequest(t, "PUT", srv.URL+path, "", "")
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("PUT %s without token: got %d", path, resp.StatusCode)
		}
	}

	resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/workouts/"+workoutID+"/soft-delete", token, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("soft-delete: got %d", resp.StatusCode)
	}
	if _, err := pool.Exec(ctx, `UPDATE movements SET deleted_at=now() WHERE id=$1`, movementID); err != nil {
		t.Fatal(err)
	}
	resp = doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/workouts/"+workoutID+"/restore", token, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("blocked restore: got %d", resp.StatusCode)
	}
	var deleted bool
	if err := pool.QueryRow(ctx, `SELECT deleted_at IS NOT NULL FROM workouts WHERE id=$1`, workoutID).Scan(&deleted); err != nil || !deleted {
		t.Fatalf("blocked restore mutated row: deleted=%v err=%v", deleted, err)
	}
	if _, err := pool.Exec(ctx, `UPDATE movements SET deleted_at=NULL WHERE id=$1`, movementID); err != nil {
		t.Fatal(err)
	}
	resp = doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/workouts/"+workoutID+"/restore", token, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("restore: got %d", resp.StatusCode)
	}
	resp = doRequest(t, "DELETE", srv.URL+"/levitate/v1/admin/workouts/"+workoutID, token, `{"expected_counts":{"workout_logs":0,"distinct_affected_users":0}}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("permanent-delete active row: got %d", resp.StatusCode)
	}
	resp = doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/workouts/"+workoutID+"/soft-delete", token, "")
	resp.Body.Close()
	resp = doRequest(t, "DELETE", srv.URL+"/levitate/v1/admin/workouts/"+workoutID, token, `{"expected_counts":{"workout_logs":0,"distinct_affected_users":0}}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("permanent-delete deleted row: got %d", resp.StatusCode)
	}
	var archiveOperation, auditOperation string
	if err := pool.QueryRow(ctx, `SELECT deletion_operation_id FROM deleted_workouts WHERE workout_id=$1`, workoutID).Scan(&archiveOperation); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT deletion_operation_id FROM catalog_deletions WHERE entity_type='workout' AND entity_id=$1`, workoutID).Scan(&auditOperation); err != nil {
		t.Fatal(err)
	}
	if archiveOperation != auditOperation {
		t.Errorf("archive operation %s != audit operation %s", archiveOperation, auditOperation)
	}
}

func TestWorkouts_AdminDelete_TypedConfirmationAndStalePreview(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "catalog_deletions", "deleted_workouts", "workout_logs", "workout_sections", "workouts", "user_profiles", "users")
	adminID := testutil.UserWithProfile(t, pool, "admin")
	otherID := testutil.User(t, pool)
	token := testutil.SignedToken(t, adminID, testSecret)
	ctx := context.Background()
	workoutID := createTestWorkout(t, pool, adminID, "typed deletion workout")
	if _, err := pool.Exec(ctx, `UPDATE workouts SET deleted_at=now() WHERE id=$1`, workoutID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO workout_logs (workout_id,created_by) VALUES ($1,$2),($1,$2),($1,$3)`, workoutID, adminID, otherID); err != nil {
		t.Fatal(err)
	}

	for label, body := range map[string]string{
		"missing": `{"expected_counts":{"workout_logs":3,"distinct_affected_users":2}}`,
		"wrong":   `{"expected_counts":{"workout_logs":3,"distinct_affected_users":2},"confirmation":"2"}`,
	} {
		resp := doRequest(t, "DELETE", srv.URL+"/levitate/v1/admin/workouts/"+workoutID, token, body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%s confirmation: got %d, want 400", label, resp.StatusCode)
		}
	}
	stale := doRequest(t, "DELETE", srv.URL+"/levitate/v1/admin/workouts/"+workoutID, token, `{"expected_counts":{"workout_logs":0,"distinct_affected_users":0}}`)
	stale.Body.Close()
	if stale.StatusCode != http.StatusConflict {
		t.Fatalf("stale preview: got %d, want 409", stale.StatusCode)
	}

	resp := doRequest(t, "DELETE", srv.URL+"/levitate/v1/admin/workouts/"+workoutID, token, `{"expected_counts":{"workout_logs":3,"distinct_affected_users":2},"confirmation":"3"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("confirmed delete: got %d", resp.StatusCode)
	}
	var source, logs, archives, audits int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM workouts WHERE id=$1`, workoutID).Scan(&source)
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM workout_logs WHERE workout_id=$1`, workoutID).Scan(&logs)
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM deleted_workouts WHERE workout_id=$1`, workoutID).Scan(&archives)
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM catalog_deletions WHERE entity_type='workout' AND entity_id=$1`, workoutID).Scan(&audits)
	if source != 0 || logs != 0 || archives != 1 || audits != 1 {
		t.Errorf("delete result source=%d logs=%d archives=%d audits=%d", source, logs, archives, audits)
	}
}

func TestAdminCatalogLifecycle_AuthAndNotFound(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)
	id := "00000000-0000-0000-0000-000000000000"
	paths := []string{
		"/levitate/v1/admin/exercises/" + id + "/soft-delete",
		"/levitate/v1/admin/exercises/" + id + "/restore",
		"/levitate/v1/admin/movements/" + id + "/restore",
		"/levitate/v1/admin/workouts/" + id + "/soft-delete",
		"/levitate/v1/admin/workouts/" + id + "/restore",
	}
	for _, path := range paths {
		resp := doRequest(t, "PUT", srv.URL+path, "", "")
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("PUT %s without token: got %d", path, resp.StatusCode)
		}
		resp = doRequest(t, "PUT", srv.URL+path, token, "")
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("PUT %s missing row: got %d", path, resp.StatusCode)
		}
	}
	deletePath := "/levitate/v1/admin/workouts/" + id
	resp := doRequest(t, "DELETE", srv.URL+deletePath, "", "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("DELETE without token: got %d", resp.StatusCode)
	}
	resp = doRequest(t, "DELETE", srv.URL+deletePath, token, `{"expected_counts":{"workout_logs":0,"distinct_affected_users":0}}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("DELETE missing row: got %d", resp.StatusCode)
	}
}

// ─── AdminGet (workouts) ─────────────────────────────────────────────────────

func TestWorkouts_AdminGet_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET",
		srv.URL+"/levitate/v1/admin/workouts/00000000-0000-0000-0000-000000000000", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /admin/workouts/{id} (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestWorkouts_AdminGet_Forbidden(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	regularID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, regularID, testSecret)

	resp := doRequest(t, "GET",
		srv.URL+"/levitate/v1/admin/workouts/00000000-0000-0000-0000-000000000000", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("GET /admin/workouts/{id} (non-admin): got %d, want 403", resp.StatusCode)
	}
}

func TestWorkouts_AdminGet(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	var workoutID string
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO workouts (name, workout_type, created_by, edit_permission, catalog_status)
		 VALUES ('Admin Get Workout XQZT', 'professional', $1, 'full', 'pending') RETURNING id`,
		adminID,
	).Scan(&workoutID); err != nil {
		t.Fatalf("insert workout: %v", err)
	}
	createTestWorkoutExercise(t, pool, workoutID, "Squat XQZT")

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/workouts/"+workoutID, token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /admin/workouts/%s: got %d, want 200", workoutID, resp.StatusCode)
	}
	var detail map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&detail); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if detail["id"] != workoutID {
		t.Errorf("id: got %v, want %q", detail["id"], workoutID)
	}
	exercises, _ := detail["exercises"].([]any)
	if len(exercises) != 1 {
		t.Errorf("exercises: got %d, want 1", len(exercises))
	}
}

func TestWorkouts_AdminGet_NotFound(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	resp := doRequest(t, "GET",
		srv.URL+"/levitate/v1/admin/workouts/00000000-0000-0000-0000-000000000000", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("GET /admin/workouts/nonexistent: got %d, want 404", resp.StatusCode)
	}
}

// ─── AdminPatch (workouts) ────────────────────────────────────────────────────

func TestWorkouts_AdminPatch_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "PATCH",
		srv.URL+"/levitate/v1/admin/workouts/00000000-0000-0000-0000-000000000000", "", `{"catalog_status":"approved"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("PATCH /admin/workouts/{id} (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestWorkouts_AdminPatch_Forbidden(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	regularID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, regularID, testSecret)

	resp := doRequest(t, "PATCH",
		srv.URL+"/levitate/v1/admin/workouts/00000000-0000-0000-0000-000000000000", token, `{"catalog_status":"approved"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("PATCH /admin/workouts/{id} (non-admin): got %d, want 403", resp.StatusCode)
	}
}

func TestWorkouts_AdminPatch_UpdatesCatalogStatus(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	var workoutID string
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO workouts (name, workout_type, created_by, edit_permission, catalog_status)
		 VALUES ('Patch Test Workout XQZT', 'professional', $1, 'full', 'pending') RETURNING id`,
		adminID,
	).Scan(&workoutID); err != nil {
		t.Fatalf("insert workout: %v", err)
	}

	resp := doRequest(t, "PATCH", srv.URL+"/levitate/v1/admin/workouts/"+workoutID, token,
		`{"catalog_status":"approved","name":"Updated Name XQZT"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PATCH /admin/workouts/%s: got %d, want 200", workoutID, resp.StatusCode)
	}
	var workout map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&workout); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if workout["catalog_status"] != "approved" {
		t.Errorf("catalog_status: got %v, want approved", workout["catalog_status"])
	}
	if workout["name"] != "Updated Name XQZT" {
		t.Errorf("name: got %v, want Updated Name XQZT", workout["name"])
	}
}

func TestWorkouts_AdminPatch_UpdatesEveryEditableFieldAndPreservesOmitted(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "user_profiles", "users")
	// Only this test's sport goes: the sports list is the migrations' lookup
	// rows, which later packages' tests (activities, imports) rely on.
	removeSport := func() { pool.Exec(context.Background(), `DELETE FROM sports WHERE name = 'patch-sport-xqzt'`) }
	removeSport()
	t.Cleanup(removeSport)

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)
	var sportID, workoutID string
	if err := pool.QueryRow(context.Background(), `INSERT INTO sports (name, label) VALUES ('patch-sport-xqzt', 'Patch Sport') RETURNING id`).Scan(&sportID); err != nil {
		t.Fatalf("insert sport: %v", err)
	}
	if err := pool.QueryRow(context.Background(), `INSERT INTO workouts (name, workout_type, default_session_mode, default_rest_duration, setup_duration, notes, created_by, edit_permission, catalog_status, catalog_note) VALUES ('All Fields XQZT', 'professional', 'youLead', 60, 0, 'old notes', $1, 'full', 'pending', 'old catalog note') RETURNING id`, adminID).Scan(&workoutID); err != nil {
		t.Fatalf("insert workout: %v", err)
	}

	body := fmt.Sprintf(`{"name":"All Fields Updated XQZT","workout_type":"personalized","default_session_mode":"appLeads","default_rest_duration":90,"setup_duration":15,"notes":"new notes","sport_id":%q,"edit_permission":"reorder","catalog_status":"approved","catalog_note":"new catalog note"}`, sportID)
	resp := doRequest(t, "PATCH", srv.URL+"/levitate/v1/admin/workouts/"+workoutID, token, body)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PATCH all fields: got %d, want 200", resp.StatusCode)
	}
	var workout db.Workout
	if err := json.NewDecoder(resp.Body).Decode(&workout); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if workout.Name != "All Fields Updated XQZT" || workout.WorkoutType != "personalized" || workout.DefaultSessionMode != "appLeads" || workout.DefaultRestDuration != 90 || workout.SetupDuration != 15 || workout.EditPermission != "reorder" || workout.CatalogStatus != "approved" {
		t.Errorf("scalar fields not updated: %+v", workout)
	}
	if workout.SportID == nil || *workout.SportID != sportID || workout.SportName == nil || *workout.SportName != "Patch Sport" {
		t.Errorf("joined/nullable fields not updated: %+v", workout)
	}

	resp2 := doRequest(t, "PATCH", srv.URL+"/levitate/v1/admin/workouts/"+workoutID, token, `{"notes":null,"sport_id":null,"catalog_note":null}`)
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("PATCH clear fields: got %d, want 200", resp2.StatusCode)
	}
	if err := json.NewDecoder(resp2.Body).Decode(&workout); err != nil {
		t.Fatalf("decode cleared: %v", err)
	}
	if workout.Name != "All Fields Updated XQZT" || workout.Notes != nil || workout.SportID != nil || workout.SportName != nil || workout.CatalogNote != nil {
		t.Errorf("partial update/clear semantics failed: %+v", workout)
	}
}

func TestWorkouts_AdminPatch_RejectsInvalidEnumsAndDurations(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "workouts", "user_profiles", "users")
	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	tests := []string{
		`{"workout_type":"group"}`,
		`{"default_session_mode":"coachLeads"}`,
		`{"edit_permission":"owner"}`,
		`{"default_rest_duration":-1}`,
		`{"setup_duration":-1}`,
	}
	for _, body := range tests {
		resp := doRequest(t, "PATCH", srv.URL+"/levitate/v1/admin/workouts/00000000-0000-0000-0000-000000000000", token, body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("PATCH %s: got %d, want 400", body, resp.StatusCode)
		}
	}
}

func TestWorkouts_AdminPatch_InvalidCatalogStatus(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	var workoutID string
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO workouts (name, workout_type, created_by, edit_permission)
		 VALUES ('Invalid Status Workout XQZT', 'professional', $1, 'full') RETURNING id`,
		adminID,
	).Scan(&workoutID); err != nil {
		t.Fatalf("insert workout: %v", err)
	}

	resp := doRequest(t, "PATCH", srv.URL+"/levitate/v1/admin/workouts/"+workoutID, token,
		`{"catalog_status":"invalid-status"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("PATCH with invalid status: got %d, want 400", resp.StatusCode)
	}
}

func TestWorkouts_AdminPatch_NotFound(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	resp := doRequest(t, "PATCH", srv.URL+"/levitate/v1/admin/workouts/00000000-0000-0000-0000-000000000000", token,
		`{"catalog_status":"approved"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("PATCH nonexistent workout: got %d, want 404", resp.StatusCode)
	}
}
