package db_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// calendarUser is a user, with a Google Calendar connection when connected;
// it returns the connection's id ("" without one).
func calendarUser(t *testing.T, pool *pgxpool.Pool, connected bool) (userID, connectionID string) {
	t.Helper()
	ctx := context.Background()
	userID = testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM google_calendar_sync_queue WHERE user_id=$1`, userID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
	})
	if !connected {
		return userID, ""
	}
	c, err := db.NewIntegrationConnectionStore(pool, integrationCipher(t)).Save(ctx, userID, db.IntegrationConnectionInput{
		Provider: "google_calendar", ExternalAccountID: "cal-1", Tokens: db.IntegrationTokens{AccessToken: "a", RefreshToken: "r"},
		Settings: []byte(`{"calendar_id":"cal-1"}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	return userID, c.ID
}

// claim is userID's claim among those Claim takes, if it took it.
func claim(t *testing.T, queue *db.GoogleCalendarSyncStore, userID string) (db.SyncClaim, bool) {
	t.Helper()
	claims, err := queue.Claim(context.Background(), 1000, time.Minute)
	if err != nil {
		t.Fatalf("Claim: %v", err)
	}
	for _, c := range claims {
		if c.UserID == userID {
			return c, true
		}
	}
	return db.SyncClaim{}, false
}

func calendarQueueRow(t *testing.T, pool *pgxpool.Pool, userID string) (exists, locked bool, attempts int, dueIn time.Duration) {
	t.Helper()
	var lockedUntil *time.Time
	var due time.Time
	err := pool.QueryRow(context.Background(),
		`SELECT locked_until, attempts, due_at FROM google_calendar_sync_queue WHERE user_id=$1`, userID).Scan(&lockedUntil, &attempts, &due)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, false, 0, 0
	}
	if err != nil {
		t.Fatal(err)
	}
	return true, lockedUntil != nil, attempts, time.Until(due)
}

func TestGoogleCalendarSyncStore_QueueLeaseAndVersion(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	queue := db.NewGoogleCalendarSyncStore(pool)

	// Only a user with a working connection is queued.
	stranger, _ := calendarUser(t, pool, false)
	if err := queue.Enqueue(ctx, stranger); err != nil {
		t.Fatal(err)
	}
	if exists, _, _, _ := calendarQueueRow(t, pool, stranger); exists {
		t.Errorf("a user with no connection was queued")
	}

	userID, _ := calendarUser(t, pool, true)
	if err := queue.Enqueue(ctx, userID); err != nil {
		t.Fatal(err)
	}
	first, ok := claim(t, queue, userID)
	if !ok {
		t.Fatal("Claim did not take the queued user")
	}
	if _, again := claim(t, queue, userID); again {
		t.Errorf("a user under lease was claimed again")
	}

	// A change during the lease: Done with the stale version keeps the row,
	// clears the lock, and leaves it due.
	if err := queue.Enqueue(ctx, userID); err != nil {
		t.Fatal(err)
	}
	if err := queue.Done(ctx, first); err != nil {
		t.Fatal(err)
	}
	if exists, locked, _, _ := calendarQueueRow(t, pool, userID); !exists || locked {
		t.Fatalf("after Done with a stale version: exists %v, locked %v; want kept and unlocked", exists, locked)
	}
	second, ok := claim(t, queue, userID)
	if !ok || second.Version <= first.Version {
		t.Fatalf("reclaim: %+v (ok %v), want a later version than %d", second, ok, first.Version)
	}
	if err := queue.Done(ctx, second); err != nil {
		t.Fatal(err)
	}
	if exists, _, _, _ := calendarQueueRow(t, pool, userID); exists {
		t.Errorf("Done with the current version left the row")
	}

	// A failure waits its backoff before it can be claimed again.
	if err := queue.Enqueue(ctx, userID); err != nil {
		t.Fatal(err)
	}
	failed, _ := claim(t, queue, userID)
	if err := queue.Retry(ctx, failed, time.Hour); err != nil {
		t.Fatal(err)
	}
	if exists, locked, attempts, dueIn := calendarQueueRow(t, pool, userID); !exists || locked || attempts != 1 || dueIn < 59*time.Minute {
		t.Errorf("after Retry: exists %v, locked %v, attempts %d, due in %v", exists, locked, attempts, dueIn)
	}
	if _, early := claim(t, queue, userID); early {
		t.Errorf("a retry was claimed before it was due")
	}
}

func TestGoogleCalendarSyncStore_EventRecords(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	queue := db.NewGoogleCalendarSyncStore(pool)
	_, connectionID := calendarUser(t, pool, true)

	etag := `"1"`
	rec := db.CalendarEvent{ScheduledWorkoutID: "0f8fad5b-d9cb-469f-a165-70867728950e", CalendarID: "cal-1", EventID: "lev0f8f",
		ETag: &etag, ContentHash: "h1", EventDate: "2026-12-18"}
	if err := queue.SaveEvent(ctx, connectionID, rec); err != nil {
		t.Fatalf("SaveEvent: %v", err)
	}
	events, err := queue.Events(ctx, connectionID)
	if err != nil || len(events) != 1 {
		t.Fatalf("Events: %+v, %v", events, err)
	}
	got := events[0]
	if got.EventID != "lev0f8f" || got.ETag == nil || *got.ETag != etag || got.ContentHash != "h1" || got.EventDate != "2026-12-18" || got.WrittenAt.IsZero() {
		t.Errorf("record = %+v", got)
	}

	rec.ContentHash, rec.EventDate = "h2", "2026-12-20"
	if err := queue.SaveEvent(ctx, connectionID, rec); err != nil {
		t.Fatal(err)
	}
	events, _ = queue.Events(ctx, connectionID)
	if len(events) != 1 || events[0].ContentHash != "h2" || events[0].EventDate != "2026-12-20" || events[0].WrittenAt.Before(got.WrittenAt) {
		t.Errorf("after a second SaveEvent: %+v, want the one record updated", events)
	}

	if err := queue.ForgetEvent(ctx, connectionID, rec.ScheduledWorkoutID); err != nil {
		t.Fatal(err)
	}
	if events, _ := queue.Events(ctx, connectionID); len(events) != 0 {
		t.Errorf("after ForgetEvent: %+v", events)
	}
}

