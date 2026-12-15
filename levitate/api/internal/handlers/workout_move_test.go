package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

type moveResponse struct {
	ID     string `json:"id"`
	Source struct {
		ID        string           `json:"id"`
		Exercises []map[string]any `json:"exercises"`
		Supersets []map[string]any `json:"supersets"`
	} `json:"source"`
	Target struct {
		ID        string           `json:"id"`
		Exercises []map[string]any `json:"exercises"`
		Supersets []map[string]any `json:"supersets"`
	} `json:"target"`
}

func moveExerciseURL(srv, workoutID, exerciseID string) string {
	return fmt.Sprintf("%s/levitate/v1/my-workouts/%s/exercises/%s/move", srv, workoutID, exerciseID)
}

func moveSupersetURL(srv, workoutID, supersetID string) string {
	return fmt.Sprintf("%s/levitate/v1/my-workouts/%s/supersets/%s/move", srv, workoutID, supersetID)
}

func TestMoveExercise_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "POST", moveExerciseURL(srv.URL, "00000000-0000-0000-0000-000000000001", "00000000-0000-0000-0000-000000000002"), "", `{}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("POST move (no token): got %d, want 401", resp.StatusCode)
	}
	resp2 := doRequest(t, "POST", moveSupersetURL(srv.URL, "00000000-0000-0000-0000-000000000001", "00000000-0000-0000-0000-000000000002"), "", `{}`)
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusUnauthorized {
		t.Fatalf("POST group move (no token): got %d, want 401", resp2.StatusCode)
	}
}

func TestMoveExercise_MovesAndCopies(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "users")
	srv := testutil.NewServer(t, pool, testSecret)

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	a := createTestWorkout(t, pool, userID, "Move handler A")
	b := createTestWorkout(t, pool, userID, "Move handler B")
	ex := createTestWorkoutExercise(t, pool, a, "Lunge")

	resp := doRequest(t, "POST", moveExerciseURL(srv.URL, a, ex), token,
		fmt.Sprintf(`{"target_workout_id":%q,"section":"Main","superset_id":null,"position":1}`, b))
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("move: got %d, want 200", resp.StatusCode)
	}
	var moved moveResponse
	if err := json.NewDecoder(resp.Body).Decode(&moved); err != nil {
		t.Fatal(err)
	}
	if moved.ID != ex || moved.Source.ID != a || len(moved.Source.Exercises) != 0 ||
		moved.Target.ID != b || len(moved.Target.Exercises) != 1 || moved.Target.Exercises[0]["id"] != ex {
		t.Errorf("move response = %+v, want the exercise, same id, now only in B", moved)
	}

	resp2 := doRequest(t, "POST", moveExerciseURL(srv.URL, b, ex), token,
		fmt.Sprintf(`{"target_workout_id":%q,"section":"Main","copy":true}`, a))
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("copy: got %d, want 200", resp2.StatusCode)
	}
	var copied moveResponse
	if err := json.NewDecoder(resp2.Body).Decode(&copied); err != nil {
		t.Fatal(err)
	}
	if copied.ID == ex || len(copied.Source.Exercises) != 1 || len(copied.Target.Exercises) != 1 {
		t.Errorf("copy response = %+v, want a new exercise in A and B unchanged", copied)
	}
}

func TestMoveExercise_Errors(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "users")
	srv := testutil.NewServer(t, pool, testSecret)
	ctx := context.Background()

	userID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	a := createTestWorkout(t, pool, userID, "Move errors A")
	b := createTestWorkout(t, pool, userID, "Move errors B")
	theirs := createTestWorkout(t, pool, otherID, "Not mine")
	ex := createTestWorkoutExercise(t, pool, a, "Row")
	theirEx := createTestWorkoutExercise(t, pool, theirs, "Their row")

	tests := []struct {
		name, url, body string
		want            int
	}{
		{"invalid body", moveExerciseURL(srv.URL, a, ex), `not json`, http.StatusBadRequest},
		{"no target workout", moveExerciseURL(srv.URL, a, ex), `{"section":"Main"}`, http.StatusBadRequest},
		{"unknown section", moveExerciseURL(srv.URL, a, ex), fmt.Sprintf(`{"target_workout_id":%q,"section":"Stretching"}`, b), http.StatusBadRequest},
		{"negative position", moveExerciseURL(srv.URL, a, ex), fmt.Sprintf(`{"target_workout_id":%q,"section":"Main","position":-1}`, b), http.StatusBadRequest},
		{"bad exercise id", moveExerciseURL(srv.URL, a, "nope"), fmt.Sprintf(`{"target_workout_id":%q}`, b), http.StatusNotFound},
		{"move from another user's workout", moveExerciseURL(srv.URL, theirs, theirEx), fmt.Sprintf(`{"target_workout_id":%q,"section":"Main"}`, b), http.StatusNotFound},
		{"copy from an invisible workout", moveExerciseURL(srv.URL, theirs, theirEx), fmt.Sprintf(`{"target_workout_id":%q,"section":"Main","copy":true}`, b), http.StatusNotFound},
		{"move into another user's workout", moveExerciseURL(srv.URL, a, ex), fmt.Sprintf(`{"target_workout_id":%q,"section":"Main"}`, theirs), http.StatusNotFound},
		{"group move with bad id", moveSupersetURL(srv.URL, a, "nope"), fmt.Sprintf(`{"target_workout_id":%q}`, b), http.StatusNotFound},
		{"group move of a missing group", moveSupersetURL(srv.URL, a, "00000000-0000-0000-0000-000000000009"), fmt.Sprintf(`{"target_workout_id":%q,"section":"Main"}`, b), http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp := doRequest(t, "POST", tt.url, token, tt.body)
			defer resp.Body.Close()
			if resp.StatusCode != tt.want {
				t.Errorf("got %d, want %d", resp.StatusCode, tt.want)
			}
		})
	}

	if _, err := pool.Exec(ctx, `INSERT INTO workouts (name, workout_type, created_by, root_id, version)
		SELECT name, workout_type, created_by, root_id, version + 1 FROM workouts WHERE id=$1`, b); err != nil {
		t.Fatal(err)
	}
	resp := doRequest(t, "POST", moveExerciseURL(srv.URL, a, ex), token, fmt.Sprintf(`{"target_workout_id":%q,"section":"Main"}`, b))
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Errorf("stale target: got %d, want 409", resp.StatusCode)
	}
}

func TestMoveSuperset_MovesTheGroup(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "users")
	srv := testutil.NewServer(t, pool, testSecret)
	ctx := context.Background()

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	a := createTestWorkout(t, pool, userID, "Group move A")
	b := createTestWorkout(t, pool, userID, "Group move B")
	var group string
	if err := pool.QueryRow(ctx, `INSERT INTO workout_supersets (workout_id, name, section, section_id, rounds)
		SELECT $1, 'Pair', 'main', id, 3 FROM workout_sections WHERE workout_id=$1 AND lower(name)='main' RETURNING id`, a).Scan(&group); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Push", "Pull"} {
		ex := createTestWorkoutExercise(t, pool, a, name)
		if _, err := pool.Exec(ctx, `UPDATE workout_exercises SET superset_id=$1 WHERE id=$2`, group, ex); err != nil {
			t.Fatal(err)
		}
	}

	resp := doRequest(t, "POST", moveSupersetURL(srv.URL, a, group), token, fmt.Sprintf(`{"target_workout_id":%q,"section":"Main","position":1}`, b))
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("group move: got %d, want 200", resp.StatusCode)
	}
	var moved moveResponse
	if err := json.NewDecoder(resp.Body).Decode(&moved); err != nil {
		t.Fatal(err)
	}
	if moved.ID != group || len(moved.Source.Supersets) != 0 || len(moved.Target.Supersets) != 1 || len(moved.Target.Exercises) != 2 {
		t.Errorf("group move response = %+v, want the group and both members in B", moved)
	}
}
