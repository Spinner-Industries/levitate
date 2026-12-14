package handlers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// ADR 031 Task 15: GET /my-workouts/{id}/versions and POST .../versions/{version}/revert.

// adjustedAIWorkout creates a plan-generated AI workout for userID and one
// engine adjustment of it, returning the original and adjusted version IDs.
func adjustedAIWorkout(t *testing.T, userID string) (string, string) {
	t.Helper()
	ctx := context.Background()
	p := testutil.Connect(t)
	rir := func(v int) *int { return &v }
	plan, err := db.NewFitnessPlanStore(p).SavePlan(ctx, userID, "Plan", "", nil, []db.FitnessPlanWeek{{
		WeekNumber: 1, Focus: "F", Rationale: "R",
		Sessions: []db.PlanSession{{Title: "Lower A", DurationMinutes: 45, Exercises: []db.GeneratedExercise{
			{Name: "Back Squat", Sets: 3, RepsLo: 5, RepsHi: 5, TargetRirLo: rir(2), TargetRirHi: rir(2)},
		}}},
	}})
	if err != nil {
		t.Fatalf("SavePlan: %v", err)
	}
	store := db.NewWorkoutStore(p)
	original := plan.Weeks[0].Sessions[0].WorkoutID
	detail, err := store.GetWithExercises(ctx, original, userID)
	if err != nil {
		t.Fatal(err)
	}
	reps := 5
	adjusted, err := store.ApplyAdaptiveAdjustment(ctx, original, userID, db.AdaptiveAdjustment{
		Reason:       "Last set had 4 reps in reserve.",
		ExerciseSets: map[string][]db.WorkoutExerciseSetInput{detail.Exercises[0].ID: {{SetIndex: 0, RepsLo: &reps}}},
	})
	if err != nil {
		t.Fatalf("ApplyAdaptiveAdjustment: %v", err)
	}
	return original, adjusted.ID
}

func TestWorkoutVersions_List(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "fitness_plan_weeks", "fitness_plans", "workout_exercises", "workout_sections", "workouts", "users")
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	original, adjusted := adjustedAIWorkout(t, userID)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/my-workouts/"+original+"/versions", token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("got %d, want 200", resp.StatusCode)
	}
	var versions []struct {
		ID        string  `json:"id"`
		Version   int     `json:"version"`
		Author    string  `json:"author"`
		Reason    *string `json:"reason"`
		IsCurrent bool    `json:"is_current"`
		Changes   []struct {
			ExerciseName string `json:"exercise_name"`
			Kind         string `json:"kind"`
		} `json:"changes"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&versions); err != nil {
		t.Fatal(err)
	}
	if len(versions) != 2 || versions[0].ID != adjusted || !versions[0].IsCurrent {
		t.Fatalf("versions = %+v, want adjusted version first and current", versions)
	}
	if versions[0].Author != "engine" || versions[0].Reason == nil || *versions[0].Reason != "Last set had 4 reps in reserve." {
		t.Errorf("latest author=%q reason=%v, want the engine's reason", versions[0].Author, versions[0].Reason)
	}
	if len(versions[0].Changes) != 1 || versions[0].Changes[0].ExerciseName != "Back Squat" || versions[0].Changes[0].Kind != "changed" {
		t.Errorf("changes = %+v, want Back Squat changed", versions[0].Changes)
	}
}

func TestWorkoutVersions_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	id := "00000000-0000-0000-0000-000000000000"
	for _, req := range []struct{ method, path string }{
		{"GET", "/levitate/v1/my-workouts/" + id + "/versions"},
		{"POST", "/levitate/v1/my-workouts/" + id + "/versions/1/revert"},
	} {
		resp := doRequest(t, req.method, srv.URL+req.path, "", "")
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s %s: got %d, want 401", req.method, req.path, resp.StatusCode)
		}
	}
}

func TestWorkoutVersions_NotFound(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "fitness_plan_weeks", "fitness_plans", "workout_exercises", "workout_sections", "workouts", "users")
	ownerID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	otherToken := testutil.SignedToken(t, otherID, testSecret)
	original, _ := adjustedAIWorkout(t, ownerID)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/my-workouts/"+original+"/versions", otherToken, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("another user's history: got %d, want 404", resp.StatusCode)
	}
	resp = doRequest(t, "POST", srv.URL+"/levitate/v1/my-workouts/"+original+"/versions/1/revert", otherToken, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("another user's revert: got %d, want 404", resp.StatusCode)
	}
}

func TestWorkoutVersions_Revert(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "fitness_plan_weeks", "fitness_plans", "workout_exercises", "workout_sections", "workouts", "users")
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	_, adjusted := adjustedAIWorkout(t, userID)
	base := srv.URL + "/levitate/v1/my-workouts/" + adjusted + "/versions/"

	resp := doRequest(t, "POST", base+"1/revert", token, "")
	var w struct {
		Version       int     `json:"version"`
		VersionAuthor string  `json:"version_author"`
		VersionReason *string `json:"version_reason"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&w); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("revert: got %d, want 201", resp.StatusCode)
	}
	if w.Version != 3 || w.VersionAuthor != "user" || w.VersionReason == nil || *w.VersionReason != "Reverted to version 1." {
		t.Errorf("revert = %+v, want v3 by the user", w)
	}

	for path, want := range map[string]int{
		"3/revert":  http.StatusUnprocessableEntity,
		"0/revert":  http.StatusBadRequest,
		"x/revert":  http.StatusBadRequest,
		"42/revert": http.StatusNotFound,
	} {
		resp := doRequest(t, "POST", base+path, token, "")
		resp.Body.Close()
		if resp.StatusCode != want {
			t.Errorf("POST %s: got %d, want %d", path, resp.StatusCode, want)
		}
	}
}

