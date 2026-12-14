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
	"github.com/jackc/pgx/v5/pgxpool"
)

// ADR 039 Task 1: movement slots carry slot_kind, default_exercise_id,
// exclusions and per-equipment set loads through every read and copy path.

type movementSlotFixture struct {
	pool                             *pgxpool.Pool
	store                            *db.WorkoutStore
	ctx                              context.Context
	userID, workoutID                string
	movementID                       string
	barbellID, dumbbellID, machineID string
}

func slotLoads(barbell, dumbbell float64) []db.WorkoutExerciseSetLoad {
	return []db.WorkoutExerciseSetLoad{
		{EquipmentType: "barbell", TargetWeight: barbell, TargetWeightUnit: "lb"},
		{EquipmentType: "dumbbell", TargetWeight: dumbbell, TargetWeightUnit: "kg"},
	}
}

// movementSlotWorkout builds an adaptive workout holding one plain exercise
// and one Bench Press slot with two loaded sets, a default (dumbbell) and an
// exclusion (machine).
func movementSlotWorkout(t *testing.T) movementSlotFixture {
	t.Helper()
	pool := testutil.Connect(t)
	ctx := context.Background()
	f := movementSlotFixture{pool: pool, store: db.NewWorkoutStore(pool), ctx: ctx, userID: testutil.User(t, pool)}
	suffix := uuid.NewString()[:8]
	movementName := "Slot Bench " + suffix
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM workouts WHERE created_by=$1`, f.userID)
		pool.Exec(ctx, `DELETE FROM exercises WHERE movement_id=$1`, f.movementID)
		pool.Exec(ctx, `DELETE FROM movements WHERE id=$1`, f.movementID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, f.userID)
	})
	if err := pool.QueryRow(ctx, `INSERT INTO movements (name) VALUES ($1) RETURNING id`, movementName).Scan(&f.movementID); err != nil {
		t.Fatalf("movement: %v", err)
	}
	for _, ex := range []struct {
		id                      *string
		name, resistance, wtype string
	}{
		{&f.barbellID, "Barbell " + movementName, "weight", "barbell"},
		{&f.dumbbellID, "Dumbbell " + movementName, "weight", "dumbbell"},
		{&f.machineID, "Machine " + movementName, "machine", "plate_loaded"},
	} {
		if err := pool.QueryRow(ctx,
			`INSERT INTO exercises (name, movement_id, movement_name, resistance_type, weight_type)
			 VALUES ($1, $2, $3, $4, $5) RETURNING id`,
			ex.name, f.movementID, movementName, ex.resistance, ex.wtype,
		).Scan(ex.id); err != nil {
			t.Fatalf("exercise %s: %v", ex.name, err)
		}
	}

	w, err := f.store.CreateWithOrigin(ctx, f.userID, "Slot workout "+suffix, "personalized", "youLead", "full", "ai", 60, 0, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	f.workoutID = w.ID
	if _, err := f.store.AddExerciseWithSection(ctx, w.ID, f.userID, nil, "Row", "Plain Row", "set", "main", nil,
		nil, nil, nil, nil, "bilateral", nil, nil, nil, nil, nil, nil, nil, nil, nil); err != nil {
		t.Fatalf("plain exercise: %v", err)
	}
	slot, err := f.store.AddExerciseWithSection(ctx, w.ID, f.userID, &f.movementID, movementName, movementName, "set", "main", nil,
		nil, nil, nil, nil, "bilateral", nil, nil, nil, nil, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatalf("slot exercise: %v", err)
	}
	if slot.SlotKind != "exercise" {
		t.Errorf("new exercise slot_kind = %q, want the default exercise", slot.SlotKind)
	}
	// The authoring API arrives in Task 2; set the slot columns directly.
	if _, err := pool.Exec(ctx,
		`UPDATE workout_exercises SET slot_kind='movement', default_exercise_id=$2 WHERE id=$1`, slot.ID, f.dumbbellID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO workout_exercise_exclusions (workout_exercise_id, exercise_id) VALUES ($1, $2)`, slot.ID, f.machineID); err != nil {
		t.Fatal(err)
	}

	reps := 8
	written, err := f.store.SetExerciseSets(ctx, slot.ID, w.ID, f.userID, []db.WorkoutExerciseSetInput{
		{SetIndex: 0, SetType: "working", RepsLo: &reps, RepsHi: &reps, Loads: slotLoads(135, 22.5)},
		{SetIndex: 1, SetType: "working", RepsLo: &reps, RepsHi: &reps, Loads: slotLoads(145, 25)},
	})
	if err != nil {
		t.Fatalf("SetExerciseSets: %v", err)
	}
	if len(written) != 2 || !slices.Equal(written[1].Loads, slotLoads(145, 25)) {
		t.Fatalf("SetExerciseSets returned %+v, want two sets carrying their loads", written)
	}
	return f
}

