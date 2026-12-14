package db_test

import (
	"context"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5"
)

func TestFitnessPlanStore_GetCurrent_NoRows(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewFitnessPlanStore(pool)
	_, err := store.GetCurrent(ctx, userID)
	if err != pgx.ErrNoRows {
		t.Errorf("GetCurrent with no plan: got %v, want ErrNoRows", err)
	}
}

func TestFitnessPlanStore_SaveAndGetCurrent(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewFitnessPlanStore(pool)
	goalIDs := []string{"goal-1", "goal-2"}
	weeks := []db.FitnessPlanWeek{
		{
			WeekNumber: 1,
			Focus:      "Foundation strength",
			Rationale:  "Establish baseline movement patterns with compound lifts.",
			Sessions: []db.PlanSession{
				{
					SuggestedDayOfWeek: "Monday",
					Title:              "Upper Body Push",
					Description:        "Bench press and overhead work",
					DurationMinutes:    60,
					GoalIDs:            []string{"goal-1"},
				},
				{
					SuggestedDayOfWeek: "Thursday",
					Title:              "Lower Body",
					Description:        "Squat and hinge patterns",
					DurationMinutes:    60,
					GoalIDs:            []string{"goal-1", "goal-2"},
				},
			},
		},
	}

	plan, err := store.SavePlan(ctx, userID, "A progressive 4-week strength plan targeting upper and lower body.", "I prefer morning workouts", goalIDs, weeks)
	if err != nil {
		t.Fatalf("SavePlan: %v", err)
	}
	if plan.ID == "" {
		t.Fatal("expected non-empty plan ID")
	}
	if plan.PlanSummary != "A progressive 4-week strength plan targeting upper and lower body." {
		t.Errorf("PlanSummary: got %q", plan.PlanSummary)
	}
	if plan.Feedback != "I prefer morning workouts" {
		t.Errorf("Feedback: got %q", plan.Feedback)
	}
	if plan.Status != "draft" {
		t.Errorf("Status: got %q, want 'draft'", plan.Status)
	}
	if len(plan.GoalIDs) != 2 {
		t.Errorf("GoalIDs len: got %d, want 2", len(plan.GoalIDs))
	}
	if len(plan.Weeks) != 1 {
		t.Fatalf("Weeks len: got %d, want 1", len(plan.Weeks))
	}
	w := plan.Weeks[0]
	if w.WeekNumber != 1 {
		t.Errorf("WeekNumber: got %d, want 1", w.WeekNumber)
	}
	if w.Focus != "Foundation strength" {
		t.Errorf("Focus: got %q", w.Focus)
	}
	if w.WeekStart == "" {
		t.Error("WeekStart: expected non-empty date string")
	}
	if len(w.Sessions) != 2 {
		t.Fatalf("Sessions len: got %d, want 2", len(w.Sessions))
	}
	if w.Sessions[0].ID == "" {
		t.Error("Session ID: expected non-empty UUID")
	}
	if w.Sessions[0].SuggestedDayOfWeek != "Monday" {
		t.Errorf("SuggestedDayOfWeek: got %q, want 'Monday'", w.Sessions[0].SuggestedDayOfWeek)
	}

	// GetCurrent should return the same plan.
	fetched, err := store.GetCurrent(ctx, userID)
	if err != nil {
		t.Fatalf("GetCurrent: %v", err)
	}
	if fetched.ID != plan.ID {
		t.Errorf("GetCurrent ID: got %q, want %q", fetched.ID, plan.ID)
	}
	if fetched.PlanSummary != plan.PlanSummary {
		t.Errorf("GetCurrent PlanSummary: got %q", fetched.PlanSummary)
	}
	if len(fetched.Weeks) != 1 {
		t.Errorf("GetCurrent Weeks len: got %d, want 1", len(fetched.Weeks))
	}
}

func TestFitnessPlanStore_GetCurrent_ReturnsLatest(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewFitnessPlanStore(pool)

	if _, err := store.SavePlan(ctx, userID, "Plan A", "", []string{}, []db.FitnessPlanWeek{}); err != nil {
		t.Fatalf("SavePlan A: %v", err)
	}
	if _, err := store.SavePlan(ctx, userID, "Plan B", "", []string{}, []db.FitnessPlanWeek{}); err != nil {
		t.Fatalf("SavePlan B: %v", err)
	}

	fetched, err := store.GetCurrent(ctx, userID)
	if err != nil {
		t.Fatalf("GetCurrent: %v", err)
	}
	if fetched.PlanSummary != "Plan B" {
		t.Errorf("GetCurrent should return latest plan, got summary %q", fetched.PlanSummary)
	}
}

