package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// ─── List ─────────────────────────────────────────────────────────────────────

func TestProgressionEnrollments_List_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/progression-enrollments", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /progression-enrollments (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestProgressionEnrollments_List(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "scheduled_workouts", "progression_enrollments", "progressions", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/progression-enrollments", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /progression-enrollments: got %d, want 200", resp.StatusCode)
	}
	var enrollments []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&enrollments); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(enrollments) != 0 {
		t.Errorf("expected empty list for new user, got %d", len(enrollments))
	}
}

// ─── Create ───────────────────────────────────────────────────────────────────

func TestProgressionEnrollments_Create_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/progression-enrollments", "",
		`{"progression_id":"00000000-0000-0000-0000-000000000000","start_date":"2025-01-06"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("POST /progression-enrollments (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestProgressionEnrollments_Create_MissingProgressionID(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "scheduled_workouts", "progression_enrollments", "progressions", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/progression-enrollments", token,
		`{"start_date":"2025-01-06"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("POST /progression-enrollments missing progression_id: got %d, want 400", resp.StatusCode)
	}
}

func TestProgressionEnrollments_Create_MissingStartDate(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "scheduled_workouts", "progression_enrollments", "progressions", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/progression-enrollments", token,
		`{"progression_id":"00000000-0000-0000-0000-000000000000"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("POST /progression-enrollments missing start_date: got %d, want 400", resp.StatusCode)
	}
}

func TestProgressionEnrollments_Create_MalformedStartDate(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "scheduled_workouts", "progression_enrollments", "progressions", "users")
	token := testutil.SignedToken(t, testutil.User(t, pool), testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/my-progressions", token,
		`{"name":"Test Progression"}`)
	defer r1.Body.Close()
	var prog map[string]any
	json.NewDecoder(r1.Body).Decode(&prog)
	progressionID := prog["id"].(string)

	for _, date := range badDates {
		wantBadDate(t, doRequest(t, "POST", srv.URL+"/levitate/v1/progression-enrollments", token,
			fmt.Sprintf(`{"progression_id":%q,"start_date":%q}`, progressionID, date)), date, "start_date must be YYYY-MM-DD")
	}
	if n := countRows(t, pool, "progression_enrollments"); n != 0 {
		t.Errorf("malformed start dates created %d enrollments", n)
	}
}

func TestProgressionEnrollments_Create(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "scheduled_workouts", "progression_enrollments", "progressions", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/my-progressions", token,
		`{"name":"Test Progression"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create progression: got %d, want 201", r1.StatusCode)
	}
	var prog map[string]any
	json.NewDecoder(r1.Body).Decode(&prog)
	progressionID := prog["id"].(string)

	body := fmt.Sprintf(`{"progression_id":%q,"start_date":"2025-01-06"}`, progressionID)
	r2 := doRequest(t, "POST", srv.URL+"/levitate/v1/progression-enrollments", token, body)
	defer r2.Body.Close()

	if r2.StatusCode != http.StatusCreated {
		t.Fatalf("POST /progression-enrollments: got %d, want 201", r2.StatusCode)
	}
	var e map[string]any
	if err := json.NewDecoder(r2.Body).Decode(&e); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if e["progression_id"] != progressionID {
		t.Errorf("progression_id: got %v, want %s", e["progression_id"], progressionID)
	}
	if e["status"] != "active" {
		t.Errorf("status: got %v, want active", e["status"])
	}
	if e["id"] == nil || e["id"] == "" {
		t.Errorf("expected non-empty id, got %v", e["id"])
	}
}

