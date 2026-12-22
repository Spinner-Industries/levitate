package db_test

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5/pgxpool"
)

func ptr[T any](v T) *T { return &v }

type workoutLogListFixture struct {
	t      *testing.T
	ctx    context.Context
	pool   *pgxpool.Pool
	store  *db.WorkoutLogStore
	userID string
}

func newWorkoutLogListFixture(t *testing.T) *workoutLogListFixture {
	t.Helper()
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM workout_logs WHERE created_by=$1`, userID)
		pool.Exec(ctx, `DELETE FROM workouts WHERE created_by=$1`, userID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
	})
	return &workoutLogListFixture{t: t, ctx: ctx, pool: pool, store: db.NewWorkoutLogStore(pool), userID: userID}
}

// workout inserts a workout and returns its id and root id; pass a root id to
// add another version of that workout.
func (f *workoutLogListFixture) workout(rootID string) (id, root string) {
	f.t.Helper()
	q := `INSERT INTO workouts (name, workout_type, created_by) VALUES ('Push Day', 'personalized', $1) RETURNING id, root_id`
	args := []any{f.userID}
	if rootID != "" {
		q = `INSERT INTO workouts (name, workout_type, created_by, root_id, version)
		     VALUES ('Push Day', 'personalized', $1, $2, 2) RETURNING id, root_id`
		args = append(args, rootID)
	}
	if err := f.pool.QueryRow(f.ctx, q, args...).Scan(&id, &root); err != nil {
		f.t.Fatalf("insert workout: %v", err)
	}
	return id, root
}

// log saves a workout log dated at and returns its id.
func (f *workoutLogListFixture) log(at time.Time, workoutID *string, sets ...db.SetLogInput) string {
	f.t.Helper()
	l, err := f.store.Create(f.ctx, workoutID, f.userID, "youLead", 600, nil, nil, db.Readiness{}, nil, nil, sets, nil)
	if err != nil {
		f.t.Fatalf("Create: %v", err)
	}
	if _, err := f.pool.Exec(f.ctx, `UPDATE workout_logs SET date=$2 WHERE id=$1`, l.ID, at); err != nil {
		f.t.Fatalf("date log: %v", err)
	}
	return l.ID
}

func (f *workoutLogListFixture) list(filter db.WorkoutLogFilter) []db.WorkoutLogSummary {
	f.t.Helper()
	logs, err := f.store.ListFiltered(f.ctx, f.userID, filter)
	if err != nil {
		f.t.Fatalf("ListFiltered: %v", err)
	}
	return logs
}

func ids(logs []db.WorkoutLogSummary) []string {
	out := make([]string, len(logs))
	for i, l := range logs {
		out[i] = l.ID
	}
	return out
}

func sameIDs(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

var logDay = time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)

func TestWorkoutLogList_FiltersByWorkoutRootAcrossVersions(t *testing.T) {
	f := newWorkoutLogListFixture(t)
	v1, root := f.workout("")
	v2, _ := f.workout(root)
	other, _ := f.workout("")

	first := f.log(logDay, &v1)
	second := f.log(logDay.AddDate(0, 0, 1), &v2)
	f.log(logDay.AddDate(0, 0, 2), &other)
	f.log(logDay.AddDate(0, 0, 3), nil)

	got := f.list(db.WorkoutLogFilter{WorkoutRootID: root})
	if want := []string{second, first}; !sameIDs(ids(got), want) {
		t.Fatalf("filtered by root: got %v, want %v (newest first, both versions)", ids(got), want)
	}
	if all := f.list(db.WorkoutLogFilter{}); len(all) != 4 {
		t.Fatalf("unfiltered: got %d logs, want 4", len(all))
	}
}

func TestWorkoutLogList_LimitKeepsTheNewest(t *testing.T) {
	f := newWorkoutLogListFixture(t)
	w, root := f.workout("")
	f.log(logDay, &w)
	middle := f.log(logDay.AddDate(0, 0, 1), &w)
	newest := f.log(logDay.AddDate(0, 0, 2), &w)

	got := f.list(db.WorkoutLogFilter{WorkoutRootID: root, Limit: 2})
	if want := []string{newest, middle}; !sameIDs(ids(got), want) {
		t.Fatalf("limit 2: got %v, want %v", ids(got), want)
	}
	if got := f.list(db.WorkoutLogFilter{Limit: 1}); len(got) != 1 || got[0].ID != newest {
		t.Fatalf("limit 1 unfiltered: got %v, want [%s]", ids(got), newest)
	}
}

func TestWorkoutLogList_UnknownRootIsEmpty(t *testing.T) {
	f := newWorkoutLogListFixture(t)
	w, _ := f.workout("")
	f.log(logDay, &w)

	got := f.list(db.WorkoutLogFilter{WorkoutRootID: "00000000-0000-0000-0000-000000000000"})
	if got == nil || len(got) != 0 {
		t.Fatalf("unknown root: got %v, want an empty, non-nil list", got)
	}
}

func TestWorkoutLogList_TotalVolumeConvertsEachSetsUnit(t *testing.T) {
	f := newWorkoutLogListFixture(t)
	f.log(logDay, nil,
		// 100 lb × 5 = 500 lb
		db.SetLogInput{MovementName: "Bench Press", SetNumber: 1, Weight: ptr(100.0), WeightUnit: "lb", Reps: ptr(5)},
		// 20 kg × 10 = 200 kg
		db.SetLogInput{MovementName: "Bench Press", SetNumber: 2, Weight: ptr(20.0), WeightUnit: "kg", Reps: ptr(10)},
		// Each side: 10 kg × 8 + 12 kg × 6 = 152 kg
		db.SetLogInput{MovementName: "Row", SetNumber: 3, Weight: ptr(10.0), WeightUnit: "kg", Reps: ptr(8),
			WeightRight: ptr(12.0), RepsRight: ptr(6)},
		// Bodyweight: no weight, nothing added.
		db.SetLogInput{MovementName: "Push-Up", SetNumber: 4, WeightUnit: "lb", Reps: ptr(20)},
		// Timed: no reps, nothing added.
		db.SetLogInput{MovementName: "Plank", SetNumber: 5, Weight: ptr(25.0), WeightUnit: "lb", DurationSeconds: ptr(60)},
	)

	got := f.list(db.WorkoutLogFilter{})
	if len(got) != 1 {
		t.Fatalf("got %d logs, want 1", len(got))
	}
	wantKg := 500*0.45359237 + 200 + 152
	wantLb := 500 + 352/0.45359237
	if math.Abs(got[0].TotalVolumeKg-wantKg) > 0.05 {
		t.Errorf("total_volume_kg: got %v, want %.1f", got[0].TotalVolumeKg, wantKg)
	}
	if math.Abs(got[0].TotalVolumeLb-wantLb) > 0.05 {
		t.Errorf("total_volume_lb: got %v, want %.1f", got[0].TotalVolumeLb, wantLb)
	}
	if got[0].SetCount != 5 {
		t.Errorf("set_count: got %d, want 5 (the volume join must not change it)", got[0].SetCount)
	}
}

func TestWorkoutLogList_NoLoadedSetsIsZeroVolume(t *testing.T) {
	f := newWorkoutLogListFixture(t)
	f.log(logDay, nil)
	f.log(logDay.AddDate(0, 0, 1), nil,
		db.SetLogInput{MovementName: "Push-Up", SetNumber: 1, WeightUnit: "lb", Reps: ptr(15)})

	for _, l := range f.list(db.WorkoutLogFilter{}) {
		if l.TotalVolumeKg != 0 || l.TotalVolumeLb != 0 {
			t.Errorf("log %s: got %v kg / %v lb, want 0", l.ID, l.TotalVolumeKg, l.TotalVolumeLb)
		}
	}
}

func TestWorkoutLogList_ListIsUnfiltered(t *testing.T) {
	f := newWorkoutLogListFixture(t)
	a, _ := f.workout("")
	b, _ := f.workout("")
	f.log(logDay, &a)
	f.log(logDay, &b)

	logs, err := f.store.List(f.ctx, f.userID)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(logs) != 2 {
		t.Fatalf("List: got %d logs, want 2", len(logs))
	}
}

func TestWorkoutLogDetail_CarriesTheGym(t *testing.T) {
	f := newWorkoutLogListFixture(t)
	var gymID string
	if err := f.pool.QueryRow(f.ctx, `INSERT INTO gyms (name, catalog_status) VALUES ('Detail Gym', 'approved') RETURNING id`).Scan(&gymID); err != nil {
		t.Fatalf("insert gym: %v", err)
	}
	t.Cleanup(func() { f.pool.Exec(f.ctx, `DELETE FROM gyms WHERE id=$1`, gymID) })

	atGym, err := f.store.Create(f.ctx, nil, f.userID, "youLead", 600, nil, nil, db.Readiness{}, nil, &gymID, nil, nil)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	d, err := f.store.GetDetail(f.ctx, atGym.ID, f.userID)
	if err != nil {
		t.Fatalf("GetDetail: %v", err)
	}
	if d.GymID == nil || *d.GymID != gymID || d.GymName == nil || *d.GymName != "Detail Gym" {
		t.Errorf("gym = %v / %v, want %s / Detail Gym", d.GymID, d.GymName, gymID)
	}

	d, err = f.store.GetDetail(f.ctx, f.log(time.Now(), nil), f.userID)
	if err != nil {
		t.Fatalf("GetDetail: %v", err)
	}
	if d.GymID != nil || d.GymName != nil {
		t.Errorf("no-gym log: gym = %v / %v, want nil / nil", d.GymID, d.GymName)
	}
}

// An exercise added mid-session and not kept has no workout exercise, so its
// sets carry the picked exercise's name and keep the order they were logged
// in, not the movement's name in alphabetical order.
func TestWorkoutLogDetail_NamesAddedExercisesInLogOrder(t *testing.T) {
	f := newWorkoutLogListFixture(t)
	workoutID, _ := f.workout("")
	logID := f.log(time.Now(), &workoutID,
		db.SetLogInput{MovementName: "Lunge", ExerciseName: ptr("Bulgarian Split Squat"), SetNumber: 1,
			Weight: ptr(25.0), Reps: ptr(8), WeightRight: ptr(30.0), RepsRight: ptr(6)},
		db.SetLogInput{MovementName: "Anti-Extension", ExerciseName: ptr("Plank"), SetNumber: 2, DurationSeconds: ptr(30)},
		db.SetLogInput{MovementName: "Horizontal Press", SetNumber: 3, Reps: ptr(10)},
	)

	d, err := f.store.GetDetail(f.ctx, logID, f.userID)
	if err != nil {
		t.Fatalf("GetDetail: %v", err)
	}
	if len(d.Sets) != 3 {
		t.Fatalf("got %d sets, want 3", len(d.Sets))
	}
	want := []struct{ movement, exercise string }{
		{"Lunge", "Bulgarian Split Squat"}, {"Anti-Extension", "Plank"}, {"Horizontal Press", ""},
	}
	for i, w := range want {
		s := d.Sets[i]
		got := ""
		if s.ExerciseName != nil {
			got = *s.ExerciseName
		}
		if s.MovementName != w.movement || got != w.exercise {
			t.Errorf("set %d = %s / %q, want %s / %q", i, s.MovementName, got, w.movement, w.exercise)
		}
	}
	if s := d.Sets[0]; *s.Weight != 25 || *s.Reps != 8 || *s.WeightRight != 30 || *s.RepsRight != 6 {
		t.Errorf("unilateral set = L %v@%v R %v@%v, want L 8@25 R 6@30", *s.Reps, *s.Weight, *s.RepsRight, *s.WeightRight)
	}
}

// A set logged after switching to one of the exercise's alternatives is
// titled by the alternative, so History lists it under Incline Bench Press
// rather than the exercise as written (#141).
func TestWorkoutLogDetail_NamesASetByTheAlternativeItWasLoggedAs(t *testing.T) {
	f := newWorkoutLogListFixture(t)
	workouts := db.NewWorkoutStore(f.pool)
	w, err := workouts.Create(f.ctx, f.userID, "Alt Switch", "personalized", "youLead", "full", 60, 0, nil, nil)
	if err != nil {
		t.Fatalf("Create workout: %v", err)
	}
	ex, err := workouts.AddExercise(f.ctx, w.ID, f.userID,
		nil, "Horizontal Press", "Bench Press", "set", "main",
		nil, ptr(8), nil, nil, "bilateral",
		nil, nil, nil, nil, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatalf("AddExercise: %v", err)
	}
	movID := createTestMovementDB(t, f.pool, "Horizontal Press (Incline) Log Detail Test")
	t.Cleanup(func() { f.pool.Exec(f.ctx, `DELETE FROM movements WHERE id=$1`, movID) })
	if _, err := workouts.SetExerciseAlternatives(f.ctx, ex.ID, w.ID, f.userID, []db.WorkoutExerciseAlternativeInput{
		{MovementID: movID, MovementName: "Incline Bench Press"},
	}); err != nil {
		t.Fatalf("SetExerciseAlternatives: %v", err)
	}

	logID := f.log(time.Now(), &w.ID,
		db.SetLogInput{ExerciseID: ex.ID, MovementName: "Horizontal Press", SetNumber: 1, Weight: ptr(135.0), Reps: ptr(8)},
		db.SetLogInput{ExerciseID: ex.ID, MovementName: "Incline Bench Press", SetNumber: 2, Weight: ptr(135.0), Reps: ptr(8)},
	)

	d, err := f.store.GetDetail(f.ctx, logID, f.userID)
	if err != nil {
		t.Fatalf("GetDetail: %v", err)
	}
	got := map[int]string{}
	for _, s := range d.Sets {
		if s.ExerciseName != nil {
			got[s.SetNumber] = *s.ExerciseName
		}
	}
	if got[1] != "Bench Press" || got[2] != "Incline Bench Press" {
		t.Errorf("exercise names by set = %v, want 1: Bench Press, 2: Incline Bench Press", got)
	}
}

// A set the app stamps with the alternative it was logged as is titled by
// that name even when the exercise lists no matching alternative, so History
// doesn't depend on the workout's alternatives still naming it (#147).
func TestWorkoutLogDetail_NamesASetByTheAlternativeItWasStampedWith(t *testing.T) {
	f := newWorkoutLogListFixture(t)
	workouts := db.NewWorkoutStore(f.pool)
	w, err := workouts.Create(f.ctx, f.userID, "Alt Stamp", "personalized", "youLead", "full", 60, 0, nil, nil)
	if err != nil {
		t.Fatalf("Create workout: %v", err)
	}
	ex, err := workouts.AddExercise(f.ctx, w.ID, f.userID,
		nil, "Horizontal Press", "Bench Press", "set", "main",
		nil, ptr(8), nil, nil, "bilateral",
		nil, nil, nil, nil, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatalf("AddExercise: %v", err)
	}

	logID := f.log(time.Now(), &w.ID,
		db.SetLogInput{ExerciseID: ex.ID, MovementName: "Horizontal Press", SetNumber: 1, Weight: ptr(135.0), Reps: ptr(8)},
		db.SetLogInput{ExerciseID: ex.ID, MovementName: "Incline Bench Press", SetNumber: 2, Weight: ptr(135.0), Reps: ptr(8),
			ExerciseName: ptr("Incline Bench Press")},
	)

	d, err := f.store.GetDetail(f.ctx, logID, f.userID)
	if err != nil {
		t.Fatalf("GetDetail: %v", err)
	}
	got := map[int]string{}
	for _, s := range d.Sets {
		if s.ExerciseName != nil {
			got[s.SetNumber] = *s.ExerciseName
		}
	}
	if got[1] != "Bench Press" || got[2] != "Incline Bench Press" {
		t.Errorf("exercise names by set = %v, want 1: Bench Press, 2: Incline Bench Press", got)
	}
}

func TestWorkoutLogStore_Create_RejectsOtherUsersScheduledWorkout(t *testing.T) {
	f := newWorkoutLogListFixture(t)
	ownerID := testutil.User(t, f.pool)
	t.Cleanup(func() { f.pool.Exec(f.ctx, `DELETE FROM users WHERE id=$1`, ownerID) })
	var scheduledID string
	if err := f.pool.QueryRow(f.ctx, `INSERT INTO scheduled_workouts (user_id, date) VALUES ($1, CURRENT_DATE) RETURNING id`, ownerID).Scan(&scheduledID); err != nil {
		t.Fatalf("insert scheduled workout: %v", err)
	}
	_, err := f.store.Create(f.ctx, nil, f.userID, "youLead", 60, nil, nil, db.Readiness{}, &scheduledID, nil, nil, nil)
	if !errors.Is(err, db.ErrScheduledWorkoutNotOwned) {
		t.Fatalf("Create with another user's scheduled workout: got %v, want ErrScheduledWorkoutNotOwned", err)
	}
}

func TestWorkoutLogStore_CreateOnce_ReturnsTheLogSavedUnderTheSameID(t *testing.T) {
	f := newWorkoutLogListFixture(t)
	clientLogID := "0b7e9c1d-2f3a-4b5c-8d6e-7f8091a2b3c4"
	set := db.SetLogInput{MovementName: "Squat", SetNumber: 1, Reps: ptr(5)}

	first, created, err := f.store.CreateOnce(f.ctx, &clientLogID, nil, nil, f.userID, "youLead", 600, nil, nil,
		db.Readiness{}, nil, nil, []db.SetLogInput{set}, nil, nil)
	if err != nil || !created {
		t.Fatalf("first CreateOnce: created=%v err=%v, want created", created, err)
	}
	again, created, err := f.store.CreateOnce(f.ctx, &clientLogID, nil, nil, f.userID, "youLead", 600, nil, nil,
		db.Readiness{}, nil, nil, []db.SetLogInput{set}, nil, nil)
	if err != nil || created {
		t.Fatalf("retried CreateOnce: created=%v err=%v, want not created", created, err)
	}
	if again.ID != first.ID {
		t.Errorf("retried CreateOnce: got log %s, want %s", again.ID, first.ID)
	}
	if got := f.list(db.WorkoutLogFilter{}); len(got) != 1 || got[0].SetCount != 1 {
		t.Errorf("after a retry: got %+v, want one log with one set", got)
	}
}

func TestWorkoutLogStore_CreateOnce_WithoutAnIDAlwaysCreates(t *testing.T) {
	f := newWorkoutLogListFixture(t)
	for i := 0; i < 2; i++ {
		if _, created, err := f.store.CreateOnce(f.ctx, nil, nil, nil, f.userID, "youLead", 600, nil, nil,
			db.Readiness{}, nil, nil, nil, nil, nil); err != nil || !created {
			t.Fatalf("CreateOnce %d: created=%v err=%v, want created", i, created, err)
		}
	}
	if got := f.list(db.WorkoutLogFilter{}); len(got) != 2 {
		t.Errorf("got %d logs, want 2", len(got))
	}
}
