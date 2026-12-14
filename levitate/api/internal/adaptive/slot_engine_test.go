package adaptive_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/adaptive"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ADR 039 Task 3: a movement slot's loads progress per equipment type.

type slotBench struct {
	t           *testing.T
	ctx         context.Context
	pool        *pgxpool.Pool
	engine      *adaptive.Engine
	workouts    *db.WorkoutStore
	userID      string
	workoutID   string
	movementID  string
	movement    string
	exerciseIDs map[string]string // equipment → catalog exercise
	familyID    string
	sessions    int
}

// newSlotBench creates a user and a workout holding one Bench Press slot: 3
// working sets of 6–8 at 1–3 RIR, loaded 135 lb barbell and 50 lb dumbbell.
func newSlotBench(t *testing.T, origin string, startedOn *time.Time) *slotBench {
	t.Helper()
	return newKindBench(t, origin, startedOn, "movement")
}

// newKindBench is newSlotBench for a slot of kind: a movement slot, or a family
// slot (ADR 040) whose barbell and dumbbell versions share one name.
func newKindBench(t *testing.T, origin string, startedOn *time.Time, kind string) *slotBench {
	t.Helper()
	pool := testutil.Connect(t)
	ctx := context.Background()
	f := &slotBench{t: t, ctx: ctx, pool: pool, engine: adaptive.NewEngine(pool, adaptive.DefaultConfig()),
		workouts: db.NewWorkoutStore(pool), exerciseIDs: map[string]string{}}
	f.userID = testutil.UserWithProfile(t, pool, "user")
	f.movement = "Slot Engine Bench " + uuid.NewString()[:8]
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM pain_substitution_suggestions WHERE user_id=$1`, f.userID)
		pool.Exec(ctx, `DELETE FROM workout_logs WHERE created_by=$1`, f.userID)
		pool.Exec(ctx, `DELETE FROM workouts WHERE created_by=$1`, f.userID)
		pool.Exec(ctx, `DELETE FROM exercises WHERE movement_id=$1`, f.movementID)
		pool.Exec(ctx, `DELETE FROM exercise_families WHERE movement_id=$1`, f.movementID)
		pool.Exec(ctx, `DELETE FROM movements WHERE id=$1`, f.movementID)
		pool.Exec(ctx, `DELETE FROM user_profiles WHERE id=$1`, f.userID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, f.userID)
	})
	if startedOn != nil {
		if _, err := db.NewUserProfileStore(pool).SetTrainingStart(ctx, f.userID, startedOn); err != nil {
			t.Fatal(err)
		}
	}
	if err := pool.QueryRow(ctx, `INSERT INTO movements (name) VALUES ($1) RETURNING id`, f.movement).Scan(&f.movementID); err != nil {
		t.Fatal(err)
	}
	for _, equipment := range []string{"barbell", "dumbbell"} {
		if kind == "family" {
			e, err := db.NewExerciseStore(pool).AdminCreate(ctx, f.userID, f.movement, &f.movementID, f.movement, "set",
				nil, nil, ptr("weight"), ptr(equipment), nil, nil, nil, "bilateral", nil, nil, nil, "", nil, "approved", nil)
			if err != nil {
				t.Fatal(err)
			}
			f.exerciseIDs[equipment], f.familyID = e.ID, *e.FamilyID
			continue
		}
		var id string
		if err := pool.QueryRow(ctx, `
			INSERT INTO exercises (name, movement_id, resistance_type, weight_type) VALUES ($1, $2, 'weight', $3) RETURNING id`,
			strings.ToUpper(equipment[:1])+equipment[1:]+" "+f.movement, f.movementID, equipment).Scan(&id); err != nil {
			t.Fatal(err)
		}
		f.exerciseIDs[equipment] = id
	}
	w, err := f.workouts.CreateWithOrigin(ctx, f.userID, "Push", "personalized", "youLead", "full", origin, 90, 0, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	f.workoutID = w.ID
	sets := make([]db.WorkoutExerciseSetInput, 3)
	for i := range sets {
		sets[i] = db.WorkoutExerciseSetInput{SetIndex: i, SetType: "working", RepsLo: ptr(6), RepsHi: ptr(8),
			TargetRirLo: ptr(1), TargetRirHi: ptr(3), Loads: []db.WorkoutExerciseSetLoad{
				{EquipmentType: "barbell", TargetWeight: 135, TargetWeightUnit: "lb"},
				{EquipmentType: "dumbbell", TargetWeight: 50, TargetWeightUnit: "lb"},
			}}
	}
	if _, err := f.workouts.AddExerciseWithSlot(ctx, w.ID, f.userID, &f.movementID, f.movement, f.movement, "set", "main", nil,
		nil, nil, nil, nil, "bilateral", nil, nil, nil, nil, nil, nil, nil, false, nil, nil,
		db.SlotInput{Kind: ptr(kind), FamilyID: familyIDOrNil(f.familyID)}, &sets); err != nil {
		t.Fatal(err)
	}
	return f
}

func familyIDOrNil(id string) *string {
	if id == "" {
		return nil
	}
	return &id
}

func (f *slotBench) current() db.WorkoutDetail {
	f.t.Helper()
	id, err := f.workouts.LatestVersionID(f.ctx, f.workoutID, f.userID)
	if err != nil {
		f.t.Fatal(err)
	}
	d, err := f.workouts.GetWithExercises(f.ctx, id, f.userID)
	if err != nil {
		f.t.Fatal(err)
	}
	return d
}

// slot is the bench's slot on d, wherever it sits among d's exercises.
func (f *slotBench) slot(d db.WorkoutDetail) db.WorkoutExercise {
	f.t.Helper()
	for _, ex := range d.Exercises {
		if ex.SlotKind != "" {
			return ex
		}
	}
	f.t.Fatal("no slot on the workout")
	return db.WorkoutExercise{}
}

// loads is each working set's load for equipment on the latest version.
func (f *slotBench) loads(equipment string) []float64 {
	f.t.Helper()
	var out []float64
	for _, s := range f.slot(f.current()).Sets {
		for _, l := range s.Loads {
			if l.EquipmentType == equipment {
				out = append(out, l.TargetWeight)
			}
		}
	}
	return out
}

// log records a slot session on equipment ("" for an old client that sends no
// choice), its final working set at finalRIR and pain when asked, then runs
// the engine as the log handler does.
func (f *slotBench) log(equipment string, finalRIR int, pain bool) []adaptive.Adjustment {
	f.t.Helper()
	d := f.current()
	ex := f.slot(d)
	load := 50.0
	for _, l := range ex.Sets[2].Loads {
		if l.EquipmentType == equipment {
			load = l.TargetWeight
		}
	}
	var sets []db.SetLogInput
	for i := 0; i < 3; i++ {
		rir := 2
		var reason *string
		if i == 2 {
			rir = finalRIR
			if pain {
				reason = ptr("pain")
			}
		}
		s := db.SetLogInput{
			ExerciseID: ex.ID, MovementName: f.movement, SetNumber: i + 1,
			Weight: ptr(load), WeightUnit: "lb", Reps: ptr(8), RIR: ptr(rir), SetType: ptr("working"), TerminationReason: reason,
			TargetWeight: ptr(load), TargetRepsLo: ptr(6), TargetRepsHi: ptr(8), TargetRirLo: ptr(1), TargetRirHi: ptr(3),
		}
		if equipment != "" {
			s.ChosenExerciseID = ptr(f.exerciseIDs[equipment])
		}
		sets = append(sets, s)
	}
	logged, err := db.NewWorkoutLogStore(f.pool).Create(f.ctx, &d.ID, f.userID, "youLead", 1800, nil, nil, db.Readiness{}, nil, nil, sets, nil)
	if err != nil {
		f.t.Fatal(err)
	}
	f.sessions++
	if _, err := f.pool.Exec(f.ctx, `UPDATE workout_logs SET date = $2 WHERE id = $1`,
		logged.ID, time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC).AddDate(0, 0, f.sessions*2)); err != nil {
		f.t.Fatal(err)
	}
	made, err := f.engine.AfterWorkoutLogged(f.ctx, f.userID, d.ID)
	if err != nil {
		f.t.Fatal(err)
	}
	if pain {
		if _, err := f.engine.AfterPainReported(f.ctx, f.userID, logged.ID); err != nil {
			f.t.Fatal(err)
		}
	}
	return made
}

func assertLoads(t *testing.T, label string, got []float64, want float64) {
	t.Helper()
	if len(got) != 3 {
		t.Fatalf("%s: %d working loads, want 3", label, len(got))
	}
	for i, v := range got {
		if v != want {
			t.Errorf("%s set %d = %v, want %v", label, i, v, want)
		}
	}
}

func TestEngine_SlotRaisesOnlyTheBarbellLoad(t *testing.T) {
	f := newSlotBench(t, "ai", experienced)
	if made := f.log("barbell", 4, false); len(made) != 0 {
		t.Fatalf("first high session adjusted: %+v", made)
	}
	made := f.log("barbell", 4, false)
	if len(made) != 1 {
		t.Fatalf("second high barbell session: %d adjustments, want 1", len(made))
	}
	if !strings.Contains(made[0].Reason, "(barbell) from 135 to 140 lb") {
		t.Errorf("reason = %q, want it to name the barbell load", made[0].Reason)
	}
	d := f.current()
	if d.ID != made[0].WorkoutID || d.VersionAuthor != "engine" {
		t.Errorf("latest version = %s by %q, want the engine's new version", d.ID, d.VersionAuthor)
	}
	if d.Exercises[0].SlotKind != "movement" {
		t.Errorf("new version slot_kind = %q, want movement", d.Exercises[0].SlotKind)
	}
	assertLoads(t, "barbell", f.loads("barbell"), 140)
	assertLoads(t, "dumbbell", f.loads("dumbbell"), 50)
}

func TestEngine_SlotInAChoiceGroupRaisesItsLoad(t *testing.T) {
	f := newSlotBench(t, "ai", experienced)
	plain, err := f.workouts.AddExerciseWithSlot(f.ctx, f.workoutID, f.userID, nil, "Hip Thrust", "Barbell Hip Thrust", "set", "main", nil,
		nil, nil, ptr("weight"), ptr("barbell"), "bilateral", nil, nil, nil, nil, nil, nil, nil, false, nil, nil, db.SlotInput{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.workouts.CreateSupersetWithExercisesSectionAndKind(f.ctx, f.workoutID, f.userID, "Pick one", "main", nil, "choice", 1, false, 0, 0, 0, "",
		[]string{f.slot(f.current()).ID, plain.ID}); err != nil {
		t.Fatal(err)
	}
	if f.slot(f.current()).SupersetID == nil {
		t.Fatal("slot is not in the choice group")
	}
	f.log("barbell", 4, false)
	made := f.log("barbell", 4, false)
	if len(made) != 1 {
		t.Fatalf("second high barbell session on a choice member: %d adjustments, want 1", len(made))
	}
	d := f.current()
	if ex := f.slot(d); ex.SlotKind != "movement" || ex.SupersetID == nil {
		t.Errorf("new version slot_kind=%q superset=%v, want the movement slot kept in its group", ex.SlotKind, ex.SupersetID)
	}
	assertLoads(t, "barbell", f.loads("barbell"), 140)
	assertLoads(t, "dumbbell", f.loads("dumbbell"), 50)
}

func TestEngine_SlotAlternatingEquipmentKeepsTwoStreaks(t *testing.T) {
	f := newSlotBench(t, "ai", experienced)
	f.log("barbell", 4, false)
	f.log("dumbbell", 4, false)
	if made := f.log("barbell", 4, false); len(made) != 1 {
		t.Fatalf("second barbell session after a dumbbell one: %d adjustments, want 1", len(made))
	}
	assertLoads(t, "barbell", f.loads("barbell"), 140)
	assertLoads(t, "dumbbell", f.loads("dumbbell"), 50)
	if made := f.log("dumbbell", 4, false); len(made) != 1 {
		t.Fatalf("second dumbbell session: %d adjustments, want 1", len(made))
	}
	assertLoads(t, "barbell", f.loads("barbell"), 140)
	assertLoads(t, "dumbbell", f.loads("dumbbell"), 55)
}

func TestEngine_SlotSetWithoutEquipmentIsIgnored(t *testing.T) {
	f := newSlotBench(t, "ai", experienced)
	for i := 0; i < 3; i++ {
		if made := f.log("", 4, false); len(made) != 0 {
			t.Fatalf("old-client session %d adjusted: %+v", i+1, made)
		}
	}
	if made := f.log("barbell", 4, false); len(made) != 0 {
		t.Errorf("one barbell session after old-client ones adjusted: %+v, want a streak of one", made)
	}
	assertLoads(t, "barbell", f.loads("barbell"), 135)
}

func TestEngine_DumbbellSlotSessionsDoNotMoveAPlainBarbellExercise(t *testing.T) {
	f := newSlotBench(t, "ai", experienced)
	plain, err := f.workouts.CreateWithOrigin(f.ctx, f.userID, "Plain push", "personalized", "youLead", "full", "ai", 90, 0, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	sets := make([]db.WorkoutExerciseSetInput, 3)
	for i := range sets {
		sets[i] = db.WorkoutExerciseSetInput{SetIndex: i, SetType: "working", RepsLo: ptr(6), RepsHi: ptr(8),
			TargetRirLo: ptr(1), TargetRirHi: ptr(3), TargetWeight: ptr(50.0), TargetWeightUnit: ptr("lb")}
	}
	if _, err := f.workouts.AddExerciseWithSlot(f.ctx, plain.ID, f.userID, &f.movementID, f.movement, "Barbell "+f.movement, "set", "main", nil,
		nil, nil, ptr("weight"), ptr("barbell"), "bilateral", nil, nil, nil, nil, nil, nil, nil, false, nil, nil, db.SlotInput{}, &sets); err != nil {
		t.Fatal(err)
	}
	f.log("dumbbell", 4, false)
	f.log("dumbbell", 4, false)
	made, err := f.engine.AfterWorkoutLogged(f.ctx, f.userID, plain.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(made) != 0 {
		t.Errorf("plain barbell exercise adjusted by dumbbell slot sessions: %+v", made)
	}
}

func TestEngine_SlotSuggestionsNameTheEquipmentAndAcceptChangesOnlyIt(t *testing.T) {
	f := newSlotBench(t, "user", experienced)
	f.log("barbell", 4, false)
	if made := f.log("barbell", 4, false); len(made) != 0 {
		t.Fatalf("a workout not opted in got a version: %+v", made)
	}
	f.log("dumbbell", 4, false)
	f.log("dumbbell", 4, false)
	if d := f.current(); d.ID != f.workoutID {
		t.Fatalf("latest version = %s, want the original %s", d.ID, f.workoutID)
	}

	open, err := f.engine.OpenSuggestions(f.ctx, f.userID, f.workoutID)
	if err != nil {
		t.Fatal(err)
	}
	byEquipment := map[string]db.EngineSuggestion{}
	for _, sg := range open {
		if sg.EquipmentType == nil {
			t.Fatalf("suggestion %q has no equipment", sg.Reason)
		}
		byEquipment[*sg.EquipmentType] = sg
	}
	barbell, dumbbell := byEquipment["barbell"], byEquipment["dumbbell"]
	if len(open) != 2 || barbell.SuggestedValue != 140 || dumbbell.SuggestedValue != 55 {
		t.Fatalf("open suggestions = %+v, want barbell 135→140 and dumbbell 50→55", open)
	}
	if !strings.Contains(dumbbell.Reason, "(dumbbell) from 50 to 55 lb") {
		t.Errorf("dumbbell reason = %q", dumbbell.Reason)
	}

	if _, err := f.engine.DecideSuggestion(f.ctx, f.userID, barbell.ID, db.DecisionAccept, nil); err != nil {
		t.Fatal(err)
	}
	assertLoads(t, "barbell after accept", f.loads("barbell"), 140)
	assertLoads(t, "dumbbell after barbell accept", f.loads("dumbbell"), 50)

	// Answering the dumbbell suggestion afterwards keeps the barbell raise.
	if _, err := f.engine.DecideSuggestion(f.ctx, f.userID, dumbbell.ID, db.DecisionOverride, ptr(60.0)); err != nil {
		t.Fatal(err)
	}
	assertLoads(t, "barbell after dumbbell override", f.loads("barbell"), 140)
	assertLoads(t, "dumbbell after override", f.loads("dumbbell"), 60)
}

func TestEngine_PainOnASlotSuggestsHidingTheExercise(t *testing.T) {
	f := newSlotBench(t, "user", experienced)
	f.log("dumbbell", 2, true)
	f.log("dumbbell", 2, true)
	open, err := db.NewPainSuggestionStore(f.pool).Open(f.ctx, f.userID)
	if err != nil {
		t.Fatal(err)
	}
	if len(open) != 1 {
		t.Fatalf("pain suggestions = %d, want 1", len(open))
	}
	p := open[0]
	name := "Dumbbell " + f.movement
	if p.SubstituteMovementID != nil || p.ExerciseName != name || !strings.Contains(p.Message, "hide "+name) {
		t.Errorf("suggestion = %+v, want one offering to hide %s with no substitute movement", p, name)
	}
}

// ADR 040 Task 2: a family slot progresses per equipment version exactly as a
// movement slot does.
func TestEngine_FamilySlotRaisesOnlyTheLoggedEquipmentsLoad(t *testing.T) {
	f := newKindBench(t, "ai", experienced, "family")
	if d := f.current(); d.Exercises[0].SlotKind != "family" || d.Exercises[0].FamilyID == nil || *d.Exercises[0].FamilyID != f.familyID {
		t.Fatalf("slot = %q / %v, want a family slot of %s", d.Exercises[0].SlotKind, d.Exercises[0].FamilyID, f.familyID)
	}
	f.log("dumbbell", 4, false)
	made := f.log("dumbbell", 4, false)
	if len(made) != 1 {
		t.Fatalf("second high dumbbell session: %d adjustments, want 1", len(made))
	}
	if !strings.Contains(made[0].Reason, "(dumbbell)") {
		t.Errorf("reason = %q, want it to name the dumbbell load", made[0].Reason)
	}
	assertLoads(t, "dumbbell", f.loads("dumbbell"), 55)
	assertLoads(t, "barbell", f.loads("barbell"), 135)
	d := f.current()
	if d.Exercises[0].SlotKind != "family" || d.Exercises[0].FamilyID == nil || *d.Exercises[0].FamilyID != f.familyID {
		t.Errorf("new version slot = %q / %v, want the family slot kept", d.Exercises[0].SlotKind, d.Exercises[0].FamilyID)
	}
}
