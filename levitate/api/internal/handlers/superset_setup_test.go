package handlers_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

func decodeSupersetSetupSec(t *testing.T, resp *http.Response) any {
	t.Helper()
	var ss map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&ss); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return ss["setup_sec"]
}

func TestWorkouts_CreateSuperset_SetupSec(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "workout_exercises", "workout_supersets", "workouts", "users")
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	workoutID := createTestWorkout(t, pool, userID, "Setup Create WRKT")
	url := fmt.Sprintf("%s/levitate/v1/my-workouts/%s/supersets", srv.URL, workoutID)

	for _, tc := range []struct {
		body string
		want float64
	}{
		{`{"name":"No setup"}`, 0},
		{`{"name":"Setup","setup_sec":60}`, 60},
	} {
		resp := doRequest(t, "POST", url, token, tc.body)
		if resp.StatusCode != http.StatusCreated {
			resp.Body.Close()
			t.Fatalf("POST %s: got %d, want 201", tc.body, resp.StatusCode)
		}
		if got := decodeSupersetSetupSec(t, resp); got != tc.want {
			t.Errorf("POST %s: setup_sec = %v, want %v", tc.body, got, tc.want)
		}
		resp.Body.Close()
	}
}

func TestWorkouts_CreateSuperset_SetupSecUnauthenticated(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "workout_exercises", "workout_supersets", "workouts", "users")
	userID := testutil.User(t, pool)
	workoutID := createTestWorkout(t, pool, userID, "Setup Unauth WRKT")

	resp := doRequest(t, "POST", fmt.Sprintf("%s/levitate/v1/my-workouts/%s/supersets", srv.URL, workoutID), "", `{"setup_sec":60}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("POST without token: got %d, want 401", resp.StatusCode)
	}
}

func TestWorkouts_Superset_SetupSecOutOfRangeRejected(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "workout_exercises", "workout_supersets", "workouts", "users")
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	workoutID := createTestWorkout(t, pool, userID, "Setup Range WRKT")
	supersetID := createTestSuperset(t, pool, workoutID, "Pair")
	exA := createTestWorkoutExercise(t, pool, workoutID, "A")
	exB := createTestWorkoutExercise(t, pool, workoutID, "B")
	base := fmt.Sprintf("%s/levitate/v1/my-workouts/%s/supersets", srv.URL, workoutID)

	for _, setup := range []int{-1, 601} {
		for _, tc := range []struct {
			method, url, body string
		}{
			{"POST", base, fmt.Sprintf(`{"setup_sec":%d}`, setup)},
			{"PUT", base + "/" + supersetID, fmt.Sprintf(`{"setup_sec":%d}`, setup)},
			{"POST", base + "/with-exercises", fmt.Sprintf(`{"setup_sec":%d,"exercise_ids":[%q,%q]}`, setup, exA, exB)},
		} {
			resp := doRequest(t, tc.method, tc.url, token, tc.body)
			resp.Body.Close()
			if resp.StatusCode != http.StatusBadRequest {
				t.Errorf("%s %s setup_sec=%d: got %d, want 400", tc.method, tc.url, setup, resp.StatusCode)
			}
		}
	}
}

func TestWorkouts_UpdateSuperset_OmittedSetupSecKeepsStoredValue(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "workout_exercises", "workout_supersets", "workouts", "users")
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	workoutID := createTestWorkout(t, pool, userID, "Setup Keep WRKT")
	supersetID := createTestSuperset(t, pool, workoutID, "Pair")
	url := fmt.Sprintf("%s/levitate/v1/my-workouts/%s/supersets/%s", srv.URL, workoutID, supersetID)

	resp := doRequest(t, "PUT", url, token, `{"rounds":3,"setup_sec":60}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT setup_sec=60: got %d, want 200", resp.StatusCode)
	}

	// The body a shipped iOS build sends: every column but setup_sec.
	resp = doRequest(t, "PUT", url, token, `{"rounds":4,"is_optional":false,"rest_between_exercises_sec":30,"rest_after_round_sec":90}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT without setup_sec: got %d, want 200", resp.StatusCode)
	}
	if got := decodeSupersetSetupSec(t, resp); got != float64(60) {
		t.Errorf("setup_sec after update without it = %v, want 60", got)
	}
}

func TestWorkouts_UpdateSuperset_ZeroSetupSecClearsIt(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "workout_exercises", "workout_supersets", "workouts", "users")
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	workoutID := createTestWorkout(t, pool, userID, "Setup Clear WRKT")
	supersetID := createTestSuperset(t, pool, workoutID, "Pair")
	url := fmt.Sprintf("%s/levitate/v1/my-workouts/%s/supersets/%s", srv.URL, workoutID, supersetID)

	resp := doRequest(t, "PUT", url, token, `{"rounds":3,"setup_sec":60}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT setup_sec=60: got %d, want 200", resp.StatusCode)
	}
	resp = doRequest(t, "PUT", url, token, `{"rounds":3,"setup_sec":0}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT setup_sec=0: got %d, want 200", resp.StatusCode)
	}
	if got := decodeSupersetSetupSec(t, resp); got != float64(0) {
		t.Errorf("setup_sec after explicit 0 = %v, want 0", got)
	}
}

func TestWorkouts_CreateSupersetWithExercises_SetupSec(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "workout_exercises", "workout_supersets", "workouts", "users")
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	workoutID := createTestWorkout(t, pool, userID, "Setup With Exercises WRKT")
	exA := createTestWorkoutExercise(t, pool, workoutID, "A")
	exB := createTestWorkoutExercise(t, pool, workoutID, "B")

	resp := doRequest(t, "POST", fmt.Sprintf("%s/levitate/v1/my-workouts/%s/supersets/with-exercises", srv.URL, workoutID), token,
		fmt.Sprintf(`{"name":"Pair","setup_sec":60,"exercise_ids":[%q,%q]}`, exA, exB))
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST with-exercises: got %d, want 201", resp.StatusCode)
	}
	var detail struct {
		Supersets []struct {
			SetupSec int `json:"setup_sec"`
		} `json:"supersets"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&detail); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(detail.Supersets) != 1 || detail.Supersets[0].SetupSec != 60 {
		t.Errorf("supersets = %+v, want one with setup_sec 60", detail.Supersets)
	}
}