func TestFitnessPlanStore_SavePlan_EmptyFeedback(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewFitnessPlanStore(pool)
	plan, err := store.SavePlan(ctx, userID, "No feedback plan", "", []string{}, []db.FitnessPlanWeek{})
	if err != nil {
		t.Fatalf("SavePlan: %v", err)
	}
	if plan.Feedback != "" {
		t.Errorf("Feedback: got %q, want ''", plan.Feedback)
	}
}

func TestFitnessPlanStore_SavePlan_MultipleWeeks(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewFitnessPlanStore(pool)
	weeks := []db.FitnessPlanWeek{
		{WeekNumber: 1, Focus: "Week 1 Focus", Rationale: "R1", Sessions: []db.PlanSession{}},
		{WeekNumber: 2, Focus: "Week 2 Focus", Rationale: "R2", Sessions: []db.PlanSession{}},
		{WeekNumber: 3, Focus: "Week 3 Focus", Rationale: "R3", Sessions: []db.PlanSession{}},
		{WeekNumber: 4, Focus: "Week 4 Focus", Rationale: "R4", Sessions: []db.PlanSession{}},
	}

	plan, err := store.SavePlan(ctx, userID, "4-week plan", "", []string{}, weeks)
	if err != nil {
		t.Fatalf("SavePlan: %v", err)
	}
	if len(plan.Weeks) != 4 {
		t.Fatalf("Weeks len: got %d, want 4", len(plan.Weeks))
	}
	for i, w := range plan.Weeks {
		wantNum := i + 1
		if w.WeekNumber != wantNum {
			t.Errorf("Weeks[%d].WeekNumber: got %d, want %d", i, w.WeekNumber, wantNum)
		}
	}
}

// ── CurrentPlan ───────────────────────────────────────────────────────────────

func TestFitnessPlanStore_CurrentPlan_NilWhenNone(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewFitnessPlanStore(pool)
	plan, err := store.CurrentPlan(ctx, userID)
	if err != nil {
		t.Fatalf("CurrentPlan: %v", err)
	}
	if plan != nil {
		t.Errorf("CurrentPlan: expected nil, got %+v", plan)
	}
}

func TestFitnessPlanStore_CurrentPlan_FiltersSuperseded(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewFitnessPlanStore(pool)

	if _, err := store.SavePlan(ctx, userID, "Only plan", "", []string{}, []db.FitnessPlanWeek{}); err != nil {
		t.Fatalf("SavePlan: %v", err)
	}

	// Supersede all plans.
	if _, err := pool.Exec(ctx, `UPDATE fitness_plans SET status = 'superseded' WHERE user_id = $1`, userID); err != nil {
		t.Fatalf("supersede: %v", err)
	}

	plan, err := store.CurrentPlan(ctx, userID)
	if err != nil {
		t.Fatalf("CurrentPlan: %v", err)
	}
	if plan != nil {
		t.Errorf("CurrentPlan: expected nil after superseding all, got %+v", plan)
	}
}

func TestFitnessPlanStore_CurrentPlan_ReturnsNonSuperseded(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewFitnessPlanStore(pool)

	plan, err := store.SavePlan(ctx, userID, "Active plan", "", []string{}, []db.FitnessPlanWeek{
		{WeekNumber: 1, Focus: "F", Rationale: "R", Sessions: []db.PlanSession{}},
	})
	if err != nil {
		t.Fatalf("SavePlan: %v", err)
	}

	current, err := store.CurrentPlan(ctx, userID)
	if err != nil {
		t.Fatalf("CurrentPlan: %v", err)
	}
	if current == nil {
		t.Fatal("CurrentPlan: expected plan, got nil")
	}
	if current.ID != plan.ID {
		t.Errorf("CurrentPlan ID: got %q, want %q", current.ID, plan.ID)
	}
	if len(current.Weeks) != 1 {
		t.Errorf("CurrentPlan Weeks len: got %d, want 1", len(current.Weeks))
	}
}

