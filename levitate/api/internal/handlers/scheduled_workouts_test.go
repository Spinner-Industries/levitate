package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// ─── List ─────────────────────────────────────────────────────────────────────

func TestScheduledWorkouts_List_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/scheduled-workouts", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /scheduled-workouts (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestScheduledWorkouts_List_Empty(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "scheduled_workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/scheduled-workouts", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /scheduled-workouts: got %d, want 200", resp.StatusCode)
	}
	var items []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&items); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(items) != 0 {
		t.Errorf("expected empty list for new user, got %d items", len(items))
	}
}

func TestScheduledWorkouts_List_IsolatedByUser(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "scheduled_workouts", "users")

	user1ID := testutil.User(t, pool)
	token1 := testutil.SignedToken(t, user1ID, testSecret)

	user2ID := testutil.User(t, pool)
	token2 := testutil.SignedToken(t, user2ID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/scheduled-workouts", token1,
		`{"date":"2026-06-01"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create scheduled workout as user1: got %d, want 201", r1.StatusCode)
	}

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/scheduled-workouts", token2, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /scheduled-workouts as user2: got %d, want 200", resp.StatusCode)
	}
	var items []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&items); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(items) != 0 {
		t.Errorf("user2 should not see user1's scheduled workouts, got %d items", len(items))
	}
}

// TestScheduledWorkouts_List_AssignedByCoach verifies that /scheduled-workouts
// flags workouts owned by someone else (a coach) with assigned_by_coach=true and
// the coach's name, while the user's own scheduled workouts are not flagged.
func TestScheduledWorkouts_List_AssignedByCoach(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "scheduled_workouts", "user_workout_library",
		"workout_exercises", "workout_supersets", "workouts", "user_profiles", "users")

	coachID := testutil.UserWithProfile(t, pool, "pro") // profile name = "Test User"
	clientID := testutil.User(t, pool)
	clientToken := testutil.SignedToken(t, clientID, testSecret)

	// Coach-owned workout scheduled for the client → assigned by coach.
	coachWorkoutID := createTestWorkout(t, pool, coachID, "Coach Assigned SCHED")
	createTestScheduledWorkout(t, pool, clientID, coachWorkoutID)
	// The client's own workout scheduled for themselves → not assigned.
	ownWorkoutID := createTestWorkout(t, pool, clientID, "Client Own SCHED")
	createTestScheduledWorkout(t, pool, clientID, ownWorkoutID)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/scheduled-workouts", clientToken, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /scheduled-workouts: got %d, want 200", resp.StatusCode)
	}
	var items []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&items); err != nil {
		t.Fatalf("decode: %v", err)
	}
	byWorkout := make(map[string]map[string]any, len(items))
	for _, it := range items {
		if wid, ok := it["workout_id"].(string); ok {
			byWorkout[wid] = it
		}
	}

	assigned := byWorkout[coachWorkoutID]
	if assigned == nil {
		t.Fatalf("coach-assigned workout %s missing from list", coachWorkoutID)
	}
	if assigned["assigned_by_coach"] != true {
		t.Errorf("assigned_by_coach: got %v, want true", assigned["assigned_by_coach"])
	}
	if assigned["coach_name"] != "Test User" {
		t.Errorf("coach_name: got %v, want %q", assigned["coach_name"], "Test User")
	}

	own := byWorkout[ownWorkoutID]
	if own == nil {
		t.Fatalf("own workout %s missing from list", ownWorkoutID)
	}
	if own["assigned_by_coach"] != false {
		t.Errorf("own assigned_by_coach: got %v, want false", own["assigned_by_coach"])
	}
	if own["coach_name"] != nil {
		t.Errorf("own coach_name: got %v, want nil", own["coach_name"])
	}
}

// ─── Create ───────────────────────────────────────────────────────────────────

func TestScheduledWorkouts_Create_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/scheduled-workouts", "",
		`{"date":"2026-06-01"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("POST /scheduled-workouts (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestScheduledWorkouts_Create(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "scheduled_workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/scheduled-workouts", token,
		`{"date":"2026-06-15"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /scheduled-workouts: got %d, want 201", resp.StatusCode)
	}
	var item map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&item); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if item["id"] == nil || item["id"] == "" {
		t.Errorf("expected non-empty id, got %v", item["id"])
	}
	if item["user_id"] != userID {
		t.Errorf("user_id: got %v, want %s", item["user_id"], userID)
	}
}

func TestScheduledWorkouts_Create_RejectsObjectionableWorkout(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "scheduled_workouts", "workouts", "users")
	userID := testutil.User(t, pool)
	var workoutID string
	if err := pool.QueryRow(context.Background(), `INSERT INTO workouts (name, created_by) VALUES ('objectionable workout', $1) RETURNING id`, userID).Scan(&workoutID); err != nil {
		t.Fatalf("seed workout: %v", err)
	}

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/scheduled-workouts",
		testutil.SignedToken(t, userID, testSecret), fmt.Sprintf(`{"workout_id":%q,"date":"2026-06-15"}`, workoutID))
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("objectionable workout: got %d, want 422", resp.StatusCode)
	}
}

func TestScheduledWorkouts_Create_MissingDate(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "scheduled_workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/scheduled-workouts", token, `{}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("POST /scheduled-workouts missing date: got %d, want 400", resp.StatusCode)
	}
}

func TestScheduledWorkouts_Create_BadBody(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "scheduled_workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/scheduled-workouts", token, "not-json{{{")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("POST /scheduled-workouts bad body: got %d, want 400", resp.StatusCode)
	}
}

