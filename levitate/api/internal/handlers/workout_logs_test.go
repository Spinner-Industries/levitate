package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// ─── List ─────────────────────────────────────────────────────────────────────

func TestWorkoutLogs_List_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/workout-logs", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /workout-logs (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestWorkoutLogs_List(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercise_log_notes", "set_logs", "workout_logs", "workout_exercises", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/workout-logs", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /workout-logs: got %d, want 200", resp.StatusCode)
	}
	var logs []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&logs); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(logs) != 0 {
		t.Errorf("expected empty list for new user, got %d logs", len(logs))
	}
}

// postLog creates a log through the API and returns its id.
func postLog(t *testing.T, url, token, body string) string {
	t.Helper()
	resp := doRequest(t, "POST", url+"/levitate/v1/workout-logs", token, body)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create log: got %d, want 201", resp.StatusCode)
	}
	var created map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&created); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return created["id"].(string)
}

func TestWorkoutLogs_List_FilterByRootUnauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/workout-logs?workout_root_id=00000000-0000-0000-0000-000000000000&limit=5", "", "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /workout-logs?workout_root_id (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestWorkoutLogs_List_FilterByRootAndLimit(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercise_log_notes", "set_logs", "workout_logs", "workout_exercises", "workouts", "users")

	ctx := context.Background()
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	var v1, root, v2, other string
	if err := pool.QueryRow(ctx,
		`INSERT INTO workouts (name, workout_type, created_by) VALUES ('Push Day', 'personalized', $1) RETURNING id, root_id`,
		userID).Scan(&v1, &root); err != nil {
		t.Fatalf("insert workout: %v", err)
	}
	if err := pool.QueryRow(ctx,
		`INSERT INTO workouts (name, workout_type, created_by, root_id, version) VALUES ('Push Day', 'personalized', $1, $2, 2) RETURNING id`,
		userID, root).Scan(&v2); err != nil {
		t.Fatalf("insert version 2: %v", err)
	}
	if err := pool.QueryRow(ctx,
		`INSERT INTO workouts (name, workout_type, created_by) VALUES ('Pull Day', 'personalized', $1) RETURNING id`,
		userID).Scan(&other); err != nil {
		t.Fatalf("insert other workout: %v", err)
	}

	set := `"sets":[{"movement_name":"Bench Press","set_number":1,"weight":100,"weight_unit":"lb","reps":5}]`
	first := postLog(t, srv.URL, token, fmt.Sprintf(`{"workout_id":%q,"session_mode":"youLead","duration_seconds":600,%s}`, v1, set))
	second := postLog(t, srv.URL, token, fmt.Sprintf(`{"workout_id":%q,"session_mode":"youLead","duration_seconds":600,%s}`, v2, set))
	postLog(t, srv.URL, token, fmt.Sprintf(`{"workout_id":%q,"session_mode":"youLead","duration_seconds":600}`, other))
	// Logs created in the same instant would tie on date; spread them out.
	for i, id := range []string{first, second} {
		if _, err := pool.Exec(ctx, `UPDATE workout_logs SET date = now() - make_interval(days => $2) WHERE id = $1`, id, 2-i); err != nil {
			t.Fatalf("date log: %v", err)
		}
	}

	get := func(query string) []map[string]any {
		t.Helper()
		resp := doRequest(t, "GET", srv.URL+"/levitate/v1/workout-logs"+query, token, "")
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET /workout-logs%s: got %d, want 200", query, resp.StatusCode)
		}
		var logs []map[string]any
		if err := json.NewDecoder(resp.Body).Decode(&logs); err != nil {
			t.Fatalf("decode: %v", err)
		}
		return logs
	}

	filtered := get("?workout_root_id=" + root)
	if len(filtered) != 2 || filtered[0]["id"] != second || filtered[1]["id"] != first {
		t.Fatalf("filtered by root: got %v, want [%s %s]", filtered, second, first)
	}
	if got := filtered[0]["total_volume_lb"]; got != float64(500) {
		t.Errorf("total_volume_lb: got %v, want 500", got)
	}
	if got, ok := filtered[0]["total_volume_kg"].(float64); !ok || got < 226.7 || got > 226.9 {
		t.Errorf("total_volume_kg: got %v, want about 226.8", filtered[0]["total_volume_kg"])
	}

	limited := get("?workout_root_id=" + root + "&limit=1")
	if len(limited) != 1 || limited[0]["id"] != second {
		t.Fatalf("limit 1: got %v, want [%s]", limited, second)
	}
	if all := get(""); len(all) != 3 {
		t.Fatalf("unfiltered: got %d logs, want 3", len(all))
	}
}

func TestWorkoutLogs_List_RejectsBadFilter(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercise_log_notes", "set_logs", "workout_logs", "workout_exercises", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	for _, query := range []string{
		"?workout_root_id=not-a-uuid",
		"?limit=0",
		"?limit=-3",
		"?limit=ten",
		"?workout_root_id=00000000-0000-0000-0000-000000000000&limit=",
	} {
		resp := doRequest(t, "GET", srv.URL+"/levitate/v1/workout-logs"+query, token, "")
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("GET /workout-logs%s: got %d, want 400", query, resp.StatusCode)
		}
	}
}

// ─── Create ───────────────────────────────────────────────────────────────────

func TestWorkoutLogs_Create_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/workout-logs", "",
		`{"workout_id":"00000000-0000-0000-0000-000000000000","session_mode":"youLead","duration_seconds":30}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("POST /workout-logs (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestWorkoutLogs_Create_BadBody(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/workout-logs", token, "not-json{{{")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("POST /workout-logs bad body: got %d, want 400", resp.StatusCode)
	}
}

func TestWorkoutLogs_Create_FreeForm(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercise_log_notes", "set_logs", "workout_logs", "workout_exercises", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/workout-logs", token,
		`{"session_mode":"youLead","duration_seconds":60}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /workout-logs free-form: got %d, want 201", resp.StatusCode)
	}
	var created map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&created); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if created["workout_id"] != nil {
		t.Errorf("workout_id: got %v, want nil for free-form log", created["workout_id"])
	}

	logID := created["id"].(string)

	listResp := doRequest(t, "GET", srv.URL+"/levitate/v1/workout-logs", token, "")
	defer listResp.Body.Close()
	var logs []map[string]any
	if err := json.NewDecoder(listResp.Body).Decode(&logs); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(logs) != 1 {
		t.Fatalf("expected 1 log, got %d", len(logs))
	}
	if logs[0]["workout_id"] != nil {
		t.Errorf("list workout_id: got %v, want nil", logs[0]["workout_id"])
	}
	if logs[0]["workout_name"] != "Free Form" {
		t.Errorf("list workout_name: got %v, want Free Form", logs[0]["workout_name"])
	}

	detailResp := doRequest(t, "GET", srv.URL+"/levitate/v1/workout-logs/"+logID, token, "")
	defer detailResp.Body.Close()
	if detailResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /workout-logs/%s: got %d, want 200", logID, detailResp.StatusCode)
	}
	var detail map[string]any
	if err := json.NewDecoder(detailResp.Body).Decode(&detail); err != nil {
		t.Fatalf("decode detail: %v", err)
	}
	if detail["workout_id"] != nil {
		t.Errorf("detail workout_id: got %v, want nil", detail["workout_id"])
	}
	if detail["workout_name"] != "Free Form" {
		t.Errorf("detail workout_name: got %v, want Free Form", detail["workout_name"])
	}
}

func TestWorkoutLogs_Create_MalformedWorkoutID(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercise_log_notes", "set_logs", "workout_logs", "workout_exercises", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/workout-logs", token,
		`{"workout_id":"not-a-uuid","session_mode":"youLead","duration_seconds":60}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("POST /workout-logs malformed workout_id: got %d, want 400", resp.StatusCode)
	}
}

func TestWorkoutLogs_Create_EmptyWorkoutID(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercise_log_notes", "set_logs", "workout_logs", "workout_exercises", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/workout-logs", token,
		`{"workout_id":"","session_mode":"youLead","duration_seconds":60}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /workout-logs empty workout_id: got %d, want 201", resp.StatusCode)
	}
	var created map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&created); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if created["workout_id"] != nil {
		t.Errorf("workout_id: got %v, want nil for empty-string workout_id", created["workout_id"])
	}
}

