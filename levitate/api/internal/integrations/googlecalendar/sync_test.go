package googlecalendar_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/auth-kit/apple"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/estimate"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/integrations/googlecalendar"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/integrations/googlecalendar/googlecalendartest"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestDuration(t *testing.T) {
	for _, tc := range []struct {
		sec  int
		want time.Duration
	}{
		{0, 15 * time.Minute},
		{14 * 60, 15 * time.Minute},
		{15 * 60, 15 * time.Minute},
		{15*60 + 1, 20 * time.Minute},
		{42 * 60, 45 * time.Minute},
		{60 * 60, 60 * time.Minute},
	} {
		if got := googlecalendar.Duration(tc.sec); got != tc.want {
			t.Errorf("Duration(%d s) = %v, want %v", tc.sec, got, tc.want)
		}
	}
}

func TestEventID(t *testing.T) {
	id := googlecalendar.EventID("0F8FAD5B-D9CB-469F-A165-70867728950E")
	if id != "lev0f8fad5bd9cb469fa16570867728950e" {
		t.Errorf("EventID = %s", id)
	}
	for _, r := range id {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'v') {
			t.Errorf("EventID %s has %q, outside base32hex", id, r)
		}
	}
}

func TestBackoff(t *testing.T) {
	if googlecalendar.Backoff(0) != time.Minute || googlecalendar.Backoff(1) != 2*time.Minute ||
		googlecalendar.Backoff(3) != 8*time.Minute || googlecalendar.Backoff(40) != 6*time.Hour {
		t.Errorf("Backoff = %v %v %v %v", googlecalendar.Backoff(0), googlecalendar.Backoff(1), googlecalendar.Backoff(3), googlecalendar.Backoff(40))
	}
}

func TestClient_Events(t *testing.T) {
	ctx := context.Background()
	stub := googlecalendartest.New(t)
	client := stubClient(stub)
	tokens, _, _, err := client.Exchange(ctx, googlecalendartest.GoodCode)
	if err != nil {
		t.Fatal(err)
	}
	calendarID, err := client.CreateCalendar(ctx, tokens.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	event := googlecalendar.Event{ID: "lev123", Summary: "Push", Start: googlecalendar.EventTime{Date: "2026-12-18"}, End: googlecalendar.EventTime{Date: "2026-12-19"}}
	saved, err := client.InsertEvent(ctx, tokens.AccessToken, calendarID, event)
	if err != nil || saved.ID != "lev123" || saved.ETag == "" {
		t.Fatalf("InsertEvent: %+v, %v", saved, err)
	}
	if _, err := client.InsertEvent(ctx, tokens.AccessToken, calendarID, event); !errors.Is(err, googlecalendar.ErrConflict) {
		t.Errorf("InsertEvent of a taken id: got %v, want ErrConflict", err)
	}
	event.Summary = "Pull"
	updated, err := client.UpdateEvent(ctx, tokens.AccessToken, calendarID, "lev123", event)
	if err != nil || updated.ETag == saved.ETag || stub.Events(calendarID)[0].Summary != "Pull" {
		t.Errorf("UpdateEvent: %+v, %v", updated, err)
	}
	if err := client.DeleteEvent(ctx, tokens.AccessToken, calendarID, "lev123"); err != nil || len(stub.Events(calendarID)) != 0 {
		t.Errorf("DeleteEvent: %v, left %v", err, stub.Events(calendarID))
	}
	if err := client.DeleteEvent(ctx, tokens.AccessToken, calendarID, "lev123"); !errors.Is(err, googlecalendar.ErrNotFound) {
		t.Errorf("DeleteEvent twice: got %v, want ErrNotFound", err)
	}
	if _, err := client.UpdateEvent(ctx, tokens.AccessToken, calendarID, "lev999", event); !errors.Is(err, googlecalendar.ErrNotFound) {
		t.Errorf("UpdateEvent of no event: got %v, want ErrNotFound", err)
	}
}

// today is the syncer's clock in the tests: the window is 2026-12-10 to
// 2027-02-15.
var today = time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)

type syncFixture struct {
	pool      *pgxpool.Pool
	stub      *googlecalendartest.Stub
	store     *db.IntegrationConnectionStore
	queue     *db.GoogleCalendarSyncStore
	scheduled *db.ScheduledWorkoutStore
	svc       *googlecalendar.Service
	syncer    *googlecalendar.Syncer
	userID    string
}

