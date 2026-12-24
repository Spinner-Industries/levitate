package db_test

import (
	"errors"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// #156: an alternative may link the exercise it is, so a switch to it brings
// that exercise's equipment, sides, form cues, video and pose.

// linkedAlternatives gives the fixture's plain Row the barbell and dumbbell
// versions of the slot's movement as linked alternatives, and returns the
// Row's id with what was saved.
func linkedAlternatives(t *testing.T, f movementSlotFixture) (string, []db.WorkoutExerciseAlternative) {
	t.Helper()
	if _, err := f.pool.Exec(f.ctx,
		`UPDATE movements SET instructions='["Elbows at 45°"]'::jsonb, notes='Shoulder blades back' WHERE id=$1`, f.movementID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(f.ctx, `UPDATE exercises SET laterality='unilateral', is_bilateral=false WHERE id=$1`, f.dumbbellID); err != nil {
		t.Fatal(err)
	}
	var rowID string
	for _, e := range f.detail(t, f.workoutID).Exercises {
		if e.SlotKind == "exercise" {
			rowID = e.ID
		}
	}
	note := "flat bench"
	saved, err := f.store.SetExerciseAlternatives(f.ctx, rowID, f.workoutID, f.userID, []db.WorkoutExerciseAlternativeInput{
		{ExerciseID: &f.barbellID, MovementName: "ignored", SortOrder: 0},
		{ExerciseID: &f.dumbbellID, SortOrder: 1, Notes: &note},
	})
	if err != nil {
		t.Fatalf("SetExerciseAlternatives: %v", err)
	}
	return rowID, saved
}

func assertLinkedAlternatives(t *testing.T, f movementSlotFixture, alts []db.WorkoutExerciseAlternative) {
	t.Helper()
	if len(alts) != 2 {
		t.Fatalf("got %d alternatives, want 2 sharing a movement", len(alts))
	}
	barbell, dumbbell := alts[0], alts[1]
	for _, a := range alts {
		if a.MovementID != f.movementID {
			t.Errorf("%s: movement_id = %s, want the exercise's %s", a.MovementName, a.MovementID, f.movementID)
		}
		if a.Exercise == nil || a.ExerciseID == nil || *a.ExerciseID != a.Exercise.ExerciseID {
			t.Fatalf("%s: exercise_id %v / exercise %+v, want the linked exercise", a.MovementName, a.ExerciseID, a.Exercise)
		}
		if string(a.Exercise.MovementInstructions) != `["Elbows at 45°"]` ||
			a.Exercise.MovementNotes == nil || *a.Exercise.MovementNotes != "Shoulder blades back" {
			t.Errorf("%s: form cues %s / %v, want the movement's", a.MovementName, a.Exercise.MovementInstructions, a.Exercise.MovementNotes)
		}
	}
	var barbellName string
	if err := f.pool.QueryRow(f.ctx, `SELECT name FROM exercises WHERE id=$1`, f.barbellID).Scan(&barbellName); err != nil {
		t.Fatal(err)
	}
	if barbell.MovementName != barbellName || *barbell.ExerciseID != f.barbellID {
		t.Errorf("first alternative = %q (%v), want the barbell exercise's name", barbell.MovementName, barbell.ExerciseID)
	}
	if barbell.Exercise.EquipmentType != "barbell" || barbell.Exercise.Laterality != "bilateral" {
		t.Errorf("barbell alternative = %s / %s, want barbell / bilateral", barbell.Exercise.EquipmentType, barbell.Exercise.Laterality)
	}
	if *dumbbell.ExerciseID != f.dumbbellID || dumbbell.Exercise.EquipmentType != "dumbbell" ||
		dumbbell.Exercise.Laterality != "unilateral" || dumbbell.Exercise.IsBilateral {
		t.Errorf("dumbbell alternative = %s / %s, want dumbbell / unilateral", dumbbell.Exercise.EquipmentType, dumbbell.Exercise.Laterality)
	}
	if dumbbell.Notes == nil || *dumbbell.Notes != "flat bench" {
		t.Errorf("dumbbell notes = %v, want flat bench", dumbbell.Notes)
	}
}

func TestWorkoutStore_LinkedAlternativesShareAMovement(t *testing.T) {
	f := movementSlotWorkout(t)
	rowID, saved := linkedAlternatives(t, f)
	assertLinkedAlternatives(t, f, saved)

	for _, e := range f.detail(t, f.workoutID).Exercises {
		if e.ID == rowID {
			assertLinkedAlternatives(t, f, e.Alternatives)
		}
	}
}

func TestWorkoutStore_LinkedAlternativeMustBeVisible(t *testing.T) {
	f := movementSlotWorkout(t)
	rowID, _ := linkedAlternatives(t, f)
	other := testutil.User(t, f.pool)
	t.Cleanup(func() { f.pool.Exec(f.ctx, `DELETE FROM users WHERE id=$1`, other) })
	var private string
	if err := f.pool.QueryRow(f.ctx,
		`INSERT INTO exercises (name, movement_id, is_custom, catalog_status, created_by)
		 VALUES ('Someone else''s press', $1, true, 'private', $2) RETURNING id`, f.movementID, other,
	).Scan(&private); err != nil {
		t.Fatal(err)
	}
	notAnID := "not-a-uuid"
	for name, alts := range map[string][]db.WorkoutExerciseAlternativeInput{
		"another user's custom exercise": {{ExerciseID: &private}},
		"not an id":                      {{ExerciseID: &notAnID}},
		"the same exercise twice":        {{ExerciseID: &f.dumbbellID}, {ExerciseID: &f.dumbbellID}},
		"no movement or exercise":        {{MovementName: "Floor Press"}},
	} {
		_, err := f.store.SetExerciseAlternatives(f.ctx, rowID, f.workoutID, f.userID, alts)
		var rule *db.SlotRuleError
		if !errors.As(err, &rule) {
			t.Errorf("%s: err = %v, want a SlotRuleError", name, err)
		}
		if err := f.store.CheckAlternatives(f.ctx, f.userID, alts); !errors.As(err, &rule) {
			t.Errorf("CheckAlternatives %s: err = %v, want a SlotRuleError", name, err)
		}
	}
	// A refused write leaves the stored alternatives alone.
	for _, e := range f.detail(t, f.workoutID).Exercises {
		if e.ID == rowID {
			assertLinkedAlternatives(t, f, e.Alternatives)
		}
	}
}

func TestWorkoutStore_DeletingTheExerciseUnlinksTheAlternative(t *testing.T) {
	f := movementSlotWorkout(t)
	rowID, _ := linkedAlternatives(t, f)
	if _, err := f.pool.Exec(f.ctx, `DELETE FROM exercises WHERE id=$1`, f.dumbbellID); err != nil {
		t.Fatal(err)
	}
	for _, e := range f.detail(t, f.workoutID).Exercises {
		if e.ID != rowID {
			continue
		}
		if len(e.Alternatives) != 2 {
			t.Fatalf("got %d alternatives, want both kept", len(e.Alternatives))
		}
		gone := e.Alternatives[1]
		if gone.ExerciseID != nil || gone.Exercise != nil || gone.MovementID != f.movementID {
			t.Errorf("deleted exercise's alternative = %+v, want it kept on its movement, unlinked", gone)
		}
	}
}

func TestWorkoutStore_CloneKeepsAlternativeLinks(t *testing.T) {
	f := movementSlotWorkout(t)
	linkedAlternatives(t, f)
	clone, err := f.store.Clone(f.ctx, f.workoutID, f.userID)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range f.detail(t, clone.ID).Exercises {
		if e.SlotKind == "exercise" {
			assertLinkedAlternatives(t, f, e.Alternatives)
		}
	}
}

func TestWorkoutLogStore_SetLogCarriesLinkedAlternative(t *testing.T) {
	f := movementSlotWorkout(t)
	t.Cleanup(func() { f.pool.Exec(f.ctx, `DELETE FROM workout_logs WHERE created_by=$1`, f.userID) })
	rowID, saved := linkedAlternatives(t, f)
	weight, reps := 25.0, 8
	logs := db.NewWorkoutLogStore(f.pool)
	log, err := logs.Create(f.ctx, &f.workoutID, f.userID, "youLead", 600, nil, nil, db.Readiness{}, nil, nil, []db.SetLogInput{
		{ExerciseID: rowID, MovementName: saved[1].MovementName, SetNumber: 1, Weight: &weight, Reps: &reps,
			ChosenExerciseID: &f.dumbbellID},
		// Not one of the Row's alternatives: dropped, as before links.
		{ExerciseID: rowID, MovementName: "Plain Row", SetNumber: 2, Weight: &weight, Reps: &reps,
			ChosenExerciseID: &f.machineID},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	detail, err := logs.GetDetail(f.ctx, log.ID, f.userID)
	if err != nil {
		t.Fatal(err)
	}
	if len(detail.Sets) != 2 {
		t.Fatalf("got %d sets, want 2", len(detail.Sets))
	}
	for _, s := range detail.Sets {
		switch s.MovementName {
		case saved[1].MovementName:
			if s.ChosenExerciseID == nil || *s.ChosenExerciseID != f.dumbbellID || s.EquipmentType == nil || *s.EquipmentType != "dumbbell" {
				t.Errorf("alternative set = %v / %v, want %s / dumbbell", s.ChosenExerciseID, s.EquipmentType, f.dumbbellID)
			}
			if s.ExerciseName == nil || *s.ExerciseName != saved[1].MovementName {
				t.Errorf("alternative set exercise_name = %v, want %q", s.ExerciseName, saved[1].MovementName)
			}
		case "Plain Row":
			if s.ChosenExerciseID != nil || s.EquipmentType != nil {
				t.Errorf("unlinked choice = %v / %v, want null / null", s.ChosenExerciseID, s.EquipmentType)
			}
		default:
			t.Errorf("unexpected set %q", s.MovementName)
		}
	}
}
