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

// ADR 031 Task 16: PUT /user-profile/training-start, and the engine running
// after POST /workout-logs.

func TestTrainingStart_SetAndClear(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")
	userID := testutil.UserWithProfile(t, pool, "user")
	token := testutil.SignedToken(t, userID, testSecret)
	url := srv.URL + "/levitate/v1/user-profile/training-start"

	resp := doRequest(t, "PUT", url, token, `{"resistance_training_started_on":"2023-04-15"}`)
	var profile struct {
		StartedOn *string `json:"resistance_training_started_on"`
	}
	json.NewDecoder(resp.Body).Decode(&profile)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || profile.StartedOn == nil || *profile.StartedOn != "2023-04-15" {
		t.Fatalf("set: got %d %v, want 200 with 2023-04-15", resp.StatusCode, profile.StartedOn)
	}

	resp = doRequest(t, "GET", srv.URL+"/levitate/v1/user-profile", token, "")
	profile.StartedOn = nil
	json.NewDecoder(resp.Body).Decode(&profile)
	resp.Body.Close()
	if profile.StartedOn == nil || *profile.StartedOn != "2023-04-15" {
		t.Errorf("GET /user-profile started_on = %v, want 2023-04-15", profile.StartedOn)
	}

	resp = doRequest(t, "PUT", url, token, `{"resistance_training_started_on":null}`)
	profile.StartedOn = ptrTo("unset")
	json.NewDecoder(resp.Body).Decode(&profile)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || profile.StartedOn != nil {
		t.Errorf("clear: got %d %v, want 200 with null", resp.StatusCode, profile.StartedOn)
	}
}

func ptrTo[T any](v T) *T { return &v }

func TestTrainingStart_InvalidAndUnauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")
	userID := testutil.UserWithProfile(t, pool, "user")
	token := testutil.SignedToken(t, userID, testSecret)
	url := srv.URL + "/levitate/v1/user-profile/training-start"

	for _, body := range []string{`{"resistance_training_started_on":"15/04/2023"}`, `nope`} {
		resp := doRequest(t, "PUT", url, token, body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("body %s: got %d, want 400", body, resp.StatusCode)
		}
	}
	resp := doRequest(t, "PUT", url, "", `{"resistance_training_started_on":"2023-04-15"}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("no token: got %d, want 401", resp.StatusCode)
	}
}

func TestWorkoutLogs_EngineAdjustsOptedInWorkout(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "set_logs", "workout_logs", "workout_exercise_sets", "workout_exercises", "workout_sections", "workouts", "user_profiles", "users")
	ctx := context.Background()
	userID := testutil.UserWithProfile(t, pool, "user")
	token := testutil.SignedToken(t, userID, testSecret)
	resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/user-profile/training-start", token, `{"resistance_training_started_on":"2019-01-01"}`)
	resp.Body.Close()

	store := db.NewWorkoutStore(pool)
	w, err := store.CreateWithOrigin(ctx, userID, "Pull", "personalized", "youLead", "full", "ai", 90, 0, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	var exerciseID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO workout_exercises (workout_id, movement_name, exercise_name, exercise_type, section, section_id,
		                               sort_order, resistance_type, weight_type)
		SELECT $1, 'Row', 'Dumbbell Row', 'set', 'main', id, 0, 'weight', 'dumbbell'
		FROM workout_sections WHERE workout_id = $1 AND name = 'Main' RETURNING id`, w.ID).Scan(&exerciseID); err != nil {
		t.Fatal(err)
	}
	load, lo, hi, rirLo, rirHi, lb := 50.0, 8, 12, 1, 2, "lb"
	if _, err := store.SetExerciseSets(ctx, exerciseID, w.ID, userID, []db.WorkoutExerciseSetInput{
		{SetIndex: 0, SetType: "working", RepsLo: &lo, RepsHi: &hi, TargetRirLo: &rirLo, TargetRirHi: &rirHi, TargetWeight: &load, TargetWeightUnit: &lb},
	}); err != nil {
		t.Fatal(err)
	}

	var latestWorkoutID *string
	for i := 0; i < 2; i++ {
		body := fmt.Sprintf(`{"workout_id":%q,"duration_seconds":1200,"session_mode":"youLead","sets":[
			{"exercise_id":%q,"movement_name":"Row","set_number":1,"weight":50,"weight_unit":"lb","reps":12,"rir":5,
			 "set_type":"working","target_weight":50,"target_reps_lo":8,"target_reps_hi":12,"target_rir_lo":1,"target_rir_hi":2}]}`,
			w.ID, exerciseID)
		resp := doRequest(t, "POST", srv.URL+"/levitate/v1/workout-logs", token, body)
		var logged struct {
			LatestWorkoutID *string `json:"latest_workout_id"`
		}
		json.NewDecoder(resp.Body).Decode(&logged)
		resp.Body.Close()
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("log %d: got %d, want 201", i+1, resp.StatusCode)
		}
		latestWorkoutID = logged.LatestWorkoutID
		if _, err := pool.Exec(ctx, `UPDATE workout_logs SET date = now() - make_interval(days => $1) WHERE id = (
			SELECT id FROM workout_logs WHERE created_by = $2 ORDER BY created_at DESC LIMIT 1)`, 10-i*5, userID); err != nil {
			t.Fatal(err)
		}
	}

	resp = doRequest(t, "GET", srv.URL+"/levitate/v1/my-workouts/"+w.ID+"/versions", token, "")
	defer resp.Body.Close()
	var versions []struct {
		Author string  `json:"author"`
		Reason *string `json:"reason"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&versions); err != nil {
		t.Fatal(err)
	}
	want := "Raised Dumbbell Row from 50 to 55 lb because your last 2 sessions ended with more reps in reserve than the 1–2 target."
	if len(versions) != 2 || versions[0].Author != "engine" || versions[0].Reason == nil || *versions[0].Reason != want {
		t.Fatalf("versions = %+v, want the engine's raise with reason %q", versions, want)
	}

	// The log response names the engine's new version, so the client can keep
	// editing the workout it just finished instead of hitting a 409 on the old one.
	if latestWorkoutID == nil || *latestWorkoutID == w.ID {
		t.Fatalf("latest_workout_id = %v, want the engine's new version, not %s", latestWorkoutID, w.ID)
	}
	add := `{"movement_name":"Curl","exercise_name":"Curl","exercise_type":"set","section":"main"}`
	resp = doRequest(t, "POST", srv.URL+"/levitate/v1/my-workouts/"+w.ID+"/exercises", token, add)
	resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Errorf("add to the pre-session version: got %d, want 409", resp.StatusCode)
	}
	resp = doRequest(t, "POST", srv.URL+"/levitate/v1/my-workouts/"+*latestWorkoutID+"/exercises", token, add)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Errorf("add to latest_workout_id: got %d, want 201", resp.StatusCode)
	}
}