func TestWorkoutVersions_MalformedIDIsNotFound(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "workouts", "users")
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	for _, req := range []struct{ method, path, body string }{
		{"PUT", "/levitate/v1/my-workouts/not-a-uuid/adaptive", `{"enabled":true}`},
		{"GET", "/levitate/v1/my-workouts/not-a-uuid/versions", ""},
		{"POST", "/levitate/v1/my-workouts/not-a-uuid/versions/1/revert", ""},
	} {
		resp := doRequest(t, req.method, srv.URL+req.path, token, req.body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("%s %s: got %d, want 404", req.method, req.path, resp.StatusCode)
		}
	}
}

// An edit saved from a version the engine has since superseded is refused
// rather than written as a second copy of the engine's version number.
func TestWorkoutUpdate_StaleVersionConflicts(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "fitness_plan_weeks", "fitness_plans", "workout_exercises", "workout_sections", "workouts", "users")
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	original, adjusted := adjustedAIWorkout(t, userID)

	body := `{"name":"Lower A","default_session_mode":"youLead"}`
	resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/my-workouts/"+original, token, body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Errorf("edit of a superseded version: got %d, want 409", resp.StatusCode)
	}
	resp = doRequest(t, "PUT", srv.URL+"/levitate/v1/my-workouts/"+adjusted, token, body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("edit of the latest version: got %d, want 200", resp.StatusCode)
	}
}

// Exercise edits aimed at a version the engine has superseded answer 409, as
// a workout edit does, instead of landing on a version nobody will see.
func TestWorkoutExerciseEdits_StaleVersionConflicts(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "fitness_plan_weeks", "fitness_plans", "workout_exercise_sets", "workout_exercises", "workout_sections", "workouts", "users")
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	original, adjusted := adjustedAIWorkout(t, userID)
	base := srv.URL + "/levitate/v1/my-workouts/"

	store := db.NewWorkoutStore(pool)
	old, err := store.GetWithExercises(context.Background(), original, userID)
	if err != nil {
		t.Fatal(err)
	}
	add := `{"movement_name":"Curl","exercise_name":"Curl","exercise_type":"set","section":"main"}`
	for _, c := range []struct{ method, path, body string }{
		{"POST", original + "/exercises", add},
		{"DELETE", original + "/exercises/" + old.Exercises[0].ID, ""},
		{"POST", original + "/sections", `{"name":"Finisher"}`},
	} {
		resp := doRequest(t, c.method, base+c.path, token, c.body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusConflict {
			t.Errorf("%s %s on a superseded version: got %d, want 409", c.method, c.path, resp.StatusCode)
		}
	}

	resp := doRequest(t, "POST", base+adjusted+"/exercises", token, add)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Errorf("adding to the latest version: got %d, want 201", resp.StatusCode)
	}
}

func TestWorkoutLatest_ResolvesSupersededVersion(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "fitness_plan_weeks", "fitness_plans", "workout_exercise_sets", "workout_exercises", "workout_sections", "workouts", "users")
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	original, adjusted := adjustedAIWorkout(t, userID)
	base := srv.URL + "/levitate/v1/my-workouts/"

	for _, id := range []string{original, adjusted} {
		resp := doRequest(t, "GET", base+id+"/latest", token, "")
		var got struct {
			ID string `json:"id"`
		}
		json.NewDecoder(resp.Body).Decode(&got)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK || got.ID != adjusted {
			t.Errorf("latest of %s: got %d %q, want 200 %q", id, resp.StatusCode, got.ID, adjusted)
		}
	}

	resp := doRequest(t, "GET", base+original+"/latest", "", "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("no token: got %d, want 401", resp.StatusCode)
	}
	otherToken := testutil.SignedToken(t, testutil.User(t, pool), testSecret)
	for _, c := range []struct{ id, token string }{
		{"not-a-uuid", token},
		{"00000000-0000-0000-0000-000000000000", token},
		{original, otherToken},
	} {
		resp := doRequest(t, "GET", base+c.id+"/latest", c.token, "")
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("latest of %s: got %d, want 404", c.id, resp.StatusCode)
		}
	}
}