func (f movementSlotFixture) detail(t *testing.T, workoutID string) db.WorkoutDetail {
	t.Helper()
	d, err := f.store.GetWithExercises(f.ctx, workoutID, f.userID)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// assertMovementSlot checks every slot field, and that the plain exercise
// reads back as an exercise with no slot data.
func (f movementSlotFixture) assertMovementSlot(t *testing.T, d db.WorkoutDetail, wantLoads ...[]db.WorkoutExerciseSetLoad) {
	t.Helper()
	if len(wantLoads) == 0 {
		wantLoads = [][]db.WorkoutExerciseSetLoad{slotLoads(135, 22.5), slotLoads(145, 25)}
	}
	var slot, plain *db.WorkoutExercise
	for i := range d.Exercises {
		switch d.Exercises[i].SlotKind {
		case "movement":
			slot = &d.Exercises[i]
		case "exercise":
			plain = &d.Exercises[i]
		}
	}
	if slot == nil || plain == nil {
		t.Fatalf("exercises = %+v, want one movement slot and one exercise", d.Exercises)
	}
	if plain.ExerciseName != "Plain Row" || plain.DefaultExerciseID != nil || len(plain.ExcludedExerciseIDs) != 0 {
		t.Errorf("plain exercise = %q default=%v exclusions=%v, want Plain Row with no slot data",
			plain.ExerciseName, plain.DefaultExerciseID, plain.ExcludedExerciseIDs)
	}
	if slot.MovementID == nil || *slot.MovementID != f.movementID {
		t.Errorf("slot movement = %v, want %s", slot.MovementID, f.movementID)
	}
	if slot.CatalogExerciseID != nil {
		t.Errorf("slot catalog_exercise_id = %s, want none", *slot.CatalogExerciseID)
	}
	if slot.DefaultExerciseID == nil || *slot.DefaultExerciseID != f.dumbbellID {
		t.Errorf("slot default = %v, want dumbbell %s", slot.DefaultExerciseID, f.dumbbellID)
	}
	if !slices.Equal(slot.ExcludedExerciseIDs, []string{f.machineID}) {
		t.Errorf("slot exclusions = %v, want [%s]", slot.ExcludedExerciseIDs, f.machineID)
	}
	if len(slot.Sets) != len(wantLoads) {
		t.Fatalf("slot sets = %d, want %d", len(slot.Sets), len(wantLoads))
	}
	for i, set := range slot.Sets {
		if !slices.Equal(set.Loads, wantLoads[i]) {
			t.Errorf("slot set %d loads = %+v, want %+v", i, set.Loads, wantLoads[i])
		}
		if set.TargetWeight != nil {
			t.Errorf("slot set %d target_weight = %v, want none", i, *set.TargetWeight)
		}
	}
}

func TestWorkoutStore_MovementSlotReadsBack(t *testing.T) {
	f := movementSlotWorkout(t)
	f.assertMovementSlot(t, f.detail(t, f.workoutID))

	admin, err := f.store.AdminGet(f.ctx, f.workoutID)
	if err != nil {
		t.Fatal(err)
	}
	f.assertMovementSlot(t, admin)

	// Read-only views name the default and the hidden exercises.
	for _, e := range admin.Exercises {
		switch e.SlotKind {
		case "movement":
			if e.DefaultExerciseName == nil || !strings.HasPrefix(*e.DefaultExerciseName, "Dumbbell ") {
				t.Errorf("slot default name = %v, want the dumbbell exercise", e.DefaultExerciseName)
			}
			if len(e.ExcludedExercises) != 1 || e.ExcludedExercises[0].ExerciseID != f.machineID ||
				!strings.HasPrefix(e.ExcludedExercises[0].Name, "Machine ") {
				t.Errorf("slot excluded = %+v, want the machine exercise by name", e.ExcludedExercises)
			}
		default:
			if e.DefaultExerciseName != nil || e.ExcludedExercises != nil {
				t.Errorf("plain exercise carries slot names: %v %+v", e.DefaultExerciseName, e.ExcludedExercises)
			}
		}
	}
}

func TestWorkoutStore_ExistingExercisesReadBackAsExercise(t *testing.T) {
	f := movementSlotWorkout(t)
	var id string
	// A row written without slot_kind, as every row before the migration was.
	if err := f.pool.QueryRow(f.ctx,
		`INSERT INTO workout_exercises (workout_id, exercise_name, section, section_id, sort_order)
		 SELECT $1, 'Legacy Curl', 'main', id, 9 FROM workout_sections WHERE workout_id=$1 AND lower(name)='main'
		 RETURNING id`, f.workoutID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	for _, e := range f.detail(t, f.workoutID).Exercises {
		if e.ID == id && (e.SlotKind != "exercise" || e.DefaultExerciseID != nil || e.ExcludedExerciseIDs == nil) {
			t.Errorf("legacy row slot_kind=%q default=%v exclusions=%v, want exercise, none, []", e.SlotKind, e.DefaultExerciseID, e.ExcludedExerciseIDs)
		}
	}
}

func TestWorkoutStore_UpdateCarriesMovementSlot(t *testing.T) {
	f := movementSlotWorkout(t)
	current := f.detail(t, f.workoutID)
	updated, err := f.store.Update(f.ctx, f.workoutID, f.userID, current.Name, "youLead", "full", 60, 0, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if updated.ID == f.workoutID {
		t.Fatal("Update did not write a new version")
	}
	f.assertMovementSlot(t, f.detail(t, updated.ID))
}

func TestWorkoutStore_CloneCarriesMovementSlot(t *testing.T) {
	f := movementSlotWorkout(t)
	clone, err := f.store.Clone(f.ctx, f.workoutID, f.userID)
	if err != nil {
		t.Fatal(err)
	}
	if clone.ID == f.workoutID {
		t.Fatal("Clone returned the source workout")
	}
	f.assertMovementSlot(t, clone)
	f.assertMovementSlot(t, f.detail(t, clone.ID))
}

func TestApplyAdaptiveAdjustment_CarriesMovementSlot(t *testing.T) {
	f := movementSlotWorkout(t)
	var slotID, plainID string
	for _, e := range f.detail(t, f.workoutID).Exercises {
		if e.SlotKind == "movement" {
			slotID = e.ID
		} else {
			plainID = e.ID
		}
	}

	// An adjustment to another exercise copies the slot into the new version.
	reps := 10
	v2, err := f.store.ApplyAdaptiveAdjustment(f.ctx, f.workoutID, f.userID, db.AdaptiveAdjustment{
		Reason:       "Row progressed.",
		ExerciseSets: map[string][]db.WorkoutExerciseSetInput{plainID: {{SetIndex: 0, RepsLo: &reps, RepsHi: &reps}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	d2 := f.detail(t, v2.ID)
	f.assertMovementSlot(t, d2)

	// A deload that rewrites the slot's own sets keeps the loads it is given.
	var slot2 string
	for _, e := range d2.Exercises {
		if e.SlotKind == "movement" {
			slot2 = e.ID
		}
	}
	if slot2 == "" || slot2 == slotID {
		t.Fatalf("slot in new version = %q, want a fresh row", slot2)
	}
	v3, err := f.store.ApplyAdaptiveAdjustment(f.ctx, v2.ID, f.userID, db.AdaptiveAdjustment{
		Reason:       "Deload.",
		ExerciseSets: map[string][]db.WorkoutExerciseSetInput{slot2: {{SetIndex: 0, SetType: "working", RepsLo: &reps, RepsHi: &reps, Loads: slotLoads(135, 22.5)}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	f.assertMovementSlot(t, f.detail(t, v3.ID), slotLoads(135, 22.5))
}

func TestWorkoutLogStore_SetLogCarriesChosenExercise(t *testing.T) {
	f := movementSlotWorkout(t)
	t.Cleanup(func() { f.pool.Exec(f.ctx, `DELETE FROM workout_logs WHERE created_by=$1`, f.userID) })
	var slotID string
	for _, e := range f.detail(t, f.workoutID).Exercises {
		if e.SlotKind == "movement" {
			slotID = e.ID
		}
	}
	// The server takes equipment and name from the chosen exercise, whatever
	// the client says.
	equipment := "barbell"
	weight, reps := 25.0, 8
	logs := db.NewWorkoutLogStore(f.pool)
	log, err := logs.Create(f.ctx, &f.workoutID, f.userID, "youLead", 600, nil, nil, db.Readiness{}, nil, nil, []db.SetLogInput{
		{ExerciseID: slotID, MovementName: "Dumbbell bench", SetNumber: 1, Weight: &weight, WeightUnit: "kg", Reps: &reps,
			ChosenExerciseID: &f.dumbbellID, EquipmentType: &equipment},
		{ExerciseID: slotID, MovementName: "Old client bench", SetNumber: 1, Weight: &weight, Reps: &reps},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}

	detail, err := logs.GetDetail(f.ctx, log.ID, f.userID)
	if err != nil {
		t.Fatal(err)
	}
	latest, err := logs.LatestSetsPerExercise(f.ctx, f.userID)
	if err != nil {
		t.Fatal(err)
	}
	best, err := logs.BestSetsPerExercise(f.ctx, f.userID)
	if err != nil {
		t.Fatal(err)
	}
	for name, sets := range map[string][]db.SetLog{"GetDetail": detail.Sets, "LatestSetsPerExercise": latest, "BestSetsPerExercise": best} {
		if len(sets) != 2 {
			t.Errorf("%s: %d sets, want 2", name, len(sets))
			continue
		}
		for _, s := range sets {
			switch {
			case strings.HasPrefix(s.MovementName, "Dumbbell Slot Bench "):
				if name == "GetDetail" && (s.ExerciseName == nil || *s.ExerciseName != s.MovementName) {
					t.Errorf("GetDetail: chosen set exercise_name = %v, want the picked exercise %q", s.ExerciseName, s.MovementName)
				}
				if s.ChosenExerciseID == nil || *s.ChosenExerciseID != f.dumbbellID || s.EquipmentType == nil || *s.EquipmentType != "dumbbell" {
					t.Errorf("%s: chosen set = %v / %v, want %s / dumbbell", name, s.ChosenExerciseID, s.EquipmentType, f.dumbbellID)
				}
			case s.MovementName == "Old client bench":
				if s.ChosenExerciseID != nil || s.EquipmentType != nil {
					t.Errorf("%s: old-client set = %v / %v, want null / null", name, s.ChosenExerciseID, s.EquipmentType)
				}
			default:
				t.Errorf("%s: unexpected set %q", name, s.MovementName)
			}
		}
	}
}

func TestWorkoutLogStore_RejectsAChoiceThatIsNotAnOption(t *testing.T) {
	f := movementSlotWorkout(t)
	t.Cleanup(func() { f.pool.Exec(f.ctx, `DELETE FROM workout_logs WHERE created_by=$1`, f.userID) })
	var slotID string
	for _, e := range f.detail(t, f.workoutID).Exercises {
		if e.SlotKind == "movement" {
			slotID = e.ID
		}
	}
	reps := 8
	// The machine exercise is excluded from the slot.
	_, err := db.NewWorkoutLogStore(f.pool).Create(f.ctx, &f.workoutID, f.userID, "youLead", 600, nil, nil, db.Readiness{}, nil, nil, []db.SetLogInput{
		{ExerciseID: slotID, MovementName: "Machine bench", SetNumber: 1, Reps: &reps, ChosenExerciseID: &f.machineID},
	}, nil)
	if !errors.Is(err, db.ErrChosenExerciseNotOption) {
		t.Errorf("err = %v, want ErrChosenExerciseNotOption", err)
	}
}
