package handlers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// ADR 031 Task 14: PUT /my-workouts/{id}/adaptive.

type adaptiveWorkoutResponse struct {
	ID              string  `json:"id"`
	RootID          string  `json:"root_id"`
	CreatedBy       *string `json:"created_by"`
	Origin          string  `json:"origin"`
	AdaptiveEnabled bool    `json:"adaptive_enabled"`
	SourceRootID    *string `json:"source_root_id"`
	WorkoutType     string  `json:"workout_type"`
}

func putAdaptive(t *testing.T, url, token, workoutID, body string) (*http.Response, adaptiveWorkoutResponse) {
	t.Helper()
	resp := doRequest(t, "PUT", url+"/levitate/v1/my-workouts/"+workoutID+"/adaptive", token, body)
	var out adaptiveWorkoutResponse
	if resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusCreated {
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			t.Fatalf("decode: %v", err)
		}
	}
	resp.Body.Close()
	return resp, out
}

func listingAdaptiveState(t *testing.T, pool testutil.DBTX, listingID string) (bool, int) {
	t.Helper()
	var adaptive bool
	var versions int
	if err := pool.QueryRow(context.Background(),
		`SELECT bool_or(adaptive_enabled), count(*) FROM workouts
		 WHERE root_id = (SELECT root_id FROM workouts WHERE id = $1)`, listingID,
	).Scan(&adaptive, &versions); err != nil {
		t.Fatal(err)
	}
	return adaptive, versions
}

func TestWorkoutAdaptive_OwnWorkoutToggle(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_sections", "workouts", "users")
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	workoutID := createTestWorkout(t, pool, userID, "Own Adaptive WRKT")

	resp, got := putAdaptive(t, srv.URL, token, workoutID, `{"enabled":true}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("enable: got %d, want 200", resp.StatusCode)
	}
	if got.ID != workoutID || !got.AdaptiveEnabled || got.Origin != "user" {
		t.Fatalf("enable: got %+v, want same workout, adaptive, origin user", got)
	}

	resp, got = putAdaptive(t, srv.URL, token, workoutID, `{"enabled":false}`)
	if resp.StatusCode != http.StatusOK || got.AdaptiveEnabled {
		t.Fatalf("disable: got %d %+v, want 200 and not adaptive", resp.StatusCode, got)
	}
}

func TestWorkoutAdaptive_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	resp, _ := putAdaptive(t, srv.URL, "", "00000000-0000-0000-0000-000000000000", `{"enabled":true}`)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("got %d, want 401", resp.StatusCode)
	}
}

func TestWorkoutAdaptive_InvalidInputAndNotFound(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_sections", "workouts", "users")
	userID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	workoutID := createTestWorkout(t, pool, userID, "Adaptive Input WRKT")
	othersID := createTestWorkout(t, pool, otherID, "Someone Else WRKT")

	for _, body := range []string{`{}`, `not json`} {
		if resp, _ := putAdaptive(t, srv.URL, token, workoutID, body); resp.StatusCode != http.StatusBadRequest {
			t.Errorf("body %q: got %d, want 400", body, resp.StatusCode)
		}
	}
	if resp, _ := putAdaptive(t, srv.URL, token, "00000000-0000-0000-0000-000000000000", `{"enabled":true}`); resp.StatusCode != http.StatusNotFound {
		t.Errorf("missing workout: got %d, want 404", resp.StatusCode)
	}
	if resp, _ := putAdaptive(t, srv.URL, token, othersID, `{"enabled":true}`); resp.StatusCode != http.StatusNotFound {
		t.Errorf("another user's workout: got %d, want 404", resp.StatusCode)
	}
}

func TestWorkoutAdaptive_MarketplaceOptInCopiesAndNeverTouchesListing(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_sections", "workouts", "users")
	ctx := context.Background()
	trainerID := testutil.User(t, pool)
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	listingID := createTestProfessionalWorkout(t, pool, trainerID, "Trainer Program WRKT")
	var listingRoot string
	if err := pool.QueryRow(ctx, `SELECT root_id FROM workouts WHERE id=$1`, listingID).Scan(&listingRoot); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO user_workout_library (user_id, workout_root_id, source) VALUES ($1, $2, 'marketplace')`, userID, listingRoot); err != nil {
		t.Fatal(err)
	}

	if resp, _ := putAdaptive(t, srv.URL, token, listingID, `{"enabled":true}`); resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("opt in without confirmation: got %d, want 422", resp.StatusCode)
	}

	resp, copy := putAdaptive(t, srv.URL, token, listingID, `{"enabled":true,"confirm_divergence":true}`)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("confirmed opt in: got %d, want 201", resp.StatusCode)
	}
	if copy.ID == listingID || copy.CreatedBy == nil || *copy.CreatedBy != userID {
		t.Fatalf("opt in must return the user's own copy, got %+v", copy)
	}
	if copy.Origin != "marketplace" || !copy.AdaptiveEnabled || copy.WorkoutType != "personalized" {
		t.Errorf("copy = %+v, want personalized marketplace copy with adaptive on", copy)
	}
	if copy.SourceRootID == nil || *copy.SourceRootID != listingRoot {
		t.Errorf("copy source_root_id = %v, want %s", copy.SourceRootID, listingRoot)
	}

	resp, again := putAdaptive(t, srv.URL, token, listingID, `{"enabled":true,"confirm_divergence":true}`)
	if resp.StatusCode != http.StatusOK || again.ID != copy.ID {
		t.Errorf("second opt in: got %d id %s, want 200 reusing copy %s", resp.StatusCode, again.ID, copy.ID)
	}
	resp, off := putAdaptive(t, srv.URL, token, listingID, `{"enabled":false}`)
	if resp.StatusCode != http.StatusOK || off.ID != copy.ID || off.AdaptiveEnabled {
		t.Errorf("opt out via listing: got %d %+v, want copy %s disabled", resp.StatusCode, off, copy.ID)
	}

	if adaptive, versions := listingAdaptiveState(t, pool, listingID); adaptive || versions != 1 {
		t.Errorf("listing adaptive=%v versions=%d, want untouched (false, 1)", adaptive, versions)
	}
}

