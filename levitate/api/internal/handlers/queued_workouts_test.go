package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// ─── GET /queued-workouts ─────────────────────────────────────────────────────

func TestQueuedWorkouts_List_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/queued-workouts", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /queued-workouts (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestQueuedWorkouts_List_Empty(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "queued_workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/queued-workouts", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /queued-workouts: got %d, want 200", resp.StatusCode)
	}
	var items []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&items); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(items) != 0 {
		t.Errorf("expected empty list for new user, got %d items", len(items))
	}
}

func TestQueuedWorkouts_List_IsolatedByUser(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "queued_workouts", "users")

	user1ID := testutil.User(t, pool)
	token1 := testutil.SignedToken(t, user1ID, testSecret)
	user2ID := testutil.User(t, pool)
	token2 := testutil.SignedToken(t, user2ID, testSecret)

	r := doRequest(t, "POST", srv.URL+"/levitate/v1/queued-workouts", token1,
		`{"workout_name":"Push Day"}`)
	defer r.Body.Close()
	if r.StatusCode != http.StatusCreated {
		t.Fatalf("POST as user1: got %d, want 201", r.StatusCode)
	}

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/queued-workouts", token2, "")
	defer resp.Body.Close()

	var items []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&items); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(items) != 0 {
		t.Errorf("user2 should not see user1's items, got %d", len(items))
	}
}

// ─── POST /queued-workouts ────────────────────────────────────────────────────

func TestQueuedWorkouts_Create_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/queued-workouts", "",
		`{"workout_name":"Push Day"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("POST (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestQueuedWorkouts_Create_HappyPath(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "queued_workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/queued-workouts", token,
		`{"workout_name":"Pull Day","repeat_weekly":true,"times_per_week":2}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST: got %d, want 201", resp.StatusCode)
	}
	var item map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&item); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if item["workout_name"] != "Pull Day" {
		t.Errorf("workout_name: got %v", item["workout_name"])
	}
	if item["repeat_weekly"] != true {
		t.Errorf("repeat_weekly: got %v", item["repeat_weekly"])
	}
}

func TestQueuedWorkouts_Create_MissingName(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "queued_workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/queued-workouts", token, `{}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("POST (no name): got %d, want 400", resp.StatusCode)
	}
}

// ─── PUT /queued-workouts/{id} ────────────────────────────────────────────────

func TestQueuedWorkouts_Update_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/queued-workouts/00000000-0000-0000-0000-000000000000", "",
		`{"repeat_weekly":true}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("PUT (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestQueuedWorkouts_Update_HappyPath(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "queued_workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	cr := doRequest(t, "POST", srv.URL+"/levitate/v1/queued-workouts", token,
		`{"workout_name":"Cardio"}`)
	defer cr.Body.Close()
	var created map[string]any
	json.NewDecoder(cr.Body).Decode(&created)
	id := created["id"].(string)

	resp := doRequest(t, "PUT",
		fmt.Sprintf("%s/levitate/v1/queued-workouts/%s", srv.URL, id),
		token, `{"repeat_weekly":true,"times_per_week":3,"sort_order":2}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT: got %d, want 200", resp.StatusCode)
	}
	var updated map[string]any
	json.NewDecoder(resp.Body).Decode(&updated)
	if updated["repeat_weekly"] != true {
		t.Errorf("repeat_weekly: got %v", updated["repeat_weekly"])
	}
}

func TestQueuedWorkouts_Update_NotFound(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "queued_workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/queued-workouts/00000000-0000-0000-0000-000000000000",
		token, `{"repeat_weekly":false,"times_per_week":1}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("PUT (not found): got %d, want 404", resp.StatusCode)
	}
}

// ─── DELETE /queued-workouts/{id} ─────────────────────────────────────────────

func TestQueuedWorkouts_Delete_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "DELETE", srv.URL+"/levitate/v1/queued-workouts/00000000-0000-0000-0000-000000000000", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("DELETE (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestQueuedWorkouts_Delete_HappyPath(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "queued_workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	cr := doRequest(t, "POST", srv.URL+"/levitate/v1/queued-workouts", token,
		`{"workout_name":"Yoga"}`)
	defer cr.Body.Close()
	var created map[string]any
	json.NewDecoder(cr.Body).Decode(&created)
	id := created["id"].(string)

	resp := doRequest(t, "DELETE",
		fmt.Sprintf("%s/levitate/v1/queued-workouts/%s", srv.URL, id),
		token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE: got %d, want 204", resp.StatusCode)
	}
}

func TestQueuedWorkouts_Delete_NotFound(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "queued_workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "DELETE",
		srv.URL+"/levitate/v1/queued-workouts/00000000-0000-0000-0000-000000000000",
		token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("DELETE (not found): got %d, want 404", resp.StatusCode)
	}
}