func TestWorkoutLogs_Create_ValidatesGymVisibility(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "workout_logs", "gyms", "users")
	ctx := context.Background()
	ownerID := testutil.User(t, pool)
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	var privateID, approvedID, ownedID string
	_ = pool.QueryRow(ctx, `INSERT INTO gyms(name,catalog_status,created_by) VALUES('Private','private',$1) RETURNING id`, ownerID).Scan(&privateID)
	_ = pool.QueryRow(ctx, `INSERT INTO gyms(name,catalog_status) VALUES('Public','approved') RETURNING id`).Scan(&approvedID)
	_ = pool.QueryRow(ctx, `INSERT INTO gyms(name,catalog_status,created_by) VALUES('Mine','private',$1) RETURNING id`, userID).Scan(&ownedID)
	bad := doRequest(t, "POST", srv.URL+"/levitate/v1/workout-logs", token, `{"gym_id":"`+privateID+`","duration_seconds":60}`)
	bad.Body.Close()
	if bad.StatusCode != http.StatusBadRequest { t.Fatalf("private gym log=%d", bad.StatusCode) }
	good := doRequest(t, "POST", srv.URL+"/levitate/v1/workout-logs", token, `{"gym_id":"`+approvedID+`","duration_seconds":60}`)
	good.Body.Close()
	if good.StatusCode != http.StatusCreated { t.Fatalf("approved gym log=%d", good.StatusCode) }
	owned := doRequest(t, "POST", srv.URL+"/levitate/v1/workout-logs", token, `{"gym_id":"`+ownedID+`","duration_seconds":60}`)
	owned.Body.Close()
	if owned.StatusCode != http.StatusCreated { t.Fatalf("owned gym log=%d", owned.StatusCode) }
}

func TestWorkoutLogs_Create_ValidatesScheduledWorkoutOwnership(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "workout_logs", "scheduled_workouts", "users")
	ctx := context.Background()
	ownerID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	var scheduledID string
	if err := pool.QueryRow(ctx, `INSERT INTO scheduled_workouts (user_id, date) VALUES ($1, CURRENT_DATE) RETURNING id`, ownerID).Scan(&scheduledID); err != nil {
		t.Fatalf("insert scheduled workout: %v", err)
	}
	body := `{"scheduled_workout_id":"` + scheduledID + `","session_mode":"youLead","duration_seconds":60,"sets":[]}`

	bad := doRequest(t, "POST", srv.URL+"/levitate/v1/workout-logs", testutil.SignedToken(t, otherID, testSecret), body)
	bad.Body.Close()
	if bad.StatusCode != http.StatusBadRequest {
		t.Fatalf("other user's scheduled workout: got %d, want 400", bad.StatusCode)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM workout_logs WHERE scheduled_workout_id=$1`, scheduledID).Scan(&n); err != nil {
		t.Fatalf("count logs: %v", err)
	}
	if n != 0 {
		t.Fatalf("logs against another user's scheduled workout: got %d, want 0", n)
	}

	malformed := doRequest(t, "POST", srv.URL+"/levitate/v1/workout-logs", testutil.SignedToken(t, otherID, testSecret),
		`{"scheduled_workout_id":"not-a-uuid","duration_seconds":60}`)
	malformed.Body.Close()
	if malformed.StatusCode != http.StatusBadRequest {
		t.Fatalf("malformed scheduled_workout_id: got %d, want 400", malformed.StatusCode)
	}

	good := doRequest(t, "POST", srv.URL+"/levitate/v1/workout-logs", testutil.SignedToken(t, ownerID, testSecret), body)
	defer good.Body.Close()
	if good.StatusCode != http.StatusCreated {
		t.Fatalf("own scheduled workout: got %d, want 201", good.StatusCode)
	}
	var created map[string]any
	if err := json.NewDecoder(good.Body).Decode(&created); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if created["scheduled_workout_id"] != scheduledID {
		t.Errorf("scheduled_workout_id: got %v, want %s", created["scheduled_workout_id"], scheduledID)
	}
}

// TestWorkoutLogs_Create_ValidatesWorkoutVisibility refuses a log of a
// workout the caller may not see, whose name the log would show them, and
// takes one of a workout they may (#3384).
func TestWorkoutLogs_Create_ValidatesWorkoutVisibility(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "set_logs", "workout_logs", "user_workout_library", "workout_exercises", "workouts", "users")
	ctx := context.Background()

	ownerID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	token := testutil.SignedToken(t, otherID, testSecret)

	privateID := createTestWorkout(t, pool, ownerID, "Private Log Workout WRKT")
	sharedID := createTestWorkout(t, pool, ownerID, "Shared Log Workout WRKT")
	professionalID := createTestProfessionalWorkout(t, pool, ownerID, "Professional Log Workout WRKT")
	if _, err := pool.Exec(ctx, `INSERT INTO user_workout_library (user_id, workout_root_id)
		SELECT $1, root_id FROM workouts WHERE id=$2`, otherID, sharedID); err != nil {
		t.Fatalf("add to library: %v", err)
	}

	for _, tc := range []struct {
		name, id string
		want     int
	}{
		{"private", privateID, http.StatusNotFound},
		{"nonexistent", "00000000-0000-0000-0000-000000000000", http.StatusNotFound},
		{"in library", sharedID, http.StatusCreated},
		{"professional", professionalID, http.StatusCreated},
	} {
		resp := doRequest(t, "POST", srv.URL+"/levitate/v1/workout-logs", token,
			`{"workout_id":"`+tc.id+`","session_mode":"youLead","duration_seconds":60,"sets":[]}`)
		resp.Body.Close()
		if resp.StatusCode != tc.want {
			t.Errorf("log another user's %s workout: got %d, want %d", tc.name, resp.StatusCode, tc.want)
		}
	}

	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM workout_logs WHERE workout_id=$1`, privateID).Scan(&n); err != nil {
		t.Fatalf("count logs: %v", err)
	}
	if n != 0 {
		t.Fatalf("logs of another user's private workout: got %d, want 0", n)
	}
}

func TestWorkoutLogs_Create(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercise_log_notes", "set_logs", "workout_logs", "workout_exercises", "workouts", "users")

	ctx := context.Background()
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	var workoutID string
	if err := pool.QueryRow(ctx,
		`INSERT INTO workouts (name, workout_type, created_by, edit_permission)
		 VALUES ('Create Log Workout', 'personalized', $1, 'full') RETURNING id`,
		userID,
	).Scan(&workoutID); err != nil {
		t.Fatalf("insert workout: %v", err)
	}

	body := fmt.Sprintf(`{
		"workout_id": %q,
		"session_mode": "youLead",
		"duration_seconds": 3600,
		"sets": [
			{"movement_name":"Squat","set_number":1,"weight":100,"weight_unit":"lb","reps":5}
		]
	}`, workoutID)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/workout-logs", token, body)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /workout-logs: got %d, want 201", resp.StatusCode)
	}
	var log map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&log); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if log["workout_id"] != workoutID {
		t.Errorf("workout_id: got %v, want %s", log["workout_id"], workoutID)
	}
	if log["session_mode"] != "youLead" {
		t.Errorf("session_mode: got %v, want youLead", log["session_mode"])
	}
	if log["id"] == nil || log["id"] == "" {
		t.Errorf("expected non-empty id in response, got %v", log["id"])
	}
}