func TestWorkoutAdaptive_CoachAssignedCopyHasCoachOrigin(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_sections", "workouts", "users")
	ctx := context.Background()
	coachID := testutil.User(t, pool)
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	programID := createTestProfessionalWorkout(t, pool, coachID, "Coach Program WRKT")
	if _, err := pool.Exec(ctx, `
		INSERT INTO user_workout_library (user_id, workout_root_id, source, assigned_by)
		SELECT $1, root_id, 'assigned', $2 FROM workouts WHERE id = $3`, userID, coachID, programID); err != nil {
		t.Fatal(err)
	}

	if resp, _ := putAdaptive(t, srv.URL, token, programID, `{"enabled":true}`); resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("opt in without confirmation: got %d, want 422", resp.StatusCode)
	}
	resp, copy := putAdaptive(t, srv.URL, token, programID, `{"enabled":true,"confirm_divergence":true}`)
	if resp.StatusCode != http.StatusCreated || copy.Origin != "coach" || !copy.AdaptiveEnabled {
		t.Fatalf("confirmed opt in: got %d %+v, want 201 adaptive coach copy", resp.StatusCode, copy)
	}
	if adaptive, versions := listingAdaptiveState(t, pool, programID); adaptive || versions != 1 {
		t.Errorf("coach program adaptive=%v versions=%d, want untouched (false, 1)", adaptive, versions)
	}
}

func TestWorkoutAdaptive_ClonedMarketplaceCopyDefaultsOffAndNeedsConfirmation(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_sections", "workouts", "users")
	trainerID := testutil.User(t, pool)
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	listingID := createTestProfessionalWorkout(t, pool, trainerID, "Cloned Program WRKT")

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/workouts/"+listingID+"/clone", token, "")
	var clone adaptiveWorkoutResponse
	if err := json.NewDecoder(resp.Body).Decode(&clone); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("clone: got %d, want 201", resp.StatusCode)
	}
	if clone.Origin != "marketplace" || clone.AdaptiveEnabled {
		t.Fatalf("clone = %+v, want marketplace origin, adaptive off", clone)
	}

	if resp, _ := putAdaptive(t, srv.URL, token, clone.ID, `{"enabled":true}`); resp.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("opt in own marketplace copy without confirmation: got %d, want 422", resp.StatusCode)
	}
	resp, got := putAdaptive(t, srv.URL, token, clone.ID, `{"enabled":true,"confirm_divergence":true}`)
	if resp.StatusCode != http.StatusOK || got.ID != clone.ID || !got.AdaptiveEnabled {
		t.Errorf("confirmed opt in: got %d %+v, want 200 on the same copy", resp.StatusCode, got)
	}
}

func TestWorkoutAdaptive_ListingOwnerCannotOptInListing(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_sections", "workouts", "users")
	trainerID := testutil.User(t, pool)
	token := testutil.SignedToken(t, trainerID, testSecret)
	listingID := createTestProfessionalWorkout(t, pool, trainerID, "Own Listing WRKT")

	if resp, _ := putAdaptive(t, srv.URL, token, listingID, `{"enabled":true,"confirm_divergence":true}`); resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("got %d, want 422", resp.StatusCode)
	}
	if adaptive, _ := listingAdaptiveState(t, pool, listingID); adaptive {
		t.Error("listing became adaptive")
	}
}