// ─── POST /queued-workouts/{id}/assign ───────────────────────────────────────

func TestQueuedWorkouts_Assign_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "POST",
		srv.URL+"/levitate/v1/queued-workouts/00000000-0000-0000-0000-000000000000/assign",
		"", `{"date":"2026-06-15"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("POST /assign (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestQueuedWorkouts_Assign_MissingDate(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "queued_workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "POST",
		srv.URL+"/levitate/v1/queued-workouts/00000000-0000-0000-0000-000000000000/assign",
		token, `{}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("POST /assign (no date): got %d, want 400", resp.StatusCode)
	}
}

func TestQueuedWorkouts_Assign_MalformedDate(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "scheduled_workouts", "queued_workouts", "users")
	token := testutil.SignedToken(t, testutil.User(t, pool), testSecret)

	cr := doRequest(t, "POST", srv.URL+"/levitate/v1/queued-workouts", token,
		`{"workout_name":"Leg Day","times_per_week":1}`)
	defer cr.Body.Close()
	var qw map[string]any
	json.NewDecoder(cr.Body).Decode(&qw)
	id := qw["id"].(string)

	for _, date := range badDates {
		wantBadDate(t, doRequest(t, "POST", srv.URL+"/levitate/v1/queued-workouts/"+id+"/assign", token,
			`{"date":"`+date+`"}`), date, "date must be YYYY-MM-DD")
	}
	if queued, scheduled := countRows(t, pool, "queued_workouts"), countRows(t, pool, "scheduled_workouts"); queued != 1 || scheduled != 0 {
		t.Errorf("after malformed dates: %d queued, %d scheduled, want 1 and 0", queued, scheduled)
	}
}

