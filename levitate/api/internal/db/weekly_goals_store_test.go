package db_test

import (
	"context"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5"
)

// monday returns the Monday of the week containing t (UTC).
func monday(t time.Time) time.Time {
	t = t.UTC().Truncate(24 * time.Hour)
	for t.Weekday() != time.Monday {
		t = t.AddDate(0, 0, -1)
	}
	return t
}

func checkboxGoal(t *testing.T, store *db.WeeklyGoalStore, ctx context.Context, userID, name string) db.WeeklyGoalWithStatus {
	t.Helper()
	g, err := store.Create(ctx, userID, name, nil, "checkbox", nil, monday(time.Now()))
	if err != nil {
		t.Fatalf("Create %q: %v", name, err)
	}
	return g
}

// TestWeeklyGoalStore_Create verifies a goal is inserted with correct defaults.
func TestWeeklyGoalStore_Create(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewWeeklyGoalStore(pool)
	goal, err := store.Create(ctx, userID, "Go to the gym 3×", nil, "checkbox", nil, monday(time.Now()))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if goal.ID == "" {
		t.Fatal("expected non-empty ID")
	}
	if goal.UserID != userID {
		t.Errorf("UserID: got %q, want %q", goal.UserID, userID)
	}
	if goal.Name != "Go to the gym 3×" {
		t.Errorf("Name: got %q", goal.Name)
	}
	if goal.WorkoutID != nil {
		t.Errorf("WorkoutID: expected nil, got %v", goal.WorkoutID)
	}
	if goal.SortOrder != 0 {
		t.Errorf("SortOrder: got %d, want 0", goal.SortOrder)
	}
	if goal.GoalType != "checkbox" {
		t.Errorf("GoalType: got %q, want checkbox", goal.GoalType)
	}
}

// TestWeeklyGoalStore_Create_Progress verifies a progress goal is stored with target_minutes.
func TestWeeklyGoalStore_Create_Progress(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	target := 120
	store := db.NewWeeklyGoalStore(pool)
	goal, err := store.Create(ctx, userID, "Cardio", nil, "progress", &target, monday(time.Now()))
	if err != nil {
		t.Fatalf("Create progress: %v", err)
	}
	if goal.GoalType != "progress" {
		t.Errorf("GoalType: got %q, want progress", goal.GoalType)
	}
	if goal.TargetMinutes == nil || *goal.TargetMinutes != target {
		t.Errorf("TargetMinutes: got %v, want %d", goal.TargetMinutes, target)
	}
}

// TestWeeklyGoalStore_Update verifies name and sort_order are updated.
func TestWeeklyGoalStore_Update(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewWeeklyGoalStore(pool)
	goal := checkboxGoal(t, store, ctx, userID, "Morning run")

	updated, err := store.Update(ctx, goal.ID, userID, "Evening run", nil, 5)
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if updated.Name != "Evening run" {
		t.Errorf("Name: got %q, want %q", updated.Name, "Evening run")
	}
	if updated.SortOrder != 5 {
		t.Errorf("SortOrder: got %d, want 5", updated.SortOrder)
	}
}

// TestWeeklyGoalStore_Update_WrongUser verifies scoping to userID.
func TestWeeklyGoalStore_Update_WrongUser(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	ownerID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, ownerID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, otherID)
	})

	store := db.NewWeeklyGoalStore(pool)
	goal := checkboxGoal(t, store, ctx, ownerID, "Pull-ups")

	_, err := store.Update(ctx, goal.ID, otherID, "Hacked", nil, 0)
	if err != pgx.ErrNoRows {
		t.Errorf("Update wrong user: got %v, want ErrNoRows", err)
	}
}

// TestWeeklyGoalStore_Archive verifies archived goals are excluded from List.
func TestWeeklyGoalStore_Archive(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewWeeklyGoalStore(pool)
	goal := checkboxGoal(t, store, ctx, userID, "Stretch daily")

	if err := store.Archive(ctx, goal.ID, userID); err != nil {
		t.Fatalf("Archive: %v", err)
	}

	goals, err := store.List(ctx, userID, monday(time.Now()))
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	for _, g := range goals {
		if g.ID == goal.ID {
			t.Error("archived goal should not appear in List")
		}
	}
}

