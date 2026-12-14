package db_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/google/uuid"
)

// ADR 041 Task 1: relinking an exercise family onto a movement pattern
// carries the movement slots that relied on it, and merges it into a
// same-named family already on the pattern.

// addMovementSlot adds a movement slot on movementID to workoutID with two
// loaded sets, the given exclusions and default.
func (f familySlotFixture) addMovementSlot(t *testing.T, workoutID, movementID string, defaultID *string, excluded ...string) string {
	t.Helper()
	slot, err := f.store.AddExerciseWithSection(f.ctx, workoutID, f.userID, &movementID, "Hinge", "Hinge", "set", "main", nil,
		nil, nil, nil, nil, "bilateral", nil, nil, nil, nil, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatalf("slot exercise: %v", err)
	}
	if _, err := f.pool.Exec(f.ctx,
		`UPDATE workout_exercises SET slot_kind='movement', default_exercise_id=$2 WHERE id=$1`, slot.ID, defaultID); err != nil {
		t.Fatal(err)
	}
	for _, id := range excluded {
		if _, err := f.pool.Exec(f.ctx,
			`INSERT INTO workout_exercise_exclusions (workout_exercise_id, exercise_id) VALUES ($1, $2)`, slot.ID, id); err != nil {
			t.Fatal(err)
		}
	}
	reps := 8
	if _, err := f.store.SetExerciseSets(f.ctx, slot.ID, workoutID, f.userID, []db.WorkoutExerciseSetInput{
		{SetIndex: 0, SetType: "working", RepsLo: &reps, RepsHi: &reps, Loads: slotLoads(135, 22.5)},
		{SetIndex: 1, SetType: "working", RepsLo: &reps, RepsHi: &reps, Loads: slotLoads(145, 25)},
	}); err != nil {
		t.Fatalf("SetExerciseSets: %v", err)
	}
	return slot.ID
}

func slotByID(t *testing.T, d db.WorkoutDetail, id string) db.WorkoutExercise {
	t.Helper()
	for _, e := range d.Exercises {
		if e.ID == id {
			return e
		}
	}
	t.Fatalf("slot %s missing from %+v", id, d.Exercises)
	return db.WorkoutExercise{}
}

func assertSlotLoads(t *testing.T, what string, e db.WorkoutExercise) {
	t.Helper()
	want := [][]db.WorkoutExerciseSetLoad{slotLoads(135, 22.5), slotLoads(145, 25)}
	if len(e.Sets) != len(want) {
		t.Fatalf("%s sets = %d, want %d", what, len(e.Sets), len(want))
	}
	for i, set := range e.Sets {
		if !slices.Equal(set.Loads, want[i]) {
			t.Errorf("%s set %d loads = %+v, want %+v", what, i, set.Loads, want[i])
		}
	}
}

func assertMovementSlot(t *testing.T, what string, e db.WorkoutExercise, movementID string) {
	t.Helper()
	if e.SlotKind != "movement" || e.FamilyID != nil || e.MovementID == nil || *e.MovementID != movementID {
		t.Errorf("%s = %s family=%v movement=%v, want a movement slot on %s", what, e.SlotKind, e.FamilyID, e.MovementID, movementID)
	}
	assertSlotLoads(t, what, e)
}

// relinkedFamilySlot checks a slot converted to a family slot on familyID
// that kept its default, exclusions and loads.
func relinkedFamilySlot(t *testing.T, what string, e db.WorkoutExercise, familyID, movementID, defaultID string, excluded []string) {
	t.Helper()
	if e.SlotKind != "family" || e.FamilyID == nil || *e.FamilyID != familyID {
		t.Fatalf("%s = %s family=%v, want a family slot on %s", what, e.SlotKind, e.FamilyID, familyID)
	}
	if e.MovementID == nil || *e.MovementID != movementID {
		t.Errorf("%s movement = %v, want %s", what, e.MovementID, movementID)
	}
	if e.DefaultExerciseID == nil || *e.DefaultExerciseID != defaultID {
		t.Errorf("%s default = %v, want %s", what, e.DefaultExerciseID, defaultID)
	}
	got := slices.Clone(e.ExcludedExerciseIDs)
	slices.Sort(got)
	want := slices.Clone(excluded)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("%s exclusions = %v, want %v", what, got, want)
	}
	assertSlotLoads(t, what, e)
}

