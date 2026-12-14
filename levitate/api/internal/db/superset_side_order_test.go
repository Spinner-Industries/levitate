package db_test

import (
	"errors"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
)

func TestWorkoutStore_SupersetSideOrder_DefaultsToPerExercise(t *testing.T) {
	store, ctx, userID, workoutID := supersetSetupWorkout(t)
	sup, err := store.CreateSuperset(ctx, workoutID, userID, "Pair", "main", 1, false, 0, 0)
	if err != nil {
		t.Fatalf("CreateSuperset: %v", err)
	}
	if sup.SideOrder != "per_exercise" {
		t.Errorf("SideOrder = %q, want per_exercise", sup.SideOrder)
	}
}

func TestWorkoutStore_SupersetSideOrder_CreateReadsBack(t *testing.T) {
	store, ctx, userID, workoutID := supersetSetupWorkout(t)
	sup, err := store.CreateSupersetWithSectionAndKind(ctx, workoutID, userID, "Pair", "main", nil, "superset", 3, false, 0, 90, 0, "per_side")
	if err != nil {
		t.Fatalf("CreateSupersetWithSectionAndKind: %v", err)
	}
	if sup.SideOrder != "per_side" {
		t.Errorf("created SideOrder = %q, want per_side", sup.SideOrder)
	}
	detail, err := store.GetWithExercises(ctx, workoutID, userID)
	if err != nil {
		t.Fatalf("GetWithExercises: %v", err)
	}
	if len(detail.Supersets) != 1 || detail.Supersets[0].SideOrder != "per_side" {
		t.Errorf("read back supersets = %+v, want one with side_order per_side", detail.Supersets)
	}
}

func TestWorkoutStore_SupersetSideOrder_UpdateWithoutValueKeepsIt(t *testing.T) {
	store, ctx, userID, workoutID := supersetSetupWorkout(t)
	sup, err := store.CreateSupersetWithSectionAndKind(ctx, workoutID, userID, "Pair", "main", nil, "superset", 3, false, 0, 90, 0, "per_side")
	if err != nil {
		t.Fatalf("CreateSupersetWithSectionAndKind: %v", err)
	}
	updated, err := store.UpdateSupersetWithSectionAndKind(ctx, sup.ID, workoutID, userID, "Pair", "", nil, "superset", 4, false, 0, 90, nil, nil)
	if err != nil {
		t.Fatalf("UpdateSupersetWithSectionAndKind: %v", err)
	}
	if updated.SideOrder != "per_side" {
		t.Errorf("SideOrder after update without it = %q, want per_side kept", updated.SideOrder)
	}
	perExercise := "per_exercise"
	updated, err = store.UpdateSupersetWithSectionAndKind(ctx, sup.ID, workoutID, userID, "Pair", "", nil, "superset", 4, false, 0, 90, nil, &perExercise)
	if err != nil {
		t.Fatalf("UpdateSupersetWithSectionAndKind: %v", err)
	}
	if updated.SideOrder != "per_exercise" {
		t.Errorf("SideOrder after explicit per_exercise = %q, want per_exercise", updated.SideOrder)
	}
}

func sideOrderPairIDs(t *testing.T, store *db.WorkoutStore, workoutID, userID string) []string {
	t.Helper()
	var ids []string
	for _, name := range []string{"Exercise A", "Exercise B"} {
		ex, err := store.AddExercise(t.Context(), workoutID, userID, nil, name, name, "set", "main",
			nil, nil, nil, nil, "unilateral", nil, nil, nil, nil, nil, nil, nil, nil, nil)
		if err != nil {
			t.Fatalf("AddExercise %q: %v", name, err)
		}
		ids = append(ids, ex.ID)
	}
	return ids
}

func TestWorkoutStore_SupersetSideOrder_CreateWithExercises(t *testing.T) {
	store, ctx, userID, workoutID := supersetSetupWorkout(t)
	ids := sideOrderPairIDs(t, store, workoutID, userID)
	detail, err := store.CreateSupersetWithExercisesSectionAndKind(ctx, workoutID, userID, "Pair", "main", nil, "superset", 3, false, 0, 90, 0, "per_side", ids)
	if err != nil {
		t.Fatalf("CreateSupersetWithExercisesSectionAndKind: %v", err)
	}
	if len(detail.Supersets) != 1 || detail.Supersets[0].SideOrder != "per_side" {
		t.Errorf("supersets = %+v, want one with side_order per_side", detail.Supersets)
	}
}

