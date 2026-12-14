package handlers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

func TestDeletePreviews_AuthAndNotFound(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")
	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	for _, entity := range []string{"exercises", "movements", "workouts"} {
		path := "/levitate/v1/admin/" + entity + "/00000000-0000-0000-0000-000000000000/delete-preview"
		resp := doRequest(t, "GET", srv.URL+path, "", "")
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("GET %s without token: got %d, want 401", path, resp.StatusCode)
		}

		resp = doRequest(t, "GET", srv.URL+path, token, "")
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("GET %s for missing row: got %d, want 404", path, resp.StatusCode)
		}
	}
}

func TestExercises_DeletePreview(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "workout_exercises", "workout_sections", "workouts", "exercises", "user_profiles", "users")
	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)
	ctx := context.Background()

	var exerciseID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO exercises (name, movement_name, catalog_status, deleted_at)
		VALUES ('Preview Match', '', 'approved', now()) RETURNING id`).Scan(&exerciseID); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		workoutID := createTestWorkout(t, pool, adminID, "exercise preview workout "+string(rune('A'+i)))
		sectionID := testWorkoutSectionID(t, pool, workoutID, "main")
		if _, err := pool.Exec(ctx, `
			INSERT INTO workout_exercises (workout_id, movement_name, exercise_name, exercise_type, section_id)
			VALUES ($1, '', $2, 'set', $3)`, workoutID, []string{"preview match", "other exercise"}[i], sectionID); err != nil {
			t.Fatal(err)
		}
	}

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/exercises/"+exerciseID+"/delete-preview", token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET exercise delete preview: got %d, want 200", resp.StatusCode)
	}
	var got struct {
		WorkoutExerciseNameMatches int `json:"workout_exercise_name_matches"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if got.WorkoutExerciseNameMatches != 1 {
		t.Errorf("workout exercise name matches = %d, want 1", got.WorkoutExerciseNameMatches)
	}
}

func TestMovements_DeletePreview(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "workout_exercise_alternatives", "workout_exercises", "workout_sections", "workouts", "exercises", "movements", "user_profiles", "users")
	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)
	ctx := context.Background()

	var movementID string
	if err := pool.QueryRow(ctx, `INSERT INTO movements (name, catalog_status, deleted_at) VALUES ('preview movement', 'approved', now()) RETURNING id`).Scan(&movementID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO exercises (name, movement_id, movement_name, is_custom, catalog_status, deleted_at) VALUES
		('catalog active', $1, 'preview movement', false, 'approved', NULL),
		('user deleted', $1, 'preview movement', true, 'private', now())`, movementID); err != nil {
		t.Fatal(err)
	}

	for i, professional := range []bool{true, false} {
		workoutType := "personalized"
		deletedAt := "now()"
		if professional {
			workoutType = "professional"
			deletedAt = "NULL"
		}
		var workoutID string
		if err := pool.QueryRow(ctx, `INSERT INTO workouts (name, workout_type, created_by, edit_permission, deleted_at) VALUES ($1,$2,$3,'full',`+deletedAt+`) RETURNING id`, "movement preview workout "+string(rune('A'+i)), workoutType, adminID).Scan(&workoutID); err != nil {
			t.Fatal(err)
		}
		sectionID := testWorkoutSectionID(t, pool, workoutID, "main")
		var workoutExerciseID string
		if err := pool.QueryRow(ctx, `
			INSERT INTO workout_exercises (workout_id, movement_id, movement_name, exercise_name, exercise_type, section_id)
			VALUES ($1,$2,'preview movement','exercise','set',$3) RETURNING id`, workoutID, movementID, sectionID).Scan(&workoutExerciseID); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `
			INSERT INTO workout_exercise_alternatives (workout_exercise_id, movement_id, movement_name)
			VALUES ($1,$2,'preview movement')`, workoutExerciseID, movementID); err != nil {
			t.Fatal(err)
		}
	}

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/movements/"+movementID+"/delete-preview", token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET movement delete preview: got %d, want 200", resp.StatusCode)
	}
	type counts struct {
		Total       int `json:"total"`
		Active      int `json:"active"`
		SoftDeleted int `json:"soft_deleted"`
		Catalog     int `json:"catalog"`
		UserOwned   int `json:"user_owned"`
	}
	var got struct {
		Exercises                   counts `json:"exercises"`
		WorkoutExercises            counts `json:"workout_exercises"`
		WorkoutExerciseAlternatives counts `json:"workout_exercise_alternatives"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	for label, count := range map[string]counts{
		"exercises": got.Exercises, "workout_exercises": got.WorkoutExercises,
		"workout_exercise_alternatives": got.WorkoutExerciseAlternatives,
	} {
		if count != (counts{Total: 2, Active: 1, SoftDeleted: 1, Catalog: 1, UserOwned: 1}) {
			t.Errorf("%s counts = %#v", label, count)
		}
	}
}

func TestWorkouts_DeletePreview(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "workout_logs", "workout_sections", "workouts", "user_profiles", "users")
	adminID := testutil.UserWithProfile(t, pool, "admin")
	otherUserID := testutil.User(t, pool)
	token := testutil.SignedToken(t, adminID, testSecret)
	ctx := context.Background()
	workoutID := createTestWorkout(t, pool, adminID, "workout preview")
	if _, err := pool.Exec(ctx, `UPDATE workouts SET deleted_at=now() WHERE id=$1`, workoutID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO workout_logs (workout_id, created_by) VALUES ($1,$2),($1,$2),($1,$3)`, workoutID, adminID, otherUserID); err != nil {
		t.Fatal(err)
	}

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/workouts/"+workoutID+"/delete-preview", token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET workout delete preview: got %d, want 200", resp.StatusCode)
	}
	var got struct {
		WorkoutLogs          int `json:"workout_logs"`
		DistinctAffectedUsers int `json:"distinct_affected_users"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if got.WorkoutLogs != 3 || got.DistinctAffectedUsers != 2 {
		t.Errorf("workout preview = %#v, want 3 logs and 2 users", got)
	}
}
