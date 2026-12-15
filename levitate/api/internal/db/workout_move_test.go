package db_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// moveFixture is a user with two workouts, A and B, each with the default
// Warmup, Main and Cooldown sections.
type moveFixture struct {
	t      *testing.T
	pool   *pgxpool.Pool
	ctx    context.Context
	store  *db.WorkoutStore
	userID string
	a, b   string
}

func newMoveFixture(t *testing.T) *moveFixture {
	t.Helper()
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM workouts WHERE created_by=$1`, userID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
	})
	f := &moveFixture{t: t, pool: pool, ctx: ctx, store: db.NewWorkoutStore(pool), userID: userID}
	f.a = f.workout(userID, "Move A")
	f.b = f.workout(userID, "Move B")
	return f
}

func (f *moveFixture) workout(owner, name string) string {
	f.t.Helper()
	w, err := f.store.Create(f.ctx, owner, name, "personalized", "youLead", "full", 60, 0, nil, nil)
	if err != nil {
		f.t.Fatal(err)
	}
	return w.ID
}

func (f *moveFixture) section(workoutID, name string) string {
	f.t.Helper()
	var id string
	if err := f.pool.QueryRow(f.ctx, `SELECT id FROM workout_sections WHERE workout_id=$1 AND lower(name)=lower($2)`, workoutID, name).Scan(&id); err != nil {
		f.t.Fatalf("section %s: %v", name, err)
	}
	return id
}

// exercise adds an exercise to workoutID's section at sortOrder, in group
// when it is not "".
func (f *moveFixture) exercise(workoutID, section, name, group string, sortOrder int) string {
	f.t.Helper()
	var groupID *string
	if group != "" {
		groupID = &group
	}
	var id string
	if err := f.pool.QueryRow(f.ctx, `INSERT INTO workout_exercises (workout_id, exercise_name, movement_name, section, section_id, superset_id, sort_order)
		VALUES ($1, $2, '', lower($3), $4, $5, $6) RETURNING id`,
		workoutID, name, section, f.section(workoutID, section), groupID, sortOrder).Scan(&id); err != nil {
		f.t.Fatalf("exercise %s: %v", name, err)
	}
	return id
}

func (f *moveFixture) group(workoutID, section, kind string, rounds int) string {
	f.t.Helper()
	var id string
	if err := f.pool.QueryRow(f.ctx, `INSERT INTO workout_supersets (workout_id, name, section, section_id, group_kind, rounds, is_optional, rest_between_exercises_sec, rest_after_round_sec, setup_sec, side_order)
		VALUES ($1, 'Group', lower($2), $3, $4, $5, true, 15, 90, 30, 'per_side') RETURNING id`,
		workoutID, section, f.section(workoutID, section), kind, rounds).Scan(&id); err != nil {
		f.t.Fatalf("group: %v", err)
	}
	return id
}

func (f *moveFixture) detail(workoutID string) db.WorkoutDetail {
	f.t.Helper()
	d, err := f.store.GetWithExercises(f.ctx, workoutID, f.userID)
	if err != nil {
		f.t.Fatalf("detail %s: %v", workoutID, err)
	}
	return d
}

// order is the exercise IDs of workoutID's section, by sort_order.
func (f *moveFixture) order(workoutID, section string) []string {
	f.t.Helper()
	rows, err := f.pool.Query(f.ctx, `SELECT id::text FROM workout_exercises WHERE workout_id=$1 AND section_id=$2 ORDER BY sort_order`,
		workoutID, f.section(workoutID, section))
	if err != nil {
		f.t.Fatal(err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		f.t.Fatal(err)
	}
	return ids
}

func (f *moveFixture) sortOrders(workoutID, section string) []int {
	f.t.Helper()
	rows, err := f.pool.Query(f.ctx, `SELECT sort_order FROM workout_exercises WHERE workout_id=$1 AND section_id=$2 ORDER BY sort_order`,
		workoutID, f.section(workoutID, section))
	if err != nil {
		f.t.Fatal(err)
	}
	orders, err := pgx.CollectRows(rows, pgx.RowTo[int])
	if err != nil {
		f.t.Fatal(err)
	}
	return orders
}

func findExercise(d db.WorkoutDetail, id string) *db.WorkoutExercise {
	for i := range d.Exercises {
		if d.Exercises[i].ID == id {
			return &d.Exercises[i]
		}
	}
	return nil
}

func dense(orders []int) bool {
	for i, o := range orders {
		if o != i {
			return false
		}
	}
	return true
}

func TestMoveExercise_ToAnotherWorkoutKeepsTheRow(t *testing.T) {
	f := newMoveFixture(t)
	ctx := f.ctx
	keep := f.exercise(f.a, "Main", "Stays", "", 0)
	moved := f.exercise(f.a, "Main", "Goes", "", 1)
	f.exercise(f.a, "Main", "Stays too", "", 2)
	f.exercise(f.b, "Main", "Already there", "", 0)

	var otherExercise, lunge string
	if err := f.pool.QueryRow(ctx, `INSERT INTO exercises (name) VALUES ('Excluded option') RETURNING id`).Scan(&otherExercise); err != nil {
		t.Fatal(err)
	}
	if err := f.pool.QueryRow(ctx, `INSERT INTO movements (name) VALUES ('Move Lunge ' || gen_random_uuid()) RETURNING id`).Scan(&lunge); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		f.pool.Exec(ctx, `DELETE FROM exercises WHERE id=$1`, otherExercise)
		f.pool.Exec(ctx, `DELETE FROM workout_exercise_alternatives WHERE movement_id=$1`, lunge)
		f.pool.Exec(ctx, `DELETE FROM movements WHERE id=$1`, lunge)
	})
	for _, q := range []string{
		`UPDATE workout_exercises SET notes='Slow down', is_optional=true WHERE id=$1`,
		`INSERT INTO workout_exercise_sets (workout_exercise_id, set_index, set_type, reps_lo, reps_hi) VALUES ($1, 0, 'working', 8, 10), ($1, 1, 'working', 8, 10)`,
		`INSERT INTO workout_exercise_intervals (workout_exercise_id, work_duration_sec, rest_duration_sec, rounds) VALUES ($1, 20, 10, 8)`,
		`INSERT INTO workout_exercise_cardio (workout_exercise_id, modality) VALUES ($1, 'bike')`,
	} {
		if _, err := f.pool.Exec(ctx, q, moved); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO workout_exercise_exclusions (workout_exercise_id, exercise_id) VALUES ($1, $2)`, moved, otherExercise); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO workout_exercise_alternatives (workout_exercise_id, movement_id, movement_name, sort_order) VALUES ($1, $2, 'Lunge', 0)`, moved, lunge); err != nil {
		t.Fatal(err)
	}
	var logID string
	if err := f.pool.QueryRow(ctx, `INSERT INTO workout_logs (workout_id, created_by) VALUES ($1, $2) RETURNING id`, f.a, f.userID).Scan(&logID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO set_logs (workout_log_id, exercise_id, movement_name, set_number) VALUES ($1, $2, 'Goes', 1)`, logID, moved); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO exercise_log_notes (workout_log_id, exercise_id, movement_name, notes) VALUES ($1, $2, 'Goes', 'felt good')`, logID, moved); err != nil {
		t.Fatal(err)
	}

	res, err := f.store.MoveExercise(ctx, moved, f.a, f.userID, db.MoveTarget{WorkoutID: f.b, Section: "Main", Position: 1})
	if err != nil {
		t.Fatalf("MoveExercise: %v", err)
	}
	if res.ID != moved || res.Source.ID != f.a || res.Target.ID != f.b {
		t.Errorf("result id %s source %s target %s, want %s, A and B", res.ID, res.Source.ID, res.Target.ID, moved)
	}
	if findExercise(res.Source, moved) != nil || findExercise(res.Source, keep) == nil {
		t.Errorf("source still has the moved exercise, or lost another")
	}
	e := findExercise(res.Target, moved)
	if e == nil {
		t.Fatalf("target does not have exercise %s", moved)
	}
	if len(e.Sets) != 2 || len(e.Alternatives) != 1 || e.Notes == nil || *e.Notes != "Slow down" || !e.IsOptional ||
		e.Interval == nil || e.Interval.Rounds != 8 || e.Cardio == nil || e.Cardio.Modality != "bike" ||
		!slices.Equal(e.ExcludedExerciseIDs, []string{otherExercise}) {
		t.Errorf("moved exercise = %+v, want its sets, alternative, notes, optional flag, interval, cardio and exclusion", e)
	}
	if got := f.order(f.b, "Main"); len(got) != 2 || got[0] != moved {
		t.Errorf("target Main = %v, want the moved exercise first", got)
	}
	if !dense(f.sortOrders(f.a, "Main")) || !dense(f.sortOrders(f.b, "Main")) {
		t.Errorf("sort orders A %v B %v, want dense from 0", f.sortOrders(f.a, "Main"), f.sortOrders(f.b, "Main"))
	}
	var setLogs, notes int
	if err := f.pool.QueryRow(ctx, `SELECT count(*) FROM set_logs WHERE exercise_id=$1`, moved).Scan(&setLogs); err != nil {
		t.Fatal(err)
	}
	if err := f.pool.QueryRow(ctx, `SELECT count(*) FROM exercise_log_notes WHERE exercise_id=$1`, moved).Scan(&notes); err != nil {
		t.Fatal(err)
	}
	if setLogs != 1 || notes != 1 {
		t.Errorf("set logs %d notes %d still pointing at the exercise, want 1 and 1", setLogs, notes)
	}
}

func TestMoveExercise_WithinWorkoutToSectionAndPosition(t *testing.T) {
	f := newMoveFixture(t)
	a := f.exercise(f.a, "Main", "A", "", 0)
	b := f.exercise(f.a, "Main", "B", "", 1)
	c := f.exercise(f.a, "Main", "C", "", 2)
	d := f.exercise(f.a, "Cooldown", "D", "", 0)

	if _, err := f.store.MoveExercise(f.ctx, c, f.a, f.userID, db.MoveTarget{WorkoutID: f.a, SectionID: ptrTo(f.section(f.a, "Cooldown")), Position: 1}); err != nil {
		t.Fatalf("to Cooldown: %v", err)
	}
	if got := f.order(f.a, "Cooldown"); !slices.Equal(got, []string{c, d}) {
		t.Errorf("Cooldown = %v, want C then D", got)
	}
	var section string
	if err := f.pool.QueryRow(f.ctx, `SELECT section FROM workout_exercises WHERE id=$1`, c).Scan(&section); err != nil || section != "cooldown" {
		t.Errorf("legacy section = %q (%v), want cooldown", section, err)
	}

	if _, err := f.store.MoveExercise(f.ctx, a, f.a, f.userID, db.MoveTarget{WorkoutID: f.a, Section: "Main", Position: 2}); err != nil {
		t.Fatalf("within Main: %v", err)
	}
	if got := f.order(f.a, "Main"); !slices.Equal(got, []string{b, a}) {
		t.Errorf("Main = %v, want B then A", got)
	}
	if !dense(f.sortOrders(f.a, "Main")) || !dense(f.sortOrders(f.a, "Cooldown")) {
		t.Errorf("sort orders not dense")
	}

	if _, err := f.store.MoveExercise(f.ctx, a, f.a, f.userID, db.MoveTarget{WorkoutID: f.a, Section: "Stretching"}); !errors.Is(err, db.ErrMoveSectionNotFound) {
		t.Errorf("unknown section: err = %v, want ErrMoveSectionNotFound", err)
	}
}

func TestMoveExercise_IntoOutOfAndBetweenGroups(t *testing.T) {
	f := newMoveFixture(t)
	x := f.exercise(f.a, "Main", "X", "", 0)
	g1 := f.group(f.a, "Main", "superset", 3)
	m1 := f.exercise(f.a, "Main", "M1", g1, 1)
	m2 := f.exercise(f.a, "Main", "M2", g1, 2)
	g2 := f.group(f.a, "Main", "superset", 2)
	n1 := f.exercise(f.a, "Main", "N1", g2, 3)
	n2 := f.exercise(f.a, "Main", "N2", g2, 4)
	members := func(group string) []string {
		t.Helper()
		rows, err := f.pool.Query(f.ctx, `SELECT id::text FROM workout_exercises WHERE superset_id=$1 ORDER BY sort_order`, group)
		if err != nil {
			t.Fatal(err)
		}
		ids, _ := pgx.CollectRows(rows, pgx.RowTo[string])
		return ids
	}

	if _, err := f.store.MoveExercise(f.ctx, x, f.a, f.userID, db.MoveTarget{WorkoutID: f.a, Section: "Main", SupersetID: &g1, Position: 1}); err != nil {
		t.Fatalf("into group: %v", err)
	}
	if got := members(g1); !slices.Equal(got, []string{x, m1, m2}) {
		t.Errorf("group 1 = %v, want X, M1, M2", got)
	}

	if _, err := f.store.MoveExercise(f.ctx, m2, f.a, f.userID, db.MoveTarget{WorkoutID: f.a, Section: "Main", Position: 1}); err != nil {
		t.Fatalf("out of group: %v", err)
	}
	if got := f.order(f.a, "Main"); got[0] != m2 {
		t.Errorf("Main = %v, want M2 first, standalone", got)
	}

	if _, err := f.store.MoveExercise(f.ctx, n1, f.a, f.userID, db.MoveTarget{WorkoutID: f.a, Section: "Main", SupersetID: &g1, Position: 2}); err != nil {
		t.Fatalf("between groups: %v", err)
	}
	if got := members(g1); !slices.Equal(got, []string{x, n1, m1}) {
		t.Errorf("group 1 = %v, want X, N1, M1", got)
	}
	if got := members(g2); !slices.Equal(got, []string{n2}) {
		t.Errorf("group 2 = %v, want N2 left on its own", got)
	}
	// Top level: M2, then group 1 (X, N1, M1), then group 2 (N2).
	if got := f.order(f.a, "Main"); !slices.Equal(got, []string{m2, x, n1, m1, n2}) || !dense(f.sortOrders(f.a, "Main")) {
		t.Errorf("Main = %v (%v), want M2, X, N1, M1, N2 densely", got, f.sortOrders(f.a, "Main"))
	}

	other := f.group(f.b, "Main", "superset", 1)
	if _, err := f.store.MoveExercise(f.ctx, m2, f.a, f.userID, db.MoveTarget{WorkoutID: f.a, Section: "Main", SupersetID: &other}); !errors.Is(err, db.ErrMoveGroupNotFound) {
		t.Errorf("group of another workout: err = %v, want ErrMoveGroupNotFound", err)
	}
}

func TestMoveExercise_ChoiceGroupRules(t *testing.T) {
	f := newMoveFixture(t)
	choice := f.group(f.a, "Main", "choice", 1)
	if _, err := f.pool.Exec(f.ctx, `UPDATE workout_supersets SET is_optional=false, side_order='per_exercise' WHERE id=$1`, choice); err != nil {
		t.Fatal(err)
	}
	c1 := f.exercise(f.a, "Main", "C1", choice, 0)
	f.exercise(f.a, "Main", "C2", choice, 1)
	opt := f.exercise(f.b, "Main", "Optional", "", 0)
	if _, err := f.pool.Exec(f.ctx, `UPDATE workout_exercises SET is_optional=true WHERE id=$1`, opt); err != nil {
		t.Fatal(err)
	}

	if _, err := f.store.MoveExercise(f.ctx, c1, f.a, f.userID, db.MoveTarget{WorkoutID: f.b, Section: "Main"}); !errors.Is(err, db.ErrChoiceGroupInvariant) {
		t.Errorf("leaving a two-member choice group: err = %v, want ErrChoiceGroupInvariant", err)
	}
	if e := findExercise(f.detail(f.a), c1); e == nil || e.SupersetID == nil || *e.SupersetID != choice {
		t.Errorf("refused move changed the exercise: %+v", e)
	}
	if _, err := f.store.MoveExercise(f.ctx, opt, f.b, f.userID, db.MoveTarget{WorkoutID: f.a, Section: "Main", SupersetID: &choice}); !errors.Is(err, db.ErrChoiceGroupOptionalExercise) {
		t.Errorf("optional into a choice group: err = %v, want ErrChoiceGroupOptionalExercise", err)
	}
	if findExercise(f.detail(f.b), opt) == nil {
		t.Errorf("refused move took the exercise out of its workout")
	}
	// A copy leaves the group alone, so it may take a choice member.
	if _, err := f.store.MoveExercise(f.ctx, c1, f.a, f.userID, db.MoveTarget{WorkoutID: f.b, Section: "Main", Copy: true}); err != nil {
		t.Errorf("copying a choice member: %v", err)
	}
}

func TestMoveExercise_CopyLeavesTheSource(t *testing.T) {
	f := newMoveFixture(t)
	src := f.exercise(f.a, "Main", "Squat", "", 0)
	if _, err := f.pool.Exec(f.ctx, `INSERT INTO workout_exercise_sets (workout_exercise_id, set_index, set_type, reps_lo) VALUES ($1, 0, 'working', 5), ($1, 1, 'working', 5), ($1, 2, 'working', 5)`, src); err != nil {
		t.Fatal(err)
	}
	f.exercise(f.b, "Main", "First", "", 0)

	res, err := f.store.MoveExercise(f.ctx, src, f.a, f.userID, db.MoveTarget{WorkoutID: f.b, Section: "Main", Position: 2, Copy: true})
	if err != nil {
		t.Fatalf("copy: %v", err)
	}
	if res.ID == src {
		t.Fatalf("copy kept the source id")
	}
	if e := findExercise(f.detail(f.a), src); e == nil || len(e.Sets) != 3 {
		t.Errorf("source after copy = %+v, want unchanged with 3 sets", e)
	}
	copied := findExercise(res.Target, res.ID)
	if copied == nil || copied.ExerciseName != "Squat" || len(copied.Sets) != 3 {
		t.Errorf("copy = %+v, want Squat with 3 sets", copied)
	}
	if got := f.order(f.b, "Main"); len(got) != 2 || got[1] != res.ID {
		t.Errorf("target Main = %v, want the copy second", got)
	}
}

func TestMoveExercise_CopyFromAVisibleWorkoutOnly(t *testing.T) {
	f := newMoveFixture(t)
	trainerID := testutil.User(t, f.pool)
	t.Cleanup(func() {
		f.pool.Exec(f.ctx, `DELETE FROM workouts WHERE created_by=$1`, trainerID)
		f.pool.Exec(f.ctx, `DELETE FROM users WHERE id=$1`, trainerID)
	})
	trainers := f.workout(trainerID, "Trainer's")
	src := f.exercise(trainers, "Main", "Coach squat", "", 0)

	if _, err := f.store.MoveExercise(f.ctx, src, trainers, f.userID, db.MoveTarget{WorkoutID: f.b, Section: "Main", Copy: true}); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("copy from an invisible workout: err = %v, want ErrNoRows", err)
	}
	var root string
	if err := f.pool.QueryRow(f.ctx, `SELECT root_id FROM workouts WHERE id=$1`, trainers).Scan(&root); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(f.ctx, `INSERT INTO user_workout_library (user_id, workout_root_id) VALUES ($1, $2)`, f.userID, root); err != nil {
		t.Fatal(err)
	}

	res, err := f.store.MoveExercise(f.ctx, src, trainers, f.userID, db.MoveTarget{WorkoutID: f.b, Section: "Main", Copy: true})
	if err != nil {
		t.Fatalf("copy from a visible workout: %v", err)
	}
	if res.Source.ID != trainers || findExercise(res.Target, res.ID) == nil {
		t.Errorf("copy result = source %s, target has copy %v", res.Source.ID, findExercise(res.Target, res.ID) != nil)
	}
	if _, err := f.store.MoveExercise(f.ctx, src, trainers, f.userID, db.MoveTarget{WorkoutID: f.b, Section: "Main"}); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("move from a workout the caller does not own: err = %v, want ErrNoRows", err)
	}
	if _, err := f.store.MoveExercise(f.ctx, res.ID, f.b, f.userID, db.MoveTarget{WorkoutID: trainers, Section: "Main"}); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("move into a workout the caller does not own: err = %v, want ErrNoRows", err)
	}
}

func TestMoveExercise_StaleSourceOrTarget(t *testing.T) {
	f := newMoveFixture(t)
	ex := f.exercise(f.a, "Main", "Row", "", 0)
	newerOf := func(workoutID string) {
		t.Helper()
		if _, err := f.pool.Exec(f.ctx, `INSERT INTO workouts (name, workout_type, created_by, root_id, version)
			SELECT name, workout_type, created_by, root_id, version + 1 FROM workouts WHERE id=$1`, workoutID); err != nil {
			t.Fatal(err)
		}
	}

	newerOf(f.b)
	if _, err := f.store.MoveExercise(f.ctx, ex, f.a, f.userID, db.MoveTarget{WorkoutID: f.b, Section: "Main"}); !errors.Is(err, db.ErrStaleWorkoutVersion) {
		t.Errorf("stale target: err = %v, want ErrStaleWorkoutVersion", err)
	}
	newerOf(f.a)
	c := f.workout(f.userID, "Move C")
	if _, err := f.store.MoveExercise(f.ctx, ex, f.a, f.userID, db.MoveTarget{WorkoutID: c, Section: "Main"}); !errors.Is(err, db.ErrStaleWorkoutVersion) {
		t.Errorf("stale source: err = %v, want ErrStaleWorkoutVersion", err)
	}
	if e := findExercise(f.detail(f.a), ex); e == nil {
		t.Errorf("refused move took the exercise")
	}
}

func TestMoveExercise_SupersedesOpenSuggestions(t *testing.T) {
	f := newMoveFixture(t)
	ex := f.exercise(f.a, "Main", "Bench Press", "", 0)
	suggestions := db.NewSuggestionStore(f.pool)
	lb := "lb"
	if _, err := suggestions.Suggest(f.ctx, db.EngineSuggestion{UserID: f.userID, Rule: db.RuleLoadProgression, WorkoutID: f.a, WorkoutExerciseID: ex,
		ExerciseName: "Bench Press", Reason: "Raised Bench Press from 100 to 105 lb.", Field: db.FieldTargetWeight,
		CurrentValue: 100, SuggestedValue: 105, Unit: &lb,
		Sets: []db.WorkoutExerciseSetInput{{SetIndex: 0, SetType: "working"}}}); err != nil {
		t.Fatal(err)
	}

	if _, err := f.store.MoveExercise(f.ctx, ex, f.a, f.userID, db.MoveTarget{WorkoutID: f.b, Section: "Main"}); err != nil {
		t.Fatal(err)
	}
	if open, err := suggestions.OpenForWorkout(f.ctx, f.userID, f.a); err != nil || len(open) != 0 {
		t.Errorf("open suggestions on the source = %+v (%v), want none", open, err)
	}
}

func TestMoveSuperset_MoveAndCopy(t *testing.T) {
	f := newMoveFixture(t)
	f.exercise(f.a, "Main", "Before", "", 0)
	group := f.group(f.a, "Main", "superset", 3)
	m1 := f.exercise(f.a, "Main", "M1", group, 1)
	m2 := f.exercise(f.a, "Main", "M2", group, 2)
	if _, err := f.pool.Exec(f.ctx, `INSERT INTO workout_exercise_sets (workout_exercise_id, set_index, set_type, reps_lo) VALUES ($1, 0, 'working', 12)`, m1); err != nil {
		t.Fatal(err)
	}
	existing := f.exercise(f.b, "Main", "Existing", "", 0)

	res, err := f.store.MoveSuperset(f.ctx, group, f.a, f.userID, db.MoveTarget{WorkoutID: f.b, Section: "Main", Position: 1})
	if err != nil {
		t.Fatalf("MoveSuperset: %v", err)
	}
	if res.ID != group || len(res.Source.Supersets) != 0 || findExercise(res.Source, m1) != nil {
		t.Errorf("source after move = %+v, want no group and no members", res.Source.Supersets)
	}
	if len(res.Target.Supersets) != 1 {
		t.Fatalf("target groups = %+v, want the moved one", res.Target.Supersets)
	}
	g := res.Target.Supersets[0]
	if g.ID != group || g.Rounds != 3 || !g.IsOptional || g.RestBetweenExercisesSec != 15 || g.RestAfterRoundSec != 90 || g.SetupSec != 30 || g.SideOrder != "per_side" {
		t.Errorf("moved group = %+v, want its id, rounds, rests, setup, side order and optional flag", g)
	}
	if got := f.order(f.b, "Main"); !slices.Equal(got, []string{m1, m2, existing}) || !dense(f.sortOrders(f.b, "Main")) {
		t.Errorf("target Main = %v, want M1, M2, then Existing", got)
	}
	if !dense(f.sortOrders(f.a, "Main")) {
		t.Errorf("source sort orders %v not dense", f.sortOrders(f.a, "Main"))
	}

	cp, err := f.store.MoveSuperset(f.ctx, group, f.b, f.userID, db.MoveTarget{WorkoutID: f.a, Section: "Cooldown", Copy: true})
	if err != nil {
		t.Fatalf("copy group: %v", err)
	}
	if cp.ID == group || len(cp.Target.Supersets) != 1 || cp.Target.Supersets[0].SetupSec != 30 {
		t.Errorf("copied group = %+v, want a new group with the same settings", cp.Target.Supersets)
	}
	var names []string
	var sets int
	for _, e := range cp.Target.Exercises {
		if e.SupersetID != nil && *e.SupersetID == cp.ID {
			names = append(names, e.ExerciseName)
			sets += len(e.Sets)
			if e.Section != "cooldown" {
				t.Errorf("copied member section = %q, want cooldown", e.Section)
			}
		}
	}
	if !slices.Equal(names, []string{"M1", "M2"}) || sets != 1 {
		t.Errorf("copied members = %v with %d sets, want M1, M2 and M1's set", names, sets)
	}
	if b := f.detail(f.b); len(b.Supersets) != 1 || findExercise(b, m1) == nil {
		t.Errorf("copy changed the source workout")
	}
}

func ptrTo(s string) *string { return &s }
