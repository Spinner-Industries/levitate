package db_test

import (
	"context"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

func TestQueuedWorkouts_Insert(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.WithTx(t, pool)
	ctx := context.Background()

	userID := testutil.User(t, tx)

	var id string
	err := tx.QueryRow(ctx,
		`INSERT INTO queued_workouts (user_id, workout_name, week_start)
		 VALUES ($1, 'Morning Run', '2026-06-01')
		 RETURNING id`,
		userID,
	).Scan(&id)
	if err != nil {
		t.Fatalf("insert queued_workout: %v", err)
	}
	if id == "" {
		t.Fatal("expected non-empty id")
	}
}

func TestQueuedWorkouts_Defaults(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.WithTx(t, pool)
	ctx := context.Background()

	userID := testutil.User(t, tx)

	var repeatWeekly bool
	var timesPerWeek, sortOrder int
	err := tx.QueryRow(ctx,
		`INSERT INTO queued_workouts (user_id, workout_name, week_start)
		 VALUES ($1, 'Squat Day', '2026-06-01')
		 RETURNING repeat_weekly, times_per_week, sort_order`,
		userID,
	).Scan(&repeatWeekly, &timesPerWeek, &sortOrder)
	if err != nil {
		t.Fatalf("insert: %v", err)
	}
	if repeatWeekly {
		t.Error("repeat_weekly default: got true, want false")
	}
	if timesPerWeek != 1 {
		t.Errorf("times_per_week default: got %d, want 1", timesPerWeek)
	}
	if sortOrder != 0 {
		t.Errorf("sort_order default: got %d, want 0", sortOrder)
	}
}

func TestQueuedWorkouts_NullWorkoutID(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.WithTx(t, pool)
	ctx := context.Background()

	userID := testutil.User(t, tx)

	var id string
	err := tx.QueryRow(ctx,
		`INSERT INTO queued_workouts (user_id, workout_id, workout_name, week_start)
		 VALUES ($1, NULL, 'Open Slot', '2026-06-01')
		 RETURNING id`,
		userID,
	).Scan(&id)
	if err != nil {
		t.Fatalf("insert with null workout_id: %v", err)
	}
}

func TestQueuedWorkouts_RegenIdempotent(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.WithTx(t, pool)
	ctx := context.Background()

	userID := testutil.User(t, tx)

	// Insert a source row.
	var sourceID string
	if err := tx.QueryRow(ctx,
		`INSERT INTO queued_workouts (user_id, workout_name, week_start, repeat_weekly)
		 VALUES ($1, 'Pull Day', '2026-06-01', true)
		 RETURNING id`,
		userID,
	).Scan(&sourceID); err != nil {
		t.Fatalf("insert source: %v", err)
	}

	// First regeneration: should insert one row.
	tag, err := tx.Exec(ctx,
		`INSERT INTO queued_workouts (user_id, workout_name, week_start, repeat_weekly, repeated_from_id)
		 VALUES ($1, 'Pull Day', '2026-06-08', true, $2)
		 ON CONFLICT (repeated_from_id) WHERE repeated_from_id IS NOT NULL DO NOTHING`,
		userID, sourceID,
	)
	if err != nil {
		t.Fatalf("first regen insert: %v", err)
	}
	if tag.RowsAffected() != 1 {
		t.Errorf("first regen: got %d rows affected, want 1", tag.RowsAffected())
	}

	// Second regeneration: should be a no-op (idempotent).
	tag2, err := tx.Exec(ctx,
		`INSERT INTO queued_workouts (user_id, workout_name, week_start, repeat_weekly, repeated_from_id)
		 VALUES ($1, 'Pull Day', '2026-06-08', true, $2)
		 ON CONFLICT (repeated_from_id) WHERE repeated_from_id IS NOT NULL DO NOTHING`,
		userID, sourceID,
	)
	if err != nil {
		t.Fatalf("second regen insert: %v", err)
	}
	if tag2.RowsAffected() != 0 {
		t.Errorf("second regen: got %d rows affected, want 0 (idempotent)", tag2.RowsAffected())
	}
}