// A second Start for a program the user is already active in returns the
// existing enrollment rather than listing the program twice. Once that
// enrollment is completed, starting again creates a fresh one.
func TestProgressionEnrollments_Create_ReusesActiveEnrollment(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "scheduled_workouts", "progression_enrollments", "progressions", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/my-progressions", token,
		`{"name":"Prog for Restart"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create progression: got %d, want 201", r1.StatusCode)
	}
	var prog map[string]any
	json.NewDecoder(r1.Body).Decode(&prog)
	progressionID := prog["id"].(string)

	enroll := func(startDate string, wantStatus int) string {
		t.Helper()
		resp := doRequest(t, "POST", srv.URL+"/levitate/v1/progression-enrollments", token,
			fmt.Sprintf(`{"progression_id":%q,"start_date":%q}`, progressionID, startDate))
		defer resp.Body.Close()
		if resp.StatusCode != wantStatus {
			t.Fatalf("POST /progression-enrollments (%s): got %d, want %d", startDate, resp.StatusCode, wantStatus)
		}
		var e map[string]any
		json.NewDecoder(resp.Body).Decode(&e)
		return e["id"].(string)
	}
	countEnrollments := func() int {
		t.Helper()
		resp := doRequest(t, "GET", srv.URL+"/levitate/v1/progression-enrollments", token, "")
		defer resp.Body.Close()
		var list []map[string]any
		json.NewDecoder(resp.Body).Decode(&list)
		return len(list)
	}

	first := enroll("2026-12-12", http.StatusCreated)
	if second := enroll("2026-12-05", http.StatusOK); second != first {
		t.Errorf("second start: got enrollment %s, want existing %s", second, first)
	}
	if n := countEnrollments(); n != 1 {
		t.Fatalf("after two starts: got %d enrollments, want 1", n)
	}

	r2 := doRequest(t, "PUT", srv.URL+"/levitate/v1/progression-enrollments/"+first, token,
		`{"status":"completed","last_scheduled_week":2}`)
	defer r2.Body.Close()
	if r2.StatusCode != http.StatusOK {
		t.Fatalf("complete enrollment: got %d, want 200", r2.StatusCode)
	}
	if again := enroll("2027-01-04", http.StatusCreated); again == first {
		t.Errorf("start after completing: reused completed enrollment %s", first)
	}
	if n := countEnrollments(); n != 2 {
		t.Errorf("after restarting a completed program: got %d enrollments, want 2", n)
	}
}

func TestProgressionEnrollments_Create_RejectsObjectionableProgression(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "scheduled_workouts", "progression_enrollments", "progressions", "users")
	userID := testutil.User(t, pool)
	var progressionID string
	if err := pool.QueryRow(context.Background(), `INSERT INTO progressions (name, created_by) VALUES ('objectionable progression', $1) RETURNING id`, userID).Scan(&progressionID); err != nil {
		t.Fatalf("seed progression: %v", err)
	}

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/progression-enrollments",
		testutil.SignedToken(t, userID, testSecret), fmt.Sprintf(`{"progression_id":%q,"start_date":"2025-01-06"}`, progressionID))
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("objectionable progression: got %d, want 422", resp.StatusCode)
	}
}

// A user can enroll only in their own or a marketplace progression.
// Enrolling in another user's private progression is a 404, and must not then
// expose it through GET /my-progressions/{id}.
func TestProgressionEnrollments_Create_OtherUsersPrivateProgression(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "scheduled_workouts", "progression_enrollments", "progressions", "users")
	ctx := context.Background()
	ownerID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	otherToken := testutil.SignedToken(t, otherID, testSecret)

	var privateID, marketplaceID string
	if err := pool.QueryRow(ctx, `INSERT INTO progressions (name, created_by) VALUES ('Private block', $1) RETURNING id`, ownerID).Scan(&privateID); err != nil {
		t.Fatalf("seed private progression: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO progressions (name, created_by, is_marketplace) VALUES ('Marketplace block', $1, true) RETURNING id`, ownerID).Scan(&marketplaceID); err != nil {
		t.Fatalf("seed marketplace progression: %v", err)
	}

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/progression-enrollments", otherToken,
		fmt.Sprintf(`{"progression_id":%q,"start_date":"2026-12-07"}`, privateID))
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("enroll in another user's private progression: got %d, want 404", resp.StatusCode)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM progression_enrollments WHERE user_id = $1`, otherID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("enrollments after rejected start: got %d, want 0", n)
	}
	get := doRequest(t, "GET", srv.URL+"/levitate/v1/my-progressions/"+privateID, otherToken, "")
	get.Body.Close()
	if get.StatusCode != http.StatusNotFound {
		t.Errorf("GET another user's private progression: got %d, want 404", get.StatusCode)
	}

	resp = doRequest(t, "POST", srv.URL+"/levitate/v1/progression-enrollments", otherToken,
		fmt.Sprintf(`{"progression_id":%q,"start_date":"2026-12-07"}`, marketplaceID))
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Errorf("enroll in a marketplace progression: got %d, want 201", resp.StatusCode)
	}
}

// ─── Update ───────────────────────────────────────────────────────────────────

func TestProgressionEnrollments_Update_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/progression-enrollments/00000000-0000-0000-0000-000000000000",
		"", `{"status":"paused"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("PUT /progression-enrollments/{id} (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestProgressionEnrollments_Update(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "scheduled_workouts", "progression_enrollments", "progressions", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/my-progressions", token,
		`{"name":"Prog for Update"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create progression: got %d, want 201", r1.StatusCode)
	}
	var prog map[string]any
	json.NewDecoder(r1.Body).Decode(&prog)
	progressionID := prog["id"].(string)

	r2 := doRequest(t, "POST", srv.URL+"/levitate/v1/progression-enrollments", token,
		fmt.Sprintf(`{"progression_id":%q,"start_date":"2025-01-06"}`, progressionID))
	defer r2.Body.Close()
	if r2.StatusCode != http.StatusCreated {
		t.Fatalf("create enrollment: got %d, want 201", r2.StatusCode)
	}
	var e map[string]any
	json.NewDecoder(r2.Body).Decode(&e)
	enrollmentID := e["id"].(string)

	r3 := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/progression-enrollments/"+enrollmentID,
		token, `{"status":"paused","last_scheduled_week":2}`)
	defer r3.Body.Close()

	if r3.StatusCode != http.StatusOK {
		t.Fatalf("PUT /progression-enrollments/%s: got %d, want 200", enrollmentID, r3.StatusCode)
	}
	var updated map[string]any
	if err := json.NewDecoder(r3.Body).Decode(&updated); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if updated["status"] != "paused" {
		t.Errorf("status: got %v, want paused", updated["status"])
	}
	if updated["last_scheduled_week"] != float64(2) {
		t.Errorf("last_scheduled_week: got %v, want 2", updated["last_scheduled_week"])
	}
}

func TestProgressionEnrollments_Update_WrongUser(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "scheduled_workouts", "progression_enrollments", "progressions", "users")

	user1ID := testutil.User(t, pool)
	token1 := testutil.SignedToken(t, user1ID, testSecret)
	user2ID := testutil.User(t, pool)
	token2 := testutil.SignedToken(t, user2ID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/my-progressions", token1,
		`{"name":"User1 Prog"}`)
	defer r1.Body.Close()
	var prog map[string]any
	json.NewDecoder(r1.Body).Decode(&prog)
	progressionID := prog["id"].(string)

	r2 := doRequest(t, "POST", srv.URL+"/levitate/v1/progression-enrollments", token1,
		fmt.Sprintf(`{"progression_id":%q,"start_date":"2025-01-06"}`, progressionID))
	defer r2.Body.Close()
	var e map[string]any
	json.NewDecoder(r2.Body).Decode(&e)
	enrollmentID := e["id"].(string)

	r3 := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/progression-enrollments/"+enrollmentID,
		token2, `{"status":"paused"}`)
	defer r3.Body.Close()

	if r3.StatusCode != http.StatusNotFound {
		t.Fatalf("PUT other user's enrollment: got %d, want 404", r3.StatusCode)
	}
}

// ─── Delete ───────────────────────────────────────────────────────────────────

func TestProgressionEnrollments_Delete_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "DELETE",
		srv.URL+"/levitate/v1/progression-enrollments/00000000-0000-0000-0000-000000000000",
		"", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("DELETE /progression-enrollments/{id} (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestProgressionEnrollments_Delete(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "scheduled_workouts", "progression_enrollments", "progressions", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/my-progressions", token,
		`{"name":"Prog for Delete"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create progression: got %d, want 201", r1.StatusCode)
	}
	var prog map[string]any
	json.NewDecoder(r1.Body).Decode(&prog)
	progressionID := prog["id"].(string)

	r2 := doRequest(t, "POST", srv.URL+"/levitate/v1/progression-enrollments", token,
		fmt.Sprintf(`{"progression_id":%q,"start_date":"2025-01-06"}`, progressionID))
	defer r2.Body.Close()
	if r2.StatusCode != http.StatusCreated {
		t.Fatalf("create enrollment: got %d, want 201", r2.StatusCode)
	}
	var e map[string]any
	json.NewDecoder(r2.Body).Decode(&e)
	enrollmentID := e["id"].(string)

	r3 := doRequest(t, "DELETE",
		srv.URL+"/levitate/v1/progression-enrollments/"+enrollmentID,
		token, "")
	defer r3.Body.Close()

	if r3.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE /progression-enrollments/%s: got %d, want 204", enrollmentID, r3.StatusCode)
	}

	r4 := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/progression-enrollments/"+enrollmentID,
		token, `{"status":"active"}`)
	defer r4.Body.Close()
	if r4.StatusCode != http.StatusNotFound {
		t.Fatalf("GET deleted enrollment: got %d, want 404", r4.StatusCode)
	}
}

