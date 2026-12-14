package adaptive_test

import (
	"context"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/adaptive"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ADR 031 Task 16: the load progression rule end to end, from logged sessions
// to a new workout version.

type benchFixture struct {
	t         *testing.T
	ctx       context.Context
	pool      *pgxpool.Pool
	engine    *adaptive.Engine
	workouts  *db.WorkoutStore
	userID    string
	workoutID string
	sessions  int
}

func ptr[T any](v T) *T { return &v }

// newBench creates a user (with an optional training start date) and a
// workout with one barbell Bench Press: 3 working sets of 6–8 at 135 lb, 1–3 RIR.
func newBench(t *testing.T, origin string, startedOn *time.Time) *benchFixture {
	t.Helper()
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.UserWithProfile(t, pool, "user")
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM workout_logs WHERE created_by=$1`, userID)
		pool.Exec(ctx, `DELETE FROM workouts WHERE created_by=$1`, userID)
		pool.Exec(ctx, `DELETE FROM user_profiles WHERE id=$1`, userID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
	})
	if startedOn != nil {
		if _, err := db.NewUserProfileStore(pool).SetTrainingStart(ctx, userID, startedOn); err != nil {
			t.Fatal(err)
		}
	}
	workouts := db.NewWorkoutStore(pool)
	w, err := workouts.CreateWithOrigin(ctx, userID, "Push", "personalized", "youLead", "full", origin, 90, 0, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	var exerciseID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO workout_exercises (workout_id, movement_name, exercise_name, exercise_type, section, section_id,
		                               sort_order, resistance_type, weight_type)
		SELECT $1, 'Bench Press', 'Bench Press', 'set', 'main', id, 0, 'weight', 'barbell'
		FROM workout_sections WHERE workout_id = $1 AND name = 'Main'
		RETURNING id`, w.ID).Scan(&exerciseID); err != nil {
		t.Fatal(err)
	}
	sets := make([]db.WorkoutExerciseSetInput, 3)
	for i := range sets {
		sets[i] = db.WorkoutExerciseSetInput{SetIndex: i, SetType: "working", RepsLo: ptr(6), RepsHi: ptr(8),
			TargetRirLo: ptr(1), TargetRirHi: ptr(3), TargetWeight: ptr(135.0), TargetWeightUnit: ptr("lb")}
	}
	if _, err := workouts.SetExerciseSets(ctx, exerciseID, w.ID, userID, sets); err != nil {
		t.Fatal(err)
	}
	return &benchFixture{t: t, ctx: ctx, pool: pool, engine: adaptive.NewEngine(pool, adaptive.DefaultConfig()),
		workouts: workouts, userID: userID, workoutID: w.ID}
}