func TestGoogleCalendarSyncStore_CalendarWorkoutsAndStates(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	queue := db.NewGoogleCalendarSyncStore(pool)
	userID, _ := calendarUser(t, pool, true)
	var workoutID string
	if err := pool.QueryRow(ctx, `INSERT INTO workouts (name, workout_type, created_by) VALUES ('Legs', 'personalized', $1) RETURNING id`,
		userID).Scan(&workoutID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM workouts WHERE id=$1`, workoutID) })
	scheduled := db.NewScheduledWorkoutStore(pool)
	at := "07:30"
	notes := "gym"
	inWindow, err := scheduled.Create(ctx, userID, &workoutID, "2026-12-18", &at, &notes)
	if err != nil {
		t.Fatal(err)
	}
	outside, err := scheduled.Create(ctx, userID, &workoutID, "2027-03-01", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO workout_logs (workout_id, created_by, duration_seconds, session_mode, scheduled_workout_id)
		VALUES ($1, $2, 60, 'youLead', $3)`, workoutID, userID, inWindow.ID); err != nil {
		t.Fatal(err)
	}

	got, err := queue.CalendarWorkouts(ctx, userID, "2026-12-10", "2027-02-15")
	if err != nil {
		t.Fatalf("CalendarWorkouts: %v", err)
	}
	if len(got) != 1 || got[0].ScheduledWorkoutID != inWindow.ID || got[0].Date != "2026-12-18" ||
		got[0].StartTime == nil || *got[0].StartTime != "07:30" || got[0].WorkoutID == nil || *got[0].WorkoutID != workoutID || !got[0].Completed {
		t.Errorf("CalendarWorkouts = %+v, want only the logged one in the window", got)
	}

	states, err := queue.ScheduledStates(ctx, userID, []string{inWindow.ID, outside.ID, "00000000-0000-0000-0000-000000000000"})
	if err != nil {
		t.Fatalf("ScheduledStates: %v", err)
	}
	st := states[inWindow.ID]
	if len(states) != 2 || st.Date != "2026-12-18" || st.StartTime == nil || *st.StartTime != "07:30" ||
		st.Notes == nil || *st.Notes != "gym" || st.UpdatedAt.IsZero() || states[outside.ID].Date != "2027-03-01" {
		t.Errorf("ScheduledStates = %+v", states)
	}
	if empty, err := queue.ScheduledStates(ctx, userID, nil); err != nil || len(empty) != 0 {
		t.Errorf("ScheduledStates of nothing: %v, %v", empty, err)
	}
}

func TestGoogleCalendarSyncStore_Watch(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	queue := db.NewGoogleCalendarSyncStore(pool)
	userID, connectionID := calendarUser(t, pool, true)

	if _, err := queue.Watch(ctx, connectionID); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("Watch before any sync: got %v, want ErrNoRows", err)
	}
	token := "seq-4"
	if err := queue.SaveSyncToken(ctx, connectionID, "cal-1", &token); err != nil {
		t.Fatal(err)
	}
	expires := time.Now().Add(7 * 24 * time.Hour).Truncate(time.Second)
	if err := queue.SaveChannel(ctx, connectionID, "cal-1", "lev-chan", "hash", "res-1", expires); err != nil {
		t.Fatal(err)
	}
	changed := time.Now().Truncate(time.Second)
	if err := queue.MarkChanged(ctx, connectionID, "cal-1", changed); err != nil {
		t.Fatal(err)
	}
	w, err := queue.WatchByChannel(ctx, "lev-chan")
	if err != nil {
		t.Fatalf("WatchByChannel: %v", err)
	}
	if w.ConnectionID != connectionID || w.UserID != userID || w.CalendarID != "cal-1" || w.SyncToken == nil || *w.SyncToken != "seq-4" ||
		w.ChannelTokenHash == nil || *w.ChannelTokenHash != "hash" || w.ChannelResourceID == nil || *w.ChannelResourceID != "res-1" ||
		w.ChannelExpiresAt == nil || !w.ChannelExpiresAt.Equal(expires) || w.LastChangeAt == nil || !w.LastChangeAt.Equal(changed) {
		t.Errorf("watch = %+v", w)
	}

	// A new sync token for the same calendar keeps the channel; for another
	// calendar it starts over without one.
	next := "seq-9"
	if err := queue.SaveSyncToken(ctx, connectionID, "cal-1", &next); err != nil {
		t.Fatal(err)
	}
	if w, _ := queue.Watch(ctx, connectionID); w.ChannelID == nil || *w.SyncToken != "seq-9" {
		t.Errorf("same calendar: %+v, want the channel kept", w)
	}
	if err := queue.SaveSyncToken(ctx, connectionID, "cal-2", nil); err != nil {
		t.Fatal(err)
	}
	if w, _ := queue.Watch(ctx, connectionID); w.CalendarID != "cal-2" || w.ChannelID != nil || w.SyncToken != nil {
		t.Errorf("another calendar: %+v, want no channel or token", w)
	}
	if _, err := queue.WatchByChannel(ctx, "lev-chan"); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("WatchByChannel of the replaced channel: %v", err)
	}
}