// ─── ScheduleWeek ─────────────────────────────────────────────────────────────

func TestProgressionEnrollments_ScheduleWeek_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "POST",
		srv.URL+"/levitate/v1/progression-enrollments/00000000-0000-0000-0000-000000000000/schedule-week",
		"", `{"week_number":1,"assignments":[{"workout_root_id":"00000000-0000-0000-0000-000000000000","date":"2025-01-06"}]}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("POST /schedule-week (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestProgressionEnrollments_ScheduleWeek(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "scheduled_workouts", "progression_enrollments", "progressions", "workout_exercises", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/my-progressions", token,
		`{"name":"Week Prog"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create progression: got %d, want 201", r1.StatusCode)
	}
	var prog map[string]any
	json.NewDecoder(r1.Body).Decode(&prog)
	progressionID := prog["id"].(string)

	r2 := doRequest(t, "POST", srv.URL+"/levitate/v1/my-workouts", token,
		`{"name":"Week Workout"}`)
	defer r2.Body.Close()
	if r2.StatusCode != http.StatusCreated {
		t.Fatalf("create workout: got %d, want 201", r2.StatusCode)
	}
	var wo map[string]any
	json.NewDecoder(r2.Body).Decode(&wo)
	rootID := wo["root_id"].(string)

	r3 := doRequest(t, "POST", srv.URL+"/levitate/v1/progression-enrollments", token,
		fmt.Sprintf(`{"progression_id":%q,"start_date":"2025-01-06"}`, progressionID))
	defer r3.Body.Close()
	if r3.StatusCode != http.StatusCreated {
		t.Fatalf("create enrollment: got %d, want 201", r3.StatusCode)
	}
	var e map[string]any
	json.NewDecoder(r3.Body).Decode(&e)
	enrollmentID := e["id"].(string)

	body := fmt.Sprintf(`{
		"week_number": 1,
		"assignments": [
			{"workout_root_id":%q,"version":1,"day_in_week":1,"date":"2025-01-06"}
		]
	}`, rootID)
	r4 := doRequest(t, "POST",
		srv.URL+"/levitate/v1/progression-enrollments/"+enrollmentID+"/schedule-week",
		token, body)
	defer r4.Body.Close()

	if r4.StatusCode != http.StatusCreated {
		t.Fatalf("POST /schedule-week: got %d, want 201", r4.StatusCode)
	}
	var result map[string]any
	if err := json.NewDecoder(r4.Body).Decode(&result); err != nil {
		t.Fatalf("decode: %v", err)
	}
	scheduled, ok := result["scheduled_workouts"].([]any)
	if !ok || len(scheduled) != 1 {
		t.Errorf("expected 1 scheduled workout, got %v", result["scheduled_workouts"])
	}
	enrollment, ok := result["enrollment"].(map[string]any)
	if !ok {
		t.Fatalf("expected enrollment in response, got %v", result["enrollment"])
	}
	if enrollment["last_scheduled_week"] != float64(1) {
		t.Errorf("last_scheduled_week: got %v, want 1", enrollment["last_scheduled_week"])
	}
}