// newSyncFixture is a user connected to a stub Google, with its calendar in
// timeZone.
func newSyncFixture(t *testing.T, timeZone string) *syncFixture {
	t.Helper()
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })
	cipher, err := apple.NewTokenCipher(bytes.Repeat([]byte{5}, 32))
	if err != nil {
		t.Fatal(err)
	}
	f := &syncFixture{
		pool: pool, stub: googlecalendartest.New(t), userID: userID,
		store: db.NewIntegrationConnectionStore(pool, cipher), queue: db.NewGoogleCalendarSyncStore(pool),
		scheduled: db.NewScheduledWorkoutStore(pool),
	}
	f.stub.SetTimeZone(timeZone)
	f.svc = googlecalendar.NewService(stubClient(f.stub), f.store, f.queue)
	f.syncer = googlecalendar.NewSyncer(f.svc, f.queue, db.NewWorkoutStore(pool), f.scheduled, "https://levitate.test/")
	f.syncer.Now = func() time.Time { return today }
	if _, err := f.svc.Connect(ctx, userID, googlecalendartest.GoodCode); err != nil {
		t.Fatal(err)
	}
	return f
}

// workout makes a workout of the user's with one section and exercise.
func (f *syncFixture) workout(t *testing.T, name string) string {
	t.Helper()
	ctx := context.Background()
	var workoutID, sectionID string
	if err := f.pool.QueryRow(ctx, `INSERT INTO workouts (name, workout_type, created_by) VALUES ($1, 'personalized', $2) RETURNING id`,
		name, f.userID).Scan(&workoutID); err != nil {
		t.Fatal(err)
	}
	if err := f.pool.QueryRow(ctx, `INSERT INTO workout_sections (workout_id, name) VALUES ($1, 'Strength') RETURNING id`, workoutID).Scan(&sectionID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx,
		`INSERT INTO workout_exercises (workout_id, section, section_id, exercise_name, suggested_sets, suggested_reps)
		 VALUES ($1, 'Strength', $2, 'Bench press', 3, 8)`, workoutID, sectionID); err != nil {
		t.Fatal(err)
	}
	return workoutID
}

func (f *syncFixture) schedule(t *testing.T, workoutID, date string, startTime *string) string {
	t.Helper()
	sw, err := f.scheduled.Create(context.Background(), f.userID, &workoutID, date, startTime, nil)
	if err != nil {
		t.Fatalf("schedule on %s: %v", date, err)
	}
	return sw.ID
}

// run is the worker's pass over the due queue.
func (f *syncFixture) run(t *testing.T) {
	t.Helper()
	if err := f.syncer.RunOnce(context.Background()); err != nil {
		t.Fatalf("RunOnce: %v", err)
	}
}

func (f *syncFixture) calendarID() string { return f.stub.Created()[len(f.stub.Created())-1] }

func (f *syncFixture) events() []googlecalendar.Event { return f.stub.Events(f.calendarID()) }

