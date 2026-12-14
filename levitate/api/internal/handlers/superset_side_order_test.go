package handlers_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

func decodeSupersetSideOrder(t *testing.T, resp *http.Response) any {
	t.Helper()
	var ss map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&ss); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return ss["side_order"]
}

// createSideOrderGroup makes a two-exercise group through the API and returns
// its ID and the URL that updates it.
func createSideOrderGroup(t *testing.T, srvURL, token, workoutID, exA, exB, sideOrder string) (string, string) {
	t.Helper()
	resp := doRequest(t, "POST", fmt.Sprintf("%s/levitate/v1/my-workouts/%s/supersets/with-exercises", srvURL, workoutID), token,
		fmt.Sprintf(`{"name":"Pair","side_order":%q,"exercise_ids":[%q,%q]}`, sideOrder, exA, exB))
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST with-exercises side_order=%s: got %d, want 201", sideOrder, resp.StatusCode)
	}
	var detail struct {
		Supersets []struct {
			ID        string `json:"id"`
			SideOrder string `json:"side_order"`
		} `json:"supersets"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&detail); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(detail.Supersets) != 1 || detail.Supersets[0].SideOrder != sideOrder {
		t.Fatalf("supersets = %+v, want one with side_order %s", detail.Supersets, sideOrder)
	}
	id := detail.Supersets[0].ID
	return id, fmt.Sprintf("%s/levitate/v1/my-workouts/%s/supersets/%s", srvURL, workoutID, id)
}

func TestWorkouts_CreateSuperset_SideOrder(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "workout_exercises", "workout_supersets", "workouts", "users")
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	workoutID := createTestWorkout(t, pool, userID, "Side Order Create WRKT")
	url := fmt.Sprintf("%s/levitate/v1/my-workouts/%s/supersets", srv.URL, workoutID)

	for _, tc := range []struct {
		body string
		want string
	}{
		{`{"name":"Default"}`, "per_exercise"},
		{`{"name":"Per exercise","side_order":"per_exercise"}`, "per_exercise"},
		{`{"name":"Per side","side_order":"per_side"}`, "per_side"},
	} {
		resp := doRequest(t, "POST", url, token, tc.body)
		if resp.StatusCode != http.StatusCreated {
			resp.Body.Close()
			t.Fatalf("POST %s: got %d, want 201", tc.body, resp.StatusCode)
		}
		if got := decodeSupersetSideOrder(t, resp); got != tc.want {
			t.Errorf("POST %s: side_order = %v, want %v", tc.body, got, tc.want)
		}
		resp.Body.Close()
	}
}

func TestWorkouts_CreateSuperset_SideOrderUnauthenticated(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "workout_exercises", "workout_supersets", "workouts", "users")
	userID := testutil.User(t, pool)
	workoutID := createTestWorkout(t, pool, userID, "Side Order Unauth WRKT")

	resp := doRequest(t, "POST", fmt.Sprintf("%s/levitate/v1/my-workouts/%s/supersets", srv.URL, workoutID), "", `{"side_order":"per_side"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("POST without token: got %d, want 401", resp.StatusCode)
	}
}

func TestWorkouts_Superset_UnknownSideOrderRejected(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "workout_exercises", "workout_supersets", "workouts", "users")
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	workoutID := createTestWorkout(t, pool, userID, "Side Order Invalid WRKT")
	supersetID := createTestSuperset(t, pool, workoutID, "Pair")
	exA := createTestWorkoutExercise(t, pool, workoutID, "A")
	exB := createTestWorkoutExercise(t, pool, workoutID, "B")
	base := fmt.Sprintf("%s/levitate/v1/my-workouts/%s/supersets", srv.URL, workoutID)

	for _, sideOrder := range []string{"", "left_first", "PER_SIDE"} {
		for _, tc := range []struct {
			method, url, body string
		}{
			{"POST", base, fmt.Sprintf(`{"side_order":%q}`, sideOrder)},
			{"PUT", base + "/" + supersetID, fmt.Sprintf(`{"side_order":%q}`, sideOrder)},
			{"POST", base + "/with-exercises", fmt.Sprintf(`{"side_order":%q,"exercise_ids":[%q,%q]}`, sideOrder, exA, exB)},
		} {
			resp := doRequest(t, tc.method, tc.url, token, tc.body)
			resp.Body.Close()
			if resp.StatusCode != http.StatusBadRequest {
				t.Errorf("%s %s side_order=%q: got %d, want 400", tc.method, tc.url, sideOrder, resp.StatusCode)
			}
		}
	}
}