func TestWorkoutStore_SupersetSideOrder_ChoiceGroupRefusesPerSide(t *testing.T) {
	store, ctx, userID, workoutID := supersetSetupWorkout(t)
	ids := sideOrderPairIDs(t, store, workoutID, userID)
	if _, err := store.CreateSupersetWithExercisesSectionAndKind(ctx, workoutID, userID, "Pick one", "main", nil, "choice", 1, false, 0, 0, 0, "per_side", ids); !errors.Is(err, db.ErrChoiceGroupPerSide) {
		t.Fatalf("create choice per_side: err = %v, want ErrChoiceGroupPerSide", err)
	}

	detail, err := store.CreateSupersetWithExercisesSectionAndKind(ctx, workoutID, userID, "Pair", "main", nil, "superset", 3, false, 0, 0, 0, "per_side", ids)
	if err != nil {
		t.Fatalf("CreateSupersetWithExercisesSectionAndKind: %v", err)
	}
	supID := detail.Supersets[0].ID
	perSide := "per_side"
	if _, err := store.UpdateSupersetWithSectionAndKind(ctx, supID, workoutID, userID, "Pair", "", nil, "choice", 1, false, 0, 0, nil, &perSide); !errors.Is(err, db.ErrChoiceGroupPerSide) {
		t.Fatalf("update to choice with per_side: err = %v, want ErrChoiceGroupPerSide", err)
	}
}

func TestWorkoutStore_SupersetSideOrder_ConvertingToChoiceResetsIt(t *testing.T) {
	store, ctx, userID, workoutID := supersetSetupWorkout(t)
	ids := sideOrderPairIDs(t, store, workoutID, userID)
	detail, err := store.CreateSupersetWithExercisesSectionAndKind(ctx, workoutID, userID, "Pair", "main", nil, "superset", 3, false, 0, 0, 0, "per_side", ids)
	if err != nil {
		t.Fatalf("CreateSupersetWithExercisesSectionAndKind: %v", err)
	}
	updated, err := store.UpdateSupersetWithSectionAndKind(ctx, detail.Supersets[0].ID, workoutID, userID, "Pair", "", nil, "choice", 1, false, 0, 0, nil, nil)
	if err != nil {
		t.Fatalf("UpdateSupersetWithSectionAndKind to choice: %v", err)
	}
	if updated.GroupKind != "choice" || updated.SideOrder != "per_exercise" {
		t.Errorf("converted group = kind %q side_order %q, want choice per_exercise", updated.GroupKind, updated.SideOrder)
	}
}

func TestWorkoutStore_SupersetSideOrder_CopiesCarryIt(t *testing.T) {
	store, ctx, userID, workoutID := supersetSetupWorkout(t)
	if _, err := store.CreateSupersetWithSectionAndKind(ctx, workoutID, userID, "Pair", "main", nil, "superset", 3, false, 0, 90, 0, "per_side"); err != nil {
		t.Fatalf("CreateSupersetWithSectionAndKind: %v", err)
	}

	clone, err := store.Clone(ctx, workoutID, userID)
	if err != nil {
		t.Fatalf("Clone: %v", err)
	}
	if len(clone.Supersets) != 1 || clone.Supersets[0].SideOrder != "per_side" {
		t.Errorf("cloned supersets = %+v, want one with side_order per_side", clone.Supersets)
	}

	version, err := store.Update(ctx, workoutID, userID, "Setup Workout v2", "youLead", "full", 60, 0, nil, nil)
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	detail, err := store.GetWithExercises(ctx, version.ID, userID)
	if err != nil {
		t.Fatalf("GetWithExercises: %v", err)
	}
	if len(detail.Supersets) != 1 || detail.Supersets[0].SideOrder != "per_side" {
		t.Errorf("new version supersets = %+v, want one with side_order per_side", detail.Supersets)
	}
}