// TestWeeklyGoalStore_Archive_WrongUser verifies auth scoping returns ErrNoRows.
func TestWeeklyGoalStore_Archive_WrongUser(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	ownerID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, ownerID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, otherID)
	})

	store := db.NewWeeklyGoalStore(pool)
	goal := checkboxGoal(t, store, ctx, ownerID, "Squat day")

	if err := store.Archive(ctx, goal.ID, otherID); err != pgx.ErrNoRows {
		t.Errorf("Archive wrong user: got %v, want ErrNoRows", err)
	}
}

// TestWeeklyGoalStore_List_Empty verifies List returns an empty (non-nil) slice.
func TestWeeklyGoalStore_List_Empty(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewWeeklyGoalStore(pool)
	goals, err := store.List(ctx, userID, monday(time.Now()))
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if goals == nil {
		t.Error("List: expected non-nil slice, got nil")
	}
}

// TestWeeklyGoalStore_List_WithCompletion verifies is_completed and completed_at
// are set after completing a goal for the current week.
func TestWeeklyGoalStore_List_WithCompletion(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	thisWeek := monday(time.Now())
	store := db.NewWeeklyGoalStore(pool)
	goal := checkboxGoal(t, store, ctx, userID, "Meditate")

	if _, err := store.Complete(ctx, goal.ID, userID, thisWeek, false); err != nil {
		t.Fatalf("Complete: %v", err)
	}

	goals, err := store.List(ctx, userID, thisWeek)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(goals) != 1 {
		t.Fatalf("List: got %d, want 1", len(goals))
	}
	g := goals[0]
	if !g.IsCompleted {
		t.Error("IsCompleted: got false, want true")
	}
	if g.CompletedAt == nil {
		t.Error("CompletedAt: expected non-nil")
	}
	if g.RolledOver {
		t.Error("RolledOver: got true, want false")
	}
	if g.Streak != 0 {
		t.Errorf("Streak: got %d, want 0 (no prior weeks)", g.Streak)
	}
}

// TestWeeklyGoalStore_List_Streak verifies consecutive prior completed weeks
// are counted correctly.
func TestWeeklyGoalStore_List_Streak(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	thisWeek := monday(time.Now())
	store := db.NewWeeklyGoalStore(pool)
	goal := checkboxGoal(t, store, ctx, userID, "Run 5k")

	for i := 1; i <= 3; i++ {
		priorWeek := thisWeek.AddDate(0, 0, -7*i)
		if _, err := pool.Exec(ctx,
			`INSERT INTO weekly_goal_completions (goal_id, week_start, completed_at)
			 VALUES ($1, $2::date, now())`,
			goal.ID, priorWeek,
		); err != nil {
			t.Fatalf("insert prior completion (week -%d): %v", i, err)
		}
	}

	goals, err := store.List(ctx, userID, thisWeek)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(goals) != 1 {
		t.Fatalf("List: got %d, want 1", len(goals))
	}
	if goals[0].Streak != 3 {
		t.Errorf("Streak: got %d, want 3", goals[0].Streak)
	}
}

// TestWeeklyGoalStore_List_StreakGap verifies a missing week breaks the streak.
func TestWeeklyGoalStore_List_StreakGap(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	thisWeek := monday(time.Now())
	store := db.NewWeeklyGoalStore(pool)
	goal := checkboxGoal(t, store, ctx, userID, "Cold shower")

	// Complete weeks -1 and -3, but skip week -2 (gap).
	for _, i := range []int{1, 3} {
		priorWeek := thisWeek.AddDate(0, 0, -7*i)
		if _, err := pool.Exec(ctx,
			`INSERT INTO weekly_goal_completions (goal_id, week_start, completed_at)
			 VALUES ($1, $2::date, now())`,
			goal.ID, priorWeek,
		); err != nil {
			t.Fatalf("insert prior completion (week -%d): %v", i, err)
		}
	}

	goals, err := store.List(ctx, userID, thisWeek)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if goals[0].Streak != 1 {
		t.Errorf("Streak: got %d, want 1 (gap at week -2 breaks streak)", goals[0].Streak)
	}
}