func TestQueuedWorkouts_Assign_NotFound(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "queued_workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "POST",
		srv.URL+"/levitate/v1/queued-workouts/00000000-0000-0000-0000-000000000000/assign",
		token, `{"date":"2026-06-15"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("POST /assign (not found): got %d, want 404", resp.StatusCode)
	}
}

func TestQueuedWorkouts_Assign_HappyPath_Decrements(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "scheduled_workouts", "queued_workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	cr := doRequest(t, "POST", srv.URL+"/levitate/v1/queued-workouts", token,
		`{"workout_name":"Leg Day","times_per_week":2}`)
	defer cr.Body.Close()
	if cr.StatusCode != http.StatusCreated {
		t.Fatalf("create queued workout: got %d, want 201", cr.StatusCode)
	}
	var qw map[string]any
	json.NewDecoder(cr.Body).Decode(&qw)
	id := qw["id"].(string)
	weekStart := qw["week_start"].(string)

	ar := doRequest(t, "POST",
		fmt.Sprintf("%s/levitate/v1/queued-workouts/%s/assign", srv.URL, id),
		token, `{"date":"2026-06-15"}`)
	defer ar.Body.Close()

	if ar.StatusCode != http.StatusCreated {
		t.Fatalf("POST /assign: got %d, want 201", ar.StatusCode)
	}
	var sw map[string]any
	json.NewDecoder(ar.Body).Decode(&sw)
	if sw["id"] == nil || sw["id"] == "" {
		t.Errorf("expected scheduled_workout id, got %v", sw["id"])
	}

	// Queued item should still exist with times_per_week decremented to 1.
	lr := doRequest(t, "GET",
		fmt.Sprintf("%s/levitate/v1/queued-workouts?week_start=%s", srv.URL, weekStart),
		token, "")
	defer lr.Body.Close()
	var items []map[string]any
	json.NewDecoder(lr.Body).Decode(&items)
	if len(items) != 1 {
		t.Fatalf("expected 1 queued item after decrement, got %d", len(items))
	}
	if int(items[0]["times_per_week"].(float64)) != 1 {
		t.Errorf("times_per_week: got %v, want 1", items[0]["times_per_week"])
	}
}

func TestQueuedWorkouts_Assign_HappyPath_Clears(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "scheduled_workouts", "queued_workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	cr := doRequest(t, "POST", srv.URL+"/levitate/v1/queued-workouts", token,
		`{"workout_name":"Push Day","times_per_week":1}`)
	defer cr.Body.Close()
	var qw map[string]any
	json.NewDecoder(cr.Body).Decode(&qw)
	id := qw["id"].(string)
	weekStart := qw["week_start"].(string)

	ar := doRequest(t, "POST",
		fmt.Sprintf("%s/levitate/v1/queued-workouts/%s/assign", srv.URL, id),
		token, `{"date":"2026-06-16"}`)
	defer ar.Body.Close()

	if ar.StatusCode != http.StatusCreated {
		t.Fatalf("POST /assign (single session): got %d, want 201", ar.StatusCode)
	}

	// Queued item should be deleted.
	lr := doRequest(t, "GET",
		fmt.Sprintf("%s/levitate/v1/queued-workouts?week_start=%s", srv.URL, weekStart),
		token, "")
	defer lr.Body.Close()
	var items []map[string]any
	json.NewDecoder(lr.Body).Decode(&items)
	if len(items) != 0 {
		t.Errorf("expected 0 queued items after last session assigned, got %d", len(items))
	}
}

// ─── completed_count auto-increment ──────────────────────────────────────────

func TestQueuedWorkouts_CompletedCount_IncrementOnLog(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "set_logs", "workout_logs", "queued_workouts", "workout_exercises", "workouts", "users")

	ctx := context.Background()
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	// Insert a workout.
	var workoutID string
	if err := pool.QueryRow(ctx,
		`INSERT INTO workouts (name, workout_type, created_by, edit_permission)
		 VALUES ('Test Workout', 'personalized', $1, 'full') RETURNING id`,
		userID,
	).Scan(&workoutID); err != nil {
		t.Fatalf("insert workout: %v", err)
	}

	// Create a queued workout for the current week with that workout_id.
	qr := doRequest(t, "POST", srv.URL+"/levitate/v1/queued-workouts", token,
		fmt.Sprintf(`{"workout_id":%q,"workout_name":"Test Workout","times_per_week":2}`, workoutID))
	defer qr.Body.Close()
	if qr.StatusCode != http.StatusCreated {
		t.Fatalf("create queued workout: got %d, want 201", qr.StatusCode)
	}
	var qw map[string]any
	json.NewDecoder(qr.Body).Decode(&qw)
	weekStart := qw["week_start"].(string)

	// Log the workout.
	logBody := fmt.Sprintf(`{"workout_id":%q,"session_mode":"youLead","duration_seconds":60}`, workoutID)
	lr := doRequest(t, "POST", srv.URL+"/levitate/v1/workout-logs", token, logBody)
	defer lr.Body.Close()
	if lr.StatusCode != http.StatusCreated {
		t.Fatalf("POST /workout-logs: got %d, want 201", lr.StatusCode)
	}

	// Verify completed_count was incremented.
	gr := doRequest(t, "GET",
		fmt.Sprintf("%s/levitate/v1/queued-workouts?week_start=%s", srv.URL, weekStart),
		token, "")
	defer gr.Body.Close()
	var items []map[string]any
	json.NewDecoder(gr.Body).Decode(&items)
	if len(items) != 1 {
		t.Fatalf("expected 1 queued item, got %d", len(items))
	}
	completedCount, _ := items[0]["completed_count"].(float64)
	if int(completedCount) != 1 {
		t.Errorf("completed_count: got %v, want 1", completedCount)
	}
}

// ─── Weekday pins ─────────────────────────────────────────────────────

func TestQueuedWorkouts_Create_PinnedWeekdays(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "queued_workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/queued-workouts", token,
		`{"workout_name":"Upper","repeat_weekly":true,"times_per_week":1,"weekdays":[4,1,4]}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST: got %d, want 201", resp.StatusCode)
	}
	var item struct {
		TimesPerWeek int   `json:"times_per_week"`
		Weekdays     []int `json:"weekdays"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&item); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if fmt.Sprint(item.Weekdays) != "[1 4]" || item.TimesPerWeek != 2 {
		t.Errorf("got %v %d×, want [1 4] 2×", item.Weekdays, item.TimesPerWeek)
	}
}

func TestQueuedWorkouts_Create_UnpinnedSendsEmptyWeekdays(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "queued_workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/queued-workouts", token, `{"workout_name":"Upper"}`)
	defer resp.Body.Close()
	var item map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&item); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if days, ok := item["weekdays"].([]any); !ok || len(days) != 0 {
		t.Errorf("weekdays: got %#v, want []", item["weekdays"])
	}
}

func TestQueuedWorkouts_Create_RejectsAnOutOfRangeWeekday(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "queued_workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/queued-workouts", token,
		`{"workout_name":"Upper","weekdays":[1,7]}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("POST weekdays [1,7]: got %d, want 400", resp.StatusCode)
	}
}

