package db_test

import (
	"slices"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
)

// ADR 041 Task 4: a body-area slot's muscle groups survive every copy path.

func TestWorkoutStore_CopiesCarryBodyAreaSlot(t *testing.T) {
	ff := newFamilyFixture(t)
	f := familySlotFixture{familyFixture: ff, store: db.NewWorkoutStore(ff.pool)}
	w, err := f.store.CreateWithOrigin(f.ctx, f.userID, "Body area workout "+f.suffix, "personalized", "youLead", "full", "ai", 60, 0, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	slot, err := f.store.AddExerciseWithSection(f.ctx, w.ID, f.userID, nil, "x", "x", "set", "main", nil,
		nil, nil, nil, nil, "bilateral", nil, nil, nil, nil, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	groups := []string{"Hamstrings", "Hips / Glutes"}
	if _, err := f.pool.Exec(f.ctx,
		`UPDATE workout_exercises SET slot_kind = 'body_area', muscle_groups = $2 WHERE id = $1`, slot.ID, groups); err != nil {
		t.Fatal(err)
	}

	check := func(what, workoutID string) {
		t.Helper()
		d := f.detail(t, workoutID)
		if len(d.Exercises) != 1 {
			t.Fatalf("%s exercises = %d, want 1", what, len(d.Exercises))
		}
		e := d.Exercises[0]
		if e.SlotKind != "body_area" || !slices.Equal(e.MuscleGroups, groups) || e.Options == nil {
			t.Errorf("%s slot = %s %v options=%v, want a body-area slot on %v with options", what, e.SlotKind, e.MuscleGroups, e.Options, groups)
		}
	}
	check("original", w.ID)
	clone, err := f.store.Clone(f.ctx, w.ID, f.userID)
	if err != nil {
		t.Fatal(err)
	}
	check("clone", clone.ID)
	updated, err := f.store.Update(f.ctx, w.ID, f.userID, w.Name, "youLead", "full", 60, 0, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	check("update", updated.ID)
}