// The same assignment checks as the coach's route.
func TestProgressionEnrollments_ScheduleWeek_InvalidAssignments(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "scheduled_workouts", "progression_enrollments", "progressions", "workout_exercises", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	decode := func(resp *http.Response, what string) map[string]any {
		t.Helper()
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("%s: got %d, want 201", what, resp.StatusCode)
		}
		var m map[string]any
		json.NewDecoder(resp.Body).Decode(&m)
		return m
	}
	prog := decode(doRequest(t, "POST", srv.URL+"/levitate/v1/my-progressions", token, `{"name":"Week Prog"}`), "create progression")
	wo := decode(doRequest(t, "POST", srv.URL+"/levitate/v1/my-workouts", token, `{"name":"Week Workout"}`), "create workout")
	e := decode(doRequest(t, "POST", srv.URL+"/levitate/v1/progression-enrollments", token,
		fmt.Sprintf(`{"progression_id":%q,"start_date":"2025-01-06"}`, prog["id"])), "create enrollment")
	rootID := wo["root_id"].(string)

	cases := []struct {
		name string
		body string
		want int
	}{
		{"bad date", fmt.Sprintf(`{"week_number":1,"assignments":[{"workout_root_id":%q,"date":"2025-02-30"}]}`, rootID), http.StatusBadRequest},
		{"day_in_week above 7", fmt.Sprintf(`{"week_number":1,"assignments":[{"workout_root_id":%q,"day_in_week":9,"date":"2025-01-06"}]}`, rootID), http.StatusBadRequest},
		{"unknown workout", `{"week_number":1,"assignments":[{"workout_root_id":"00000000-0000-0000-0000-0000000000aa","date":"2025-01-06"}]}`, http.StatusUnprocessableEntity},
	}
	for _, c := range cases {
		resp := doRequest(t, "POST", srv.URL+"/levitate/v1/progression-enrollments/"+e["id"].(string)+"/schedule-week", token, c.body)
		resp.Body.Close()
		if resp.StatusCode != c.want {
			t.Errorf("%s: got %d, want %d", c.name, resp.StatusCode, c.want)
		}
	}
}

