package db_test

import (
	"context"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5"
)

func TestFitnessGoalStore_Create(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewFitnessGoalStore(pool)
	target := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	goal, err := store.Create(ctx, userID, "Run a 5K", db.GoalCategoryEnduranceEvent, "No notes", target)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if goal.ID == "" {
		t.Fatal("expected non-empty ID")
	}
	if goal.UserID != userID {
		t.Errorf("UserID: got %q, want %q", goal.UserID, userID)
	}
	if goal.Title != "Run a 5K" {
		t.Errorf("Title: got %q", goal.Title)
	}
	if goal.Category != db.GoalCategoryEnduranceEvent {
		t.Errorf("Category: got %q, want %q", goal.Category, db.GoalCategoryEnduranceEvent)
	}
	if goal.Status != "active" {
		t.Errorf("Status: got %q, want 'active'", goal.Status)
	}
	if goal.TargetDate != "2027-01-01" {
		t.Errorf("TargetDate: got %q, want '2027-01-01'", goal.TargetDate)
	}
}

func TestFitnessGoalStore_Create_InvalidCategory(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewFitnessGoalStore(pool)
	_, err := store.Create(ctx, userID, "Run", "Cardio", "", time.Now())
	if err == nil {
		t.Fatal("expected error for invalid category, got nil")
	}
	if err != db.ErrInvalidCategory {
		t.Errorf("Create invalid category: got %v, want ErrInvalidCategory", err)
	}
}

func TestFitnessGoalStore_List(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewFitnessGoalStore(pool)

	later := time.Date(2027, 6, 1, 0, 0, 0, 0, time.UTC)
	earlier := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	if _, err := store.Create(ctx, userID, "Later Goal", db.GoalCategoryCustom, "", later); err != nil {
		t.Fatalf("Create later: %v", err)
	}
	if _, err := store.Create(ctx, userID, "Earlier Goal", db.GoalCategoryCustom, "", earlier); err != nil {
		t.Fatalf("Create earlier: %v", err)
	}

	goals, err := store.List(ctx, userID)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(goals) != 2 {
		t.Fatalf("List: got %d goals, want 2", len(goals))
	}
	if goals[0].TargetDate > goals[1].TargetDate {
		t.Errorf("List: expected ascending target_date order, got %q before %q",
			goals[0].TargetDate, goals[1].TargetDate)
	}
}

func TestFitnessGoalStore_List_ExcludesAbandoned(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewFitnessGoalStore(pool)
	goal, err := store.Create(ctx, userID, "Will abandon", db.GoalCategoryCustom, "", time.Now().AddDate(1, 0, 0))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := store.SetStatus(ctx, goal.ID, userID, "abandoned"); err != nil {
		t.Fatalf("SetStatus: %v", err)
	}

	goals, err := store.List(ctx, userID)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	for _, g := range goals {
		if g.ID == goal.ID {
			t.Error("abandoned goal should not appear in List")
		}
	}
}

func TestFitnessGoalStore_List_Empty(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewFitnessGoalStore(pool)
	goals, err := store.List(ctx, userID)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if goals == nil {
		t.Error("List: expected non-nil slice, got nil")
	}
}

func TestFitnessGoalStore_Update(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewFitnessGoalStore(pool)
	goal, err := store.Create(ctx, userID, "Original", db.GoalCategoryCustom, "", time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	newTarget := time.Date(2028, 3, 15, 0, 0, 0, 0, time.UTC)
	updated, err := store.Update(ctx, goal.ID, userID, "Updated", db.GoalCategoryStrengthMilestone, "some notes", newTarget)
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if updated.Title != "Updated" {
		t.Errorf("Title: got %q, want 'Updated'", updated.Title)
	}
	if updated.Category != db.GoalCategoryStrengthMilestone {
		t.Errorf("Category: got %q", updated.Category)
	}
	if updated.Notes != "some notes" {
		t.Errorf("Notes: got %q", updated.Notes)
	}
	if updated.TargetDate != "2028-03-15" {
		t.Errorf("TargetDate: got %q, want '2028-03-15'", updated.TargetDate)
	}
}

func TestFitnessGoalStore_Update_WrongUser(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	ownerID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, ownerID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, otherID)
	})

	store := db.NewFitnessGoalStore(pool)
	goal, _ := store.Create(ctx, ownerID, "Mine", db.GoalCategoryCustom, "", time.Now().AddDate(1, 0, 0))

	_, err := store.Update(ctx, goal.ID, otherID, "Hacked", db.GoalCategoryCustom, "", time.Now().AddDate(1, 0, 0))
	if err != pgx.ErrNoRows {
		t.Errorf("Update wrong user: got %v, want ErrNoRows", err)
	}
}

func TestFitnessGoalStore_SetStatus(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewFitnessGoalStore(pool)
	goal, _ := store.Create(ctx, userID, "Goal", db.GoalCategoryCustom, "", time.Now().AddDate(1, 0, 0))

	if err := store.SetStatus(ctx, goal.ID, userID, "completed"); err != nil {
		t.Fatalf("SetStatus completed: %v", err)
	}

	goals, _ := store.List(ctx, userID)
	if len(goals) != 1 || goals[0].Status != "completed" {
		t.Errorf("SetStatus: expected completed status; goals: %+v", goals)
	}
}

func TestFitnessGoalStore_SetStatus_WrongUser(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	ownerID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, ownerID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, otherID)
	})

	store := db.NewFitnessGoalStore(pool)
	goal, _ := store.Create(ctx, ownerID, "Goal", db.GoalCategoryCustom, "", time.Now().AddDate(1, 0, 0))

	if err := store.SetStatus(ctx, goal.ID, otherID, "completed"); err != pgx.ErrNoRows {
		t.Errorf("SetStatus wrong user: got %v, want ErrNoRows", err)
	}
}

func TestFitnessGoalStore_Delete(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewFitnessGoalStore(pool)
	goal, _ := store.Create(ctx, userID, "To delete", db.GoalCategoryCustom, "", time.Now().AddDate(1, 0, 0))

	if err := store.Delete(ctx, goal.ID, userID); err != nil {
		t.Fatalf("Delete: %v", err)
	}

	goals, _ := store.List(ctx, userID)
	for _, g := range goals {
		if g.ID == goal.ID {
			t.Error("deleted goal should not appear in List")
		}
	}
}

func TestFitnessGoalStore_Delete_WrongUser(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	ownerID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, ownerID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, otherID)
	})

	store := db.NewFitnessGoalStore(pool)
	goal, _ := store.Create(ctx, ownerID, "Mine", db.GoalCategoryCustom, "", time.Now().AddDate(1, 0, 0))

	if err := store.Delete(ctx, goal.ID, otherID); err != pgx.ErrNoRows {
		t.Errorf("Delete wrong user: got %v, want ErrNoRows", err)
	}
}