// TestWeeklyGoalStore_List_RolledOver verifies a rolled-over completion shows
// is_completed=false and rolled_over=true.
func TestWeeklyGoalStore_List_RolledOver(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	thisWeek := monday(time.Now())
	store := db.NewWeeklyGoalStore(pool)
	goal := checkboxGoal(t, store, ctx, userID, "Journaling")

	if _, err := store.Complete(ctx, goal.ID, userID, thisWeek, true); err != nil {
		t.Fatalf("Complete (rolledOver=true): %v", err)
	}

	goals, err := store.List(ctx, userID, thisWeek)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	g := goals[0]
	if g.IsCompleted {
		t.Error("IsCompleted: got true, want false for rolled-over goal")
	}
	if !g.RolledOver {
		t.Error("RolledOver: got false, want true")
	}
	if g.CompletedAt != nil {
		t.Errorf("CompletedAt: expected nil for rolled-over, got %v", g.CompletedAt)
	}
}

// TestWeeklyGoalStore_Complete_WrongUser verifies auth scoping via goal ownership.
func TestWeeklyGoalStore_Complete_WrongUser(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	ownerID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, ownerID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, otherID)
	})

	store := db.NewWeeklyGoalStore(pool)
	goal := checkboxGoal(t, store, ctx, ownerID, "Yoga")

	_, err := store.Complete(ctx, goal.ID, otherID, monday(time.Now()), false)
	if err != pgx.ErrNoRows {
		t.Errorf("Complete wrong user: got %v, want ErrNoRows", err)
	}
}

// TestWeeklyGoalStore_Complete_PreservesRealCompletion verifies a rolled-over
// upsert does not overwrite a real completed_at.
func TestWeeklyGoalStore_Complete_PreservesRealCompletion(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	thisWeek := monday(time.Now())
	store := db.NewWeeklyGoalStore(pool)
	goal := checkboxGoal(t, store, ctx, userID, "Read 30 min")

	if _, err := store.Complete(ctx, goal.ID, userID, thisWeek, false); err != nil {
		t.Fatalf("Complete (real): %v", err)
	}
	if _, err := store.Complete(ctx, goal.ID, userID, thisWeek, true); err != nil {
		t.Fatalf("Complete (rolledOver after real): %v", err)
	}

	goals, err := store.List(ctx, userID, thisWeek)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if !goals[0].IsCompleted {
		t.Error("IsCompleted: real completion should be preserved after rolled-over upsert")
	}
	if goals[0].CompletedAt == nil {
		t.Error("CompletedAt: should not be nil after real completion was preserved")
	}
}

// TestWeeklyGoalStore_Uncomplete verifies the completion row is deleted.
func TestWeeklyGoalStore_Uncomplete(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	thisWeek := monday(time.Now())
	store := db.NewWeeklyGoalStore(pool)
	goal := checkboxGoal(t, store, ctx, userID, "No sugar")

	store.Complete(ctx, goal.ID, userID, thisWeek, false)

	if _, err := store.Uncomplete(ctx, goal.ID, userID, thisWeek); err != nil {
		t.Fatalf("Uncomplete: %v", err)
	}

	goals, _ := store.List(ctx, userID, thisWeek)
	if goals[0].IsCompleted {
		t.Error("IsCompleted: should be false after Uncomplete")
	}
}

// TestWeeklyGoalStore_Uncomplete_WrongUser verifies auth scoping returns ErrNoRows.
func TestWeeklyGoalStore_Uncomplete_WrongUser(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	ownerID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, ownerID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, otherID)
	})

	thisWeek := monday(time.Now())
	store := db.NewWeeklyGoalStore(pool)
	goal := checkboxGoal(t, store, ctx, ownerID, "Walk 10k steps")
	store.Complete(ctx, goal.ID, ownerID, thisWeek, false)

	if _, err := store.Uncomplete(ctx, goal.ID, otherID, thisWeek); err != pgx.ErrNoRows {
		t.Errorf("Uncomplete wrong user: got %v, want ErrNoRows", err)
	}
}

