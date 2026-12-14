package db_test

import (
	"context"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ADR 031 Task 18: what the volume escalation rule reads, and its record.

type escalationFixture struct {
	t       *testing.T
	ctx     context.Context
	pool    *pgxpool.Pool
	store   *db.EscalationStore
	userID  string
	group   string
	movedID string
}

func newEscalationFixture(t *testing.T) *escalationFixture {
	t.Helper()
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	suffix := uuid.NewString()[:8]
	group := "Chest " + suffix
	var muscleID, movementID string
	if err := pool.QueryRow(ctx, `INSERT INTO muscles (name, muscle_group, body_region) VALUES ($1, $2, 'chest') RETURNING id`,
		"Pec "+suffix, group).Scan(&muscleID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx,
		`WITH m AS (INSERT INTO movements (name) VALUES ($1) RETURNING id)
		 INSERT INTO movement_muscles (movement_id, muscle_id, is_primary) SELECT id, $2, true FROM m RETURNING movement_id`,
		"Bench "+suffix, muscleID).Scan(&movementID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM workouts WHERE created_by=$1`, userID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
		pool.Exec(ctx, `DELETE FROM movements WHERE id=$1`, movementID)
		pool.Exec(ctx, `DELETE FROM muscles WHERE id=$1`, muscleID)
	})
	return &escalationFixture{t: t, ctx: ctx, pool: pool, store: db.NewEscalationStore(pool), userID: userID, group: group, movedID: movementID}
}

// workout creates a workout with one exercise of the fixture's movement
// carrying the given number of working sets (plus one warm-up).
func (f *escalationFixture) workout(working int) string {
	f.t.Helper()
	store := db.NewWorkoutStore(f.pool)
	w, err := store.CreateWithOrigin(f.ctx, f.userID, "Push "+uuid.NewString()[:8], "personalized", "youLead", "full", "ai", 90, 0, nil, nil)
	if err != nil {
		f.t.Fatal(err)
	}
	var exerciseID string
	if err := f.pool.QueryRow(f.ctx, `
		INSERT INTO workout_exercises (workout_id, movement_id, movement_name, exercise_name, exercise_type, section, section_id, sort_order)
		SELECT $1, $2, 'Bench', 'Bench Press', 'set', 'main', id, 0
		FROM workout_sections WHERE workout_id = $1 AND name = 'Main' RETURNING id`, w.ID, f.movedID).Scan(&exerciseID); err != nil {
		f.t.Fatal(err)
	}
	sets := []db.WorkoutExerciseSetInput{{SetIndex: 0, SetType: "warmup", RepsLo: intPtr(10)}}
	for i := 0; i < working; i++ {
		sets = append(sets, db.WorkoutExerciseSetInput{SetIndex: i + 1, SetType: "working", RepsLo: intPtr(8)})
	}
	if _, err := store.SetExerciseSets(f.ctx, exerciseID, w.ID, f.userID, sets); err != nil {
		f.t.Fatal(err)
	}
	return w.ID
}

func (f *escalationFixture) queue(workoutID *string, weeksAgo, timesPerWeek, completed int) {
	f.t.Helper()
	if _, err := f.pool.Exec(f.ctx,
		`INSERT INTO queued_workouts (user_id, workout_id, workout_name, times_per_week, completed_count, week_start)
		 VALUES ($1, $2, 'Push', $3, $4, (CURRENT_DATE - EXTRACT(DOW FROM CURRENT_DATE)::int)::date - 7 * $5)`,
		f.userID, workoutID, timesPerWeek, completed, weeksAgo); err != nil {
		f.t.Fatal(err)
	}
}

func TestEscalationStore_PrimaryMuscleGroups(t *testing.T) {
	f := newEscalationFixture(t)
	groups, err := f.store.PrimaryMuscleGroups(f.ctx, []string{f.movedID, uuid.NewString()})
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 1 || groups[f.movedID] != f.group {
		t.Errorf("groups = %v, want only %s → %s", groups, f.movedID, f.group)
	}
}

func TestEscalationStore_ScheduleAdherence(t *testing.T) {
	f := newEscalationFixture(t)
	f.queue(nil, 3, 2, 2)
	f.queue(nil, 2, 2, 1)
	f.queue(nil, 1, 2, 2)
	f.queue(nil, 0, 2, 2)
	f.queue(nil, 6, 2, 0) // outside the dates

	now := time.Now()
	completed, scheduled, err := f.store.ScheduleAdherence(f.ctx, f.userID, now.AddDate(0, 0, -21), now)
	if err != nil {
		t.Fatal(err)
	}
	if completed != 7 || scheduled != 8 {
		t.Errorf("adherence = %d/%d, want 7/8 over the four weeks overlapping the dates", completed, scheduled)
	}
}

func TestEscalationStore_WeeklyPrescribedSetsAndTimesPerWeek(t *testing.T) {
	f := newEscalationFixture(t)
	w := f.workout(4)
	f.queue(&w, 0, 2, 0)
	f.queue(&w, 1, 3, 0) // last week: not counted

	weekly, err := f.store.WeeklyPrescribedSets(f.ctx, f.userID, f.group)
	if err != nil {
		t.Fatal(err)
	}
	if weekly != 8 {
		t.Errorf("weekly sets = %d, want 4 working sets × 2 a week", weekly)
	}
	if other, _ := f.store.WeeklyPrescribedSets(f.ctx, f.userID, "Legs"); other != 0 {
		t.Errorf("another group's weekly sets = %d, want 0", other)
	}
	times, err := f.store.QueuedTimesPerWeek(f.ctx, f.userID, w)
	if err != nil || times != 2 {
		t.Errorf("times per week = %d (%v), want 2", times, err)
	}
	unqueued := f.workout(3)
	if times, _ := f.store.QueuedTimesPerWeek(f.ctx, f.userID, unqueued); times != 0 {
		t.Errorf("unqueued workout's times per week = %d, want 0", times)
	}
}

func TestEscalationStore_RecordAndLastEscalation(t *testing.T) {
	f := newEscalationFixture(t)
	if last, err := f.store.LastEscalation(f.ctx, f.userID, f.group); err != nil || last != nil {
		t.Fatalf("before any: %v, %v; want nil", last, err)
	}
	w := f.workout(3)
	rec, err := f.store.Record(f.ctx, db.VolumeEscalation{UserID: f.userID, MuscleGroup: f.group, WorkoutID: w,
		ExerciseName: "Bench Press", WeeklySetsBefore: 12, WeeklySetsAfter: 13, Reason: "Trying one more working set."})
	if err != nil || rec.ID == "" {
		t.Fatalf("record: %+v, %v", rec, err)
	}
	last, err := f.store.LastEscalation(f.ctx, f.userID, f.group)
	if err != nil || last == nil || !last.Equal(rec.CreatedAt) {
		t.Errorf("last = %v (%v), want %v", last, err, rec.CreatedAt)
	}
}

func TestDeloadStore_LatestAcceptedDeloadEnd(t *testing.T) {
	_, store, userID := deloadUser(t)
	ctx := context.Background()
	if end, err := store.LatestAcceptedDeloadEnd(ctx, userID); err != nil || end != nil {
		t.Fatalf("no deloads: %v, %v; want nil", end, err)
	}
	now := time.Now()
	d, err := store.Offer(ctx, userID, "load_spike", "r", 40, now, now.Add(7*24*time.Hour), 42*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if end, _ := store.LatestAcceptedDeloadEnd(ctx, userID); end != nil {
		t.Errorf("an open offer counted as accepted: %v", end)
	}
	if _, err := store.Decide(ctx, d.ID, userID, db.DeloadAccepted, now); err != nil {
		t.Fatal(err)
	}
	if end, err := store.LatestAcceptedDeloadEnd(ctx, userID); err != nil || end == nil || !end.Equal(d.EndsAt) {
		t.Errorf("accepted: end = %v (%v), want %v", end, err, d.EndsAt)
	}
}
