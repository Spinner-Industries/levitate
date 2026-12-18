package handlers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/integrations/googlecalendar"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

type scheduledWithTime struct {
	ID        string  `json:"id"`
	Date      string  `json:"date"`
	StartTime *string `json:"start_time"`
	Notes     *string `json:"notes"`
}

func decodeScheduled(t *testing.T, resp *http.Response, want int) scheduledWithTime {
	t.Helper()
	defer resp.Body.Close()
	if resp.StatusCode != want {
		t.Fatalf("got %d, want %d", resp.StatusCode, want)
	}
	var sw scheduledWithTime
	if err := json.NewDecoder(resp.Body).Decode(&sw); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return sw
}

func TestScheduledWorkouts_StartTime(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "scheduled_workouts", "users")
	token := testutil.SignedToken(t, testutil.User(t, pool), testSecret)
	url := srv.URL + "/levitate/v1/scheduled-workouts"

	created := decodeScheduled(t, doRequest(t, "POST", url, token, `{"date":"2026-12-18","start_time":"07:30"}`), http.StatusCreated)
	if created.StartTime == nil || *created.StartTime != "07:30" {
		t.Errorf("created start_time = %v, want 07:30", created.StartTime)
	}
	plain := decodeScheduled(t, doRequest(t, "POST", url, token, `{"date":"2026-12-18"}`), http.StatusCreated)
	if plain.StartTime != nil {
		t.Errorf("start_time without one sent = %v, want null", *plain.StartTime)
	}

	resp := doRequest(t, "GET", url, token, "")
	var items []scheduledWithTime
	if err := json.NewDecoder(resp.Body).Decode(&items); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	for _, item := range items {
		if item.ID == created.ID && (item.StartTime == nil || *item.StartTime != "07:30") {
			t.Errorf("GET start_time = %v, want 07:30", item.StartTime)
		}
	}

	// A client that does not send start_time keeps it; null clears it.
	moved := decodeScheduled(t, doRequest(t, "PUT", url+"/"+created.ID, token, `{"date":"2026-12-19","notes":"gym"}`), http.StatusOK)
	if moved.Date[:10] != "2026-12-19" || moved.StartTime == nil || *moved.StartTime != "07:30" {
		t.Errorf("update without start_time = %+v, want 07:30 kept", moved)
	}
	changed := decodeScheduled(t, doRequest(t, "PUT", url+"/"+created.ID, token, `{"date":"2026-12-19","start_time":"18:05"}`), http.StatusOK)
	if changed.StartTime == nil || *changed.StartTime != "18:05" {
		t.Errorf("update start_time = %v, want 18:05", changed.StartTime)
	}
	cleared := decodeScheduled(t, doRequest(t, "PUT", url+"/"+created.ID, token, `{"date":"2026-12-19","start_time":null}`), http.StatusOK)
	if cleared.StartTime != nil {
		t.Errorf("start_time after null = %v, want null", *cleared.StartTime)
	}

	for _, body := range []string{`{"date":"2026-12-18","start_time":"25:00"}`, `{"date":"2026-12-18","start_time":"7.30pm"}`, `{"date":"2026-12-18","start_time":730}`} {
		resp := doRequest(t, "POST", url, token, body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("POST %s: got %d, want 400", body, resp.StatusCode)
		}
	}
	resp = doRequest(t, "PUT", url+"/"+created.ID, token, `{"date":"2026-12-19","start_time":"24:00"}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("PUT start_time 24:00: got %d, want 400", resp.StatusCode)
	}
}

func TestWeekPlan_StartTime(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "scheduled_workouts", "queued_workouts", "users")
	ctx := context.Background()
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	var workoutID string
	if err := pool.QueryRow(ctx, `INSERT INTO workouts (name, workout_type, created_by) VALUES ('Push', 'personalized', $1) RETURNING id`,
		userID).Scan(&workoutID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM workouts WHERE id=$1`, workoutID) })
	if _, err := pool.Exec(ctx, `INSERT INTO scheduled_workouts (user_id, workout_id, date, start_time) VALUES
		($1, $2, '2026-12-14', '17:45'), ($1, $2, '2026-12-15', NULL)`, userID, workoutID); err != nil {
		t.Fatal(err)
	}

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/week-plan?week_start=2026-12-14", token, "")
	defer resp.Body.Close()
	var body struct {
		Entries []struct {
			Days []struct {
				Date      string  `json:"date"`
				StartTime *string `json:"start_time"`
			} `json:"days"`
		} `json:"entries"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if len(body.Entries) != 1 || len(body.Entries[0].Days) != 2 {
		t.Fatalf("week plan = %+v", body)
	}
	days := body.Entries[0].Days
	if days[0].StartTime == nil || *days[0].StartTime != "17:45" || days[1].StartTime != nil {
		t.Errorf("days = %+v, want 17:45 then none", days)
	}
}

// A scheduled-workout request does not wait on Google: with the calendar
// down it succeeds, and the write is queued and retried until it lands.
func TestScheduledWorkouts_SucceedWhileGoogleCalendarIsDown(t *testing.T) {
	srv, stub, store := googleCalendarServer(t)
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	connectGoogleCalendar(t, srv, token)
	var workoutID string
	if err := pool.QueryRow(ctx, `INSERT INTO workouts (name, workout_type, created_by) VALUES ('Push', 'personalized', $1) RETURNING id`,
		userID).Scan(&workoutID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM workouts WHERE id=$1`, workoutID) })

	stub.Down(true)
	created := decodeScheduled(t, doRequest(t, "POST", srv+"/levitate/v1/scheduled-workouts", token,
		`{"workout_id":"`+workoutID+`","date":"2026-12-18","start_time":"07:30"}`), http.StatusCreated)
	if created.StartTime == nil || *created.StartTime != "07:30" {
		t.Errorf("start_time = %v, want 07:30", created.StartTime)
	}

	queue := db.NewGoogleCalendarSyncStore(pool)
	svc := googlecalendar.NewService(googlecalendar.NewClient(googlecalendar.Config{
		ClientID: "client-id", ClientSecret: "client-secret", BaseURL: stub.URL,
	}), store, queue)
	syncer := googlecalendar.NewSyncer(svc, queue, db.NewWorkoutStore(pool), db.NewScheduledWorkoutStore(pool), "")
	if err := syncer.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	conn, err := store.Get(ctx, userID, googlecalendar.Provider)
	if err != nil || conn.Status != "connected" || conn.LastError == nil || *conn.LastError != googlecalendar.SyncErrorMessage {
		t.Errorf("connection while Google is down = %+v (err %v)", conn, err)
	}
	if rows, _ := getIntegrations(t, srv, token); rows[1].LastError == nil || *rows[1].LastError != googlecalendar.SyncErrorMessage {
		t.Errorf("GET /integrations google_calendar = %+v, want the sync error", rows[1])
	}

	stub.Down(false)
	if _, err := pool.Exec(ctx, `UPDATE google_calendar_sync_queue SET due_at=now() WHERE user_id=$1`, userID); err != nil {
		t.Fatal(err)
	}
	syncer.Now = func() time.Time { return time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC) }
	if err := syncer.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	events := stub.Events(stub.Created()[0])
	if len(events) != 1 || events[0].ID != googlecalendar.EventID(created.ID) || events[0].Start.DateTime != "2026-12-18T07:30:00" {
		t.Errorf("events once Google is back = %+v", events)
	}
	if conn, _ := store.Get(ctx, userID, googlecalendar.Provider); conn.LastError != nil {
		t.Errorf("last_error after the retry = %v, want cleared", *conn.LastError)
	}
}
