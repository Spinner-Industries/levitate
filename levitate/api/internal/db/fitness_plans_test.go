package db_test

import (
	"context"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

func TestFitnessGoals_NotesDefaultEmpty(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.WithTx(t, pool)
	ctx := context.Background()
	userID := testutil.User(t, tx)

	var notes string
	err := tx.QueryRow(ctx,
		`INSERT INTO fitness_goals (user_id, title, category, target_date)
		 VALUES ($1, 'Run 5K', 'endurance_event', '2026-12-31')
		 RETURNING notes`,
		userID,
	).Scan(&notes)
	if err != nil {
		t.Fatalf("insert fitness_goal: %v", err)
	}
	if notes != "" {
		t.Errorf("notes default: got %q, want ''", notes)
	}
}

func TestFitnessGoals_StatusDefaultActive(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.WithTx(t, pool)
	ctx := context.Background()
	userID := testutil.User(t, tx)

	var status string
	err := tx.QueryRow(ctx,
		`INSERT INTO fitness_goals (user_id, title, category, target_date)
		 VALUES ($1, 'Bench 100kg', 'strength_milestone', '2026-09-01')
		 RETURNING status`,
		userID,
	).Scan(&status)
	if err != nil {
		t.Fatalf("insert fitness_goal: %v", err)
	}
	if status != "active" {
		t.Errorf("status default: got %q, want 'active'", status)
	}
}

func TestFitnessPlans_Insert(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.WithTx(t, pool)
	ctx := context.Background()
	userID := testutil.User(t, tx)

	var id string
	err := tx.QueryRow(ctx,
		`INSERT INTO fitness_plans (user_id, plan_summary, goal_ids)
		 VALUES ($1, 'A 4-week strength plan', '["goal-1"]')
		 RETURNING id`,
		userID,
	).Scan(&id)
	if err != nil {
		t.Fatalf("insert fitness_plan: %v", err)
	}
	if id == "" {
		t.Fatal("expected non-empty plan id")
	}
}

func TestFitnessPlans_StatusDefault(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.WithTx(t, pool)
	ctx := context.Background()
	userID := testutil.User(t, tx)

	var status string
	err := tx.QueryRow(ctx,
		`INSERT INTO fitness_plans (user_id, plan_summary, goal_ids)
		 VALUES ($1, 'Build endurance', '[]')
		 RETURNING status`,
		userID,
	).Scan(&status)
	if err != nil {
		t.Fatalf("insert fitness_plan: %v", err)
	}
	if status != "draft" {
		t.Errorf("status default: got %q, want 'draft'", status)
	}
}

func TestFitnessPlans_FeedbackDefault(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.WithTx(t, pool)
	ctx := context.Background()
	userID := testutil.User(t, tx)

	var feedback string
	err := tx.QueryRow(ctx,
		`INSERT INTO fitness_plans (user_id, plan_summary, goal_ids)
		 VALUES ($1, 'Body composition focus', '[]')
		 RETURNING feedback`,
		userID,
	).Scan(&feedback)
	if err != nil {
		t.Fatalf("insert fitness_plan: %v", err)
	}
	if feedback != "" {
		t.Errorf("feedback default: got %q, want ''", feedback)
	}
}

func TestFitnessPlanWeeks_Insert(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.WithTx(t, pool)
	ctx := context.Background()
	userID := testutil.User(t, tx)

	var planID string
	if err := tx.QueryRow(ctx,
		`INSERT INTO fitness_plans (user_id, plan_summary, goal_ids)
		 VALUES ($1, 'Test plan', '[]') RETURNING id`,
		userID,
	).Scan(&planID); err != nil {
		t.Fatalf("insert plan: %v", err)
	}

	var weekID string
	err := tx.QueryRow(ctx,
		`INSERT INTO fitness_plan_weeks (plan_id, week_number, week_start, focus, rationale, sessions)
		 VALUES ($1, 1, '2026-05-18', 'Base building', 'Establish aerobic foundation', '[]')
		 RETURNING id`,
		planID,
	).Scan(&weekID)
	if err != nil {
		t.Fatalf("insert fitness_plan_week: %v", err)
	}
	if weekID == "" {
		t.Fatal("expected non-empty week id")
	}
}

func TestFitnessPlanWeeks_UniqueConstraint(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.WithTx(t, pool)
	ctx := context.Background()
	userID := testutil.User(t, tx)

	var planID string
	if err := tx.QueryRow(ctx,
		`INSERT INTO fitness_plans (user_id, plan_summary, goal_ids)
		 VALUES ($1, 'Test plan', '[]') RETURNING id`,
		userID,
	).Scan(&planID); err != nil {
		t.Fatalf("insert plan: %v", err)
	}

	insert := `INSERT INTO fitness_plan_weeks (plan_id, week_number, week_start, focus, rationale, sessions)
	           VALUES ($1, 1, '2026-05-18', 'Focus', 'Rationale', '[]')`
	if _, err := tx.Exec(ctx, insert, planID); err != nil {
		t.Fatalf("first insert: %v", err)
	}
	if _, err := tx.Exec(ctx, insert, planID); err == nil {
		t.Fatal("expected unique constraint violation on duplicate (plan_id, week_number)")
	}
}

func TestFitnessPlanWeeks_ApprovedAtNullable(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.WithTx(t, pool)
	ctx := context.Background()
	userID := testutil.User(t, tx)

	var planID string
	if err := tx.QueryRow(ctx,
		`INSERT INTO fitness_plans (user_id, plan_summary, goal_ids)
		 VALUES ($1, 'Test plan', '[]') RETURNING id`,
		userID,
	).Scan(&planID); err != nil {
		t.Fatalf("insert plan: %v", err)
	}

	var approvedAt *string
	err := tx.QueryRow(ctx,
		`INSERT INTO fitness_plan_weeks (plan_id, week_number, week_start, focus, rationale, sessions)
		 VALUES ($1, 1, '2026-05-18', 'Focus', 'Rationale', '[]')
		 RETURNING approved_at::text`,
		planID,
	).Scan(&approvedAt)
	if err != nil {
		t.Fatalf("insert: %v", err)
	}
	if approvedAt != nil {
		t.Errorf("approved_at: expected nil, got %v", *approvedAt)
	}
}

func TestFitnessPlanWeeks_CascadeDeleteOnPlan(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.WithTx(t, pool)
	ctx := context.Background()
	userID := testutil.User(t, tx)

	var planID string
	if err := tx.QueryRow(ctx,
		`INSERT INTO fitness_plans (user_id, plan_summary, goal_ids)
		 VALUES ($1, 'Test plan', '[]') RETURNING id`,
		userID,
	).Scan(&planID); err != nil {
		t.Fatalf("insert plan: %v", err)
	}

	if _, err := tx.Exec(ctx,
		`INSERT INTO fitness_plan_weeks (plan_id, week_number, week_start, focus, rationale, sessions)
		 VALUES ($1, 1, '2026-05-18', 'Focus', 'Rationale', '[]')`,
		planID,
	); err != nil {
		t.Fatalf("insert week: %v", err)
	}

	if _, err := tx.Exec(ctx, `DELETE FROM fitness_plans WHERE id=$1`, planID); err != nil {
		t.Fatalf("delete plan: %v", err)
	}

	var count int
	if err := tx.QueryRow(ctx,
		`SELECT count(*) FROM fitness_plan_weeks WHERE plan_id=$1`, planID,
	).Scan(&count); err != nil {
		t.Fatalf("count weeks: %v", err)
	}
	if count != 0 {
		t.Errorf("expected cascade delete to remove weeks, got %d", count)
	}
}