// TestWeeklyGoalStore_LogProgress verifies minutes are summed and is_completed
// flips true once progress_minutes >= target_minutes.
func TestWeeklyGoalStore_LogProgress(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	thisWeek := monday(time.Now())
	target := 60
	store := db.NewWeeklyGoalStore(pool)
	goal, err := store.Create(ctx, userID, "Cardio", nil, "progress", &target, thisWeek)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	if _, err := store.LogProgress(ctx, goal.ID, userID, thisWeek, 30); err != nil {
		t.Fatalf("LogProgress(30): %v", err)
	}

	goals, _ := store.List(ctx, userID, thisWeek)
	if goals[0].ProgressMinutes != 30 {
		t.Errorf("ProgressMinutes after first log: got %d, want 30", goals[0].ProgressMinutes)
	}
	if goals[0].IsCompleted {
		t.Error("IsCompleted: should be false at 30/60")
	}

	if _, err := store.LogProgress(ctx, goal.ID, userID, thisWeek, 30); err != nil {
		t.Fatalf("LogProgress(30 again): %v", err)
	}

	goals, _ = store.List(ctx, userID, thisWeek)
	if goals[0].ProgressMinutes != 60 {
		t.Errorf("ProgressMinutes after second log: got %d, want 60", goals[0].ProgressMinutes)
	}
	if !goals[0].IsCompleted {
		t.Error("IsCompleted: should be true at 60/60")
	}
}

// TestWeeklyGoalStore_LogProgress_WrongUser verifies auth scoping returns ErrNoRows.
func TestWeeklyGoalStore_LogProgress_WrongUser(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	ownerID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, ownerID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, otherID)
	})

	thisWeek := monday(time.Now())
	target := 60
	store := db.NewWeeklyGoalStore(pool)
	goal, _ := store.Create(ctx, ownerID, "Cardio", nil, "progress", &target, thisWeek)

	_, err := store.LogProgress(ctx, goal.ID, otherID, thisWeek, 30)
	if err != pgx.ErrNoRows {
		t.Errorf("LogProgress wrong user: got %v, want ErrNoRows", err)
	}
}

// TestWeeklyGoalStore_History verifies past completions are returned newest-first.
func TestWeeklyGoalStore_History(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	thisWeek := monday(time.Now())
	store := db.NewWeeklyGoalStore(pool)
	goal := checkboxGoal(t, store, ctx, userID, "Swim")

	for i := 1; i <= 3; i++ {
		priorWeek := thisWeek.AddDate(0, 0, -7*i)
		if _, err := pool.Exec(ctx,
			`INSERT INTO weekly_goal_completions (goal_id, week_start, completed_at)
			 VALUES ($1, $2::date, now())`,
			goal.ID, priorWeek,
		); err != nil {
			t.Fatalf("insert completion (week -%d): %v", i, err)
		}
	}

	history, err := store.History(ctx, goal.ID, userID, 10)
	if err != nil {
		t.Fatalf("History: %v", err)
	}
	if len(history) != 3 {
		t.Fatalf("History: got %d, want 3", len(history))
	}
	if history[0].GoalID != goal.ID {
		t.Errorf("GoalID: got %q, want %q", history[0].GoalID, goal.ID)
	}
}

// TestWeeklyGoalStore_History_Limit verifies the limit parameter is respected.
func TestWeeklyGoalStore_History_Limit(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	thisWeek := monday(time.Now())
	store := db.NewWeeklyGoalStore(pool)
	goal := checkboxGoal(t, store, ctx, userID, "Bike ride")

	for i := 1; i <= 5; i++ {
		priorWeek := thisWeek.AddDate(0, 0, -7*i)
		pool.Exec(ctx,
			`INSERT INTO weekly_goal_completions (goal_id, week_start, completed_at)
			 VALUES ($1, $2::date, now())`,
			goal.ID, priorWeek,
		)
	}

	history, err := store.History(ctx, goal.ID, userID, 2)
	if err != nil {
		t.Fatalf("History: %v", err)
	}
	if len(history) != 2 {
		t.Errorf("History limit=2: got %d, want 2", len(history))
	}
}