// TestWorkoutLogs_Create_Idempotent verifies that creating two logs for the same
// workout succeeds both times (no unique constraint prevents duplicate sessions);
// only a repeated client_log_id dedupes, as the next test shows.
func TestWorkoutLogs_Create_Idempotent(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercise_log_notes", "set_logs", "workout_logs", "workout_exercises", "workouts", "users")

	ctx := context.Background()
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	var workoutID string
	if err := pool.QueryRow(ctx,
		`INSERT INTO workouts (name, workout_type, created_by, edit_permission)
		 VALUES ('Idempotent Workout', 'personalized', $1, 'full') RETURNING id`,
		userID,
	).Scan(&workoutID); err != nil {
		t.Fatalf("insert workout: %v", err)
	}

	body := fmt.Sprintf(`{"workout_id":%q,"session_mode":"youLead","duration_seconds":900}`, workoutID)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/workout-logs", token, body)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("first POST /workout-logs: got %d, want 201", r1.StatusCode)
	}

	r2 := doRequest(t, "POST", srv.URL+"/levitate/v1/workout-logs", token, body)
	defer r2.Body.Close()
	if r2.StatusCode != http.StatusCreated {
		t.Fatalf("second POST /workout-logs: got %d, want 201", r2.StatusCode)
	}

	listResp := doRequest(t, "GET", srv.URL+"/levitate/v1/workout-logs", token, "")
	defer listResp.Body.Close()
	var logs []map[string]any
	json.NewDecoder(listResp.Body).Decode(&logs)
	if len(logs) != 2 {
		t.Errorf("expected 2 logs after two creates, got %d", len(logs))
	}
}

// TestWorkoutLogs_Create_RetryWithClientLogID is a Save retried after the
// first POST committed but timed out on the device (#3102): the same
// client_log_id returns the stored log and stores no second one.
func TestWorkoutLogs_Create_RetryWithClientLogID(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercise_log_notes", "set_logs", "workout_logs", "workout_exercises", "workouts", "users")

	ctx := context.Background()
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	// Upper case, as Swift's UUID().uuidString writes it.
	body := `{
		"client_log_id": "6F1C2A4E-8B3D-4C5E-9F70-112233445566",
		"session_mode": "youLead",
		"duration_seconds": 900,
		"sets": [
			{"movement_name":"Squat","set_number":1,"weight":100,"weight_unit":"lb","reps":5},
			{"movement_name":"Squat","set_number":2,"weight":100,"weight_unit":"lb","reps":5}
		]
	}`

	first := postLog(t, srv.URL, token, body)

	r2 := doRequest(t, "POST", srv.URL+"/levitate/v1/workout-logs", token, body)
	defer r2.Body.Close()
	if r2.StatusCode != http.StatusOK {
		t.Fatalf("retried POST /workout-logs: got %d, want 200", r2.StatusCode)
	}
	var retried map[string]any
	if err := json.NewDecoder(r2.Body).Decode(&retried); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if retried["id"] != first {
		t.Errorf("retried id: got %v, want the first log %s", retried["id"], first)
	}
	if badges, ok := retried["badges_earned"].([]any); !ok || len(badges) != 0 {
		t.Errorf("retried badges_earned: got %v, want []", retried["badges_earned"])
	}

	var logs, sets int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM workout_logs WHERE created_by=$1`, userID).Scan(&logs); err != nil {
		t.Fatalf("count logs: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM set_logs sl JOIN workout_logs wl ON wl.id = sl.workout_log_id WHERE wl.created_by=$1`, userID).Scan(&sets); err != nil {
		t.Fatalf("count sets: %v", err)
	}
	if logs != 1 || sets != 2 {
		t.Errorf("after a retried save: got %d logs and %d sets, want 1 and 2", logs, sets)
	}
}

// TestWorkoutLogs_Create_ClientLogIDIsPerUser checks one user's
// client_log_id never hands back, or blocks, another user's log.
func TestWorkoutLogs_Create_ClientLogIDIsPerUser(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercise_log_notes", "set_logs", "workout_logs", "workout_exercises", "workouts", "users")

	tokenA := testutil.SignedToken(t, testutil.User(t, pool), testSecret)
	tokenB := testutil.SignedToken(t, testutil.User(t, pool), testSecret)
	body := `{"client_log_id":"6f1c2a4e-8b3d-4c5e-9f70-112233445566","session_mode":"youLead","duration_seconds":900}`

	a := postLog(t, srv.URL, tokenA, body)
	b := postLog(t, srv.URL, tokenB, body)
	if a == b {
		t.Errorf("second user got the first user's log %s", a)
	}
}

