package db_test

import (
	"context"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// TestWeeklyGoals_Insert verifies the happy path: a goal row can be inserted
// with just the required fields and gets a generated UUID back.
func TestWeeklyGoals_Insert(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.WithTx(t, pool)
	ctx := context.Background()

	userID := testutil.User(t, tx)

	var goalID string
	err := tx.QueryRow(ctx,
		`INSERT INTO weekly_goals (user_id, name) VALUES ($1, $2) RETURNING id`,
		userID, "Go to the gym 3 times",
	).Scan(&goalID)
	if err != nil {
		t.Fatalf("insert weekly_goal: %v", err)
	}
	if goalID == "" {
		t.Fatal("expected non-empty goal id")
	}
}

// TestWeeklyGoals_SortOrderDefault verifies sort_order defaults to 0.
func TestWeeklyGoals_SortOrderDefault(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.WithTx(t, pool)
	ctx := context.Background()

	userID := testutil.User(t, tx)

	var sortOrder int
	err := tx.QueryRow(ctx,
		`INSERT INTO weekly_goals (user_id, name) VALUES ($1, $2) RETURNING sort_order`,
		userID, "Morning run",
	).Scan(&sortOrder)
	if err != nil {
		t.Fatalf("insert weekly_goal: %v", err)
	}
	if sortOrder != 0 {
		t.Errorf("sort_order default: got %d, want 0", sortOrder)
	}
}

// TestWeeklyGoals_WorkoutIDNullable verifies workout_id can be NULL.
func TestWeeklyGoals_WorkoutIDNullable(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.WithTx(t, pool)
	ctx := context.Background()

	userID := testutil.User(t, tx)

	var goalID string
	err := tx.QueryRow(ctx,
		`INSERT INTO weekly_goals (user_id, name, workout_id) VALUES ($1, $2, NULL) RETURNING id`,
		userID, "Stretch daily",
	).Scan(&goalID)
	if err != nil {
		t.Fatalf("insert weekly_goal with null workout_id: %v", err)
	}
}

// TestWeeklyGoalCompletions_Insert verifies inserting a completion row for the
// current week's Monday date.
func TestWeeklyGoalCompletions_Insert(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.WithTx(t, pool)
	ctx := context.Background()

	userID := testutil.User(t, tx)

	var goalID string
	if err := tx.QueryRow(ctx,
		`INSERT INTO weekly_goals (user_id, name) VALUES ($1, $2) RETURNING id`,
		userID, "Go to the gym",
	).Scan(&goalID); err != nil {
		t.Fatalf("insert weekly_goal: %v", err)
	}

	var completionID string
	err := tx.QueryRow(ctx,
		`INSERT INTO weekly_goal_completions (goal_id, week_start)
		 VALUES ($1, date_trunc('week', now())::date)
		 RETURNING id`,
		goalID,
	).Scan(&completionID)
	if err != nil {
		t.Fatalf("insert weekly_goal_completion: %v", err)
	}
	if completionID == "" {
		t.Fatal("expected non-empty completion id")
	}
}

// TestWeeklyGoalCompletions_UniqueConstraint verifies that inserting two
// completions for the same goal and week_start is rejected.
func TestWeeklyGoalCompletions_UniqueConstraint(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.WithTx(t, pool)
	ctx := context.Background()

	userID := testutil.User(t, tx)

	var goalID string
	if err := tx.QueryRow(ctx,
		`INSERT INTO weekly_goals (user_id, name) VALUES ($1, $2) RETURNING id`,
		userID, "Go to the gym",
	).Scan(&goalID); err != nil {
		t.Fatalf("insert weekly_goal: %v", err)
	}

	if _, err := tx.Exec(ctx,
		`INSERT INTO weekly_goal_completions (goal_id, week_start) VALUES ($1, date_trunc('week', now())::date)`,
		goalID,
	); err != nil {
		t.Fatalf("first insert: %v", err)
	}

	if _, err := tx.Exec(ctx,
		`INSERT INTO weekly_goal_completions (goal_id, week_start) VALUES ($1, date_trunc('week', now())::date)`,
		goalID,
	); err == nil {
		t.Fatal("expected unique constraint violation on duplicate (goal_id, week_start), got nil")
	}
}

// TestWeeklyGoalCompletions_RolledOverDefault verifies rolled_over defaults to false.
func TestWeeklyGoalCompletions_RolledOverDefault(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.WithTx(t, pool)
	ctx := context.Background()

	userID := testutil.User(t, tx)

	var goalID string
	if err := tx.QueryRow(ctx,
		`INSERT INTO weekly_goals (user_id, name) VALUES ($1, $2) RETURNING id`,
		userID, "Meditate",
	).Scan(&goalID); err != nil {
		t.Fatalf("insert weekly_goal: %v", err)
	}

	var rolledOver bool
	err := tx.QueryRow(ctx,
		`INSERT INTO weekly_goal_completions (goal_id, week_start) VALUES ($1, date_trunc('week', now())::date)
		 RETURNING rolled_over`,
		goalID,
	).Scan(&rolledOver)
	if err != nil {
		t.Fatalf("insert: %v", err)
	}
	if rolledOver {
		t.Error("rolled_over default: got true, want false")
	}
}
