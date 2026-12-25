package db_test

import (
	"context"
	"errors"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5"
)

var gettingStartedProviders = []string{"strava", "apple_health"}

func TestUserProfileStore_GettingStarted_StepsFollowRows(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	store := db.NewUserProfileStore(pool)

	cases := []struct {
		name   string
		insert string
		done   func(db.GettingStarted) bool
	}{
		{"scheduled workout", `INSERT INTO scheduled_workouts (user_id, date) VALUES ($1, CURRENT_DATE)`,
			func(g db.GettingStarted) bool { return g.ScheduledWorkout }},
		{"queued workout", `INSERT INTO queued_workouts (user_id, workout_name, week_start) VALUES ($1, 'Push Day', CURRENT_DATE)`,
			func(g db.GettingStarted) bool { return g.ScheduledWorkout }},
		{"workout log", `INSERT INTO workout_logs (created_by) VALUES ($1)`,
			func(g db.GettingStarted) bool { return g.FinishedSession }},
		{"manual activity", `INSERT INTO activities (user_id, sport, name, started_at, local_date) VALUES ($1, 'cycling', 'Ride', now(), CURRENT_DATE)`,
			func(g db.GettingStarted) bool { return g.AddedActivity }},
		{"connection", `INSERT INTO integration_connections (user_id, provider, external_account_id, access_token_encrypted, status) VALUES ($1, 'strava', '1', '\x01', 'needs_reconnect')`,
			func(g db.GettingStarted) bool { return g.ConnectedIntegration }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			userID := testutil.UserWithProfile(t, pool, "user")
			otherID := testutil.UserWithProfile(t, pool, "user")
			t.Cleanup(func() {
				pool.Exec(ctx, `DELETE FROM workout_logs WHERE created_by = ANY($1)`, []string{userID, otherID})
				pool.Exec(ctx, `DELETE FROM users WHERE id = ANY($1)`, []string{userID, otherID})
			})

			before, err := store.GettingStarted(ctx, userID, gettingStartedProviders)
			if err != nil {
				t.Fatalf("GettingStarted: %v", err)
			}
			if before != (db.GettingStarted{}) {
				t.Fatalf("new user: got %+v, want every step false", before)
			}

			if _, err := pool.Exec(ctx, tc.insert, userID); err != nil {
				t.Fatalf("insert: %v", err)
			}
			after, err := store.GettingStarted(ctx, userID, gettingStartedProviders)
			if err != nil {
				t.Fatalf("GettingStarted: %v", err)
			}
			if !tc.done(after) {
				t.Errorf("after %s: got %+v, want its step done", tc.name, after)
			}

			other, err := store.GettingStarted(ctx, otherID, gettingStartedProviders)
			if err != nil {
				t.Fatalf("GettingStarted other: %v", err)
			}
			if other != (db.GettingStarted{}) {
				t.Errorf("other user after %s: got %+v, want every step false", tc.name, other)
			}
		})
	}
}

func TestUserProfileStore_GettingStarted_ImportedActivityAndUncountedProvider(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	store := db.NewUserProfileStore(pool)
	userID := testutil.UserWithProfile(t, pool, "user")
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	if _, err := pool.Exec(ctx,
		`INSERT INTO activities (user_id, sport, name, started_at, local_date, source, external_id)
		 VALUES ($1, 'cycling', 'Imported ride', now(), CURRENT_DATE, 'strava', '42')`, userID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO integration_connections (user_id, provider, external_account_id, access_token_encrypted)
		 VALUES ($1, 'wahoo', '1', '\x01')`, userID); err != nil {
		t.Fatal(err)
	}

	got, err := store.GettingStarted(ctx, userID, gettingStartedProviders)
	if err != nil {
		t.Fatalf("GettingStarted: %v", err)
	}
	if got.AddedActivity {
		t.Error("add_activity: an imported activity ticked it")
	}
	if got.ConnectedIntegration {
		t.Error("connect_integration: a provider not in the list ticked it")
	}
}

func TestUserProfileStore_DismissGettingStarted(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	store := db.NewUserProfileStore(pool)
	userID := testutil.UserWithProfile(t, pool, "user")
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	first, err := store.DismissGettingStarted(ctx, userID)
	if err != nil {
		t.Fatalf("DismissGettingStarted: %v", err)
	}
	second, err := store.DismissGettingStarted(ctx, userID)
	if err != nil {
		t.Fatalf("DismissGettingStarted again: %v", err)
	}
	if !second.Equal(first) {
		t.Errorf("second dismissal: got %v, want the first %v", second, first)
	}
	got, err := store.GettingStarted(ctx, userID, gettingStartedProviders)
	if err != nil {
		t.Fatalf("GettingStarted: %v", err)
	}
	if got.DismissedAt == nil || !got.DismissedAt.Equal(first) {
		t.Errorf("dismissed_at: got %v, want %v", got.DismissedAt, first)
	}

	noProfile := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, noProfile) })
	if _, err := store.DismissGettingStarted(ctx, noProfile); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("DismissGettingStarted without a profile: got %v, want ErrNoRows", err)
	}
}
