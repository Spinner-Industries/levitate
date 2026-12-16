package handlers_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

func optionalURL(srv, workoutID, exerciseID string) string {
	return fmt.Sprintf("%s/levitate/v1/my-workouts/%s/exercises/%s", srv, workoutID, exerciseID)
}

func TestPatchExercise_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	resp := doRequest(t, "PATCH", optionalURL(srv.URL, "00000000-0000-0000-0000-000000000001", "00000000-0000-0000-0000-000000000002"), "", `{"is_optional":true}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("PATCH (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestPatchExercise_TogglesOptional(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "workout_exercises", "workouts", "users")
	srv := testutil.NewServer(t, pool, testSecret)
	ctx := context.Background()

	userID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	workoutID := createTestWorkout(t, pool, userID, "Optional toggle")
	exerciseID := createTestWorkoutExercise(t, pool, workoutID, "Face Pull")
	if _, err := pool.Exec(ctx, `UPDATE workout_exercises SET notes='Slow' WHERE id=$1`, exerciseID); err != nil {
		t.Fatal(err)
	}

	resp := doRequest(t, "PATCH", optionalURL(srv.URL, workoutID, exerciseID), token, `{"is_optional":true}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("PATCH: got %d, want 204", resp.StatusCode)
	}
	var optional bool
	var notes *string
	if err := pool.QueryRow(ctx, `SELECT is_optional, notes FROM workout_exercises WHERE id=$1`, exerciseID).Scan(&optional, &notes); err != nil {
		t.Fatal(err)
	}
	if !optional || notes == nil || *notes != "Slow" {
		t.Errorf("after PATCH optional=%v notes=%v, want optional with its notes", optional, notes)
	}

	for _, tt := range []struct {
		name, url, body string
		token           string
		want            int
	}{
		{"missing field", optionalURL(srv.URL, workoutID, exerciseID), `{}`, token, http.StatusBadRequest},
		{"invalid body", optionalURL(srv.URL, workoutID, exerciseID), `nope`, token, http.StatusBadRequest},
		{"bad exercise id", optionalURL(srv.URL, workoutID, "nope"), `{"is_optional":true}`, token, http.StatusNotFound},
		{"another user's workout", optionalURL(srv.URL, workoutID, exerciseID), `{"is_optional":false}`, testutil.SignedToken(t, otherID, testSecret), http.StatusNotFound},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := doRequest(t, "PATCH", tt.url, tt.token, tt.body)
			r.Body.Close()
			if r.StatusCode != tt.want {
				t.Errorf("got %d, want %d", r.StatusCode, tt.want)
			}
		})
	}
}