// ─── Update ───────────────────────────────────────────────────────────────────

func TestScheduledWorkouts_Update_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/scheduled-workouts/00000000-0000-0000-0000-000000000000",
		"", `{"date":"2026-07-01"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("PUT /scheduled-workouts/{id} (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestScheduledWorkouts_Update(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "scheduled_workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/scheduled-workouts", token,
		`{"date":"2026-06-01"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create: got %d, want 201", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)

	r2 := doRequest(t, "PUT", srv.URL+"/levitate/v1/scheduled-workouts/"+id, token,
		`{"date":"2026-07-04"}`)
	defer r2.Body.Close()

	if r2.StatusCode != http.StatusOK {
		t.Fatalf("PUT /scheduled-workouts/%s: got %d, want 200", id, r2.StatusCode)
	}
	var updated map[string]any
	if err := json.NewDecoder(r2.Body).Decode(&updated); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if updated["id"] != id {
		t.Errorf("id: got %v, want %s", updated["id"], id)
	}
}

func TestScheduledWorkouts_Update_WrongUser(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "scheduled_workouts", "users")

	user1ID := testutil.User(t, pool)
	token1 := testutil.SignedToken(t, user1ID, testSecret)

	user2ID := testutil.User(t, pool)
	token2 := testutil.SignedToken(t, user2ID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/scheduled-workouts", token1,
		`{"date":"2026-06-01"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create as user1: got %d, want 201", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)

	r2 := doRequest(t, "PUT", srv.URL+"/levitate/v1/scheduled-workouts/"+id, token2,
		`{"date":"2026-08-01"}`)
	defer r2.Body.Close()

	if r2.StatusCode != http.StatusNotFound {
		t.Fatalf("PUT other user's scheduled workout: got %d, want 404", r2.StatusCode)
	}
}

func TestScheduledWorkouts_Update_WithFlagFields(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "scheduled_workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/scheduled-workouts", token,
		`{"date":"2026-06-01"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create: got %d, want 201", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)

	// PUT with flag fields set.
	r2 := doRequest(t, "PUT", srv.URL+"/levitate/v1/scheduled-workouts/"+id, token,
		`{"date":"2026-06-01","flag_reason":"wrong_exercise","flag_note":"sets are for the wrong day"}`)
	defer r2.Body.Close()
	if r2.StatusCode != http.StatusOK {
		t.Fatalf("PUT with flag fields: got %d, want 200", r2.StatusCode)
	}
	var updated map[string]any
	if err := json.NewDecoder(r2.Body).Decode(&updated); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if updated["flag_reason"] != "wrong_exercise" {
		t.Errorf("flag_reason: got %v, want wrong_exercise", updated["flag_reason"])
	}
	if updated["flag_note"] != "sets are for the wrong day" {
		t.Errorf("flag_note: got %v, want 'sets are for the wrong day'", updated["flag_note"])
	}

	// PUT without flag fields — existing flag columns must be preserved.
	r3 := doRequest(t, "PUT", srv.URL+"/levitate/v1/scheduled-workouts/"+id, token,
		`{"date":"2026-06-02"}`)
	defer r3.Body.Close()
	if r3.StatusCode != http.StatusOK {
		t.Fatalf("PUT without flag fields: got %d, want 200", r3.StatusCode)
	}
	var preserved map[string]any
	if err := json.NewDecoder(r3.Body).Decode(&preserved); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if preserved["flag_reason"] != "wrong_exercise" {
		t.Errorf("flag_reason after omit: got %v, want wrong_exercise (should be preserved)", preserved["flag_reason"])
	}
	if preserved["flag_note"] != "sets are for the wrong day" {
		t.Errorf("flag_note after omit: got %v, want preserved", preserved["flag_note"])
	}
}

func TestScheduledWorkouts_Update_InvalidFlagReason(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "scheduled_workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/scheduled-workouts", token,
		`{"date":"2026-06-01"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create: got %d, want 201", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)

	resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/scheduled-workouts/"+id, token,
		`{"date":"2026-06-01","flag_reason":"bad_value"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("PUT with invalid flag_reason: got %d, want 400", resp.StatusCode)
	}
}

// ─── Delete ───────────────────────────────────────────────────────────────────

func TestScheduledWorkouts_Delete_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "DELETE",
		srv.URL+"/levitate/v1/scheduled-workouts/00000000-0000-0000-0000-000000000000",
		"", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("DELETE /scheduled-workouts/{id} (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestScheduledWorkouts_Delete(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "scheduled_workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/scheduled-workouts", token,
		`{"date":"2026-06-20"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create: got %d, want 201", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)

	r2 := doRequest(t, "DELETE", srv.URL+"/levitate/v1/scheduled-workouts/"+id, token, "")
	defer r2.Body.Close()

	if r2.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE /scheduled-workouts/%s: got %d, want 204", id, r2.StatusCode)
	}

	r3 := doRequest(t, "GET", srv.URL+"/levitate/v1/scheduled-workouts", token, "")
	defer r3.Body.Close()
	var items []map[string]any
	json.NewDecoder(r3.Body).Decode(&items)
	if len(items) != 0 {
		t.Errorf("expected 0 items after delete, got %d", len(items))
	}
}

func TestScheduledWorkouts_Delete_WrongUser(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "scheduled_workouts", "users")

	user1ID := testutil.User(t, pool)
	token1 := testutil.SignedToken(t, user1ID, testSecret)

	user2ID := testutil.User(t, pool)
	token2 := testutil.SignedToken(t, user2ID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/scheduled-workouts", token1,
		`{"date":"2026-06-01"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create as user1: got %d, want 201", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)

	r2 := doRequest(t, "DELETE", srv.URL+"/levitate/v1/scheduled-workouts/"+id, token2, "")
	defer r2.Body.Close()

	if r2.StatusCode != http.StatusNotFound {
		t.Fatalf("DELETE other user's scheduled workout: got %d, want 404", r2.StatusCode)
	}
}

func TestScheduledWorkouts_Create_OtherUsersWorkoutNotFound(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "scheduled_workouts", "workouts", "users")
	ownerID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	workoutID := createTestWorkout(t, pool, ownerID, "Someone Else's SCHED")

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/scheduled-workouts",
		testutil.SignedToken(t, otherID, testSecret), fmt.Sprintf(`{"workout_id":%q,"date":"2026-12-01"}`, workoutID))
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("other user's workout: got %d, want 404", resp.StatusCode)
	}

	list := doRequest(t, "GET", srv.URL+"/levitate/v1/scheduled-workouts", testutil.SignedToken(t, otherID, testSecret), "")
	defer list.Body.Close()
	var items []map[string]any
	json.NewDecoder(list.Body).Decode(&items)
	if len(items) != 0 {
		t.Fatalf("other user's list: got %d items, want 0", len(items))
	}
}