// ── SavePlan supersedes previous plans ────────────────────────────────────────

func TestFitnessPlanStore_SavePlan_MarksPreviousAsSuperseded(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewFitnessPlanStore(pool)

	first, err := store.SavePlan(ctx, userID, "First plan", "", []string{}, []db.FitnessPlanWeek{})
	if err != nil {
		t.Fatalf("SavePlan first: %v", err)
	}
	if first.Status != "draft" {
		t.Errorf("first plan status: got %q, want 'draft'", first.Status)
	}

	second, err := store.SavePlan(ctx, userID, "Second plan", "", []string{}, []db.FitnessPlanWeek{})
	if err != nil {
		t.Fatalf("SavePlan second: %v", err)
	}
	if second.Status != "draft" {
		t.Errorf("second plan status: got %q, want 'draft'", second.Status)
	}

	var firstStatus string
	if err := pool.QueryRow(ctx, `SELECT status FROM fitness_plans WHERE id=$1`, first.ID).Scan(&firstStatus); err != nil {
		t.Fatalf("query first plan status: %v", err)
	}
	if firstStatus != "superseded" {
		t.Errorf("first plan should be superseded, got %q", firstStatus)
	}

	current, err := store.CurrentPlan(ctx, userID)
	if err != nil {
		t.Fatalf("CurrentPlan: %v", err)
	}
	if current == nil {
		t.Fatal("CurrentPlan: expected second plan, got nil")
	}
	if current.ID != second.ID {
		t.Errorf("CurrentPlan: got id %q, want %q", current.ID, second.ID)
	}
}

// ── ApproveWeek ───────────────────────────────────────────────────────────────

func TestFitnessPlanStore_ApproveWeek(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewFitnessPlanStore(pool)
	plan, err := store.SavePlan(ctx, userID, "Plan", "", []string{}, []db.FitnessPlanWeek{
		{WeekNumber: 1, Focus: "Week 1", Rationale: "R1", Sessions: []db.PlanSession{}},
	})
	if err != nil {
		t.Fatalf("SavePlan: %v", err)
	}
	if len(plan.Weeks) != 1 {
		t.Fatalf("Weeks len: got %d, want 1", len(plan.Weeks))
	}
	if plan.Weeks[0].ApprovedAt != nil {
		t.Errorf("week approved_at: expected nil initially")
	}

	if err := store.ApproveWeek(ctx, plan.ID, 1, userID); err != nil {
		t.Fatalf("ApproveWeek: %v", err)
	}

	current, err := store.CurrentPlan(ctx, userID)
	if err != nil || current == nil {
		t.Fatalf("CurrentPlan after approve: err=%v nil=%v", err, current == nil)
	}
	if len(current.Weeks) != 1 {
		t.Fatalf("Weeks len after approve: got %d, want 1", len(current.Weeks))
	}
	if current.Weeks[0].ApprovedAt == nil {
		t.Error("week approved_at: expected non-nil after approval")
	}
}

func TestFitnessPlanStore_ApproveWeek_WrongUser(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	ownerID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, ownerID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, otherID)
	})

	store := db.NewFitnessPlanStore(pool)
	plan, err := store.SavePlan(ctx, ownerID, "Plan", "", []string{}, []db.FitnessPlanWeek{
		{WeekNumber: 1, Focus: "Week 1", Rationale: "R1", Sessions: []db.PlanSession{}},
	})
	if err != nil {
		t.Fatalf("SavePlan: %v", err)
	}

	if err := store.ApproveWeek(ctx, plan.ID, 1, otherID); err != pgx.ErrNoRows {
		t.Errorf("ApproveWeek wrong user: got %v, want ErrNoRows", err)
	}
}

func TestFitnessPlanStore_ApproveWeek_WeekNotFound(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewFitnessPlanStore(pool)
	plan, err := store.SavePlan(ctx, userID, "Plan", "", []string{}, []db.FitnessPlanWeek{})
	if err != nil {
		t.Fatalf("SavePlan: %v", err)
	}

	if err := store.ApproveWeek(ctx, plan.ID, 99, userID); err != pgx.ErrNoRows {
		t.Errorf("ApproveWeek not found: got %v, want ErrNoRows", err)
	}
}
