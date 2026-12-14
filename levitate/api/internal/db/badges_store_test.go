package db_test

import (
	"context"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5/pgxpool"
)

// badgeWeek is a Monday at noon UTC; every badge fixture dates logs from it.
var badgeWeek = time.Date(2025, 1, 6, 12, 0, 0, 0, time.UTC)

type badgeFixture struct {
	t      *testing.T
	ctx    context.Context
	pool   *pgxpool.Pool
	store  *db.BadgeStore
	userID string
	dates  map[string]time.Time
}

func newBadgeFixture(t *testing.T) *badgeFixture {
	t.Helper()
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM workout_logs WHERE created_by=$1`, userID)
		pool.Exec(ctx, `DELETE FROM workouts WHERE created_by=$1`, userID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
	})
	return &badgeFixture{t: t, ctx: ctx, pool: pool, store: db.NewBadgeStore(pool), userID: userID, dates: map[string]time.Time{}}
}

// log saves a workout log dated at and returns its id.
func (f *badgeFixture) log(at time.Time, workoutID *string, sets ...db.SetLogInput) string {
	f.t.Helper()
	l, err := db.NewWorkoutLogStore(f.pool).Create(f.ctx, workoutID, f.userID, "youLead", 600, nil, nil, db.Readiness{}, nil, nil, sets, nil)
	if err != nil {
		f.t.Fatalf("Create: %v", err)
	}
	if _, err := f.pool.Exec(f.ctx, `UPDATE workout_logs SET date=$2 WHERE id=$1`, l.ID, at); err != nil {
		f.t.Fatalf("date log: %v", err)
	}
	f.dates[l.ID] = at
	return l.ID
}

func (f *badgeFixture) evaluate(logID string) []db.EarnedBadge {
	f.t.Helper()
	earned, err := f.store.Evaluate(f.ctx, f.userID, logID)
	if err != nil {
		f.t.Fatalf("Evaluate: %v", err)
	}
	if earned == nil {
		f.t.Fatal("Evaluate returned nil, want a non-nil slice")
	}
	return earned
}

type storedBadge struct {
	subject      string
	tier         int
	earnedAt     time.Time
	workoutLogID string
}

// stored returns the user's rows for one family, ordered by subject and tier.
func (f *badgeFixture) stored(badgeKey string) []storedBadge {
	f.t.Helper()
	rows, err := f.pool.Query(f.ctx,
		`SELECT subject, tier, earned_at, workout_log_id::text FROM user_badges
		 WHERE user_id=$1 AND badge_key=$2 ORDER BY subject, tier`, f.userID, badgeKey)
	if err != nil {
		f.t.Fatal(err)
	}
	defer rows.Close()
	var out []storedBadge
	for rows.Next() {
		var b storedBadge
		if err := rows.Scan(&b.subject, &b.tier, &b.earnedAt, &b.workoutLogID); err != nil {
			f.t.Fatal(err)
		}
		out = append(out, b)
	}
	return out
}

// wantStored asserts a family's rows are exactly these tiers, each attributed
// to the given log and dated with it.
func (f *badgeFixture) wantStored(badgeKey string, want map[int]string) {
	f.t.Helper()
	got := f.stored(badgeKey)
	if len(got) != len(want) {
		f.t.Fatalf("%s rows = %+v, want tiers %v", badgeKey, got, want)
	}
	for _, b := range got {
		logID, ok := want[b.tier]
		if !ok || b.workoutLogID != logID || !b.earnedAt.Equal(f.dates[logID]) {
			f.t.Errorf("%s tier %d = %+v, want log %s at %v", badgeKey, b.tier, b, logID, f.dates[logID])
		}
	}
}

func TestBadgeStore_Evaluate_TenthWorkout(t *testing.T) {
	f := newBadgeFixture(t)
	var logIDs []string
	for i := range 10 {
		logIDs = append(logIDs, f.log(badgeWeek.Add(time.Duration(i)*time.Hour), nil))
		if i == 8 {
			if earned := f.evaluate(logIDs[8]); len(earned) != 0 {
				t.Fatalf("9th workout earned %+v, want nothing", earned)
			}
		}
	}

	earned := f.evaluate(logIDs[9])
	if len(earned) != 1 {
		t.Fatalf("10th workout earned %+v, want workouts tier 10", earned)
	}
	b := earned[0]
	if b.BadgeKey != db.BadgeWorkouts || b.Tier != 10 || b.Subject != "" || b.SubjectName != "" ||
		b.WorkoutLogID == nil || *b.WorkoutLogID != logIDs[9] || !b.EarnedAt.Equal(f.dates[logIDs[9]]) {
		t.Errorf("earned = %+v, want workouts 10 by the 10th log", b)
	}
	f.wantStored(db.BadgeWorkouts, map[int]string{10: logIDs[9]})
}

func TestBadgeStore_Evaluate_BackfillsHistorySilently(t *testing.T) {
	f := newBadgeFixture(t)
	var logIDs []string
	for i := range 30 {
		logIDs = append(logIDs, f.log(badgeWeek.Add(time.Duration(i)*time.Hour), nil))
	}

	if earned := f.evaluate(logIDs[29]); len(earned) != 0 {
		t.Fatalf("first evaluation earned %+v, want nothing (tiers crossed by earlier logs)", earned)
	}
	f.wantStored(db.BadgeWorkouts, map[int]string{10: logIDs[9], 25: logIDs[24]})

	if earned := f.evaluate(logIDs[29]); len(earned) != 0 {
		t.Fatalf("second evaluation earned %+v, want nothing", earned)
	}
	f.wantStored(db.BadgeWorkouts, map[int]string{10: logIDs[9], 25: logIDs[24]})
}

func TestBadgeStore_Evaluate_StreakWeeks(t *testing.T) {
	f := newBadgeFixture(t)
	week := func(n int, hours int) time.Time {
		return badgeWeek.AddDate(0, 0, 7*n).Add(time.Duration(hours) * time.Hour)
	}
	f.log(week(0, 0), nil)
	w1 := f.log(week(1, 0), nil)
	f.log(week(1, 24), nil) // a second log in a week never moves the crossing
	f.log(week(2, 48), nil)
	w3 := f.log(week(3, 0), nil)

	earned := f.evaluate(w3)
	if len(earned) != 1 || earned[0].BadgeKey != db.BadgeStreakWeeks || earned[0].Tier != 4 {
		t.Fatalf("4th consecutive week earned %+v, want streak_weeks 4 only (2 is backfilled)", earned)
	}
	f.wantStored(db.BadgeStreakWeeks, map[int]string{2: w1, 4: w3})

	// Two empty weeks break the run; a new 2-week run must not earn 2 again.
	f.log(week(6, 0), nil)
	w7 := f.log(week(7, 0), nil)
	if earned := f.evaluate(w7); len(earned) != 0 {
		t.Fatalf("second 2-week run earned %+v, want nothing", earned)
	}
	f.wantStored(db.BadgeStreakWeeks, map[int]string{2: w1, 4: w3})
}

func TestBadgeStore_Evaluate_TonnageCrossesOnExactSet(t *testing.T) {
	f := newBadgeFixture(t)
	bench := func(weight float64, unit string, reps int) db.SetLogInput {
		return db.SetLogInput{MovementName: "Bench", SetNumber: 1, Weight: f64(weight), WeightUnit: unit, Reps: intPtr(reps)}
	}
	// 2 × 10 000 lb is 9 071.85 kg; 92.8 kg × 10 leaves it at 9 999.85 kg.
	f.log(badgeWeek, nil, bench(1000, "lb", 10))
	f.log(badgeWeek.Add(time.Hour), nil, bench(1000, "lb", 10))
	below := f.log(badgeWeek.Add(2*time.Hour), nil, bench(92.8, "kg", 10))
	if earned := f.evaluate(below); len(earned) != 0 {
		t.Fatalf("9 999.85 kg earned %+v, want nothing", earned)
	}
	if got := f.stored(db.BadgeTonnageKg); len(got) != 0 {
		t.Fatalf("tonnage rows = %+v, want none below 10 000 kg", got)
	}

	crossing := f.log(badgeWeek.Add(3*time.Hour), nil, bench(1, "kg", 1))
	earned := f.evaluate(crossing)
	if len(earned) != 1 || earned[0].BadgeKey != db.BadgeTonnageKg || earned[0].Tier != 10_000 {
		t.Fatalf("crossing log earned %+v, want tonnage_kg 10000", earned)
	}
	f.wantStored(db.BadgeTonnageKg, map[int]string{10_000: crossing})
}

func TestBadgeStore_Evaluate_MovementSessionsByHistoryKey(t *testing.T) {
	f := newBadgeFixture(t)
	w, err := db.NewWorkoutStore(f.pool).CreateWithOrigin(f.ctx, f.userID, "Legs", "personalized", "youLead", "full", "ai", 90, 0, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	var exerciseID string
	if err := f.pool.QueryRow(f.ctx, `
		INSERT INTO workout_exercises (workout_id, movement_name, exercise_name, exercise_type, section, section_id, sort_order)
		SELECT $1, 'Goblet Squat', 'Goblet Squat', 'set', 'main', id, 0
		FROM workout_sections WHERE workout_id = $1 AND name = 'Main' RETURNING id`, w.ID).Scan(&exerciseID); err != nil {
		t.Fatal(err)
	}
	// Catalog sessions carry no movement name of their own, so they key off
	// the workout exercise; free-form sessions key off the logged name.
	catalog := db.SetLogInput{ExerciseID: exerciseID, SetNumber: 1, Weight: f64(20), WeightUnit: "kg", Reps: intPtr(10)}
	freeForm := db.SetLogInput{MovementName: "Goblet Squat ", SetNumber: 1, Weight: f64(20), WeightUnit: "kg", Reps: intPtr(10)}
	var logIDs []string
	for i := range 10 {
		set := freeForm
		var workoutID *string
		if i%2 == 0 {
			set, workoutID = catalog, &w.ID
		}
		logIDs = append(logIDs, f.log(badgeWeek.Add(time.Duration(i)*time.Hour), workoutID, set))
	}

	// The 10th log is also the 10th workout, so it earns that tier too.
	var movement []db.EarnedBadge
	for _, b := range f.evaluate(logIDs[9]) {
		if b.BadgeKey != db.BadgeWorkouts {
			movement = append(movement, b)
		}
	}
	if len(movement) != 1 {
		t.Fatalf("10th session earned %+v, want movement_sessions 10", movement)
	}
	b := movement[0]
	if b.BadgeKey != db.BadgeMovementSessions || b.Tier != 10 || b.Subject != "name:goblet squat" || b.SubjectName != "Goblet Squat" {
		t.Errorf("earned = %+v, want movement_sessions 10 for name:goblet squat named Goblet Squat", b)
	}
	f.wantStored(db.BadgeMovementSessions, map[int]string{10: logIDs[9]})
}

func TestBadgeStore_Progress_LapsedStreakAndUnstoredTiers(t *testing.T) {
	f := newBadgeFixture(t)
	// A 4-week run long ago, never evaluated: tiers 2 and 4 are reached by
	// history but have no rows yet.
	for n := range 4 {
		f.log(badgeWeek.AddDate(0, 0, 7*n), nil)
	}

	progress, err := f.store.Progress(f.ctx, f.userID)
	if err != nil {
		t.Fatalf("Progress: %v", err)
	}
	byKey := map[string]db.BadgeProgress{}
	for _, p := range progress {
		byKey[p.BadgeKey] = p
	}
	if len(progress) != 3 {
		t.Fatalf("progress = %+v, want workouts, streak_weeks and tonnage_kg only", progress)
	}
	if s := byKey[db.BadgeStreakWeeks]; s.Current != 0 || s.NextTier == nil || *s.NextTier != 8 {
		t.Errorf("streak = %+v, want a lapsed run (0) toward 8, past the reached 2 and 4", s)
	}
	if w := byKey[db.BadgeWorkouts]; w.Current != 4 || w.NextTier == nil || *w.NextTier != 10 || len(w.Tiers) != len(db.WorkoutsTiers) {
		t.Errorf("workouts = %+v, want 4 toward 10", w)
	}
	if tn := byKey[db.BadgeTonnageKg]; tn.Current != 0 || tn.NextTier == nil || *tn.NextTier != 10_000 {
		t.Errorf("tonnage = %+v, want 0 toward 10000", tn)
	}
}