// current is the latest version of the workout and its bench exercise.
func (f *benchFixture) current() db.WorkoutDetail {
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

// log records a session against the latest version, its final working set at
// finalRIR, snapshotting the prescription shown (reps 6–8 unless overridden),
// then runs the engine as the log handler does.
func (f *benchFixture) log(finalRIR int, repsHi int) []adaptive.Adjustment {
	f.t.Helper()
	d := f.current()
	ex := d.Exercises[0]
	load := *ex.Sets[0].TargetWeight
	var sets []db.SetLogInput
	for i := 0; i < 3; i++ {
		rir := 2
		if i == 2 {
			rir = finalRIR
		}
		sets = append(sets, db.SetLogInput{
			ExerciseID: ex.ID, MovementName: "Bench Press", SetNumber: i + 1,
			Weight: ptr(load), WeightUnit: "lb", Reps: ptr(8), RIR: ptr(rir), SetType: ptr("working"),
			TargetWeight: ptr(load), TargetRepsLo: ptr(6), TargetRepsHi: ptr(repsHi), TargetRirLo: ptr(1), TargetRirHi: ptr(3),
		})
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
	return made
}

func (f *benchFixture) load() float64 {
	f.t.Helper()
	return *f.current().Exercises[0].Sets[2].TargetWeight
}

var experienced = ptr(time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC))

func TestEngine_BeginnerHeldAfterTwoHighSessionsAndRaisedAfterThird(t *testing.T) {
	f := newBench(t, "ai", nil)
	for i := 0; i < 2; i++ {
		if made := f.log(5, 8); len(made) != 0 {
			t.Fatalf("session %d: adjusted %+v, want hold", i+1, made)
		}
	}
	made := f.log(5, 8)
	if len(made) != 1 {
		t.Fatalf("third high session: %d adjustments, want 1", len(made))
	}
	want := "Raised Bench Press from 135 to 140 lb because your last 3 sessions ended with more reps in reserve than the 1–3 target."
	if made[0].Reason != want {
		t.Errorf("reason = %q, want %q", made[0].Reason, want)
	}
	d := f.current()
	if d.ID != made[0].WorkoutID || d.VersionAuthor != "engine" || d.VersionReason == nil || *d.VersionReason != want {
		t.Errorf("latest version = %s by %q (%v), want the engine's version with its reason", d.ID, d.VersionAuthor, d.VersionReason)
	}
	for _, s := range d.Exercises[0].Sets {
		if *s.TargetWeight != 140 || *s.RepsLo != 6 || *s.TargetRirHi != 3 {
			t.Errorf("set %d = %v lb %d reps RIR hi %d, want 140 lb with the rest unchanged", s.SetIndex, *s.TargetWeight, *s.RepsLo, *s.TargetRirHi)
		}
	}

	if made, err := f.engine.AfterWorkoutLogged(f.ctx, f.userID, d.ID); err != nil || len(made) != 0 {
		t.Errorf("re-running after a raise: %+v %v, want no further change", made, err)
	}
}

func TestEngine_ExperiencedRaisedAfterTwo(t *testing.T) {
	f := newBench(t, "ai", experienced)
	if made := f.log(4, 8); len(made) != 0 {
		t.Fatalf("first high session adjusted: %+v", made)
	}
	if made := f.log(4, 8); len(made) != 1 {
		t.Fatalf("second high session: %d adjustments, want 1", len(made))
	}
	if got := f.load(); got != 140 {
		t.Errorf("load = %v, want 140", got)
	}
}

func TestEngine_ExperiencedLowHoldsThenReducesByOneIncrement(t *testing.T) {
	f := newBench(t, "ai", experienced)
	if made := f.log(0, 8); len(made) != 0 {
		t.Fatalf("first low session should hold, got %+v", made)
	}
	made := f.log(0, 8)
	if len(made) != 1 {
		t.Fatalf("second low session: %d adjustments, want 1", len(made))
	}
	if got := f.load(); got != 130 {
		t.Errorf("load = %v, want exactly one 5 lb increment down to 130", got)
	}
	want := "Lowered Bench Press from 135 to 130 lb because your last 2 sessions ended with fewer reps in reserve than the 1–3 target."
	if made[0].Reason != want {
		t.Errorf("reason = %q", made[0].Reason)
	}
}

func TestEngine_InRangeSessionResetsTheSequence(t *testing.T) {
	f := newBench(t, "ai", experienced)
	f.log(4, 8)
	f.log(2, 8)
	if made := f.log(4, 8); len(made) != 0 {
		t.Errorf("high, in range, high: adjusted %+v, want hold", made)
	}
	if got := f.load(); got != 135 {
		t.Errorf("load = %v, want 135", got)
	}
}

func TestEngine_PrescriptionChangeResetsTheSequence(t *testing.T) {
	f := newBench(t, "ai", experienced)
	f.log(4, 10) // logged against an 6–10 prescription
	if made := f.log(4, 8); len(made) != 0 {
		t.Errorf("high on an older prescription then high on the current one: adjusted %+v, want hold", made)
	}
}

func TestEngine_NeverWritesAWorkoutThatIsNotOptedIn(t *testing.T) {
	f := newBench(t, "user", experienced)
	f.log(4, 8)
	if made := f.log(4, 8); len(made) != 0 {
		t.Errorf("not opted in: adjusted %+v", made)
	}
	if v := f.current().Version; v != 1 {
		t.Errorf("version = %d, want 1", v)
	}
}

func TestEngine_IgnoresAnotherUsersWorkout(t *testing.T) {
	f := newBench(t, "ai", experienced)
	other := testutil.User(t, f.pool)
	t.Cleanup(func() { f.pool.Exec(f.ctx, `DELETE FROM users WHERE id=$1`, other) })
	if made, err := f.engine.AfterWorkoutLogged(f.ctx, other, f.workoutID); err != nil || len(made) != 0 {
		t.Errorf("another user's workout: %+v %v, want nothing", made, err)
	}
}

// Two exercises that both progress in one log each get their own stepped
// load. They tie on section and sort order, so a re-read version can return
// them in either order; changes must follow each exercise by id, not position.
func TestEngine_ProgressesEachExerciseByIdentity(t *testing.T) {
	f := newBench(t, "ai", experienced)
	var pressID string
	if err := f.pool.QueryRow(f.ctx, `
		INSERT INTO workout_exercises (workout_id, movement_name, exercise_name, exercise_type, section, section_id,
		                               sort_order, resistance_type, weight_type)
		SELECT $1, 'Overhead Press', 'Overhead Press', 'set', 'main', id, 0, 'weight', 'barbell'
		FROM workout_sections WHERE workout_id = $1 AND name = 'Main'
		RETURNING id`, f.workoutID).Scan(&pressID); err != nil {
		t.Fatal(err)
	}
	sets := make([]db.WorkoutExerciseSetInput, 3)
	for i := range sets {
		sets[i] = db.WorkoutExerciseSetInput{SetIndex: i, SetType: "working", RepsLo: ptr(6), RepsHi: ptr(8),
			TargetRirLo: ptr(1), TargetRirHi: ptr(3), TargetWeight: ptr(95.0), TargetWeightUnit: ptr("lb")}
	}
	if _, err := f.workouts.SetExerciseSets(f.ctx, pressID, f.workoutID, f.userID, sets); err != nil {
		t.Fatal(err)
	}

	logBoth := func() []adaptive.Adjustment {
		t.Helper()
		d := f.current()
		var logged []db.SetLogInput
		for _, ex := range d.Exercises {
			load := *ex.Sets[0].TargetWeight
			for i := 0; i < 3; i++ {
				rir := 2
				if i == 2 {
					rir = 4
				}
				logged = append(logged, db.SetLogInput{
					ExerciseID: ex.ID, MovementName: ex.ExerciseName, SetNumber: i + 1,
					Weight: ptr(load), WeightUnit: "lb", Reps: ptr(8), RIR: ptr(rir), SetType: ptr("working"),
					TargetWeight: ptr(load), TargetRepsLo: ptr(6), TargetRepsHi: ptr(8), TargetRirLo: ptr(1), TargetRirHi: ptr(3),
				})
			}
		}
		l, err := db.NewWorkoutLogStore(f.pool).Create(f.ctx, &d.ID, f.userID, "youLead", 1800, nil, nil, db.Readiness{}, nil, nil, logged, nil)
		if err != nil {
			t.Fatal(err)
		}
		f.sessions++
		if _, err := f.pool.Exec(f.ctx, `UPDATE workout_logs SET date = $2 WHERE id = $1`,
			l.ID, time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC).AddDate(0, 0, f.sessions*2)); err != nil {
			t.Fatal(err)
		}
		made, err := f.engine.AfterWorkoutLogged(f.ctx, f.userID, d.ID)
		if err != nil {
			t.Fatal(err)
		}
		return made
	}
	logBoth()
	if made := logBoth(); len(made) != 2 {
		t.Fatalf("second high session: %d adjustments, want one per exercise", len(made))
	}
	want := map[string]float64{"Bench Press": 140, "Overhead Press": 100}
	for _, ex := range f.current().Exercises {
		for _, s := range ex.Sets {
			if s.TargetWeight == nil || *s.TargetWeight != want[ex.ExerciseName] {
				t.Errorf("%s set %d load = %v, want %v", ex.ExerciseName, s.SetIndex, s.TargetWeight, want[ex.ExerciseName])
			}
		}
	}
}
