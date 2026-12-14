package db_test

import (
	"context"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/google/uuid"
)

func workoutWithCopyColumns(t *testing.T) (*db.WorkoutStore, context.Context, string, string) {
	t.Helper()
	pool := testutil.Connect(t)
	ctx := context.Background()
	var movementID, exerciseID string
	if err := pool.QueryRow(ctx, `INSERT INTO movements (name) VALUES ($1) RETURNING id`, "Copy Deadlift "+uuid.NewString()[:8]).Scan(&movementID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO exercises (name, movement_id, resistance_type, weight_type) VALUES ('Barbell Copy Deadlift', $1, 'weight', 'barbell') RETURNING id`, movementID).Scan(&exerciseID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM exercises WHERE movement_id=$1`, movementID)
		pool.Exec(ctx, `DELETE FROM movements WHERE id=$1`, movementID)
	})
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })
	store := db.NewWorkoutStore(pool)
	w, err := store.Create(ctx, userID, "Copy columns", "personalized", "youLead", "full", 60, 0, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	var sectionID, groupID string
	if err := pool.QueryRow(ctx, `INSERT INTO workout_sections (workout_id,name,sort_order,is_optional,session_mode) VALUES ($1,'Options',3,true,'appLeads') RETURNING id`, w.ID).Scan(&sectionID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO workout_supersets (workout_id,name,section,section_id,group_kind,rounds,setup_sec) VALUES ($1,'Choose one','options',$2,'choice',1,45) RETURNING id`, w.ID, sectionID).Scan(&groupID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO workout_exercises (workout_id,exercise_name,section,section_id,superset_id,is_optional,sort_order)
		VALUES ($1,'Choice A','options',$2,$3,false,0),
		       ($1,'Choice B','options',$2,$3,false,1),
		       ($1,'Optional extra','options',$2,NULL,true,2)`, w.ID, sectionID, groupID); err != nil {
		t.Fatal(err)
	}
	// An "Any" slot is a choice member too (#1815).
	if _, err := pool.Exec(ctx, `
		INSERT INTO workout_exercises (workout_id,movement_id,movement_name,exercise_name,section,section_id,superset_id,sort_order,slot_kind,default_exercise_id)
		VALUES ($1,$2,'Copy Deadlift','Any Deadlift','options',$3,$4,3,'movement',$5)`, w.ID, movementID, sectionID, groupID, exerciseID); err != nil {
		t.Fatal(err)
	}
	return store, ctx, userID, w.ID
}

func assertWorkoutCopyColumns(t *testing.T, detail db.WorkoutDetail) {
	t.Helper()
	foundSection := false
	for _, section := range detail.Sections {
		if section.Name == "Options" {
			foundSection = true
			if !section.IsOptional {
				t.Error("copied Options section is not optional")
			}
			if section.SessionMode == nil || *section.SessionMode != "appLeads" {
				t.Errorf("copied Options section session_mode = %v, want appLeads", section.SessionMode)
			}
		}
	}
	if !foundSection {
		t.Error("copied Options section not found")
	}
	if len(detail.Supersets) != 1 || detail.Supersets[0].GroupKind != "choice" {
		t.Errorf("copied supersets = %+v, want one choice group", detail.Supersets)
	} else if detail.Supersets[0].SetupSec != 45 {
		t.Errorf("copied group setup_sec = %d, want 45", detail.Supersets[0].SetupSec)
	}
	foundOptionalExercise, foundSlot := false, false
	for _, exercise := range detail.Exercises {
		if exercise.ExerciseName == "Any Deadlift" {
			foundSlot = true
			if exercise.SlotKind != "movement" || exercise.MovementID == nil || exercise.DefaultExerciseID == nil {
				t.Errorf("copied slot member: slot_kind=%q movement=%v default=%v, want the movement slot kept", exercise.SlotKind, exercise.MovementID, exercise.DefaultExerciseID)
			}
			if len(detail.Supersets) == 1 && (exercise.SupersetID == nil || *exercise.SupersetID != detail.Supersets[0].ID) {
				t.Errorf("copied slot member superset = %v, want the copied choice group", exercise.SupersetID)
			}
			if exercise.Options == nil || len(*exercise.Options) != 1 {
				t.Errorf("copied slot member options = %v, want its one exercise", exercise.Options)
			}
		}
		if exercise.ExerciseName == "Optional extra" {
			foundOptionalExercise = true
			if !exercise.IsOptional {
				t.Error("copied Optional extra exercise is not optional")
			}
		}
	}
	if !foundOptionalExercise {
		t.Error("copied Optional extra exercise not found")
	}
	if !foundSlot {
		t.Error("copied slot member not found")
	}
}

func TestWorkoutStore_UpdateCarriesOptionalScopeAndGroupKind(t *testing.T) {
	store, ctx, userID, workoutID := workoutWithCopyColumns(t)
	updated, err := store.Update(ctx, workoutID, userID, "Copy columns", "youLead", "full", 60, 0, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	detail, err := store.GetWithExercises(ctx, updated.ID, userID)
	if err != nil {
		t.Fatal(err)
	}
	assertWorkoutCopyColumns(t, detail)
}

func TestWorkoutStore_CloneCarriesOptionalScopeAndGroupKind(t *testing.T) {
	store, ctx, userID, workoutID := workoutWithCopyColumns(t)
	detail, err := store.Clone(ctx, workoutID, userID)
	if err != nil {
		t.Fatal(err)
	}
	assertWorkoutCopyColumns(t, detail)
}

func TestWorkoutStore_MarketplaceCloneCarriesOptionalScopeAndGroupKind(t *testing.T) {
	store, ctx, _, workoutID := workoutWithCopyColumns(t)
	pool := testutil.Connect(t)
	if _, err := pool.Exec(ctx, `UPDATE workouts SET workout_type='professional' WHERE id=$1`, workoutID); err != nil {
		t.Fatal(err)
	}
	athleteID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, athleteID) })
	detail, err := store.Clone(ctx, workoutID, athleteID)
	if err != nil {
		t.Fatal(err)
	}
	if detail.Origin != "marketplace" {
		t.Errorf("clone origin = %q, want marketplace", detail.Origin)
	}
	assertWorkoutCopyColumns(t, detail)
}