func TestWorkouts_UpdateSuperset_OmittedSideOrderKeepsStoredValue(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "workout_exercises", "workout_supersets", "workouts", "users")
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	workoutID := createTestWorkout(t, pool, userID, "Side Order Keep WRKT")
	supersetID := createTestSuperset(t, pool, workoutID, "Pair")
	url := fmt.Sprintf("%s/levitate/v1/my-workouts/%s/supersets/%s", srv.URL, workoutID, supersetID)

	resp := doRequest(t, "PUT", url, token, `{"rounds":3,"side_order":"per_side"}`)
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		t.Fatalf("PUT side_order=per_side: got %d, want 200", resp.StatusCode)
	}
	if got := decodeSupersetSideOrder(t, resp); got != "per_side" {
		t.Errorf("side_order after setting it = %v, want per_side", got)
	}
	resp.Body.Close()

	// The body a shipped iOS build sends: every column but side_order.
	resp = doRequest(t, "PUT", url, token, `{"rounds":4,"is_optional":false,"rest_between_exercises_sec":30,"rest_after_round_sec":90,"setup_sec":0}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT without side_order: got %d, want 200", resp.StatusCode)
	}
	if got := decodeSupersetSideOrder(t, resp); got != "per_side" {
		t.Errorf("side_order after update without it = %v, want per_side", got)
	}
}

func TestWorkouts_Superset_ChoiceGroupRefusesPerSide(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "workout_exercises", "workout_supersets", "workouts", "users")
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	workoutID := createTestWorkout(t, pool, userID, "Side Order Choice WRKT")
	exA := createTestWorkoutExercise(t, pool, workoutID, "A")
	exB := createTestWorkoutExercise(t, pool, workoutID, "B")

	resp := doRequest(t, "POST", fmt.Sprintf("%s/levitate/v1/my-workouts/%s/supersets/with-exercises", srv.URL, workoutID), token,
		fmt.Sprintf(`{"name":"Pick one","group_kind":"choice","side_order":"per_side","exercise_ids":[%q,%q]}`, exA, exB))
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("POST choice group with per_side: got %d, want 422", resp.StatusCode)
	}

	_, url := createSideOrderGroup(t, srv.URL, token, workoutID, exA, exB, "per_side")
	resp = doRequest(t, "PUT", url, token, `{"group_kind":"choice","side_order":"per_side"}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("PUT choice with per_side: got %d, want 422", resp.StatusCode)
	}
}

func TestWorkouts_UpdateSuperset_ConvertingToChoiceResetsSideOrder(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "workout_exercises", "workout_supersets", "workouts", "users")
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	workoutID := createTestWorkout(t, pool, userID, "Side Order Reset WRKT")
	exA := createTestWorkoutExercise(t, pool, workoutID, "A")
	exB := createTestWorkoutExercise(t, pool, workoutID, "B")
	_, url := createSideOrderGroup(t, srv.URL, token, workoutID, exA, exB, "per_side")

	resp := doRequest(t, "PUT", url, token, `{"name":"Pair","group_kind":"choice"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT group_kind=choice: got %d, want 200", resp.StatusCode)
	}
	if got := decodeSupersetSideOrder(t, resp); got != "per_exercise" {
		t.Errorf("side_order after converting to choice = %v, want per_exercise", got)
	}
}

func TestWorkouts_Clone_CarriesSideOrder(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "users")
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	workoutID := createTestWorkout(t, pool, userID, "Side Order Clone WRKT")
	exA := createTestWorkoutExercise(t, pool, workoutID, "A")
	exB := createTestWorkoutExercise(t, pool, workoutID, "B")
	createSideOrderGroup(t, srv.URL, token, workoutID, exA, exB, "per_side")

	resp := doRequest(t, "POST", fmt.Sprintf("%s/levitate/v1/my-workouts/%s/clone", srv.URL, workoutID), token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST clone: got %d, want 201", resp.StatusCode)
	}
	var detail struct {
		Supersets []struct {
			SideOrder string `json:"side_order"`
		} `json:"supersets"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&detail); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(detail.Supersets) != 1 || detail.Supersets[0].SideOrder != "per_side" {
		t.Errorf("cloned supersets = %+v, want one with side_order per_side", detail.Supersets)
	}
}