func TestQueuedWorkouts_Skip(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "queued_workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	cr := doRequest(t, "POST", srv.URL+"/levitate/v1/queued-workouts", token,
		`{"workout_name":"Upper","weekdays":[1,4]}`)
	defer cr.Body.Close()
	var created map[string]any
	json.NewDecoder(cr.Body).Decode(&created)
	id := created["id"].(string)

	sr := doRequest(t, "POST", srv.URL+"/levitate/v1/queued-workouts/"+id+"/skip", token, `{"weekday":1}`)
	defer sr.Body.Close()
	if sr.StatusCode != http.StatusOK {
		t.Fatalf("skip Monday: got %d, want 200", sr.StatusCode)
	}
	var skipped struct {
		SkippedWeekdays []int `json:"skipped_weekdays"`
	}
	json.NewDecoder(sr.Body).Decode(&skipped)
	if fmt.Sprint(skipped.SkippedWeekdays) != "[1]" {
		t.Errorf("skipped_weekdays: got %v, want [1]", skipped.SkippedWeekdays)
	}

	nr := doRequest(t, "POST", srv.URL+"/levitate/v1/queued-workouts/"+id+"/skip", token, `{"weekday":2}`)
	defer nr.Body.Close()
	if nr.StatusCode != http.StatusConflict {
		t.Errorf("skip an unpinned Tuesday: got %d, want 409", nr.StatusCode)
	}
	br := doRequest(t, "POST", srv.URL+"/levitate/v1/queued-workouts/"+id+"/skip", token, `{}`)
	defer br.Body.Close()
	if br.StatusCode != http.StatusBadRequest {
		t.Errorf("skip with no weekday: got %d, want 400", br.StatusCode)
	}
}

