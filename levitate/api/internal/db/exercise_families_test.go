package db_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ADR 040 Task 1: exercise families, their store, and family slots carried
// through every workout read and copy path.

type familyFixture struct {
	pool                  *pgxpool.Pool
	ctx                   context.Context
	exercises             *db.ExerciseStore
	families              *db.ExerciseFamilyStore
	adminID, userID       string
	otherID               string
	movementID, movement2 string
	suffix                string
}

func newFamilyFixture(t *testing.T) *familyFixture {
	t.Helper()
	pool := testutil.Connect(t)
	ctx := context.Background()
	f := &familyFixture{
		pool: pool, ctx: ctx,
		exercises: db.NewExerciseStore(pool), families: db.NewExerciseFamilyStore(pool),
		adminID: testutil.User(t, pool), userID: testutil.User(t, pool), otherID: testutil.User(t, pool),
		suffix: uuid.NewString()[:8],
	}
	for _, mv := range []*string{&f.movementID, &f.movement2} {
		if err := pool.QueryRow(ctx, `INSERT INTO movements (name) VALUES ($1) RETURNING id`, "Family Hinge "+uuid.NewString()[:8]).Scan(mv); err != nil {
			t.Fatalf("movement: %v", err)
		}
	}
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM workouts WHERE created_by = ANY($1)`, []string{f.adminID, f.userID, f.otherID})
		pool.Exec(ctx, `DELETE FROM exercises WHERE movement_id = ANY($1) OR name ILIKE '%' || $2`, []string{f.movementID, f.movement2}, f.suffix)
		pool.Exec(ctx, `DELETE FROM exercise_families WHERE movement_id = ANY($1) OR name ILIKE '%' || $2`, []string{f.movementID, f.movement2}, f.suffix)
		pool.Exec(ctx, `DELETE FROM movements WHERE id = ANY($1)`, []string{f.movementID, f.movement2})
		pool.Exec(ctx, `DELETE FROM users WHERE id = ANY($1)`, []string{f.adminID, f.userID, f.otherID})
	})
	return f
}

func (f *familyFixture) catalog(t *testing.T, name string, movementID *string, weightType string) db.Exercise {
	t.Helper()
	e, err := f.exercises.AdminCreate(f.ctx, f.adminID, name, movementID, "Hinge", "set",
		nil, nil, str("weight"), &weightType, nil, nil, nil, "bilateral", nil, nil, nil, "", nil, "approved", nil)
	if err != nil {
		t.Fatalf("AdminCreate %s %s: %v", name, weightType, err)
	}
	return e
}

func (f *familyFixture) mine(t *testing.T, userID, name string, movementID *string, weightType string) db.Exercise {
	t.Helper()
	e, err := f.exercises.CreateMine(f.ctx, userID, name, movementID, "Hinge", "set",
		nil, nil, str("weight"), &weightType, nil, nil, nil, "bilateral", nil, nil, nil, "", nil)
	if err != nil {
		t.Fatalf("CreateMine %s %s: %v", name, weightType, err)
	}
	return e
}

func (f *familyFixture) familyMovement(t *testing.T, familyID string) *string {
	t.Helper()
	var mv *string
	if err := f.pool.QueryRow(f.ctx, `SELECT movement_id FROM exercise_families WHERE id = $1`, familyID).Scan(&mv); err != nil {
		t.Fatal(err)
	}
	return mv
}

func assertFamily(t *testing.T, what string, e db.Exercise, wantFamilyID string) {
	t.Helper()
	if e.FamilyID == nil {
		t.Fatalf("%s has no family", what)
	}
	if wantFamilyID != "" && *e.FamilyID != wantFamilyID {
		t.Errorf("%s family = %s, want %s", what, *e.FamilyID, wantFamilyID)
	}
}

func TestExerciseStore_WritesAssignFamilies(t *testing.T) {
	f := newFamilyFixture(t)
	name := "Family RDL " + f.suffix

	barbell := f.catalog(t, name, &f.movementID, "barbell")
	assertFamily(t, "catalog barbell", barbell, "")
	familyID := *barbell.FamilyID
	if barbell.FamilyName == nil || *barbell.FamilyName != name {
		t.Errorf("family_name = %v, want %q", barbell.FamilyName, name)
	}
	if mv := f.familyMovement(t, familyID); mv == nil || *mv != f.movementID {
		t.Errorf("family movement = %v, want %s", mv, f.movementID)
	}
	assertFamily(t, "catalog dumbbell", f.catalog(t, name, &f.movementID, "dumbbell"), familyID)

	// A private exercise named like a catalog one is the user's own
	// equipment version of it.
	assertFamily(t, "private kettlebell", f.mine(t, f.userID, " family rdl "+f.suffix, &f.movementID, "kettlebell"), familyID)

	// The same name on another movement is another exercise.
	other := f.catalog(t, name, &f.movement2, "trap_bar")
	assertFamily(t, "other movement", other, "")
	if *other.FamilyID == familyID {
		t.Error("an exercise on another movement joined the family")
	}

	// Private exercises without a catalog family share their creator's
	// private family, and nobody else's.
	own := f.mine(t, f.userID, "Own Hinge "+f.suffix, &f.movementID, "kettlebell")
	assertFamily(t, "own", own, "")
	assertFamily(t, "own dumbbell", f.mine(t, f.userID, "Own Hinge "+f.suffix, &f.movementID, "dumbbell"), *own.FamilyID)
	theirs := f.mine(t, f.otherID, "Own Hinge "+f.suffix, &f.movementID, "kettlebell")
	if *theirs.FamilyID == *own.FamilyID {
		t.Error("another user's private exercise joined this user's private family")
	}

	// Editing the movement moves the exercise to the family of its new name
	// and movement, so exercises.movement_id always equals the family's.
	moved, err := f.exercises.UpdateMine(f.ctx, own.ID, f.userID, own.Name, &f.movement2, "Hinge 2", "set",
		nil, nil, str("weight"), str("kettlebell"), nil, nil, nil, nil, nil, nil, nil, nil, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	assertFamily(t, "moved", moved, "")
	if *moved.FamilyID == *own.FamilyID {
		t.Error("UpdateMine kept the family after a movement change")
	}
	if mv := f.familyMovement(t, *moved.FamilyID); mv == nil || *mv != f.movement2 {
		t.Errorf("moved family movement = %v, want %s", mv, f.movement2)
	}

	patched, err := f.exercises.AdminPatch(f.ctx, other.ID, nil, nil, &f.movementID, nil, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	assertFamily(t, "patched", patched, familyID)

	// Approving a private exercise moves it into the catalog family.
	approved, err := f.exercises.AdminApprove(f.ctx, theirs.ID)
	if err != nil {
		t.Fatal(err)
	}
	assertFamily(t, "approved", approved, "")
	var custom bool
	var status string
	if err := f.pool.QueryRow(f.ctx, `SELECT is_custom, catalog_status FROM exercise_families WHERE id = $1`, *approved.FamilyID).Scan(&custom, &status); err != nil {
		t.Fatal(err)
	}
	if custom || status != "approved" {
		t.Errorf("approved exercise's family is_custom=%v status=%s, want an approved catalog family", custom, status)
	}

	clone, err := f.exercises.CloneToMine(f.ctx, barbell.ID, f.otherID)
	if err != nil {
		t.Fatal(err)
	}
	assertFamily(t, "clone", clone, "")
	if *clone.FamilyID == familyID {
		t.Error("a \"Copy of\" clone joined the source's family")
	}

	var mismatched int
	if err := f.pool.QueryRow(f.ctx, `
		SELECT count(*) FROM exercises e JOIN exercise_families fam ON fam.id = e.family_id
		WHERE e.movement_id IS DISTINCT FROM fam.movement_id
		  AND (e.movement_id = ANY($1) OR fam.movement_id = ANY($1))`,
		[]string{f.movementID, f.movement2}).Scan(&mismatched); err != nil {
		t.Fatal(err)
	}
	if mismatched != 0 {
		t.Errorf("%d exercises have a movement other than their family's", mismatched)
	}
}

func familyByID(families []db.ExerciseFamily, id string) *db.ExerciseFamily {
	for i := range families {
		if families[i].ID == id {
			return &families[i]
		}
	}
	return nil
}

func versionIDs(fam db.ExerciseFamily) []string {
	var ids []string
	for _, v := range fam.Versions {
		ids = append(ids, v.ExerciseID)
	}
	slices.Sort(ids)
	return ids
}

func TestExerciseFamilyStore_ListAndGetVisibility(t *testing.T) {
	f := newFamilyFixture(t)
	name := "Family Deadlift " + f.suffix
	barbell := f.catalog(t, name, &f.movementID, "barbell")
	familyID := *barbell.FamilyID
	mine := f.mine(t, f.userID, name, &f.movementID, "dumbbell")
	private := f.mine(t, f.userID, "Private Hinge "+f.suffix, &f.movementID, "kettlebell")
	elsewhere := f.catalog(t, "Elsewhere "+f.suffix, &f.movement2, "barbell")

	list, err := f.families.List(f.ctx, f.userID, &f.movementID)
	if err != nil {
		t.Fatal(err)
	}
	fam := familyByID(list, familyID)
	if fam == nil {
		t.Fatalf("catalog family missing from %+v", list)
	}
	if fam.Name != name || fam.MovementID == nil || *fam.MovementID != f.movementID || fam.IsCustom {
		t.Errorf("family = %+v, want the catalog family on the movement", fam)
	}
	want := []string{barbell.ID, mine.ID}
	slices.Sort(want)
	if got := versionIDs(*fam); !slices.Equal(got, want) {
		t.Errorf("owner sees versions %v, want %v", got, want)
	}
	for _, v := range fam.Versions {
		if v.ExerciseID == barbell.ID && v.EquipmentType != "barbell" {
			t.Errorf("barbell version equipment_type = %q", v.EquipmentType)
		}
	}
	if familyByID(list, *private.FamilyID) == nil {
		t.Error("owner does not see their private family")
	}
	if familyByID(list, *elsewhere.FamilyID) != nil {
		t.Error("movement filter returned a family on another movement")
	}

	// Another user sees the catalog family with only its approved version,
	// and not the private family.
	list, err = f.families.List(f.ctx, f.otherID, nil)
	if err != nil {
		t.Fatal(err)
	}
	fam = familyByID(list, familyID)
	if fam == nil || !slices.Equal(versionIDs(*fam), []string{barbell.ID}) {
		t.Errorf("other user sees %+v, want the catalog family with only its approved version", fam)
	}
	if familyByID(list, *private.FamilyID) != nil {
		t.Error("another user sees a private family")
	}
	if familyByID(list, *elsewhere.FamilyID) == nil {
		t.Error("unfiltered list is missing a family")
	}

	got, err := f.families.Get(f.ctx, *private.FamilyID, f.userID)
	if err != nil {
		t.Fatal(err)
	}
	if !got.IsCustom || !slices.Equal(versionIDs(got), []string{private.ID}) {
		t.Errorf("Get private family = %+v", got)
	}
	if _, err := f.families.Get(f.ctx, *private.FamilyID, f.otherID); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("Get another user's private family err = %v, want ErrNoRows", err)
	}
	if _, err := f.families.Get(f.ctx, uuid.NewString(), f.userID); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("Get unknown family err = %v, want ErrNoRows", err)
	}
}

func TestExerciseFamilyStore_AdminUpdate(t *testing.T) {
	f := newFamilyFixture(t)
	name := "Family Swing " + f.suffix
	barbell := f.catalog(t, name, &f.movementID, "barbell")
	familyID := *barbell.FamilyID
	mine := f.mine(t, f.userID, name, &f.movementID, "kettlebell")

	notes := "Hinge, don't squat."
	updated, err := f.families.AdminUpdate(f.ctx, familyID, f.adminID, db.ExerciseFamilyUpdate{Notes: &notes})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Name != name || updated.Notes == nil || *updated.Notes != notes || *updated.MovementID != f.movementID {
		t.Errorf("notes-only update = %+v, want name and movement kept", updated)
	}

	// A movement change and rename carry every version, private ones too.
	newName := "Family Kettlebell Swing " + f.suffix
	updated, err = f.families.AdminUpdate(f.ctx, familyID, f.adminID, db.ExerciseFamilyUpdate{Name: &newName, MovementID: &f.movement2})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Name != newName || updated.MovementID == nil || *updated.MovementID != f.movement2 || updated.Notes == nil || *updated.Notes != notes {
		t.Errorf("update = %+v, want renamed onto movement 2 with notes kept", updated)
	}
	if !slices.Equal(versionIDs(updated), []string{barbell.ID}) {
		t.Errorf("admin sees versions %v, want only the approved one", versionIDs(updated))
	}
	for _, id := range []string{barbell.ID, mine.ID} {
		var exName string
		var mv, fam *string
		if err := f.pool.QueryRow(f.ctx, `SELECT name, movement_id, family_id FROM exercises WHERE id = $1`, id).Scan(&exName, &mv, &fam); err != nil {
			t.Fatal(err)
		}
		if exName != newName || mv == nil || *mv != f.movement2 || fam == nil || *fam != familyID {
			t.Errorf("version %s = %q / %v / %v, want %q on movement 2 in the family", id, exName, mv, fam, newName)
		}
	}

	// Editing a moved version keeps it in its family.
	kept, err := f.exercises.UpdateMine(f.ctx, mine.ID, f.userID, newName, &f.movement2, "Hinge 2", "set",
		nil, nil, str("weight"), str("kettlebell"), nil, nil, nil, nil, nil, nil, nil, nil, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	assertFamily(t, "edited version", kept, familyID)

	// A collision with another catalog family names it.
	blocker := f.catalog(t, "Family Blocker "+f.suffix, &f.movementID, "barbell")
	_, err = f.families.AdminUpdate(f.ctx, familyID, f.adminID, db.ExerciseFamilyUpdate{
		Name: str(strings.ToUpper("Family Blocker " + f.suffix)), MovementID: &f.movementID,
	})
	var conflict *db.ExerciseFamilyConflictError
	if !errors.As(err, &conflict) || conflict.FamilyID != *blocker.FamilyID {
		t.Errorf("colliding update err = %v, want a conflict naming %s", err, *blocker.FamilyID)
	}

	if _, err := f.families.AdminUpdate(f.ctx, familyID, f.adminID, db.ExerciseFamilyUpdate{MovementID: str(uuid.NewString())}); !errors.Is(err, db.ErrFamilyMovementNotFound) {
		t.Errorf("unknown movement err = %v, want ErrFamilyMovementNotFound", err)
	}
	if _, err := f.families.AdminUpdate(f.ctx, uuid.NewString(), f.adminID, db.ExerciseFamilyUpdate{Notes: &notes}); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("unknown family err = %v, want ErrNoRows", err)
	}
}

// familySlotWorkout builds an adaptive workout holding one plain exercise and
// one family slot with two loaded sets, a default (dumbbell) and an
// exclusion (kettlebell).
type familySlotFixture struct {
	*familyFixture
	store                               *db.WorkoutStore
	workoutID, familyID                 string
	barbellID, dumbbellID, kettlebellID string
}

func familySlotWorkout(t *testing.T) familySlotFixture {
	t.Helper()
	ff := newFamilyFixture(t)
	f := familySlotFixture{familyFixture: ff, store: db.NewWorkoutStore(ff.pool)}
	name := "Family Slot RDL " + ff.suffix
	barbell := ff.catalog(t, name, &ff.movementID, "barbell")
	f.familyID, f.barbellID = *barbell.FamilyID, barbell.ID
	f.dumbbellID = ff.catalog(t, name, &ff.movementID, "dumbbell").ID
	f.kettlebellID = ff.catalog(t, name, &ff.movementID, "kettlebell").ID

	w, err := f.store.CreateWithOrigin(ff.ctx, ff.userID, "Family slot workout "+ff.suffix, "personalized", "youLead", "full", "ai", 60, 0, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	f.workoutID = w.ID
	if _, err := f.store.AddExerciseWithSection(ff.ctx, w.ID, ff.userID, nil, "Row", "Plain Row", "set", "main", nil,
		nil, nil, nil, nil, "bilateral", nil, nil, nil, nil, nil, nil, nil, nil, nil); err != nil {
		t.Fatalf("plain exercise: %v", err)
	}
	slot, err := f.store.AddExerciseWithSection(ff.ctx, w.ID, ff.userID, &ff.movementID, "Hinge", name, "set", "main", nil,
		nil, nil, nil, nil, "bilateral", nil, nil, nil, nil, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatalf("slot exercise: %v", err)
	}
	// The authoring API arrives in Task 2; set the slot columns directly.
	if _, err := ff.pool.Exec(ff.ctx,
		`UPDATE workout_exercises SET slot_kind='family', family_id=$2, default_exercise_id=$3 WHERE id=$1`,
		slot.ID, f.familyID, f.dumbbellID); err != nil {
		t.Fatal(err)
	}
	if _, err := ff.pool.Exec(ff.ctx,
		`INSERT INTO workout_exercise_exclusions (workout_exercise_id, exercise_id) VALUES ($1, $2)`, slot.ID, f.kettlebellID); err != nil {
		t.Fatal(err)
	}
	for i, loads := range [][]db.WorkoutExerciseSetLoad{slotLoads(135, 22.5), slotLoads(145, 25)} {
		var setID string
		if err := ff.pool.QueryRow(ff.ctx,
			`INSERT INTO workout_exercise_sets (workout_exercise_id, set_index, set_type, reps_lo, reps_hi)
			 VALUES ($1, $2, 'working', 8, 8) RETURNING id`, slot.ID, i).Scan(&setID); err != nil {
			t.Fatal(err)
		}
		for _, l := range loads {
			if _, err := ff.pool.Exec(ff.ctx,
				`INSERT INTO workout_exercise_set_loads (workout_exercise_set_id, equipment_type, target_weight, target_weight_unit)
				 VALUES ($1, $2, $3, $4)`, setID, l.EquipmentType, l.TargetWeight, l.TargetWeightUnit); err != nil {
				t.Fatal(err)
			}
		}
	}
	return f
}

func (f familySlotFixture) detail(t *testing.T, workoutID string) db.WorkoutDetail {
	t.Helper()
	d, err := f.store.GetWithExercises(f.ctx, workoutID, f.userID)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func (f familySlotFixture) slotID(t *testing.T, d db.WorkoutDetail) string {
	t.Helper()
	for _, e := range d.Exercises {
		if e.SlotKind == "family" {
			return e.ID
		}
	}
	t.Fatalf("no family slot in %+v", d.Exercises)
	return ""
}

func (f familySlotFixture) assertFamilySlot(t *testing.T, d db.WorkoutDetail, wantLoads ...[]db.WorkoutExerciseSetLoad) {
	t.Helper()
	if len(wantLoads) == 0 {
		wantLoads = [][]db.WorkoutExerciseSetLoad{slotLoads(135, 22.5), slotLoads(145, 25)}
	}
	var slot, plain *db.WorkoutExercise
	for i := range d.Exercises {
		switch d.Exercises[i].SlotKind {
		case "family":
			slot = &d.Exercises[i]
		case "exercise":
			plain = &d.Exercises[i]
		}
	}
	if slot == nil || plain == nil {
		t.Fatalf("exercises = %+v, want one family slot and one exercise", d.Exercises)
	}
	if plain.FamilyID != nil {
		t.Errorf("plain exercise family_id = %s, want none", *plain.FamilyID)
	}
	if slot.FamilyID == nil || *slot.FamilyID != f.familyID {
		t.Errorf("slot family_id = %v, want %s", slot.FamilyID, f.familyID)
	}
	if slot.DefaultExerciseID == nil || *slot.DefaultExerciseID != f.dumbbellID {
		t.Errorf("slot default = %v, want dumbbell %s", slot.DefaultExerciseID, f.dumbbellID)
	}
	if !slices.Equal(slot.ExcludedExerciseIDs, []string{f.kettlebellID}) {
		t.Errorf("slot exclusions = %v, want [%s]", slot.ExcludedExerciseIDs, f.kettlebellID)
	}
	if len(slot.Sets) != len(wantLoads) {
		t.Fatalf("slot sets = %d, want %d", len(slot.Sets), len(wantLoads))
	}
	for i, set := range slot.Sets {
		if !slices.Equal(set.Loads, wantLoads[i]) {
			t.Errorf("slot set %d loads = %+v, want %+v", i, set.Loads, wantLoads[i])
		}
	}
}

func TestWorkoutStore_FamilySlotReadsBack(t *testing.T) {
	f := familySlotWorkout(t)
	f.assertFamilySlot(t, f.detail(t, f.workoutID))
	admin, err := f.store.AdminGet(f.ctx, f.workoutID)
	if err != nil {
		t.Fatal(err)
	}
	f.assertFamilySlot(t, admin)
}

func TestWorkoutStore_UpdateCarriesFamilySlot(t *testing.T) {
	f := familySlotWorkout(t)
	current := f.detail(t, f.workoutID)
	updated, err := f.store.Update(f.ctx, f.workoutID, f.userID, current.Name, "youLead", "full", 60, 0, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if updated.ID == f.workoutID {
		t.Fatal("Update did not write a new version")
	}
	f.assertFamilySlot(t, f.detail(t, updated.ID))
}

func TestWorkoutStore_CloneCarriesFamilySlot(t *testing.T) {
	f := familySlotWorkout(t)
	clone, err := f.store.Clone(f.ctx, f.workoutID, f.userID)
	if err != nil {
		t.Fatal(err)
	}
	if clone.ID == f.workoutID {
		t.Fatal("Clone returned the source workout")
	}
	f.assertFamilySlot(t, clone)
	f.assertFamilySlot(t, f.detail(t, clone.ID))
}

func TestApplyAdaptiveAdjustment_CarriesFamilySlot(t *testing.T) {
	f := familySlotWorkout(t)
	var plainID string
	for _, e := range f.detail(t, f.workoutID).Exercises {
		if e.SlotKind == "exercise" {
			plainID = e.ID
		}
	}
	reps := 10
	v2, err := f.store.ApplyAdaptiveAdjustment(f.ctx, f.workoutID, f.userID, db.AdaptiveAdjustment{
		Reason:       "Row progressed.",
		ExerciseSets: map[string][]db.WorkoutExerciseSetInput{plainID: {{SetIndex: 0, RepsLo: &reps, RepsHi: &reps}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	d2 := f.detail(t, v2.ID)
	f.assertFamilySlot(t, d2)

	// An adjustment that rewrites the slot's own sets keeps its family and
	// the loads it is given.
	v3, err := f.store.ApplyAdaptiveAdjustment(f.ctx, v2.ID, f.userID, db.AdaptiveAdjustment{
		Reason:       "Deload.",
		ExerciseSets: map[string][]db.WorkoutExerciseSetInput{f.slotID(t, d2): {{SetIndex: 0, SetType: "working", RepsLo: &reps, RepsHi: &reps, Loads: slotLoads(135, 22.5)}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	f.assertFamilySlot(t, f.detail(t, v3.ID), slotLoads(135, 22.5))
}

func TestMovementStore_DeleteMovesExerciseFamilies(t *testing.T) {
	f := newFamilyFixture(t)
	movements := db.NewMovementStore(f.pool)
	name := "Family Merge " + f.suffix
	source := f.catalog(t, name, &f.movementID, "barbell")
	target := f.catalog(t, name, &f.movement2, "dumbbell")
	private := f.mine(t, f.userID, "Family Private "+f.suffix, &f.movementID, "kettlebell")

	preview, err := movements.DeletePreview(f.ctx, f.movementID)
	if err != nil {
		t.Fatal(err)
	}
	if err := movements.Delete(f.ctx, f.movementID, f.adminID, preview, &db.MovementDeleteResolution{ReassignTo: &f.movement2}); err != nil {
		t.Fatalf("Delete: %v", err)
	}

	// The source's catalog family collides with the target's, so it merges
	// into it; the private family just moves.
	var familyID, movementID *string
	if err := f.pool.QueryRow(f.ctx, `SELECT family_id, movement_id FROM exercises WHERE id = $1`, source.ID).Scan(&familyID, &movementID); err != nil {
		t.Fatal(err)
	}
	if familyID == nil || *familyID != *target.FamilyID || movementID == nil || *movementID != f.movement2 {
		t.Errorf("reassigned exercise family=%v movement=%v, want %s on %s", familyID, movementID, *target.FamilyID, f.movement2)
	}
	var retired bool
	if err := f.pool.QueryRow(f.ctx, `SELECT deleted_at IS NOT NULL FROM exercise_families WHERE id = $1`, *source.FamilyID).Scan(&retired); err != nil {
		t.Fatal(err)
	}
	if !retired {
		t.Error("merged source family is still live")
	}
	if mv := f.familyMovement(t, *private.FamilyID); mv == nil || *mv != f.movement2 {
		t.Errorf("private family movement = %v, want %s", mv, f.movement2)
	}

	// Cascading a movement leaves its families empty; they are retired so the
	// foreign key's SET NULL cannot collide with a movement-less family.
	f.catalog(t, name, nil, "kettlebell")
	preview, err = movements.DeletePreview(f.ctx, f.movement2)
	if err != nil {
		t.Fatal(err)
	}
	if err := movements.Delete(f.ctx, f.movement2, f.adminID, preview, &db.MovementDeleteResolution{Cascade: true}); err != nil {
		t.Fatalf("cascade Delete: %v", err)
	}
	var live int
	if err := f.pool.QueryRow(f.ctx, `SELECT count(*) FROM exercise_families WHERE id = ANY($1) AND deleted_at IS NULL`,
		[]string{*target.FamilyID, *private.FamilyID}).Scan(&live); err != nil {
		t.Fatal(err)
	}
	if live != 0 {
		t.Errorf("%d families of a cascaded movement are still live", live)
	}
}

// ADR 055: a family serves its own pose if set, else its movement's once
// reviewed (#3259), else none, and its exercises and movement serve the same
// resolution.
func TestPoseResolution(t *testing.T) {
	f := newFamilyFixture(t)
	movements := db.NewMovementStore(f.pool)
	barbell := f.catalog(t, "Pose Deadlift "+f.suffix, &f.movementID, "barbell")
	familyID := *barbell.FamilyID
	movementPose := testPoseJSON(t, func(p map[string]any) { setLoad("none")(p); p["trace"] = []any{"hip"} })
	familyPose := testPoseJSON(t, nil)

	check := func(what string, wantPose []byte, wantSource string) {
		t.Helper()
		assertPose := func(of string, got *db.Pose, gotSource *string) {
			t.Helper()
			if wantPose == nil {
				if got != nil || gotSource != nil {
					t.Errorf("%s: %s pose = %+v source %v, want none", what, of, got, gotSource)
				}
				return
			}
			want, err := db.ParsePose(wantPose)
			if err != nil {
				t.Fatal(err)
			}
			if got == nil || gotSource == nil || *gotSource != wantSource || !posesEqual(*got, *want) {
				t.Errorf("%s: %s pose = %+v source %v, want %+v from %s", what, of, got, gotSource, want, wantSource)
			}
		}
		fam, err := f.families.Get(f.ctx, familyID, f.userID)
		if err != nil {
			t.Fatal(err)
		}
		assertPose("family", fam.Pose, fam.PoseSource)
		list, err := f.families.List(f.ctx, f.userID, &f.movementID)
		if err != nil {
			t.Fatal(err)
		}
		if listed := familyByID(list, familyID); listed == nil {
			t.Fatalf("%s: family missing from list", what)
		} else {
			assertPose("listed family", listed.Pose, listed.PoseSource)
		}
		ex, err := f.exercises.GetByID(f.ctx, barbell.ID)
		if err != nil {
			t.Fatal(err)
		}
		assertPose("exercise", ex.Pose, ex.PoseSource)
	}
	checkMovement := func(what string, wantPose bool) {
		t.Helper()
		mv, err := movements.GetByID(f.ctx, f.movementID)
		if err != nil {
			t.Fatal(err)
		}
		if wantPose != (mv.Pose != nil) || wantPose != (mv.PoseSource != nil && *mv.PoseSource == "movement") {
			t.Errorf("%s: movement pose = %+v source %v, want pose %v", what, mv.Pose, mv.PoseSource, wantPose)
		}
		if wantPose && (mv.Pose.Load != "none" || len(mv.Pose.Trace) != 1) {
			t.Errorf("%s: movement pose = %+v, want the movement's own", what, mv.Pose)
		}
	}

	check("neither", nil, "")
	checkMovement("neither", false)

	// #3259: a new family has no verdict yet, so it shows nothing, not its
	// movement's pose; reviewed, it inherits.
	if _, err := f.pool.Exec(f.ctx, `UPDATE movements SET pose = $2 WHERE id = $1`, f.movementID, movementPose); err != nil {
		t.Fatal(err)
	}
	check("movement only, family unreviewed", nil, "")
	checkMovement("movement only, family unreviewed", true)
	if _, err := f.pool.Exec(f.ctx, `UPDATE exercise_families SET pose_status = 'reviewed' WHERE id = $1`, familyID); err != nil {
		t.Fatal(err)
	}
	check("movement only", movementPose, "movement")
	checkMovement("movement only", true)

	if _, err := f.pool.Exec(f.ctx, `UPDATE exercise_families SET pose = $2 WHERE id = $1`, familyID, familyPose); err != nil {
		t.Fatal(err)
	}
	check("family and movement", familyPose, "family")
	checkMovement("family and movement", true)

	if _, err := f.pool.Exec(f.ctx, `UPDATE movements SET pose = NULL WHERE id = $1`, f.movementID); err != nil {
		t.Fatal(err)
	}
	check("family only", familyPose, "family")
	checkMovement("family only", false)

	// #3134: a family marked none shows nothing, not its movement's pose.
	if _, err := f.pool.Exec(f.ctx, `UPDATE movements SET pose = $2 WHERE id = $1`, f.movementID, movementPose); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(f.ctx, `UPDATE exercise_families SET pose = NULL, pose_status = 'none' WHERE id = $1`, familyID); err != nil {
		t.Fatal(err)
	}
	check("family none under a posed movement", nil, "")
	checkMovement("family none under a posed movement", true)

	// A movement marked none serves nothing, to itself or a family inheriting it.
	if _, err := f.pool.Exec(f.ctx, `UPDATE exercise_families SET pose_status = 'reviewed' WHERE id = $1`, familyID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(f.ctx, `UPDATE movements SET pose = NULL, pose_status = 'none' WHERE id = $1`, f.movementID); err != nil {
		t.Fatal(err)
	}
	check("movement none", nil, "")
	checkMovement("movement none", false)

	// A family's own pose still shows under a none movement.
	if _, err := f.pool.Exec(f.ctx, `UPDATE exercise_families SET pose = $2, pose_status = 'reviewed' WHERE id = $1`, familyID, familyPose); err != nil {
		t.Fatal(err)
	}
	check("own pose under a none movement", familyPose, "family")

	// None means no pose: the database refuses both together.
	if _, err := f.pool.Exec(f.ctx, `UPDATE exercise_families SET pose_status = 'none' WHERE id = $1`, familyID); err == nil {
		t.Error("a family with a pose was marked none")
	}
	if _, err := f.pool.Exec(f.ctx, `UPDATE movements SET pose = $2 WHERE id = $1`, f.movementID, movementPose); err == nil {
		t.Error("a none movement was given a pose")
	}
}

// #3133/#3134: a custom family serves its own pose or nothing; it never
// inherits its movement's.
func TestPoseResolution_CustomFamilyNeverInherits(t *testing.T) {
	f := newFamilyFixture(t)
	mine := f.mine(t, f.userID, "My Pose Pull "+f.suffix, &f.movementID, "barbell")
	familyID := *mine.FamilyID
	if _, err := f.pool.Exec(f.ctx, `UPDATE movements SET pose = $2 WHERE id = $1`, f.movementID, testPoseJSON(t, nil)); err != nil {
		t.Fatal(err)
	}
	fam, err := f.families.Get(f.ctx, familyID, f.userID)
	if err != nil {
		t.Fatal(err)
	}
	if !fam.IsCustom || fam.Pose != nil || fam.PoseSource != nil {
		t.Errorf("custom family pose = %+v source %v, want none", fam.Pose, fam.PoseSource)
	}
	ex, err := f.exercises.GetByID(f.ctx, mine.ID)
	if err != nil {
		t.Fatal(err)
	}
	if ex.Pose != nil || ex.PoseSource != nil {
		t.Errorf("custom exercise pose = %+v source %v, want none", ex.Pose, ex.PoseSource)
	}

	if _, err := f.pool.Exec(f.ctx, `UPDATE exercise_families SET pose = $2 WHERE id = $1`, familyID, testPoseJSON(t, setLoad("dumbbells"))); err != nil {
		t.Fatal(err)
	}
	ex, err = f.exercises.GetByID(f.ctx, mine.ID)
	if err != nil {
		t.Fatal(err)
	}
	if ex.Pose == nil || ex.PoseSource == nil || *ex.PoseSource != "family" || ex.Pose.Load != "dumbbells" {
		t.Errorf("custom exercise pose = %+v source %v, want its family's own", ex.Pose, ex.PoseSource)
	}
}

// TestWorkoutExercisePose: a workout row serves its figure — a family slot's
// family pose, a plain exercise's catalog family pose, else the movement's
// once the family is reviewed (#3259).
func TestWorkoutExercisePose(t *testing.T) {
	f := familySlotWorkout(t)
	name := "Family Slot RDL " + f.suffix
	if _, err := f.store.AddExerciseWithSection(f.ctx, f.workoutID, f.userID, &f.movementID, "Hinge", name, "set", "main", nil,
		nil, nil, str("weight"), str("barbell"), "bilateral", nil, nil, nil, nil, nil, nil, nil, nil, nil); err != nil {
		t.Fatalf("exercise row: %v", err)
	}
	movementPose := testPoseJSON(t, func(p map[string]any) { setLoad("none")(p); p["trace"] = []any{"hip"} })
	familyPose := testPoseJSON(t, nil)

	check := func(what string, slotPose, exercisePose []byte) {
		t.Helper()
		want := map[string][]byte{"family": slotPose, "exercise": exercisePose}
		for _, e := range f.detail(t, f.workoutID).Exercises {
			kind := e.SlotKind
			if e.MovementID == nil {
				kind = "no movement"
			}
			wantRaw := want[kind]
			if wantRaw == nil {
				if e.Pose != nil {
					t.Errorf("%s: %s row pose = %+v, want none", what, kind, e.Pose)
				}
				if e.Options != nil {
					for _, o := range *e.Options {
						if o.Pose != nil {
							t.Errorf("%s: option %s pose = %+v, want none", what, o.ExerciseID, o.Pose)
						}
					}
				}
				continue
			}
			wantPose, err := db.ParsePose(wantRaw)
			if err != nil {
				t.Fatal(err)
			}
			if e.Pose == nil || !posesEqual(*e.Pose, *wantPose) {
				t.Errorf("%s: %s row pose = %+v, want %+v", what, kind, e.Pose, wantPose)
			}
			if e.Options == nil {
				continue
			}
			// A family slot's options all carry its figure; no movement fields, so no movement pose.
			for _, o := range *e.Options {
				if o.Pose == nil || !posesEqual(*o.Pose, *wantPose) || o.MovementPose != nil {
					t.Errorf("%s: option %s pose = %+v movement pose %+v, want %+v", what, o.ExerciseID, o.Pose, o.MovementPose, wantPose)
				}
			}
		}
	}

	check("neither", nil, nil)
	if _, err := f.pool.Exec(f.ctx, `UPDATE movements SET pose = $2 WHERE id = $1`, f.movementID, movementPose); err != nil {
		t.Fatal(err)
	}
	check("movement only, family unreviewed", nil, nil)
	if _, err := f.pool.Exec(f.ctx, `UPDATE exercise_families SET pose_status = 'reviewed' WHERE id = $1`, f.familyID); err != nil {
		t.Fatal(err)
	}
	check("movement only", movementPose, movementPose)
	if _, err := f.pool.Exec(f.ctx, `UPDATE exercise_families SET pose = $2 WHERE id = $1`, f.familyID, familyPose); err != nil {
		t.Fatal(err)
	}
	check("family and movement", familyPose, familyPose)

	// #3134: a family marked none shows nothing on the slot, its options or a
	// row of one of its exercises, though its movement is posed.
	if _, err := f.pool.Exec(f.ctx, `UPDATE exercise_families SET pose = NULL, pose_status = 'none' WHERE id = $1`, f.familyID); err != nil {
		t.Fatal(err)
	}
	check("family none", nil, nil)
}

// TestPoseResolution_CustomFamily: a custom family serves its own pose or
// none, never its movement's, on the family, its exercises, slot options,
// workout rows and the admin entry; a custom exercise in a catalog family
// keeps the catalog family's.
func TestPoseResolution_CustomFamily(t *testing.T) {
	f := newFamilyFixture(t)
	workouts := db.NewWorkoutStore(f.pool)
	poses := db.NewPoseStore(f.pool)
	catalogEx := f.catalog(t, "Pose Catalog RDL "+f.suffix, &f.movementID, "barbell")
	equipmentEx := f.mine(t, f.userID, "Pose Catalog RDL "+f.suffix, &f.movementID, "kettlebell")
	customName := "Pose Own Hinge " + f.suffix
	customEx := f.mine(t, f.userID, customName, &f.movementID, "kettlebell")
	customID := *customEx.FamilyID
	// Another user's personal exercise named like a free-text row must not
	// change that row's figure.
	theirName := "Pose Their Hinge " + f.suffix
	theirEx := f.mine(t, f.otherID, theirName, &f.movementID, "kettlebell")
	if fam, err := f.families.Get(f.ctx, customID, f.userID); err != nil || !fam.IsCustom {
		t.Fatalf("custom family = %+v, %v; want a custom family", fam, err)
	}
	if *equipmentEx.FamilyID != *catalogEx.FamilyID {
		t.Fatal("the private equipment version did not join the catalog family")
	}

	w, err := workouts.CreateWithOrigin(f.ctx, f.userID, "Custom pose workout "+f.suffix, "personalized", "youLead", "full", "ai", 60, 0, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	slot, err := workouts.AddExerciseWithSection(f.ctx, w.ID, f.userID, &f.movementID, "Hinge", "Hinge slot", "set", "main", nil,
		nil, nil, nil, nil, "bilateral", nil, nil, nil, nil, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(f.ctx, `UPDATE workout_exercises SET slot_kind = 'movement' WHERE id = $1`, slot.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := workouts.AddExerciseWithSection(f.ctx, w.ID, f.userID, &f.movementID, "Hinge", customName, "set", "main", nil,
		nil, nil, str("weight"), str("kettlebell"), "bilateral", nil, nil, nil, nil, nil, nil, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := workouts.AddExerciseWithSection(f.ctx, w.ID, f.userID, &f.movementID, "Hinge", theirName, "set", "main", nil,
		nil, nil, str("weight"), str("kettlebell"), "bilateral", nil, nil, nil, nil, nil, nil, nil, nil, nil); err != nil {
		t.Fatal(err)
	}

	movementPose := testPoseJSON(t, func(p map[string]any) { setLoad("none")(p); p["trace"] = []any{"hip"} })
	familyPose := testPoseJSON(t, nil)
	parse := func(raw []byte) *db.Pose {
		if raw == nil {
			return nil
		}
		p, err := db.ParsePose(raw)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	samePose := func(got, want *db.Pose) bool {
		return (got == nil) == (want == nil) && (got == nil || posesEqual(*got, *want))
	}
	sameSource := func(got *string, want string) bool {
		return (got == nil && want == "") || (got != nil && *got == want)
	}

	check := func(what string, wantRaw []byte, wantSource string) {
		t.Helper()
		want := parse(wantRaw)
		fam, err := f.families.Get(f.ctx, customID, f.userID)
		if err != nil {
			t.Fatal(err)
		}
		if !samePose(fam.Pose, want) || !sameSource(fam.PoseSource, wantSource) {
			t.Errorf("%s: family pose = %+v source %v, want %+v from %q", what, fam.Pose, fam.PoseSource, want, wantSource)
		}
		list, err := f.families.List(f.ctx, f.userID, &f.movementID)
		if err != nil {
			t.Fatal(err)
		}
		if listed := familyByID(list, customID); listed == nil {
			t.Fatalf("%s: custom family missing from list", what)
		} else if !samePose(listed.Pose, want) || !sameSource(listed.PoseSource, wantSource) {
			t.Errorf("%s: listed family pose = %+v source %v, want %+v from %q", what, listed.Pose, listed.PoseSource, want, wantSource)
		}
		ex, err := f.exercises.GetByID(f.ctx, customEx.ID)
		if err != nil {
			t.Fatal(err)
		}
		if !samePose(ex.Pose, want) || !sameSource(ex.PoseSource, wantSource) {
			t.Errorf("%s: exercise pose = %+v source %v, want %+v from %q", what, ex.Pose, ex.PoseSource, want, wantSource)
		}
		entry, err := poses.Get(f.ctx, "family", customID)
		if err != nil {
			t.Fatal(err)
		}
		if entry.Inherits || !samePose(entry.ResolvedPose, want) {
			t.Errorf("%s: admin entry inherits=%v resolved %+v, want inherits=false resolved %+v", what, entry.Inherits, entry.ResolvedPose, want)
		}

		mvPose := parse(movementPose)
		detail, err := workouts.GetWithExercises(f.ctx, w.ID, f.userID)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range detail.Exercises {
			if e.SlotKind == "exercise" && e.ExerciseName == theirName {
				if !samePose(e.Pose, mvPose) {
					t.Errorf("%s: row named like another user's exercise pose = %+v, want the movement's", what, e.Pose)
				}
				continue
			}
			if e.SlotKind == "exercise" {
				if !samePose(e.Pose, want) {
					t.Errorf("%s: workout row pose = %+v, want %+v", what, e.Pose, want)
				}
				continue
			}
			if e.Options == nil {
				t.Fatalf("%s: movement slot has no options", what)
			}
			seen := 0
			for _, o := range *e.Options {
				wantOption := mvPose
				if o.ExerciseID == customEx.ID {
					wantOption = want
				} else if o.ExerciseID != catalogEx.ID && o.ExerciseID != equipmentEx.ID {
					continue
				}
				seen++
				if !samePose(o.Pose, wantOption) {
					t.Errorf("%s: option %s pose = %+v, want %+v", what, o.Name, o.Pose, wantOption)
				}
			}
			if seen != 3 {
				t.Errorf("%s: %d of 3 options listed", what, seen)
			}
		}
	}

	if _, err := f.pool.Exec(f.ctx, `UPDATE movements SET pose = $2 WHERE id = $1`, f.movementID, movementPose); err != nil {
		t.Fatal(err)
	}
	// Reviewed, the catalog family inherits (#3259); the custom one still does not.
	if _, err := f.pool.Exec(f.ctx, `UPDATE exercise_families SET pose_status = 'reviewed' WHERE id = ANY($1)`,
		[]string{*catalogEx.FamilyID, customID}); err != nil {
		t.Fatal(err)
	}
	check("movement only", nil, "")
	for _, id := range []string{catalogEx.ID, equipmentEx.ID} {
		ex, err := f.exercises.GetByID(f.ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if !samePose(ex.Pose, parse(movementPose)) || !sameSource(ex.PoseSource, "movement") {
			t.Errorf("catalog family exercise %s pose = %+v source %v, want the movement's", ex.Name, ex.Pose, ex.PoseSource)
		}
	}

	if _, err := f.pool.Exec(f.ctx, `UPDATE exercise_families SET pose = $2 WHERE id = ANY($1)`, []string{customID, *theirEx.FamilyID}, familyPose); err != nil {
		t.Fatal(err)
	}
	check("own pose", familyPose, "family")
}

func posesEqual(a, b db.Pose) bool {
	if a.V != b.V || a.Load != b.Load || a.Yaw != b.Yaw || !slices.Equal(a.Trace, b.Trace) || !slices.Equal(a.Bench, b.Bench) {
		return false
	}
	for i := range a.Frames {
		if len(a.Frames[i]) != len(b.Frames[i]) {
			return false
		}
		for j, xy := range a.Frames[i] {
			if b.Frames[i][j] != xy {
				return false
			}
		}
	}
	return true
}

// Relinking an exercise to another movement used to give it a new, blank
// family and strand the old one with its figure and aliases. A family with
// one member now moves with it; a shared family still splits (see
// TestExerciseStore_WritesAssignFamilies).
func TestExerciseStore_MovementChangeKeepsSoleMemberFamily(t *testing.T) {
	f := newFamilyFixture(t)
	solo := f.catalog(t, "Family Solo "+f.suffix, &f.movementID, "barbell")
	assertFamily(t, "solo", solo, "")

	// A workout slot on the family: it must follow the family's movement.
	workouts := db.NewWorkoutStore(f.pool)
	w, err := workouts.CreateWithOrigin(f.ctx, f.userID, "Family solo workout "+f.suffix, "personalized", "youLead", "full", "ai", 60, 0, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	slot, err := workouts.AddExerciseWithSection(f.ctx, w.ID, f.userID, &f.movementID, "Hinge", solo.Name, "set", "main", nil,
		nil, nil, nil, nil, "bilateral", nil, nil, nil, nil, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatalf("slot exercise: %v", err)
	}
	if _, err := f.pool.Exec(f.ctx,
		`UPDATE workout_exercises SET slot_kind='family', family_id=$2 WHERE id=$1`, slot.ID, *solo.FamilyID); err != nil {
		t.Fatal(err)
	}

	moved, err := f.exercises.AdminPatch(f.ctx, solo.ID, nil, nil, &f.movement2, nil, nil, nil, nil)
	if err != nil {
		t.Fatalf("AdminPatch: %v", err)
	}
	assertFamily(t, "moved solo", moved, *solo.FamilyID)
	if mv := f.familyMovement(t, *solo.FamilyID); mv == nil || *mv != f.movement2 {
		t.Errorf("family movement = %v, want %s", mv, f.movement2)
	}
	var slotMovement *string
	var slotMovementName, wantMovementName string
	if err := f.pool.QueryRow(f.ctx,
		`SELECT we.movement_id, we.movement_name, (SELECT name FROM movements WHERE id = $2)
		 FROM workout_exercises we WHERE we.id = $1`, slot.ID, f.movement2,
	).Scan(&slotMovement, &slotMovementName, &wantMovementName); err != nil {
		t.Fatal(err)
	}
	if slotMovement == nil || *slotMovement != f.movement2 || slotMovementName != wantMovementName {
		t.Errorf("family slot movement = %v %q, want %s %q", slotMovement, slotMovementName, f.movement2, wantMovementName)
	}

	mine := f.mine(t, f.userID, "Family Solo Mine "+f.suffix, &f.movementID, "kettlebell")
	movedMine, err := f.exercises.UpdateMine(f.ctx, mine.ID, f.userID, mine.Name, &f.movement2, "Hinge 2", "set",
		nil, nil, str("weight"), str("kettlebell"), nil, nil, nil, nil, nil, nil, nil, nil, "", nil)
	if err != nil {
		t.Fatalf("UpdateMine: %v", err)
	}
	assertFamily(t, "moved private solo", movedMine, *mine.FamilyID)
	if mv := f.familyMovement(t, *mine.FamilyID); mv == nil || *mv != f.movement2 {
		t.Errorf("private family movement = %v, want %s", mv, f.movement2)
	}
}

// Catalog reads hide every exercise under a trashed movement, so linking an
// exercise to one makes it vanish. On 2026-12-07 stale catalog suggestions did
// that to 27 production exercises.
func TestExerciseStore_RejectsMoveToTrashedMovement(t *testing.T) {
	f := newFamilyFixture(t)
	stays := f.catalog(t, "Family Stays "+f.suffix, &f.movement2, "barbell")
	mover := f.catalog(t, "Family Mover "+f.suffix, &f.movementID, "barbell")
	if _, err := f.pool.Exec(f.ctx, `UPDATE movements SET deleted_at = now() WHERE id = $1`, f.movement2); err != nil {
		t.Fatal(err)
	}

	if _, err := f.exercises.AdminPatch(f.ctx, mover.ID, nil, nil, &f.movement2, nil, nil, nil, nil); !errors.Is(err, db.ErrExerciseMovementInTrash) {
		t.Fatalf("AdminPatch onto a trashed movement: err = %v, want ErrExerciseMovementInTrash", err)
	}
	var movementID, familyID *string
	if err := f.pool.QueryRow(f.ctx, `SELECT movement_id, family_id FROM exercises WHERE id = $1`, mover.ID).Scan(&movementID, &familyID); err != nil {
		t.Fatal(err)
	}
	if movementID == nil || *movementID != f.movementID || familyID == nil || *familyID != *mover.FamilyID {
		t.Errorf("rejected move changed the exercise: movement=%v family=%v", movementID, familyID)
	}

	// An exercise already under the trashed movement can still be edited.
	if _, err := f.exercises.AdminPatch(f.ctx, stays.ID, nil, nil, nil, nil, str("timer"), nil, nil); err != nil {
		t.Errorf("AdminPatch of an exercise already under a trashed movement: %v", err)
	}
}