func TestWorkoutLogs_Create_MalformedClientLogID(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercise_log_notes", "set_logs", "workout_logs", "workout_exercises", "workouts", "users")

	token := testutil.SignedToken(t, testutil.User(t, pool), testSecret)
	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/workout-logs", token,
		`{"client_log_id":"not-a-uuid","session_mode":"youLead","duration_seconds":900}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("POST /workout-logs with malformed client_log_id: got %d, want 400", resp.StatusCode)
	}
}

// ─── GetDetail ────────────────────────────────────────────────────────────────

func TestWorkoutLogs_GetDetail_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET",
		srv.URL+"/levitate/v1/workout-logs/00000000-0000-0000-0000-000000000000",
		"", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /workout-logs/{id} (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestWorkoutLogs_GetDetail(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercise_log_notes", "set_logs", "workout_logs", "workout_exercises", "workouts", "users")

	ctx := context.Background()
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	var workoutID string
	if err := pool.QueryRow(ctx,
		`INSERT INTO workouts (name, workout_type, created_by, edit_permission)
		 VALUES ('Detail Workout', 'personalized', $1, 'full') RETURNING id`,
		userID,
	).Scan(&workoutID); err != nil {
		t.Fatalf("insert workout: %v", err)
	}

	createBody := fmt.Sprintf(`{
		"workout_id": %q,
		"session_mode": "youLead",
		"duration_seconds": 1800,
		"sets": [
			{"movement_name":"Deadlift","set_number":1,"weight":200,"weight_unit":"lb","reps":3}
		],
		"exercise_notes": [
			{"movement_name":"Deadlift","notes":"Felt strong today"}
		]
	}`, workoutID)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/workout-logs", token, createBody)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create log: got %d, want 201", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	logID := created["id"].(string)

	r2 := doRequest(t, "GET", srv.URL+"/levitate/v1/workout-logs/"+logID, token, "")
	defer r2.Body.Close()

	if r2.StatusCode != http.StatusOK {
		t.Fatalf("GET /workout-logs/%s: got %d, want 200", logID, r2.StatusCode)
	}
	var detail map[string]any
	if err := json.NewDecoder(r2.Body).Decode(&detail); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if detail["id"] != logID {
		t.Errorf("id: got %v, want %s", detail["id"], logID)
	}
	sets, ok := detail["sets"].([]any)
	if !ok || len(sets) != 1 {
		t.Errorf("sets: got %v, want 1 item", detail["sets"])
	}
	notes, ok := detail["exercise_notes"].([]any)
	if !ok || len(notes) != 1 {
		t.Errorf("exercise_notes: got %v, want 1 item", detail["exercise_notes"])
	}
}

// TestWorkoutLogs_GetDetail_WrongUser verifies that a log owned by user1 is
// not visible to user2 (GetDetail scopes by created_by).
func TestWorkoutLogs_GetDetail_WrongUser(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercise_log_notes", "set_logs", "workout_logs", "workout_exercises", "workouts", "users")

	ctx := context.Background()
	user1ID := testutil.User(t, pool)
	token1 := testutil.SignedToken(t, user1ID, testSecret)

	user2ID := testutil.User(t, pool)
	token2 := testutil.SignedToken(t, user2ID, testSecret)

	var workoutID string
	if err := pool.QueryRow(ctx,
		`INSERT INTO workouts (name, workout_type, created_by, edit_permission)
		 VALUES ('User1 Workout', 'personalized', $1, 'full') RETURNING id`,
		user1ID,
	).Scan(&workoutID); err != nil {
		t.Fatalf("insert workout: %v", err)
	}

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/workout-logs", token1,
		fmt.Sprintf(`{"workout_id":%q,"session_mode":"youLead","duration_seconds":600}`, workoutID))
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create log: got %d, want 201", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	logID := created["id"].(string)

	r2 := doRequest(t, "GET", srv.URL+"/levitate/v1/workout-logs/"+logID, token2, "")
	defer r2.Body.Close()

	if r2.StatusCode != http.StatusNotFound {
		t.Fatalf("GET other user's log: got %d, want 404", r2.StatusCode)
	}
}

// ─── ListForWorkout ───────────────────────────────────────────────────────────

func TestWorkoutLogs_ListForWorkout_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET",
		srv.URL+"/levitate/v1/my-workouts/00000000-0000-0000-0000-000000000000/history",
		"", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /my-workouts/{id}/history (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestWorkoutLogs_ListForWorkout(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercise_log_notes", "set_logs", "workout_logs", "workout_exercises", "workouts", "users")

	ctx := context.Background()
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	var workoutID string
	if err := pool.QueryRow(ctx,
		`INSERT INTO workouts (name, workout_type, created_by, edit_permission)
		 VALUES ('History Workout', 'personalized', $1, 'full') RETURNING id`,
		userID,
	).Scan(&workoutID); err != nil {
		t.Fatalf("insert workout: %v", err)
	}

	body := fmt.Sprintf(`{"workout_id":%q,"session_mode":"youLead","duration_seconds":1200}`, workoutID)
	for i := 0; i < 2; i++ {
		r := doRequest(t, "POST", srv.URL+"/levitate/v1/workout-logs", token, body)
		r.Body.Close()
		if r.StatusCode != http.StatusCreated {
			t.Fatalf("create log %d: got %d, want 201", i+1, r.StatusCode)
		}
	}

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/my-workouts/"+workoutID+"/history", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /my-workouts/%s/history: got %d, want 200", workoutID, resp.StatusCode)
	}
	var history []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&history); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(history) != 2 {
		t.Errorf("history count: got %d, want 2", len(history))
	}
	for _, h := range history {
		if h["workout_id"] != workoutID {
			t.Errorf("workout_id: got %v, want %s", h["workout_id"], workoutID)
		}
		if _, ok := h["workout_version"]; !ok {
			t.Error("missing workout_version field")
		}
		if _, ok := h["exercise_names"]; !ok {
			t.Error("missing exercise_names field")
		}
	}
}

func TestWorkoutLogs_ListForWorkout_UsesPerformedExerciseNames(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercise_log_notes", "set_logs", "workout_logs", "workout_exercises", "workouts", "users")

	ctx := context.Background()
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	var workoutID string
	if err := pool.QueryRow(ctx,
		`INSERT INTO workouts (name, workout_type, created_by, edit_permission)
		 VALUES ('Performed Exercise History', 'personalized', $1, 'full') RETURNING id`,
		userID,
	).Scan(&workoutID); err != nil {
		t.Fatalf("insert workout: %v", err)
	}
	sectionIDs := map[string]string{
		"warmup":  testWorkoutSectionID(t, pool, workoutID, "Warmup"),
		"main":     testWorkoutSectionID(t, pool, workoutID, "Main"),
		"cooldown": testWorkoutSectionID(t, pool, workoutID, "Cooldown"),
	}

	type configuredExercise struct {
		name, movement, section string
		sortOrder               int
	}
	configured := []configuredExercise{
		{name: "Skipped Warm-up", movement: "Skipped Movement", section: "warmup", sortOrder: 0},
		{name: "Warm-up Squat", movement: "Air Squat", section: "warmup", sortOrder: 1},
		{name: "", movement: "Bench Press", section: "main", sortOrder: 0},
		{name: "Cooldown Stretch", movement: "Configured Stretch", section: "cooldown", sortOrder: 0},
	}
	exerciseIDs := make([]string, len(configured))
	for i, exercise := range configured {
		if err := pool.QueryRow(ctx,
			`INSERT INTO workout_exercises
			 (workout_id, exercise_name, movement_name, section, section_id, sort_order)
			 VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
			workoutID, exercise.name, exercise.movement, exercise.section, sectionIDs[exercise.section], exercise.sortOrder,
		).Scan(&exerciseIDs[i]); err != nil {
			t.Fatalf("insert workout exercise %d: %v", i, err)
		}
	}

	body := fmt.Sprintf(`{
		"workout_id": %q,
		"session_mode": "youLead",
		"duration_seconds": 1200,
		"sets": [
			{"exercise_id":%q,"movement_name":"","set_number":1,"reps":10},
			{"exercise_id":%q,"movement_name":"","set_number":2,"reps":10},
			{"exercise_id":%q,"movement_name":"","set_number":1,"reps":8},
			{"exercise_id":%q,"movement_name":"Custom Stretch","set_number":1,"duration_seconds":30},
			{"movement_name":"Free-form Finisher","set_number":1,"duration_seconds":60},
			{"movement_name":"","set_number":1,"reps":5}
		]
	}`, workoutID, exerciseIDs[1], exerciseIDs[1], exerciseIDs[2], exerciseIDs[3])
	createdResp := doRequest(t, "POST", srv.URL+"/levitate/v1/workout-logs", token, body)
	defer createdResp.Body.Close()
	if createdResp.StatusCode != http.StatusCreated {
		t.Fatalf("create log: got %d, want 201", createdResp.StatusCode)
	}
	var created map[string]any
	if err := json.NewDecoder(createdResp.Body).Decode(&created); err != nil {
		t.Fatalf("decode create: %v", err)
	}

	historyResp := doRequest(t, "GET", srv.URL+"/levitate/v1/my-workouts/"+workoutID+"/history", token, "")
	defer historyResp.Body.Close()
	if historyResp.StatusCode != http.StatusOK {
		t.Fatalf("GET history: got %d, want 200", historyResp.StatusCode)
	}
	var history []map[string]any
	if err := json.NewDecoder(historyResp.Body).Decode(&history); err != nil {
		t.Fatalf("decode history: %v", err)
	}
	if len(history) != 1 {
		t.Fatalf("history count: got %d, want 1", len(history))
	}
	wantNames := []string{"Warm-up Squat", "Bench Press", "Custom Stretch", "Free-form Finisher", "Unknown Exercise"}
	gotNames, ok := history[0]["exercise_names"].([]any)
	if !ok || len(gotNames) != len(wantNames) {
		t.Fatalf("exercise_names: got %v, want %v", history[0]["exercise_names"], wantNames)
	}
	for i, want := range wantNames {
		if gotNames[i] != want {
			t.Errorf("exercise_names[%d]: got %v, want %q", i, gotNames[i], want)
		}
	}

	detailResp := doRequest(t, "GET", srv.URL+"/levitate/v1/workout-logs/"+created["id"].(string), token, "")
	defer detailResp.Body.Close()
	if detailResp.StatusCode != http.StatusOK {
		t.Fatalf("GET detail: got %d, want 200", detailResp.StatusCode)
	}
	var detail map[string]any
	if err := json.NewDecoder(detailResp.Body).Decode(&detail); err != nil {
		t.Fatalf("decode detail: %v", err)
	}
	sets := detail["sets"].([]any)
	wantSetNames := []string{"Warm-up Squat", "Warm-up Squat", "Bench Press", "Custom Stretch", "Free-form Finisher", "Unknown Exercise"}
	if len(sets) != len(wantSetNames) {
		t.Fatalf("detail sets: got %d, want %d", len(sets), len(wantSetNames))
	}
	for i, want := range wantSetNames {
		if got := sets[i].(map[string]any)["movement_name"]; got != want {
			t.Errorf("sets[%d].movement_name: got %v, want %q", i, got, want)
		}
	}
}