func TestQueuedWorkouts_Skip_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/queued-workouts/00000000-0000-0000-0000-000000000000/skip", "",
		`{"weekday":1}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("POST skip (no token): got %d, want 401", resp.StatusCode)
	}
}

// Another user's entry, or an unknown id, is not found: SkipDay is scoped to
// the caller and leaves the owner's entry as it was.
func TestQueuedWorkouts_Skip_NotFound(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "queued_workouts", "users")

	ownerID := testutil.User(t, pool)
	ownerToken := testutil.SignedToken(t, ownerID, testSecret)
	otherToken := testutil.SignedToken(t, testutil.User(t, pool), testSecret)

	cr := doRequest(t, "POST", srv.URL+"/levitate/v1/queued-workouts", ownerToken,
		`{"workout_name":"Upper","weekdays":[1,4]}`)
	defer cr.Body.Close()
	var created map[string]any
	json.NewDecoder(cr.Body).Decode(&created)
	id := created["id"].(string)

	or := doRequest(t, "POST", srv.URL+"/levitate/v1/queued-workouts/"+id+"/skip", otherToken, `{"weekday":1}`)
	defer or.Body.Close()
	if or.StatusCode != http.StatusNotFound {
		t.Errorf("skip another user's entry: got %d, want 404", or.StatusCode)
	}
	ur := doRequest(t, "POST", srv.URL+"/levitate/v1/queued-workouts/00000000-0000-0000-0000-000000000000/skip",
		ownerToken, `{"weekday":1}`)
	defer ur.Body.Close()
	if ur.StatusCode != http.StatusNotFound {
		t.Errorf("skip an unknown id: got %d, want 404", ur.StatusCode)
	}

	gr := doRequest(t, "GET", srv.URL+"/levitate/v1/queued-workouts", ownerToken, "")
	defer gr.Body.Close()
	var items []struct {
		SkippedWeekdays []int `json:"skipped_weekdays"`
	}
	json.NewDecoder(gr.Body).Decode(&items)
	if len(items) != 1 || len(items[0].SkippedWeekdays) != 0 {
		t.Errorf("owner's entry after another user's skip: got %+v, want one entry with nothing skipped", items)
	}
}

func TestQueuedWorkouts_Assign_RefusesPinned(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "queued_workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	cr := doRequest(t, "POST", srv.URL+"/levitate/v1/queued-workouts", token,
		`{"workout_name":"Upper","weekdays":[3]}`)
	defer cr.Body.Close()
	var created map[string]any
	json.NewDecoder(cr.Body).Decode(&created)

	ar := doRequest(t, "POST", srv.URL+"/levitate/v1/queued-workouts/"+created["id"].(string)+"/assign", token,
		`{"date":"2026-12-16"}`)
	defer ar.Body.Close()
	if ar.StatusCode != http.StatusConflict {
		t.Errorf("assign a pinned entry: got %d, want 409", ar.StatusCode)
	}
}

// A log settles the pinned day it was done on, and one done off its days
// settles the first open one; the other pinned days stay to do.
func TestQueuedWorkouts_LogSettlesOnePinnedDay(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "set_logs", "workout_logs", "queued_workouts", "workout_exercises", "workouts", "users")

	ctx := context.Background()
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	var workoutID string
	if err := pool.QueryRow(ctx,
		`INSERT INTO workouts (name, workout_type, created_by, edit_permission)
		 VALUES ('Upper', 'personalized', $1, 'full') RETURNING id`,
		userID,
	).Scan(&workoutID); err != nil {
		t.Fatalf("insert workout: %v", err)
	}

	qr := doRequest(t, "POST", srv.URL+"/levitate/v1/queued-workouts", token,
		fmt.Sprintf(`{"workout_id":%q,"workout_name":"Upper","weekdays":[1,4,6]}`, workoutID))
	defer qr.Body.Close()
	if qr.StatusCode != http.StatusCreated {
		t.Fatalf("create queued workout: got %d, want 201", qr.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(qr.Body).Decode(&created)
	weekStart := created["week_start"].(string)

	logOn := func(weekday string) {
		t.Helper()
		body := fmt.Sprintf(`{"workout_id":%q,"session_mode":"youLead","duration_seconds":60%s}`, workoutID, weekday)
		lr := doRequest(t, "POST", srv.URL+"/levitate/v1/workout-logs", token, body)
		defer lr.Body.Close()
		if lr.StatusCode != http.StatusCreated {
			t.Fatalf("POST /workout-logs: got %d, want 201", lr.StatusCode)
		}
	}
	done := func() (string, int) {
		t.Helper()
		gr := doRequest(t, "GET", fmt.Sprintf("%s/levitate/v1/queued-workouts?week_start=%s", srv.URL, weekStart), token, "")
		defer gr.Body.Close()
		var items []struct {
			DoneWeekdays   []int `json:"done_weekdays"`
			CompletedCount int   `json:"completed_count"`
		}
		json.NewDecoder(gr.Body).Decode(&items)
		if len(items) != 1 {
			t.Fatalf("expected 1 queued item, got %d", len(items))
		}
		return fmt.Sprint(items[0].DoneWeekdays), items[0].CompletedCount
	}

	logOn(`,"local_weekday":4`)
	if days, n := done(); days != "[4]" || n != 1 {
		t.Errorf("done on Thursday: got %s (%d done), want [4] (1)", days, n)
	}
	logOn(`,"local_weekday":2`)
	if days, n := done(); days != "[4 1]" || n != 2 {
		t.Errorf("done on unpinned Tuesday: got %s (%d done), want [4 1] (2)", days, n)
	}
	logOn(``)
	if days, n := done(); days != "[4 1 6]" || n != 3 {
		t.Errorf("done with no weekday: got %s (%d done), want [4 1 6] (3)", days, n)
	}
}