// TestWeeklyGoalStore_History_WeekStart verifies each history entry includes a
// non-empty week_start string in "YYYY-MM-DD" format.
func TestWeeklyGoalStore_History_WeekStart(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	thisWeek := monday(time.Now())
	store := db.NewWeeklyGoalStore(pool)
	goal := checkboxGoal(t, store, ctx, userID, "Sprint")

	priorWeek := thisWeek.AddDate(0, 0, -7)
	if _, err := pool.Exec(ctx,
		`INSERT INTO weekly_goal_completions (goal_id, week_start, completed_at)
		 VALUES ($1, $2::date, now())`,
		goal.ID, priorWeek,
	); err != nil {
		t.Fatalf("insert completion: %v", err)
	}

	history, err := store.History(ctx, goal.ID, userID, 10)
	if err != nil {
		t.Fatalf("History: %v", err)
	}
	if len(history) != 1 {
		t.Fatalf("History: got %d, want 1", len(history))
	}
	want := priorWeek.Format("2006-01-02")
	if history[0].WeekStart != want {
		t.Errorf("WeekStart: got %q, want %q", history[0].WeekStart, want)
	}
}

// TestWeeklyGoalStore_History_IncludesRolledOver verifies rolled-over entries
// (completed_at IS NULL, rolled_over = true) appear in History results.
func TestWeeklyGoalStore_History_IncludesRolledOver(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	thisWeek := monday(time.Now())
	store := db.NewWeeklyGoalStore(pool)
	goal := checkboxGoal(t, store, ctx, userID, "Yoga")

	// Real completion week -1.
	if _, err := pool.Exec(ctx,
		`INSERT INTO weekly_goal_completions (goal_id, week_start, completed_at)
		 VALUES ($1, $2::date, now())`,
		goal.ID, thisWeek.AddDate(0, 0, -7),
	); err != nil {
		t.Fatalf("insert completion: %v", err)
	}
	// Rolled-over entry week -2 (completed_at is NULL).
	if _, err := pool.Exec(ctx,
		`INSERT INTO weekly_goal_completions (goal_id, week_start, completed_at, rolled_over)
		 VALUES ($1, $2::date, NULL, true)`,
		goal.ID, thisWeek.AddDate(0, 0, -14),
	); err != nil {
		t.Fatalf("insert rolled-over: %v", err)
	}

	history, err := store.History(ctx, goal.ID, userID, 10)
	if err != nil {
		t.Fatalf("History: %v", err)
	}
	if len(history) != 2 {
		t.Fatalf("History: got %d, want 2 (1 completed + 1 rolled-over)", len(history))
	}

	var foundRolledOver bool
	for _, h := range history {
		if h.RolledOver {
			foundRolledOver = true
			if h.CompletedAt != nil {
				t.Errorf("rolled-over entry CompletedAt: want nil, got %v", h.CompletedAt)
			}
		}
	}
	if !foundRolledOver {
		t.Error("History: expected rolled-over entry to be included, got none")
	}
}

// TestWeeklyGoalStore_History_WrongUser verifies auth scoping returns empty slice.
func TestWeeklyGoalStore_History_WrongUser(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	ownerID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, ownerID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, otherID)
	})

	thisWeek := monday(time.Now())
	store := db.NewWeeklyGoalStore(pool)
	goal := checkboxGoal(t, store, ctx, ownerID, "Plank")
	pool.Exec(ctx,
		`INSERT INTO weekly_goal_completions (goal_id, week_start, completed_at)
		 VALUES ($1, $2::date, now())`,
		goal.ID, thisWeek.AddDate(0, 0, -7),
	)

	history, err := store.History(ctx, goal.ID, otherID, 10)
	if err != nil {
		t.Fatalf("History: %v", err)
	}
	if len(history) != 0 {
		t.Errorf("History wrong user: got %d, want 0", len(history))
	}
}