func TestWorkoutLogs_OrderingUsesSectionsWithLegacyFallback(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercise_log_notes", "set_logs", "workout_logs", "workout_exercises", "workouts", "users")
	ctx := context.Background()
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	workoutID := createTestWorkout(t, pool, userID, "Rollout-safe ordering WRKT")
	warmupSectionID := testWorkoutSectionID(t, pool, workoutID, "Warmup")
	mainSectionID := testWorkoutSectionID(t, pool, workoutID, "Main")

	var prioritySectionID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO workout_sections (workout_id, name, sort_order)
		VALUES ($1, 'Priority', -1) RETURNING id`, workoutID).Scan(&prioritySectionID); err != nil {
		t.Fatalf("insert priority section: %v", err)
	}
	type exerciseFixture struct {
		name, legacySection string
		sectionID           *string
	}
	fixtures := []exerciseFixture{
		{name: "Legacy Main", legacySection: "main", sectionID: &mainSectionID},
		{name: "Section-backed First", legacySection: "cooldown", sectionID: &prioritySectionID},
		{name: "Legacy Warmup", legacySection: "warmup", sectionID: &warmupSectionID},
	}
	var exerciseIDs []string
	for _, fixture := range fixtures {
		var id string
		if err := pool.QueryRow(ctx, `
			INSERT INTO workout_exercises (workout_id, exercise_name, section, section_id)
			VALUES ($1, $2, $3, $4) RETURNING id`,
			workoutID, fixture.name, fixture.legacySection, fixture.sectionID).Scan(&id); err != nil {
			t.Fatalf("insert %s: %v", fixture.name, err)
		}
		exerciseIDs = append(exerciseIDs, id)
	}

	body := fmt.Sprintf(`{
		"workout_id":%q,
		"session_mode":"youLead",
		"sets":[
			{"exercise_id":%q,"set_number":1},
			{"exercise_id":%q,"set_number":1},
			{"exercise_id":%q,"set_number":1}
		]
	}`, workoutID, exerciseIDs[0], exerciseIDs[1], exerciseIDs[2])
	createdResp := doRequest(t, "POST", srv.URL+"/levitate/v1/workout-logs", token, body)
	defer createdResp.Body.Close()
	if createdResp.StatusCode != http.StatusCreated {
		t.Fatalf("create log: got %d, want 201", createdResp.StatusCode)
	}
	var created map[string]any
	if err := json.NewDecoder(createdResp.Body).Decode(&created); err != nil {
		t.Fatalf("decode create: %v", err)
	}

	want := []string{"Section-backed First", "Legacy Warmup", "Legacy Main"}
	historyResp := doRequest(t, "GET", srv.URL+"/levitate/v1/my-workouts/"+workoutID+"/history", token, "")
	defer historyResp.Body.Close()
	var history []map[string]any
	if historyResp.StatusCode != http.StatusOK {
		t.Fatalf("history: got %d, want 200", historyResp.StatusCode)
	}
	if err := json.NewDecoder(historyResp.Body).Decode(&history); err != nil {
		t.Fatalf("decode history: %v", err)
	}
	gotNames := history[0]["exercise_names"].([]any)
	for i, name := range want {
		if gotNames[i] != name {
			t.Errorf("history name[%d] = %v, want %q", i, gotNames[i], name)
		}
	}

	detailResp := doRequest(t, "GET", srv.URL+"/levitate/v1/workout-logs/"+created["id"].(string), token, "")
	defer detailResp.Body.Close()
	var detail map[string]any
	if detailResp.StatusCode != http.StatusOK {
		t.Fatalf("detail: got %d, want 200", detailResp.StatusCode)
	}
	if err := json.NewDecoder(detailResp.Body).Decode(&detail); err != nil {
		t.Fatalf("decode detail: %v", err)
	}
	sets := detail["sets"].([]any)
	for i, name := range want {
		if got := sets[i].(map[string]any)["movement_name"]; got != name {
			t.Errorf("detail set[%d] = %v, want %q", i, got, name)
		}
	}
}

// ─── LatestSetsPerExercise ────────────────────────────────────────────────────

func TestWorkoutLogs_BestSetsPerExercise_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	for _, path := range []string{
		"/levitate/v1/best-sets",
		"/levitate/v1/my-workouts/00000000-0000-0000-0000-000000000000/best-sets",
	} {
		resp := doRequest(t, "GET", srv.URL+path, "", "")
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("GET %s (no token): got %d, want 401", path, resp.StatusCode)
		}
	}
}

func TestWorkoutLogs_BestSetsPerExercise_Empty(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercise_log_notes", "set_logs", "workout_logs", "workout_exercises", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	for _, path := range []string{
		"/levitate/v1/best-sets",
		"/levitate/v1/my-workouts/00000000-0000-0000-0000-000000000000/best-sets",
	} {
		resp := doRequest(t, "GET", srv.URL+path, token, "")
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			t.Fatalf("GET %s: got %d, want 200", path, resp.StatusCode)
		}
		var sets []map[string]any
		if err := json.NewDecoder(resp.Body).Decode(&sets); err != nil {
			resp.Body.Close()
			t.Fatalf("decode: %v", err)
		}
		resp.Body.Close()
		if len(sets) != 0 {
			t.Fatalf("GET %s: expected empty list, got %v", path, sets)
		}
	}
}

func TestWorkoutLogs_BestSetsPerExercise_OnePriorSet(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercise_log_notes", "set_logs", "workout_logs", "workout_exercises", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	r := doRequest(t, "POST", srv.URL+"/levitate/v1/workout-logs", token,
		`{"session_mode":"youLead","duration_seconds":600,"sets":[{"movement_name":"Deadlift","set_number":1,"weight":125,"weight_unit":"kg","reps":3}]}`)
	defer r.Body.Close()
	if r.StatusCode != http.StatusCreated {
		t.Fatalf("create log: got %d, want 201", r.StatusCode)
	}

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/my-workouts/00000000-0000-0000-0000-000000000000/best-sets", token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /my-workouts/{id}/best-sets: got %d, want 200", resp.StatusCode)
	}
	var sets []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&sets); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(sets) != 1 || sets[0]["weight"] != float64(125) || sets[0]["weight_unit"] != "kg" {
		t.Fatalf("expected original 125 kg set, got %v", sets)
	}
}

func TestWorkoutLogs_BestSetsPerExercise_NormalizesUnits(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercise_log_notes", "set_logs", "workout_logs", "workout_exercises", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	r := doRequest(t, "POST", srv.URL+"/levitate/v1/workout-logs", token,
		`{"session_mode":"youLead","duration_seconds":600,"sets":[{"movement_name":"Bench Press","set_number":1,"weight":100,"weight_unit":"lb","reps":5},{"movement_name":"Bench Press","set_number":2,"weight":50,"weight_unit":"kg","reps":5}]}`)
	defer r.Body.Close()
	if r.StatusCode != http.StatusCreated {
		t.Fatalf("create log: got %d, want 201", r.StatusCode)
	}

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/best-sets", token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /best-sets: got %d, want 200", resp.StatusCode)
	}
	var sets []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&sets); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(sets) != 1 || sets[0]["weight"] != float64(50) || sets[0]["weight_unit"] != "kg" {
		t.Fatalf("expected original 50 kg set, got %v", sets)
	}
}

func TestWorkoutLogs_BestSetsPerExercise_ConsidersConvertedRightWeight(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercise_log_notes", "set_logs", "workout_logs", "workout_exercises", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	r := doRequest(t, "POST", srv.URL+"/levitate/v1/workout-logs", token,
		`{"session_mode":"youLead","duration_seconds":600,"sets":[{"movement_name":"Single-arm Row","set_number":1,"weight":60,"weight_right":60,"weight_unit":"lb","reps":8},{"movement_name":"Single-arm Row","set_number":2,"weight":20,"weight_right":30,"weight_unit":"kg","reps":8}]}`)
	defer r.Body.Close()
	if r.StatusCode != http.StatusCreated {
		t.Fatalf("create log: got %d, want 201", r.StatusCode)
	}

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/best-sets", token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /best-sets: got %d, want 200", resp.StatusCode)
	}
	var sets []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&sets); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(sets) != 1 || sets[0]["weight"] != float64(20) || sets[0]["weight_right"] != float64(30) || sets[0]["weight_unit"] != "kg" {
		t.Fatalf("expected original unilateral 20/30 kg set, got %v", sets)
	}
}

// ─── Badges on create ─────────────────────────────────────────────────────────

func TestWorkoutLogs_Create_BadgesEarned(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_badges", "exercise_log_notes", "set_logs", "workout_logs", "workout_exercises", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	for i := 1; i <= 10; i++ {
		resp := doRequest(t, "POST", srv.URL+"/levitate/v1/workout-logs", token, `{"duration_seconds":600}`)
		var body struct {
			ID           string           `json:"id"`
			BadgesEarned []map[string]any `json:"badges_earned"`
		}
		err := json.NewDecoder(resp.Body).Decode(&body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusCreated || err != nil {
			t.Fatalf("create log %d: got %d, %v; want 201", i, resp.StatusCode, err)
		}
		if body.BadgesEarned == nil {
			t.Fatalf("create log %d: badges_earned missing or null", i)
		}
		if i < 10 && len(body.BadgesEarned) != 0 {
			t.Fatalf("create log %d: badges_earned = %v, want []", i, body.BadgesEarned)
		}
		if i == 10 && (len(body.BadgesEarned) != 1 || body.BadgesEarned[0]["badge_key"] != "workouts" || body.BadgesEarned[0]["tier"] != float64(10)) {
			t.Fatalf("10th log: badges_earned = %v, want workouts tier 10", body.BadgesEarned)
		}
	}
}

type failingBadges struct{}

func (failingBadges) Evaluate(context.Context, string, string) ([]db.EarnedBadge, error) {
	return nil, errors.New("badge evaluation failed")
}

func TestWorkoutLogs_Create_BadgeFailureStillCreates(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{Badges: failingBadges{}})
	testutil.Truncate(t, pool, "user_badges", "exercise_log_notes", "set_logs", "workout_logs", "workout_exercises", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/workout-logs", token,
		`{"duration_seconds":600,"sets":[{"movement_name":"Squat","set_number":1,"weight":100,"weight_unit":"kg","reps":5}]}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create log: got %d, want 201", resp.StatusCode)
	}
	var body map[string]json.RawMessage
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if string(body["badges_earned"]) != "[]" {
		t.Fatalf("badges_earned = %s, want []", body["badges_earned"])
	}
	var logs int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM workout_logs WHERE created_by=$1`, userID).Scan(&logs); err != nil || logs != 1 {
		t.Fatalf("saved logs = %d, %v; want 1", logs, err)
	}
}

// ─── Records ──────────────────────────────────────────────────────────────────

func TestWorkoutLogs_Records_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	for _, path := range []string{
		"/levitate/v1/records",
		"/levitate/v1/my-workouts/00000000-0000-0000-0000-000000000000/records",
	} {
		resp := doRequest(t, "GET", srv.URL+path, "", "")
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("GET %s (no token): got %d, want 401", path, resp.StatusCode)
		}
	}
}

func TestWorkoutLogs_Records_Empty(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercise_log_notes", "set_logs", "workout_logs", "workout_exercises", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/records", token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /records: got %d, want 200", resp.StatusCode)
	}
	var records []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&records); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if records == nil || len(records) != 0 {
		t.Fatalf("GET /records: expected empty list, got %v", records)
	}
}

func TestWorkoutLogs_Records_BothRoutesMatch(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercise_log_notes", "set_logs", "workout_logs", "workout_exercises", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	r := doRequest(t, "POST", srv.URL+"/levitate/v1/workout-logs", token,
		`{"session_mode":"youLead","duration_seconds":600,"sets":[{"movement_name":"Bench Press","set_number":1,"weight":220,"weight_unit":"lb","reps":3,"rir":2},{"movement_name":"Run","set_number":1,"distance":5,"distance_unit":"km"}]}`)
	r.Body.Close()
	if r.StatusCode != http.StatusCreated {
		t.Fatalf("create log: got %d, want 201", r.StatusCode)
	}

	var bodies []string
	for _, path := range []string{
		"/levitate/v1/records",
		"/levitate/v1/my-workouts/00000000-0000-0000-0000-000000000000/records",
	} {
		resp := doRequest(t, "GET", srv.URL+path, token, "")
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET %s: got %d, want 200", path, resp.StatusCode)
		}
		bodies = append(bodies, string(body))
	}
	if bodies[0] != bodies[1] {
		t.Fatalf("routes differ:\n/records: %s\n/my-workouts/{id}/records: %s", bodies[0], bodies[1])
	}

	var records []struct {
		HistoryKey string `json:"history_key"`
		Weight     *struct {
			Value float64 `json:"value"`
			Unit  string  `json:"unit"`
		} `json:"weight"`
		Distance *struct {
			Value float64 `json:"value"`
			Unit  string  `json:"unit"`
		} `json:"distance"`
		RepLadder []map[string]any `json:"rep_ladder"`
	}
	if err := json.Unmarshal([]byte(bodies[0]), &records); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(records) != 2 || records[0].HistoryKey != "name:bench press" || records[1].HistoryKey != "name:run" {
		t.Fatalf("records = %s, want bench press and run", bodies[0])
	}
	if w := records[0].Weight; w == nil || w.Unit != "kg" || w.Value < 99.79 || w.Value > 99.80 || len(records[0].RepLadder) != 1 {
		t.Errorf("bench press = %s, want 99.79 kg weight and one ladder rung", bodies[0])
	}
	if d := records[1].Distance; d == nil || d.Unit != "m" || d.Value != 5000 || records[1].RepLadder == nil {
		t.Errorf("run = %s, want 5000 m distance and an empty ladder", bodies[0])
	}
}

func TestWorkoutLogs_LatestSetsPerExercise_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET",
		srv.URL+"/levitate/v1/my-workouts/00000000-0000-0000-0000-000000000000/latest-sets",
		"", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /my-workouts/{id}/latest-sets (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestWorkoutLogs_LatestSetsPerExercise_Empty(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercise_log_notes", "set_logs", "workout_logs", "workout_exercises", "workouts", "users")

	ctx := context.Background()
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	var workoutID string
	if err := pool.QueryRow(ctx,
		`INSERT INTO workouts (name, workout_type, created_by, edit_permission)
		 VALUES ('Empty Sets Workout', 'personalized', $1, 'full') RETURNING id`,
		userID,
	).Scan(&workoutID); err != nil {
		t.Fatalf("insert workout: %v", err)
	}

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/my-workouts/"+workoutID+"/latest-sets", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /my-workouts/%s/latest-sets: got %d, want 200", workoutID, resp.StatusCode)
	}
	var sets []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&sets); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(sets) != 0 {
		t.Errorf("expected empty list, got %d sets", len(sets))
	}
}

func TestWorkoutLogs_LatestSetsPerExercise(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercise_log_notes", "set_logs", "workout_logs", "workout_exercises", "workouts", "users")

	ctx := context.Background()
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	var workoutID string
	if err := pool.QueryRow(ctx,
		`INSERT INTO workouts (name, workout_type, created_by, edit_permission)
		 VALUES ('Latest Sets Workout', 'personalized', $1, 'full') RETURNING id`,
		userID,
	).Scan(&workoutID); err != nil {
		t.Fatalf("insert workout: %v", err)
	}

	// First session: 3 sets of Squat at 80 kg.
	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/workout-logs", token,
		fmt.Sprintf(`{
			"workout_id": %q,
			"session_mode": "youLead",
			"duration_seconds": 2400,
			"sets": [
				{"movement_name":"Squat","set_number":1,"weight":80,"weight_unit":"kg","reps":5},
				{"movement_name":"Squat","set_number":2,"weight":80,"weight_unit":"kg","reps":5},
				{"movement_name":"Squat","set_number":3,"weight":80,"weight_unit":"kg","reps":5}
			]
		}`, workoutID))
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create first session: got %d, want 201", r1.StatusCode)
	}

	// Second session: 2 sets of Squat at 90 kg (the latest).
	r2 := doRequest(t, "POST", srv.URL+"/levitate/v1/workout-logs", token,
		fmt.Sprintf(`{
			"workout_id": %q,
			"session_mode": "youLead",
			"duration_seconds": 2400,
			"sets": [
				{"movement_name":"Squat","set_number":1,"weight":90,"weight_unit":"kg","reps":4},
				{"movement_name":"Squat","set_number":2,"weight":90,"weight_unit":"kg","reps":4}
			]
		}`, workoutID))
	defer r2.Body.Close()
	if r2.StatusCode != http.StatusCreated {
		t.Fatalf("create second session: got %d, want 201", r2.StatusCode)
	}

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/my-workouts/"+workoutID+"/latest-sets", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /my-workouts/%s/latest-sets: got %d, want 200", workoutID, resp.StatusCode)
	}
	var sets []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&sets); err != nil {
		t.Fatalf("decode: %v", err)
	}
	// Latest session had 2 Squat sets.
	if len(sets) != 2 {
		t.Errorf("latest sets: got %d, want 2 (from most recent session)", len(sets))
	}
	for _, s := range sets {
		if s["movement_name"] != "Squat" {
			t.Errorf("movement_name: got %v, want Squat", s["movement_name"])
		}
		if s["weight"] != float64(90) {
			t.Errorf("weight: got %v, want 90 (from latest session)", s["weight"])
		}
	}
}

func TestWorkoutLogs_LatestSetsPerExercise_ResolvesDistinctConfiguredExerciseNames(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercise_log_notes", "set_logs", "workout_logs", "workout_exercises", "workouts", "users")

	ctx := context.Background()
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	var workoutID string
	if err := pool.QueryRow(ctx,
		`INSERT INTO workouts (name, workout_type, created_by, edit_permission)
		 VALUES ('Configured Exercise History', 'personalized', $1, 'full') RETURNING id`,
		userID,
	).Scan(&workoutID); err != nil {
		t.Fatalf("insert workout: %v", err)
	}
	warmupSectionID := testWorkoutSectionID(t, pool, workoutID, "Warmup")
	mainSectionID := testWorkoutSectionID(t, pool, workoutID, "Main")

	var timerExerciseID, strengthExerciseID string
	if err := pool.QueryRow(ctx,
		`INSERT INTO workout_exercises (workout_id, movement_name, exercise_name, exercise_type, section, section_id, sort_order)
		 VALUES ($1, '', 'Treadmill Warm-up', 'timer', 'warmup', $2, 0) RETURNING id`,
		workoutID, warmupSectionID,
	).Scan(&timerExerciseID); err != nil {
		t.Fatalf("insert timer exercise: %v", err)
	}
	if err := pool.QueryRow(ctx,
		`INSERT INTO workout_exercises (workout_id, movement_name, exercise_name, exercise_type, section, section_id, sort_order)
		 VALUES ($1, '', 'Back Squat', 'set', 'main', $2, 1) RETURNING id`,
		workoutID, mainSectionID,
	).Scan(&strengthExerciseID); err != nil {
		t.Fatalf("insert strength exercise: %v", err)
	}

	created := doRequest(t, "POST", srv.URL+"/levitate/v1/workout-logs", token,
		fmt.Sprintf(`{
			"workout_id": %q,
			"session_mode": "youLead",
			"duration_seconds": 1200,
			"sets": [
				{"exercise_id":%q,"movement_name":"","set_number":1,"duration_seconds":300},
				{"exercise_id":%q,"movement_name":"","set_number":1,"weight":100,"weight_unit":"kg","reps":5}
			]
		}`, workoutID, timerExerciseID, strengthExerciseID))
	defer created.Body.Close()
	if created.StatusCode != http.StatusCreated {
		t.Fatalf("create session: got %d, want 201", created.StatusCode)
	}

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/my-workouts/"+workoutID+"/latest-sets", token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("latest sets: got %d, want 200", resp.StatusCode)
	}
	var sets []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&sets); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(sets) != 2 {
		t.Fatalf("latest sets: got %d, want 2 distinct histories", len(sets))
	}

	byName := make(map[string]map[string]any, len(sets))
	for _, set := range sets {
		byName[set["movement_name"].(string)] = set
	}
	if got := byName["Treadmill Warm-up"]["duration_seconds"]; got != float64(300) {
		t.Errorf("timer duration: got %v, want 300", got)
	}
	if got := byName["Back Squat"]["weight"]; got != float64(100) {
		t.Errorf("strength weight: got %v, want 100", got)
	}
}

// ─── Per-side (Left/Right) set logging ────────────────────────────────────────

func TestWorkoutLogs_Create_WithRightSideValues(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercise_log_notes", "set_logs", "workout_logs", "workout_exercises", "workouts", "users")

	ctx := context.Background()
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	var workoutID string
	if err := pool.QueryRow(ctx,
		`INSERT INTO workouts (name, workout_type, created_by, edit_permission)
		 VALUES ('Unilateral Workout', 'personalized', $1, 'full') RETURNING id`,
		userID,
	).Scan(&workoutID); err != nil {
		t.Fatalf("insert workout: %v", err)
	}

	body := fmt.Sprintf(`{
		"workout_id": %q,
		"session_mode": "youLead",
		"duration_seconds": 1800,
		"sets": [
			{
				"movement_name": "Single Arm Row",
				"set_number": 1,
				"weight": 30,
				"weight_unit": "lb",
				"reps": 10,
				"rpe": 8,
				"weight_right": 28,
				"reps_right": 10,
				"rpe_right": 9
			}
		]
	}`, workoutID)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/workout-logs", token, body)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /workout-logs: got %d, want 201", resp.StatusCode)
	}
	var created map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&created); err != nil {
		t.Fatalf("decode: %v", err)
	}
	logID := created["id"].(string)

	// Fetch detail and verify right-side values round-trip.
	r2 := doRequest(t, "GET", srv.URL+"/levitate/v1/workout-logs/"+logID, token, "")
	defer r2.Body.Close()
	if r2.StatusCode != http.StatusOK {
		t.Fatalf("GET /workout-logs/%s: got %d, want 200", logID, r2.StatusCode)
	}
	var detail map[string]any
	if err := json.NewDecoder(r2.Body).Decode(&detail); err != nil {
		t.Fatalf("decode detail: %v", err)
	}
	sets, ok := detail["sets"].([]any)
	if !ok || len(sets) != 1 {
		t.Fatalf("sets: expected 1, got %v", detail["sets"])
	}
	set := sets[0].(map[string]any)
	if set["weight_right"] != float64(28) {
		t.Errorf("weight_right: got %v, want 28", set["weight_right"])
	}
	if set["reps_right"] != float64(10) {
		t.Errorf("reps_right: got %v, want 10", set["reps_right"])
	}
	if set["rpe_right"] != float64(9) {
		t.Errorf("rpe_right: got %v, want 9", set["rpe_right"])
	}
	if set["duration_seconds_right"] != nil {
		t.Errorf("duration_seconds_right: expected nil, got %v", set["duration_seconds_right"])
	}
	if set["distance_right"] != nil {
		t.Errorf("distance_right: expected nil, got %v", set["distance_right"])
	}
}

// #768: an exercise newly added to a workout should still show the weights the
// user last used for that movement, even though it was logged in a different
// workout. History used to be scoped to the queried workout's root_id.
func TestWorkoutLogs_LatestSets_SpansOtherWorkouts(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercise_log_notes", "set_logs", "workout_logs", "workout_exercises", "workouts", "users")

	ctx := context.Background()
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	newWorkout := func(name string) string {
		var id string
		if err := pool.QueryRow(ctx,
			`INSERT INTO workouts (name, workout_type, created_by, edit_permission)
			 VALUES ($1, 'personalized', $2, 'full') RETURNING id`,
			name, userID,
		).Scan(&id); err != nil {
			t.Fatalf("insert workout %q: %v", name, err)
		}
		return id
	}
	pullDay := newWorkout("Pull Day")
	pushDay := newWorkout("Push Day")

	// Bench Press was logged in Pull Day...
	r := doRequest(t, "POST", srv.URL+"/levitate/v1/workout-logs", token,
		fmt.Sprintf(`{
			"workout_id": %q,
			"session_mode": "youLead",
			"duration_seconds": 1800,
			"sets": [
				{"movement_name":"Bench Press","set_number":1,"weight":70,"weight_unit":"kg","reps":8}
			]
		}`, pullDay))
	defer r.Body.Close()
	if r.StatusCode != http.StatusCreated {
		t.Fatalf("create log: got %d, want 201", r.StatusCode)
	}

	// ...and must show up when Push Day asks for its previous weights.
	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/my-workouts/"+pushDay+"/latest-sets", token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET latest-sets: got %d, want 200", resp.StatusCode)
	}
	var sets []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&sets); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(sets) != 1 {
		t.Fatalf("expected Bench Press history from the other workout, got %d sets", len(sets))
	}
	if sets[0]["movement_name"] != "Bench Press" {
		t.Errorf("movement_name: got %v, want Bench Press", sets[0]["movement_name"])
	}
	if sets[0]["weight"].(float64) != 70 {
		t.Errorf("weight: got %v, want 70", sets[0]["weight"])
	}
}

// A free-form session has a NULL workout_id, which the old inner join on
// `workouts` silently excluded from history entirely.
func TestWorkoutLogs_LatestSets_IncludesFreeFormSessions(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercise_log_notes", "set_logs", "workout_logs", "workout_exercises", "workouts", "users")

	ctx := context.Background()
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	var workoutID string
	if err := pool.QueryRow(ctx,
		`INSERT INTO workouts (name, workout_type, created_by, edit_permission)
		 VALUES ('Leg Day', 'personalized', $1, 'full') RETURNING id`,
		userID,
	).Scan(&workoutID); err != nil {
		t.Fatalf("insert workout: %v", err)
	}

	// No workout_id at all — a free-form session.
	r := doRequest(t, "POST", srv.URL+"/levitate/v1/workout-logs", token,
		`{
			"session_mode": "youLead",
			"duration_seconds": 600,
			"sets": [
				{"movement_name":"Farmer Carry","set_number":1,"weight":32,"weight_unit":"kg","reps":1}
			]
		}`)
	defer r.Body.Close()
	if r.StatusCode != http.StatusCreated {
		t.Fatalf("create free-form log: got %d, want 201", r.StatusCode)
	}

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/my-workouts/"+workoutID+"/latest-sets", token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET latest-sets: got %d, want 200", resp.StatusCode)
	}
	var sets []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&sets); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(sets) != 1 || sets[0]["movement_name"] != "Farmer Carry" {
		t.Fatalf("expected free-form Farmer Carry in history, got %v", sets)
	}
}

// A free-form session has no workout, so the client has no id to put in the
// path — it asks the workout-less route instead and must get the same history.
func TestWorkoutLogs_LatestSets_WithoutWorkoutInPath(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercise_log_notes", "set_logs", "workout_logs", "workout_exercises", "workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	r := doRequest(t, "POST", srv.URL+"/levitate/v1/workout-logs", token,
		`{
			"session_mode": "youLead",
			"duration_seconds": 600,
			"sets": [
				{"movement_name":"Farmer Carry","set_number":1,"weight":32,"weight_unit":"kg","reps":1}
			]
		}`)
	defer r.Body.Close()
	if r.StatusCode != http.StatusCreated {
		t.Fatalf("create free-form log: got %d, want 201", r.StatusCode)
	}

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/latest-sets", token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /latest-sets: got %d, want 200", resp.StatusCode)
	}
	var sets []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&sets); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(sets) != 1 || sets[0]["movement_name"] != "Farmer Carry" {
		t.Fatalf("expected Farmer Carry in history, got %v", sets)
	}
}

func TestWorkoutLogs_LatestSets_WithoutWorkoutInPath_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/latest-sets", "", "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /latest-sets (no token): got %d, want 401", resp.StatusCode)
	}
}

// Another user's logs must never leak into this user's history.
func TestWorkoutLogs_LatestSets_ScopedToUser(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercise_log_notes", "set_logs", "workout_logs", "workout_exercises", "workouts", "users")

	ctx := context.Background()
	mine := testutil.User(t, pool)
	theirs := testutil.User(t, pool)
	myToken := testutil.SignedToken(t, mine, testSecret)
	theirToken := testutil.SignedToken(t, theirs, testSecret)

	var myWorkout, theirWorkout string
	if err := pool.QueryRow(ctx,
		`INSERT INTO workouts (name, workout_type, created_by, edit_permission)
		 VALUES ('Mine', 'personalized', $1, 'full') RETURNING id`, mine,
	).Scan(&myWorkout); err != nil {
		t.Fatalf("insert my workout: %v", err)
	}
	if err := pool.QueryRow(ctx,
		`INSERT INTO workouts (name, workout_type, created_by, edit_permission)
		 VALUES ('Theirs', 'personalized', $1, 'full') RETURNING id`, theirs,
	).Scan(&theirWorkout); err != nil {
		t.Fatalf("insert their workout: %v", err)
	}

	r := doRequest(t, "POST", srv.URL+"/levitate/v1/workout-logs", theirToken,
		fmt.Sprintf(`{
			"workout_id": %q,
			"session_mode": "youLead",
			"duration_seconds": 1200,
			"sets": [{"movement_name":"Deadlift","set_number":1,"weight":200,"weight_unit":"kg","reps":1}]
		}`, theirWorkout))
	defer r.Body.Close()
	if r.StatusCode != http.StatusCreated {
		t.Fatalf("create their log: got %d, want 201", r.StatusCode)
	}

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/my-workouts/"+myWorkout+"/latest-sets", myToken, "")
	defer resp.Body.Close()
	var sets []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&sets); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(sets) != 0 {
		t.Fatalf("another user's history leaked: %v", sets)
	}
}

func TestWorkoutLogs_LatestSets_RightSidePreserved(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercise_log_notes", "set_logs", "workout_logs", "workout_exercises", "workouts", "users")

	ctx := context.Background()
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	var workoutID string
	if err := pool.QueryRow(ctx,
		`INSERT INTO workouts (name, workout_type, created_by, edit_permission)
		 VALUES ('Unilateral Latest', 'personalized', $1, 'full') RETURNING id`,
		userID,
	).Scan(&workoutID); err != nil {
		t.Fatalf("insert workout: %v", err)
	}

	body := fmt.Sprintf(`{
		"workout_id": %q,
		"session_mode": "youLead",
		"duration_seconds": 900,
		"sets": [
			{"movement_name":"Lunge","set_number":1,"reps":12,"reps_right":11,"rpe":6,"rpe_right":7}
		]
	}`, workoutID)

	r := doRequest(t, "POST", srv.URL+"/levitate/v1/workout-logs", token, body)
	defer r.Body.Close()
	if r.StatusCode != http.StatusCreated {
		t.Fatalf("create log: got %d, want 201", r.StatusCode)
	}

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/my-workouts/"+workoutID+"/latest-sets", token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET latest-sets: got %d, want 200", resp.StatusCode)
	}
	var sets []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&sets); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(sets) != 1 {
		t.Fatalf("expected 1 set, got %d", len(sets))
	}
	if sets[0]["reps_right"] != float64(11) {
		t.Errorf("reps_right: got %v, want 11", sets[0]["reps_right"])
	}
	if sets[0]["rpe_right"] != float64(7) {
		t.Errorf("rpe_right: got %v, want 7", sets[0]["rpe_right"])
	}
}