func TestExerciseFamilyStore_RelinkConvertsAndRepointsMovementSlots(t *testing.T) {
	ff := newFamilyFixture(t)
	f := familySlotFixture{familyFixture: ff, store: db.NewWorkoutStore(ff.pool)}
	from, to := f.movementID, f.movement2

	rdl := "Relink RDL " + f.suffix
	barbell := f.catalog(t, rdl, &from, "barbell")
	familyID := *barbell.FamilyID
	dumbbell := f.catalog(t, rdl, &from, "dumbbell")
	kettlebell := f.catalog(t, rdl, &from, "kettlebell")
	goodMorning := f.catalog(t, "Relink Good Morning "+f.suffix, &from, "barbell")
	// Another user's private version is not a catalog option, so it cannot
	// stop a slot converting.
	f.mine(t, f.otherID, "Relink Private Hinge "+f.suffix, &from, "barbell")

	w, err := f.store.CreateWithOrigin(f.ctx, f.userID, "Relink workout "+f.suffix, "personalized", "youLead", "full", "ai", 60, 0, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Only the RDL's versions are left after the Good Morning is hidden.
	onlyFamily := f.addMovementSlot(t, w.ID, from, &dumbbell.ID, goodMorning.ID, kettlebell.ID)
	// Offers the RDL and the Good Morning.
	mixed := f.addMovementSlot(t, w.ID, from, nil)
	// Never offered the RDL.
	other := f.addMovementSlot(t, w.ID, from, &goodMorning.ID, barbell.ID, dumbbell.ID, kettlebell.ID)
	// No catalog options at all.
	empty := f.addMovementSlot(t, w.ID, from, nil, barbell.ID, dumbbell.ID, kettlebell.ID, goodMorning.ID)

	relinked, err := f.families.AdminUpdate(f.ctx, familyID, f.adminID, db.ExerciseFamilyUpdate{MovementID: &to})
	if err != nil {
		t.Fatalf("relink: %v", err)
	}
	if relinked.ID != familyID || relinked.MovementID == nil || *relinked.MovementID != to {
		t.Errorf("relinked = %+v, want the family on the pattern", relinked)
	}
	for _, id := range []string{barbell.ID, dumbbell.ID, kettlebell.ID} {
		var mv string
		if err := f.pool.QueryRow(f.ctx, `SELECT movement_id FROM exercises WHERE id = $1`, id).Scan(&mv); err != nil {
			t.Fatal(err)
		}
		if mv != to {
			t.Errorf("version %s movement = %s, want %s", id, mv, to)
		}
	}

	d := f.detail(t, w.ID)
	converted := slotByID(t, d, onlyFamily)
	relinkedFamilySlot(t, "only-family slot", converted, familyID, to, dumbbell.ID, []string{goodMorning.ID, kettlebell.ID})
	if converted.ExerciseName != rdl {
		t.Errorf("converted slot exercise_name = %q, want the family's %q", converted.ExerciseName, rdl)
	}
	assertMovementSlot(t, "mixed slot", slotByID(t, d, mixed), to)
	assertMovementSlot(t, "other slot", slotByID(t, d, other), from)
	assertMovementSlot(t, "empty slot", slotByID(t, d, empty), from)

	// Relinking the old movement's last catalog family converts the slot
	// that only offered it and takes the rest with it.
	if _, err := f.families.AdminUpdate(f.ctx, *goodMorning.FamilyID, f.adminID, db.ExerciseFamilyUpdate{MovementID: &to}); err != nil {
		t.Fatalf("second relink: %v", err)
	}
	d = f.detail(t, w.ID)
	relinkedFamilySlot(t, "good-morning slot", slotByID(t, d, other), *goodMorning.FamilyID, to, goodMorning.ID,
		[]string{barbell.ID, dumbbell.ID, kettlebell.ID})
	assertMovementSlot(t, "empty slot after the movement emptied", slotByID(t, d, empty), to)
	relinkedFamilySlot(t, "only-family slot", slotByID(t, d, onlyFamily), familyID, to, dumbbell.ID, []string{goodMorning.ID, kettlebell.ID})

	// The converted slots survive every copy path.
	clone, err := f.store.Clone(f.ctx, w.ID, f.userID)
	if err != nil {
		t.Fatal(err)
	}
	updated, err := f.store.Update(f.ctx, w.ID, f.userID, d.Name, "youLead", "full", 60, 0, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for what, copied := range map[string]db.WorkoutDetail{"update": f.detail(t, updated.ID), "clone": f.detail(t, clone.ID)} {
		var rdlSlots, goodMorningSlots, onPattern int
		for _, e := range copied.Exercises {
			switch {
			case e.SlotKind == "family" && e.FamilyID != nil && *e.FamilyID == familyID:
				rdlSlots++
				relinkedFamilySlot(t, what+" RDL slot", e, familyID, to, dumbbell.ID, []string{goodMorning.ID, kettlebell.ID})
			case e.SlotKind == "family" && e.FamilyID != nil && *e.FamilyID == *goodMorning.FamilyID:
				goodMorningSlots++
				relinkedFamilySlot(t, what+" good-morning slot", e, *goodMorning.FamilyID, to, goodMorning.ID,
					[]string{barbell.ID, dumbbell.ID, kettlebell.ID})
			case e.SlotKind == "movement":
				onPattern++
				assertMovementSlot(t, what+" movement slot", e, to)
			}
		}
		if rdlSlots != 1 || goodMorningSlots != 1 || onPattern != 2 {
			t.Errorf("%s copy has %d RDL, %d good-morning and %d movement slots, want 1, 1, 2", what, rdlSlots, goodMorningSlots, onPattern)
		}
	}
}

func TestExerciseFamilyStore_RelinkMergesSameNamedFamily(t *testing.T) {
	f := familySlotWorkout(t)
	pattern := f.movement2
	var third string
	if err := f.pool.QueryRow(f.ctx, `INSERT INTO movements (name) VALUES ($1) RETURNING id`, "Family Hinge "+uuid.NewString()[:8]).Scan(&third); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		f.pool.Exec(f.ctx, `DELETE FROM catalog_suggestions WHERE rationale ILIKE '%' || $1`, f.suffix)
		f.pool.Exec(f.ctx, `DELETE FROM exercises WHERE movement_id = $1`, third)
		f.pool.Exec(f.ctx, `DELETE FROM exercise_families WHERE movement_id = $1`, third)
		f.pool.Exec(f.ctx, `DELETE FROM movements WHERE id = $1`, third)
	})

	// The fixture's family (barbell, dumbbell, kettlebell on movementID, with
	// a family slot) is relinked onto the pattern first; a same-named family
	// on another movement follows and merges into it.
	name := "Family Slot RDL " + f.suffix
	first := f.familyID
	if _, err := f.families.AdminUpdate(f.ctx, first, f.adminID, db.ExerciseFamilyUpdate{MovementID: &pattern}); err != nil {
		t.Fatalf("first relink: %v", err)
	}
	trap := f.catalog(t, strings.ToUpper(name), &third, "trap_bar")
	second := *trap.FamilyID
	private := f.mine(t, f.userID, name, &third, "landmine")
	if *private.FamilyID != second {
		t.Fatalf("private version family = %s, want %s", *private.FamilyID, second)
	}
	notes := "Push the hips back."
	if _, err := f.pool.Exec(f.ctx, `UPDATE exercise_families SET notes = $2 WHERE id = $1`, second, notes); err != nil {
		t.Fatal(err)
	}

	w, err := f.store.CreateWithOrigin(f.ctx, f.userID, "Merge workout "+f.suffix, "personalized", "youLead", "full", "ai", 60, 0, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	familySlot := f.addMovementSlot(t, w.ID, third, nil)
	if _, err := f.pool.Exec(f.ctx,
		`UPDATE workout_exercises SET slot_kind = 'family', family_id = $2, default_exercise_id = $3 WHERE id = $1`,
		familySlot, second, trap.ID); err != nil {
		t.Fatal(err)
	}
	movementSlot := f.addMovementSlot(t, w.ID, third, &trap.ID)

	var pendingID, approvedID string
	for _, status := range []string{"pending", "approved"} {
		id := &pendingID
		if status == "approved" {
			id = &approvedID
		}
		if err := f.pool.QueryRow(f.ctx,
			`INSERT INTO catalog_suggestions (entity_type, operation, entity_id, payload, rationale, status)
			 VALUES ('family', 'modify', $1, '{"notes":"x"}', $2, $3) RETURNING id`,
			second, "relink "+f.suffix, status).Scan(id); err != nil {
			t.Fatal(err)
		}
	}

	merged, err := f.families.AdminUpdate(f.ctx, second, f.adminID, db.ExerciseFamilyUpdate{MovementID: &pattern})
	if err != nil {
		t.Fatalf("merging relink: %v", err)
	}
	if merged.ID != first {
		t.Errorf("relink returned family %s, want the survivor %s", merged.ID, first)
	}
	if merged.Name != name || merged.Notes == nil || *merged.Notes != notes {
		t.Errorf("survivor = %q notes %v, want its own name and the merged family's notes", merged.Name, merged.Notes)
	}
	want := []string{f.barbellID, f.dumbbellID, f.kettlebellID, trap.ID}
	slices.Sort(want)
	if got := versionIDs(merged); !slices.Equal(got, want) {
		t.Errorf("survivor versions = %v, want %v", got, want)
	}
	var privateFamily, privateMovement string
	if err := f.pool.QueryRow(f.ctx, `SELECT family_id, movement_id FROM exercises WHERE id = $1`, private.ID).Scan(&privateFamily, &privateMovement); err != nil {
		t.Fatal(err)
	}
	if privateFamily != first || privateMovement != pattern {
		t.Errorf("private version family=%s movement=%s, want %s on %s", privateFamily, privateMovement, first, pattern)
	}
	var retired bool
	if err := f.pool.QueryRow(f.ctx, `SELECT deleted_at IS NOT NULL FROM exercise_families WHERE id = $1`, second).Scan(&retired); err != nil {
		t.Fatal(err)
	}
	if !retired {
		t.Error("merged family is still live")
	}

	d := f.detail(t, w.ID)
	slot := slotByID(t, d, familySlot)
	if slot.SlotKind != "family" || slot.FamilyID == nil || *slot.FamilyID != first || *slot.MovementID != pattern {
		t.Errorf("family slot = %s family=%v movement=%v, want the survivor on the pattern", slot.SlotKind, slot.FamilyID, slot.MovementID)
	}
	if slot.DefaultExerciseID == nil || *slot.DefaultExerciseID != trap.ID {
		t.Errorf("family slot default = %v, want %s", slot.DefaultExerciseID, trap.ID)
	}
	relinkedFamilySlot(t, "movement slot", slotByID(t, d, movementSlot), first, pattern, trap.ID, []string{})
	// The original family slot on the survivor is untouched.
	f.assertFamilySlot(t, f.detail(t, f.workoutID))

	for id, wantStatus := range map[string]string{pendingID: "rejected", approvedID: "approved"} {
		var status string
		var note *string
		if err := f.pool.QueryRow(f.ctx, `SELECT status, review_note FROM catalog_suggestions WHERE id = $1`, id).Scan(&status, &note); err != nil {
			t.Fatal(err)
		}
		if status != wantStatus {
			t.Errorf("suggestion %s status = %s, want %s", id, status, wantStatus)
		}
		if wantStatus == "rejected" && (note == nil || !strings.Contains(*note, first)) {
			t.Errorf("rejected suggestion note = %v, want it to name %s", note, first)
		}
	}

	// A rename onto a taken name is still a conflict, not a merge.
	other := f.catalog(t, "Family Other "+f.suffix, &pattern, "barbell")
	_, err = f.families.AdminUpdate(f.ctx, *other.FamilyID, f.adminID, db.ExerciseFamilyUpdate{Name: &name})
	var conflict *db.ExerciseFamilyConflictError
	if !errors.As(err, &conflict) || conflict.FamilyID != first {
		t.Errorf("rename collision err = %v, want a conflict naming %s", err, first)
	}
}