// ─── Dates ────────────────────────────────────────────────────────────────────

// badDates are dates the scheduling routes answer with a 400.
var badDates = []string{"2026-13-45", "2026-02-30", "tomorrow", "2026-6-1", "06/01/2026", "2026-06-01T25:00:00Z"}

// wantBadDate checks resp is a 400 with message.
func wantBadDate(t *testing.T, resp *http.Response, date, message string) {
	t.Helper()
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusBadRequest || strings.TrimSpace(string(body)) != message {
		t.Errorf("date %q: got %d %q, want 400 %q", date, resp.StatusCode, body, message)
	}
}

func countRows(t *testing.T, db testutil.DBTX, table string) int {
	t.Helper()
	var n int
	if err := db.QueryRow(context.Background(), `SELECT count(*) FROM `+table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestScheduledWorkouts_MalformedDate(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "scheduled_workouts", "users")
	token := testutil.SignedToken(t, testutil.User(t, pool), testSecret)

	for _, date := range badDates {
		wantBadDate(t, doRequest(t, "POST", srv.URL+"/levitate/v1/scheduled-workouts", token,
			`{"date":"`+date+`"}`), date, "date must be YYYY-MM-DD")
	}
	if n := countRows(t, pool, "scheduled_workouts"); n != 0 {
		t.Fatalf("malformed dates scheduled %d workouts", n)
	}

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/scheduled-workouts", token, `{"date":"2026-06-01","notes":"gym"}`)
	defer r1.Body.Close()
	var sw map[string]any
	json.NewDecoder(r1.Body).Decode(&sw)
	id := sw["id"].(string)
	for _, date := range badDates {
		wantBadDate(t, doRequest(t, "PUT", srv.URL+"/levitate/v1/scheduled-workouts/"+id, token,
			`{"date":"`+date+`","notes":"changed"}`), date, "date must be YYYY-MM-DD")
	}
	var stored string
	if err := pool.QueryRow(context.Background(),
		`SELECT date::text || ' ' || notes FROM scheduled_workouts WHERE id = $1`, id).Scan(&stored); err != nil || stored != "2026-06-01 gym" {
		t.Errorf("after malformed updates: %q, err %v, want 2026-06-01 gym", stored, err)
	}
}

// The app's flag form sends back the date as the API returned it, a full
// timestamp.
func TestScheduledWorkouts_Update_AcceptsTheReturnedDate(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "scheduled_workouts", "users")
	token := testutil.SignedToken(t, testutil.User(t, pool), testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/scheduled-workouts", token, `{"date":"2026-06-01"}`)
	defer r1.Body.Close()
	var sw map[string]any
	json.NewDecoder(r1.Body).Decode(&sw)
	date := sw["date"].(string)
	if date != "2026-06-01T00:00:00Z" {
		t.Fatalf("returned date: got %q, want a full timestamp", date)
	}

	r2 := doRequest(t, "PUT", srv.URL+"/levitate/v1/scheduled-workouts/"+sw["id"].(string), token,
		`{"date":"`+date+`","flag_reason":"missing_info"}`)
	defer r2.Body.Close()
	var updated map[string]any
	json.NewDecoder(r2.Body).Decode(&updated)
	if r2.StatusCode != http.StatusOK || updated["date"] != date || updated["flag_reason"] != "missing_info" {
		t.Errorf("flag with the returned date: got %d %v", r2.StatusCode, updated)
	}
}
