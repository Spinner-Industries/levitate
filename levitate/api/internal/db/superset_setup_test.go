package db_test

import (
	"context"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

func supersetSetupWorkout(t *testing.T) (*db.WorkoutStore, context.Context, string, string) {
	t.Helper()
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM workouts WHERE created_by=$1`, userID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
	})
	store := db.NewWorkoutStore(pool)
	w, err := store.Create(ctx, userID, "Setup Workout", "personalized", "youLead", "full", 60, 0, nil, nil)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	return store, ctx, userID, w.ID
}

func TestWorkoutStore_SupersetSetupSec_DefaultsToZero(t *testing.T) {
	store, ctx, userID, workoutID := supersetSetupWorkout(t)
	sup, err := store.CreateSuperset(ctx, workoutID, userID, "Pair", "main", 1, false, 0, 0)
	if err != nil {
		t.Fatalf("CreateSuperset: %v", err)
	}
	if sup.SetupSec != 0 {
		t.Errorf("SetupSec = %d, want 0", sup.SetupSec)
	}
}

func TestWorkoutStore_SupersetSetupSec_CreateReadsBack(t *testing.T) {
	store, ctx, userID, workoutID := supersetSetupWorkout(t)
	sup, err := store.CreateSupersetWithSectionAndKind(ctx, workoutID, userID, "Pair", "main", nil, "superset", 3, false, 0, 90, 60, "")
	if err != nil {
		t.Fatalf("CreateSupersetWithSectionAndKind: %v", err)
	}
	if sup.SetupSec != 60 {
		t.Errorf("created SetupSec = %d, want 60", sup.SetupSec)
	}
	detail, err := store.GetWithExercises(ctx, workoutID, userID)
	if err != nil {
		t.Fatalf("GetWithExercises: %v", err)
	}
	if len(detail.Supersets) != 1 || detail.Supersets[0].SetupSec != 60 {
		t.Errorf("read back supersets = %+v, want one with setup_sec 60", detail.Supersets)
	}
}

func TestWorkoutStore_SupersetSetupSec_UpdateWithoutValueKeepsIt(t *testing.T) {
	store, ctx, userID, workoutID := supersetSetupWorkout(t)
	sup, err := store.CreateSupersetWithSectionAndKind(ctx, workoutID, userID, "Pair", "main", nil, "superset", 3, false, 0, 90, 60, "")
	if err != nil {
		t.Fatalf("CreateSupersetWithSectionAndKind: %v", err)
	}
	updated, err := store.UpdateSupersetWithSectionAndKind(ctx, sup.ID, workoutID, userID, "Pair", "", nil, "superset", 4, false, 0, 90, nil, nil)
	if err != nil {
		t.Fatalf("UpdateSupersetWithSectionAndKind: %v", err)
	}
	if updated.SetupSec != 60 {
		t.Errorf("SetupSec after update without it = %d, want 60 kept", updated.SetupSec)
	}
	if updated.Rounds != 4 {
		t.Errorf("Rounds = %d, want 4", updated.Rounds)
	}
}

func TestWorkoutStore_SupersetSetupSec_UpdateWithZeroClearsIt(t *testing.T) {
	store, ctx, userID, workoutID := supersetSetupWorkout(t)
	sup, err := store.CreateSupersetWithSectionAndKind(ctx, workoutID, userID, "Pair", "main", nil, "superset", 3, false, 0, 90, 60, "")
	if err != nil {
		t.Fatalf("CreateSupersetWithSectionAndKind: %v", err)
	}
	zero := 0
	updated, err := store.UpdateSupersetWithSectionAndKind(ctx, sup.ID, workoutID, userID, "Pair", "", nil, "superset", 3, false, 0, 90, &zero, nil)
	if err != nil {
		t.Fatalf("UpdateSupersetWithSectionAndKind: %v", err)
	}
	if updated.SetupSec != 0 {
		t.Errorf("SetupSec after explicit 0 = %d, want 0", updated.SetupSec)
	}
}

func TestWorkoutStore_SupersetSetupSec_CreateWithExercises(t *testing.T) {
	store, ctx, userID, workoutID := supersetSetupWorkout(t)
	var ids []string
	for _, name := range []string{"Exercise A", "Exercise B"} {
		ex, err := store.AddExercise(ctx, workoutID, userID, nil, name, name, "set", "main",
			nil, nil, nil, nil, "unilateral", nil, nil, nil, nil, nil, nil, nil, nil, nil)
		if err != nil {
			t.Fatalf("AddExercise %q: %v", name, err)
		}
		ids = append(ids, ex.ID)
	}
	detail, err := store.CreateSupersetWithExercisesSectionAndKind(ctx, workoutID, userID, "Pair", "main", nil, "superset", 3, false, 0, 90, 30, "", ids)
	if err != nil {
		t.Fatalf("CreateSupersetWithExercisesSectionAndKind: %v", err)
	}
	if len(detail.Supersets) != 1 || detail.Supersets[0].SetupSec != 30 {
		t.Errorf("supersets = %+v, want one with setup_sec 30", detail.Supersets)
	}
}