// Scheduling a week that is already scheduled moves its workouts rather
// than adding a second copy, and leaves a row a workout log points at alone.
func TestProgressionEnrollments_ScheduleWeek_RescheduleReplacesWeek(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "workout_logs", "scheduled_workouts", "progression_enrollments", "progressions", "workout_exercises", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	decode := func(resp *http.Response, what string) map[string]any {
		t.Helper()
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("%s: got %d, want 201", what, resp.StatusCode)
		}
		var m map[string]any
		json.NewDecoder(resp.Body).Decode(&m)
		return m
	}
	prog := decode(doRequest(t, "POST", srv.URL+"/levitate/v1/my-progressions", token, `{"name":"Week Prog"}`), "create progression")
	woA := decode(doRequest(t, "POST", srv.URL+"/levitate/v1/my-workouts", token, `{"name":"A"}`), "create workout A")
	woB := decode(doRequest(t, "POST", srv.URL+"/levitate/v1/my-workouts", token, `{"name":"B"}`), "create workout B")
	e := decode(doRequest(t, "POST", srv.URL+"/levitate/v1/progression-enrollments", token,
		fmt.Sprintf(`{"progression_id":%q,"start_date":"2026-11-25"}`, prog["id"])), "create enrollment")
	scheduleURL := srv.URL + "/levitate/v1/progression-enrollments/" + e["id"].(string) + "/schedule-week"

	schedule := func(dateA, dateB string) {
		t.Helper()
		decode(doRequest(t, "POST", scheduleURL, token, fmt.Sprintf(`{"week_number":1,"assignments":[
			{"workout_root_id":%q,"version":1,"day_in_week":1,"date":%q},
			{"workout_root_id":%q,"version":1,"day_in_week":3,"date":%q}]}`,
			woA["root_id"], dateA, woB["root_id"], dateB)), "schedule week 1")
	}
	listed := func() []string {
		t.Helper()
		resp := doRequest(t, "GET", srv.URL+"/levitate/v1/scheduled-workouts", token, "")
		defer resp.Body.Close()
		var rows []map[string]any
		if err := json.NewDecoder(resp.Body).Decode(&rows); err != nil {
			t.Fatalf("decode scheduled workouts: %v", err)
		}
		var out []string
		for _, r := range rows {
			out = append(out, fmt.Sprintf("%s %s", r["workout_name"], r["date"].(string)[:10]))
		}
		return out
	}
	assertListed := func(want []string) {
		t.Helper()
		got := listed()
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("scheduled workouts: got %v, want %v", got, want)
		}
	}

	ids := func() []string {
		t.Helper()
		rows, err := pool.Query(context.Background(),
			`SELECT id::text FROM scheduled_workouts WHERE user_id=$1 ORDER BY day_in_week`, userID)
		if err != nil {
			t.Fatalf("list scheduled ids: %v", err)
		}
		defer rows.Close()
		var out []string
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				t.Fatalf("scan scheduled id: %v", err)
			}
			out = append(out, id)
		}
		return out
	}

	schedule("2026-11-25", "2026-11-27")
	before := ids()
	schedule("2026-11-26", "2026-11-28")
	assertListed([]string{"A 2026-11-26", "B 2026-11-28"})
	// The original rows move; new ones beside them were the staging failure.
	if after := ids(); fmt.Sprint(after) != fmt.Sprint(before) {
		t.Errorf("rescheduled ids: got %v, want the original rows %v", after, before)
	}

	// A finished workout stays on the day it was done; rescheduling adds a new one.
	var scheduledA string
	if err := pool.QueryRow(context.Background(),
		`SELECT id FROM scheduled_workouts WHERE user_id=$1 AND day_in_week=1`, userID).Scan(&scheduledA); err != nil {
		t.Fatalf("find scheduled A: %v", err)
	}
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO workout_logs (workout_id, created_by, scheduled_workout_id)
		 SELECT workout_id, user_id, id FROM scheduled_workouts WHERE id=$1`, scheduledA); err != nil {
		t.Fatalf("log scheduled A: %v", err)
	}
	schedule("2026-11-29", "2026-11-30")
	assertListed([]string{"A 2026-11-26", "A 2026-11-29", "B 2026-11-30"})
}