func (f *syncFixture) queued(t *testing.T) bool {
	t.Helper()
	var n int
	if err := f.pool.QueryRow(context.Background(), `SELECT count(*) FROM google_calendar_sync_queue WHERE user_id=$1`, f.userID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n > 0
}

func strPtr(s string) *string { return &s }

func TestSync_EventFollowsTheScheduledWorkout(t *testing.T) {
	f := newSyncFixture(t, "UTC")
	ctx := context.Background()
	workoutID := f.workout(t, "Push Day")

	// Created when scheduled.
	id := f.schedule(t, workoutID, "2026-12-18", nil)
	if !f.queued(t) {
		t.Fatal("scheduling did not queue the user")
	}
	f.run(t)
	events := f.events()
	if len(events) != 1 {
		t.Fatalf("events = %+v, want 1", events)
	}
	e := events[0]
	if e.ID != googlecalendar.EventID(id) || e.Summary != "Push Day" ||
		e.Start != (googlecalendar.EventTime{Date: "2026-12-18"}) || e.End != (googlecalendar.EventTime{Date: "2026-12-19"}) {
		t.Errorf("all-day event = %+v", e)
	}
	for _, want := range []string{"Strength\n- Bench press: 3 × 8", "Open in Levitate: https://levitate.test/plan/week?week=2026-12-14"} {
		if !strings.Contains(e.Description, want) {
			t.Errorf("description %q lacks %q", e.Description, want)
		}
	}
	if e.ExtendedProperties.Private["levitate_scheduled_workout_id"] != id || e.ExtendedProperties.Private["levitate_workout_id"] != workoutID {
		t.Errorf("private properties = %v", e.ExtendedProperties.Private)
	}
	if f.queued(t) {
		t.Errorf("user still queued after a sync")
	}

	// Nothing changed: nothing written.
	calls := f.stub.EventCalls()
	if err := f.syncer.Sync(ctx, f.userID); err != nil || f.stub.EventCalls() != calls {
		t.Errorf("repeat sync: err %v, %d writes, want none", err, f.stub.EventCalls()-calls)
	}

	update := func(date string, startTime db.StartTimeChange) {
		t.Helper()
		if _, err := f.scheduled.Update(ctx, id, f.userID, date, startTime, nil, nil, nil); err != nil {
			t.Fatal(err)
		}
		f.run(t)
	}

	// Moved.
	update("2026-12-20", db.StartTimeChange{})
	if events := f.events(); len(events) != 1 || events[0].ID != e.ID || events[0].Start.Date != "2026-12-20" {
		t.Errorf("after a move: %+v", events)
	}

	// A start time makes it a timed event lasting the workout's estimate.
	update("2026-12-20", db.StartTimeChange{Set: true, Value: strPtr("07:30")})
	details, err := db.NewWorkoutStore(f.pool).WorkoutDetails(ctx, []string{workoutID}, f.userID)
	if err != nil {
		t.Fatal(err)
	}
	end := time.Date(2026, 12, 20, 7, 30, 0, 0, time.UTC).Add(googlecalendar.Duration(estimate.Workout(details[workoutID]).RequiredSec))
	if events := f.events(); len(events) != 1 ||
		events[0].Start != (googlecalendar.EventTime{DateTime: "2026-12-20T07:30:00", TimeZone: "UTC"}) ||
		events[0].End != (googlecalendar.EventTime{DateTime: end.Format("2006-01-02T15:04:05"), TimeZone: "UTC"}) {
		t.Errorf("after setting a time: %+v, want end %s", events, end)
	}

	// Clearing it makes it all-day again.
	update("2026-12-20", db.StartTimeChange{Set: true})
	if events := f.events(); len(events) != 1 || events[0].Start != (googlecalendar.EventTime{Date: "2026-12-20"}) {
		t.Errorf("after clearing the time: %+v", events)
	}

	// Renamed.
	if _, err := f.pool.Exec(ctx, `UPDATE workouts SET name='Push Day II' WHERE id=$1`, workoutID); err != nil {
		t.Fatal(err)
	}
	f.run(t)
	if events := f.events(); len(events) != 1 || events[0].Summary != "Push Day II" {
		t.Errorf("after a rename: %+v", events)
	}

	// Logged.
	if _, err := f.pool.Exec(ctx,
		`INSERT INTO workout_logs (workout_id, created_by, duration_seconds, session_mode, scheduled_workout_id)
		 VALUES ($1, $2, 1800, 'youLead', $3)`, workoutID, f.userID, id); err != nil {
		t.Fatal(err)
	}
	f.run(t)
	if events := f.events(); len(events) != 1 || events[0].Summary != googlecalendar.DoneMark+"Push Day II" {
		t.Errorf("after logging: %+v", events)
	}
	if _, err := f.pool.Exec(ctx, `DELETE FROM workout_logs WHERE scheduled_workout_id=$1`, id); err != nil {
		t.Fatal(err)
	}

	// Unscheduled.
	if err := f.scheduled.Delete(ctx, id, f.userID); err != nil {
		t.Fatal(err)
	}
	f.run(t)
	if events := f.events(); len(events) != 0 {
		t.Errorf("after unscheduling: %+v", events)
	}
	conn, _ := f.store.Get(ctx, f.userID, googlecalendar.Provider)
	if written, _ := f.queue.Events(ctx, conn.ID); len(written) != 0 {
		t.Errorf("records left after unscheduling: %+v", written)
	}
	if conn.LastSyncAt == nil || conn.LastError != nil {
		t.Errorf("connection after syncs = %+v", conn)
	}
}

func TestSync_WorkoutScheduledOnTwoDays(t *testing.T) {
	f := newSyncFixture(t, "UTC")
	workoutID := f.workout(t, "Legs")
	first := f.schedule(t, workoutID, "2026-12-18", nil)
	second := f.schedule(t, workoutID, "2026-12-21", strPtr("18:00"))
	f.run(t)
	events := f.events()
	if len(events) != 2 || events[0].ID != googlecalendar.EventID(first) || events[1].ID != googlecalendar.EventID(second) ||
		events[1].Start.DateTime != "2026-12-21T18:00:00" {
		t.Errorf("events = %+v, want one per scheduled day", events)
	}
}

func TestSync_WorkoutDeletedRemovesItsEvents(t *testing.T) {
	f := newSyncFixture(t, "UTC")
	workoutID := f.workout(t, "Legs")
	f.schedule(t, workoutID, "2026-12-18", nil)
	f.run(t)
	if _, err := f.pool.Exec(context.Background(), `UPDATE workouts SET deleted_at=now() WHERE id=$1`, workoutID); err != nil {
		t.Fatal(err)
	}
	f.run(t)
	if events := f.events(); len(events) != 0 {
		t.Errorf("events after deleting the workout = %+v", events)
	}
}

func TestSync_RetryDoesNotDuplicate(t *testing.T) {
	f := newSyncFixture(t, "UTC")
	ctx := context.Background()
	workoutID := f.workout(t, "Legs")
	f.stub.LoseNextInsert()
	f.schedule(t, workoutID, "2026-12-18", nil)

	f.run(t)
	conn, _ := f.store.Get(ctx, f.userID, googlecalendar.Provider)
	if conn.Status != "connected" || conn.LastError == nil || *conn.LastError != googlecalendar.SyncErrorMessage {
		t.Errorf("connection after a failed write = %+v", conn)
	}
	var attempts int
	var due time.Time
	if err := f.pool.QueryRow(ctx, `SELECT attempts, due_at FROM google_calendar_sync_queue WHERE user_id=$1`, f.userID).Scan(&attempts, &due); err != nil {
		t.Fatalf("queue row after a failure: %v", err)
	}
	if attempts != 1 || time.Until(due) < 30*time.Second {
		t.Errorf("retry: attempts %d, due in %v; want 1, about a minute", attempts, time.Until(due))
	}
	calls := f.stub.EventCalls()
	f.run(t)
	if f.stub.EventCalls() != calls {
		t.Errorf("a retry ran before it was due")
	}

	if _, err := f.pool.Exec(ctx, `UPDATE google_calendar_sync_queue SET due_at=now() WHERE user_id=$1`, f.userID); err != nil {
		t.Fatal(err)
	}
	f.run(t)
	if events := f.events(); len(events) != 1 {
		t.Errorf("events after the retry = %+v, want the one", events)
	}
	conn, _ = f.store.Get(ctx, f.userID, googlecalendar.Provider)
	if conn.LastError != nil || f.queued(t) {
		t.Errorf("after the retry: last_error %v, still queued %v", conn.LastError, f.queued(t))
	}
}

func TestSync_WindowEdges(t *testing.T) {
	f := newSyncFixture(t, "UTC")
	workoutID := f.workout(t, "Legs")
	for _, date := range []string{"2026-12-09", "2026-12-10", "2027-02-15", "2027-02-16"} {
		f.schedule(t, workoutID, date, nil)
	}
	f.run(t)
	dates := func() (out []string) {
		for _, e := range f.events() {
			out = append(out, e.Start.Date)
		}
		return out
	}
	if got := strings.Join(dates(), ","); got != "2026-12-10,2027-02-15" {
		t.Errorf("events on %s, want 2026-12-10 (7 days ago) and 2027-02-15 (60 ahead)", got)
	}

	// A day later the window has moved: the event that left it stays as
	// history and the one that entered it is written.
	f.syncer.Now = func() time.Time { return today.AddDate(0, 0, 1) }
	if err := f.syncer.Sync(context.Background(), f.userID); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(dates(), ","); got != "2026-12-10,2027-02-15,2027-02-16" {
		t.Errorf("a day later events on %s", got)
	}
}

func TestSync_TimedEventInTheCalendarsTimeZone(t *testing.T) {
	f := newSyncFixture(t, "America/New_York")
	workoutID := f.workout(t, "Legs")
	f.schedule(t, workoutID, "2026-12-18", strPtr("06:15"))
	f.run(t)
	events := f.events()
	if len(events) != 1 || events[0].Start != (googlecalendar.EventTime{DateTime: "2026-12-18T06:15:00", TimeZone: "America/New_York"}) {
		t.Errorf("events = %+v", events)
	}
}

func TestSync_ReconnectWritesToTheNewCalendar(t *testing.T) {
	f := newSyncFixture(t, "UTC")
	ctx := context.Background()
	workoutID := f.workout(t, "Legs")
	f.schedule(t, workoutID, "2026-12-18", nil)
	f.run(t)
	old := f.calendarID()
	f.stub.UserDeletes(old)

	f.schedule(t, workoutID, "2026-12-19", nil)
	f.run(t)
	conn, _ := f.store.Get(ctx, f.userID, googlecalendar.Provider)
	if conn.Status != "needs_reconnect" || conn.LastError == nil || *conn.LastError != googlecalendar.CalendarDeletedMessage {
		t.Errorf("after the calendar was deleted: %+v", conn)
	}
	if f.queued(t) {
		t.Errorf("a connection needing reconnect stays queued")
	}

	if _, err := f.svc.Connect(ctx, f.userID, googlecalendartest.GoodCode); err != nil {
		t.Fatal(err)
	}
	f.run(t)
	if f.calendarID() == old || len(f.events()) != 2 {
		t.Errorf("after reconnecting: calendar %s, events %+v; want both on a new calendar", f.calendarID(), f.events())
	}
}

func TestSyncQueue_ChangeDuringASyncAndPeriodicSyncs(t *testing.T) {
	f := newSyncFixture(t, "UTC")
	ctx := context.Background()
	f.run(t)
	if f.queued(t) {
		t.Fatal("still queued after the first sync")
	}

	// A change while a sync holds the user leaves them queued and due.
	if err := f.queue.Enqueue(ctx, f.userID); err != nil {
		t.Fatal(err)
	}
	claims, err := f.queue.Claim(ctx, 100, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	var claim db.SyncClaim
	for _, c := range claims {
		if c.UserID == f.userID {
			claim = c
		}
	}
	if claim.UserID == "" {
		t.Fatal("Claim did not take the queued user")
	}
	again, _ := f.queue.Claim(ctx, 100, time.Minute)
	for _, c := range again {
		if c.UserID == f.userID {
			t.Errorf("a claimed user was claimed again")
		}
	}
	if err := f.queue.Enqueue(ctx, f.userID); err != nil {
		t.Fatal(err)
	}
	if err := f.queue.Done(ctx, claim); err != nil {
		t.Fatal(err)
	}
	if !f.queued(t) {
		t.Fatal("a change made during the sync was dropped")
	}
	f.run(t)
	if f.queued(t) {
		t.Errorf("still queued after syncing the change")
	}

	// Connections are synced without a notification every 15 minutes after
	// a change in the last day, and hourly otherwise.
	periodic := func(lastSync, lastChange string) bool {
		t.Helper()
		if _, err := f.pool.Exec(ctx, `DELETE FROM google_calendar_sync_queue WHERE user_id=$1`, f.userID); err != nil {
			t.Fatal(err)
		}
		if _, err := f.pool.Exec(ctx, `UPDATE integration_connections SET last_sync_at = now() - $2::interval WHERE user_id=$1`, f.userID, lastSync); err != nil {
			t.Fatal(err)
		}
		if _, err := f.pool.Exec(ctx,
			`UPDATE google_calendar_watches SET last_change_at = now() - $2::interval
			 WHERE connection_id = (SELECT id FROM integration_connections WHERE user_id=$1)`, f.userID, lastChange); err != nil {
			t.Fatal(err)
		}
		if err := f.queue.EnqueuePeriodic(ctx, googlecalendar.BusyEvery, googlecalendar.IdleEvery); err != nil {
			t.Fatal(err)
		}
		return f.queued(t)
	}
	for _, tc := range []struct {
		lastSync, lastChange string
		want                 bool
	}{
		{"1 minute", "1 hour", false},
		{"20 minutes", "1 hour", true},
		{"20 minutes", "2 days", false},
		{"2 hours", "2 days", true},
	} {
		if got := periodic(tc.lastSync, tc.lastChange); got != tc.want {
			t.Errorf("synced %s ago, changed %s ago: queued %v, want %v", tc.lastSync, tc.lastChange, got, tc.want)
		}
	}
}
