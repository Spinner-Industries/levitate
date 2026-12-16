package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

func myWorkoutIDs(t *testing.T, url, token string) []string {
	t.Helper()
	resp := doRequest(t, "GET", url, token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET %s: got %d, want 200", url, resp.StatusCode)
	}
	var ws []struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&ws); err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, w := range ws {
		ids = append(ids, w.ID)
	}
	return ids
}

func TestArchiveWorkout_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	for _, path := range []string{"archive", "unarchive"} {
		resp := doRequest(t, "POST", srv.URL+"/levitate/v1/my-workouts/00000000-0000-0000-0000-000000000001/"+path, "", "")
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("POST %s (no token): got %d, want 401", path, resp.StatusCode)
		}
	}
}

func TestArchiveWorkout_ArchiveListAndRestore(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "scheduled_workouts", "workout_exercises", "workouts", "users")
	srv := testutil.NewServer(t, pool, testSecret)

	userID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	old := createTestWorkout(t, pool, userID, "Push 2025")
	current := createTestWorkout(t, pool, userID, "Push")
	theirs := createTestWorkout(t, pool, otherID, "Theirs")
	base := srv.URL + "/levitate/v1/my-workouts"

	resp := doRequest(t, "POST", base+"/"+old+"/archive", token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("archive: got %d, want 200", resp.StatusCode)
	}
	var archived struct {
		ID         string  `json:"id"`
		ArchivedAt *string `json:"archived_at"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&archived); err != nil || archived.ArchivedAt == nil {
		t.Errorf("archive response = %+v (%v), want archived_at set", archived, err)
	}

	if got := myWorkoutIDs(t, base, token); len(got) != 1 || got[0] != current {
		t.Errorf("GET /my-workouts = %v, want only the current workout", got)
	}
	if got := myWorkoutIDs(t, base+"?archived=only", token); len(got) != 1 || got[0] != old {
		t.Errorf("archived=only = %v, want the archived workout", got)
	}
	if got := myWorkoutIDs(t, base+"?archived=include", token); len(got) != 2 {
		t.Errorf("archived=include = %v, want both", got)
	}
	bad := doRequest(t, "GET", base+"?archived=yes", token, "")
	bad.Body.Close()
	if bad.StatusCode != http.StatusBadRequest {
		t.Errorf("archived=yes: got %d, want 400", bad.StatusCode)
	}

	get := doRequest(t, "GET", base+"/"+old, token, "")
	get.Body.Close()
	if get.StatusCode != http.StatusOK {
		t.Errorf("GET an archived workout: got %d, want 200", get.StatusCode)
	}

	sched := doRequest(t, "POST", srv.URL+"/levitate/v1/scheduled-workouts", token, fmt.Sprintf(`{"workout_id":%q,"date":"2026-12-20"}`, old))
	sched.Body.Close()
	if sched.StatusCode != http.StatusConflict {
		t.Errorf("scheduling an archived workout: got %d, want 409", sched.StatusCode)
	}

	for _, path := range []string{"/archive", "/unarchive"} {
		r := doRequest(t, "POST", base+"/"+theirs+path, token, "")
		r.Body.Close()
		if r.StatusCode != http.StatusNotFound {
			t.Errorf("POST %s on another user's workout: got %d, want 404", path, r.StatusCode)
		}
	}

	restore := doRequest(t, "POST", base+"/"+old+"/unarchive", token, "")
	restore.Body.Close()
	if restore.StatusCode != http.StatusOK {
		t.Fatalf("unarchive: got %d, want 200", restore.StatusCode)
	}
	if got := myWorkoutIDs(t, base, token); len(got) != 2 {
		t.Errorf("GET /my-workouts after restore = %v, want both", got)
	}
}

func TestArchiveWorkout_PlannedIsConflictUntilUnscheduled(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "scheduled_workouts", "workout_exercises", "workouts", "users")
	srv := testutil.NewServer(t, pool, testSecret)
	ctx := context.Background()

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	id := createTestWorkout(t, pool, userID, "Planned")
	var future string
	if err := pool.QueryRow(ctx, `INSERT INTO scheduled_workouts (user_id, workout_id, date) VALUES ($1, $2, CURRENT_DATE + 3) RETURNING id`, userID, id).Scan(&future); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO scheduled_workouts (user_id, workout_id, date) VALUES ($1, $2, CURRENT_DATE - 3)`, userID, id); err != nil {
		t.Fatal(err)
	}
	url := srv.URL + "/levitate/v1/my-workouts/" + id + "/archive"

	resp := doRequest(t, "POST", url, token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("archive of a planned workout: got %d, want 409", resp.StatusCode)
	}
	var body struct {
		Error    string `json:"error"`
		Blockers []struct {
			Kind string `json:"kind"`
			ID   string `json:"id"`
			Date string `json:"date"`
		} `json:"blockers"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Error == "" || len(body.Blockers) != 1 || body.Blockers[0].Kind != "scheduled" || body.Blockers[0].ID != future {
		t.Errorf("409 body = %+v, want the future schedule listed", body)
	}

	resp2 := doRequest(t, "POST", url+"?unschedule=true", token, "")
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("archive with unschedule: got %d, want 200", resp2.StatusCode)
	}
	var left int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM scheduled_workouts WHERE user_id=$1`, userID).Scan(&left); err != nil || left != 1 {
		t.Errorf("scheduled rows left = %d (%v), want the past one", left, err)
	}
}

// Assigning a This Week entry of an archived workout is refused before the
// entry changes: it keeps its sessions and no schedule is made.
func TestArchiveWorkout_AssignQueuedIsConflict(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "queued_workouts", "scheduled_workouts", "workout_exercises", "workouts", "users")
	srv := testutil.NewServer(t, pool, testSecret)
	ctx := context.Background()

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	id := createTestWorkout(t, pool, userID, "Archived")
	var entry string
	if err := pool.QueryRow(ctx, `INSERT INTO queued_workouts (user_id, workout_id, workout_name, times_per_week, week_start)
		VALUES ($1, $2, 'Archived', 2, CURRENT_DATE - EXTRACT(DOW FROM CURRENT_DATE)::int) RETURNING id`, userID, id).Scan(&entry); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE workouts SET archived_at = now() WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/queued-workouts/"+entry+"/assign", token, `{"date":"2026-12-17"}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("assign of an archived workout: got %d, want 409", resp.StatusCode)
	}
	var times, scheduled int
	if err := pool.QueryRow(ctx, `SELECT times_per_week FROM queued_workouts WHERE id = $1`, entry).Scan(&times); err != nil || times != 2 {
		t.Errorf("entry times_per_week = %d (%v), want 2: unchanged", times, err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM scheduled_workouts WHERE user_id = $1`, userID).Scan(&scheduled); err != nil || scheduled != 0 {
		t.Errorf("schedules = %d (%v), want none", scheduled, err)
	}
}
