package db_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ADR 031 Task 17: deload offers, decisions and the evidence the rule reads.

func deloadUser(t *testing.T) (*pgxpool.Pool, *db.DeloadStore, string) {
	t.Helper()
	pool := testutil.Connect(t)
	userID := testutil.User(t, pool)
	t.Cleanup(func() {
		ctx := context.Background()
		pool.Exec(ctx, `DELETE FROM workout_logs WHERE created_by=$1`, userID)
		pool.Exec(ctx, `DELETE FROM workouts WHERE created_by=$1`, userID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
	})
	return pool, db.NewDeloadStore(pool), userID
}

func TestDeloadStore_OfferSpacing(t *testing.T) {
	_, store, userID := deloadUser(t)
	ctx := context.Background()
	start := time.Now().Add(-41 * 24 * time.Hour)
	week := 7 * 24 * time.Hour
	interval := 42 * 24 * time.Hour

	first, err := store.Offer(ctx, userID, "load_spike", "Your training load spiked.", 40, start, start.Add(week), interval)
	if err != nil {
		t.Fatal(err)
	}
	if first.Disposition != nil || first.Signal != "load_spike" || first.Reason != "Your training load spiked." {
		t.Errorf("offer = %+v, want an undecided load_spike offer with its reason", first)
	}

	now := start.Add(interval - time.Minute)
	if _, err := store.Offer(ctx, userID, "form_breakdown", "r", 40, now, now.Add(week), interval); !errors.Is(err, db.ErrDeloadTooSoon) {
		t.Errorf("offer inside 42 days: err = %v, want ErrDeloadTooSoon", err)
	}
	now = start.Add(interval)
	if _, err := store.Offer(ctx, userID, "form_breakdown", "r", 40, now, now.Add(week), interval); err != nil {
		t.Errorf("offer at 42 days: %v", err)
	}

	latest, err := store.Latest(ctx, userID, now)
	if err != nil || latest.Signal != "form_breakdown" {
		t.Errorf("latest = %+v, %v; want the form_breakdown offer", latest, err)
	}
	list, err := store.List(ctx, userID, now)
	if err != nil || len(list) != 2 || list[0].Signal != "form_breakdown" {
		t.Errorf("list = %+v, %v; want both, newest first", list, err)
	}
}

// Concurrent offers (two sessions logged at once) still leave one offer.
func TestDeloadStore_OfferSpacingHoldsUnderConcurrency(t *testing.T) {
	pool, store, userID := deloadUser(t)
	ctx := context.Background()
	now := time.Now()
	var wg sync.WaitGroup
	errs := make([]error, 8)
	for i := range errs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, errs[i] = store.Offer(ctx, userID, "load_spike", "r", 40, now, now.Add(7*24*time.Hour), 42*24*time.Hour)
		}(i)
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil && !errors.Is(err, db.ErrDeloadTooSoon) {
			t.Fatalf("concurrent offer: %v", err)
		}
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM deloads WHERE user_id = $1`, userID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("concurrent offers created %d deloads, want 1", n)
	}
}

func TestDeloadStore_RestoreBookkeeping(t *testing.T) {
	pool, store, userID := deloadUser(t)
	ctx := context.Background()
	w, err := db.NewWorkoutStore(pool).CreateWithOrigin(ctx, userID, "Legs", "personalized", "youLead", "full", "ai", 90, 0, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now().Add(-3 * 24 * time.Hour)
	d, err := store.Offer(ctx, userID, "load_spike", "r", 40, start, start.Add(7*24*time.Hour), 42*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := store.AddWorkout(ctx, d.ID, w.ID); err != nil {
			t.Fatalf("AddWorkout #%d: %v", i+1, err)
		}
	}

	if pending, err := store.PendingRestores(ctx, userID, time.Now()); err != nil || len(pending) != 0 {
		t.Errorf("during the deload: pending = %+v, %v; want none", pending, err)
	}
	after := d.EndsAt.Add(time.Minute)
	pending, err := store.PendingRestores(ctx, userID, after)
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 1 || pending[0].DeloadID != d.ID || pending[0].WorkoutID != w.ID || !pending[0].EndsAt.Equal(d.EndsAt) {
		t.Fatalf("after the end: pending = %+v, want the one workout once", pending)
	}
	other := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(context.Background(), `DELETE FROM users WHERE id=$1`, other) })
	if pending, err := store.PendingRestores(ctx, other, after); err != nil || len(pending) != 0 {
		t.Errorf("another user: pending = %+v, %v; want none", pending, err)
	}

	if err := store.MarkRestored(ctx, d.ID, w.ID, after); err != nil {
		t.Fatal(err)
	}
	if pending, err := store.PendingRestores(ctx, userID, after); err != nil || len(pending) != 0 {
		t.Errorf("after MarkRestored: pending = %+v, %v; want none", pending, err)
	}
}

func TestWorkoutStore_LatestAdaptiveWorkoutIDs(t *testing.T) {
	pool, _, userID := deloadUser(t)
	ctx := context.Background()
	workouts := db.NewWorkoutStore(pool)
	ai, err := workouts.CreateWithOrigin(ctx, userID, "Legs", "personalized", "youLead", "full", "ai", 90, 0, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	latest, err := workouts.Update(ctx, ai.ID, userID, "Legs", "youLead", "full", 90, 0, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := workouts.CreateWithOrigin(ctx, userID, "Arms", "personalized", "youLead", "full", "user", 90, 0, nil, nil); err != nil {
		t.Fatal(err)
	}
	other := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(context.Background(), `DELETE FROM workouts WHERE created_by=$1`, other)
		pool.Exec(context.Background(), `DELETE FROM users WHERE id=$1`, other)
	})
	if _, err := workouts.CreateWithOrigin(ctx, other, "Legs", "personalized", "youLead", "full", "ai", 90, 0, nil, nil); err != nil {
		t.Fatal(err)
	}

	ids, err := workouts.LatestAdaptiveWorkoutIDs(ctx, userID)
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 1 || ids[0] != latest.ID {
		t.Errorf("ids = %v, want only the latest version %s of the opted-in workout", ids, latest.ID)
	}
}

func TestDeloadStore_DecideRecordsDisposition(t *testing.T) {
	pool, store, userID := deloadUser(t)
	ctx := context.Background()
	now := time.Now()
	d, err := store.Offer(ctx, userID, "target_misses", "r", 40, now, now.Add(7*24*time.Hour), 42*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}

	other := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(context.Background(), `DELETE FROM users WHERE id=$1`, other) })
	if _, err := store.Decide(ctx, d.ID, other, db.DeloadDismissed, now); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("another user's deload: err = %v, want ErrNoRows", err)
	}

	dismissed, err := store.Decide(ctx, d.ID, userID, db.DeloadDismissed, now)
	if err != nil {
		t.Fatal(err)
	}
	if dismissed.Disposition == nil || *dismissed.Disposition != "dismissed" || dismissed.DecidedAt == nil ||
		dismissed.Status != db.DeloadStatusDismissed || !dismissed.StartsAt.Equal(d.StartsAt) || !dismissed.EndsAt.Equal(d.EndsAt) {
		t.Errorf("dismissed = %+v, want start, end and the dismissal recorded", dismissed)
	}
	if _, err := store.Decide(ctx, d.ID, userID, db.DeloadAccepted, now); !errors.Is(err, db.ErrDeloadDecided) {
		t.Errorf("deciding twice: err = %v, want ErrDeloadDecided", err)
	}
}

func TestDeloadStore_CannotAcceptAnEndedOffer(t *testing.T) {
	_, store, userID := deloadUser(t)
	ctx := context.Background()
	start := time.Now().Add(-8 * 24 * time.Hour)
	d, err := store.Offer(ctx, userID, "load_spike", "r", 40, start, start.Add(7*24*time.Hour), 42*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if d.StatusAt(time.Now()) != db.DeloadStatusExpired {
		t.Errorf("status = %s, want expired", d.StatusAt(time.Now()))
	}
	if _, err := store.Decide(ctx, d.ID, userID, db.DeloadAccepted, time.Now()); !errors.Is(err, db.ErrDeloadDecided) {
		t.Errorf("accepting an ended offer: err = %v, want ErrDeloadDecided", err)
	}
}

func TestDeloadStatusAt(t *testing.T) {
	start := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	accepted, dismissed := db.DeloadAccepted, db.DeloadDismissed
	d := db.Deload{StartsAt: start, EndsAt: start.AddDate(0, 0, 7)}
	during, after := start.AddDate(0, 0, 3), start.AddDate(0, 0, 7)
	cases := []struct {
		disposition *string
		at          time.Time
		want        string
	}{
		{nil, during, db.DeloadStatusOffered},
		{nil, after, db.DeloadStatusExpired},
		{&accepted, during, db.DeloadStatusActive},
		{&accepted, after, db.DeloadStatusCompleted},
		{&dismissed, during, db.DeloadStatusDismissed},
	}
	for _, tc := range cases {
		d.Disposition = tc.disposition
		if got := d.StatusAt(tc.at); got != tc.want {
			t.Errorf("disposition %v at %v: status = %s, want %s", tc.disposition, tc.at, got, tc.want)
		}
	}
}

// logSession logs one free-form session of sets, dated at, and returns its id.
func logSession(t *testing.T, pool *pgxpool.Pool, userID string, at time.Time, rpe *int, duration int, sets []db.SetLogInput) string {
	t.Helper()
	ctx := context.Background()
	log, err := db.NewWorkoutLogStore(pool).Create(ctx, nil, userID, "youLead", duration, nil, rpe, db.Readiness{}, nil, nil, sets, nil)
	if err != nil {
		t.Fatalf("log session: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE workout_logs SET date=$1 WHERE id=$2`, at, log.ID); err != nil {
		t.Fatal(err)
	}
	return log.ID
}

func TestWorkoutLogStore_SessionLoads(t *testing.T) {
	pool, _, userID := deloadUser(t)
	ctx := context.Background()
	now := time.Now()
	logSession(t, pool, userID, now.Add(-48*time.Hour), intPtr(6), 1800, nil)
	logSession(t, pool, userID, now.Add(-24*time.Hour), nil, 1800, nil)
	logSession(t, pool, userID, now.Add(-60*24*time.Hour), intPtr(6), 1800, nil)

	loads, err := db.NewWorkoutLogStore(pool).SessionLoads(ctx, userID, now.Add(-35*24*time.Hour), now)
	if err != nil {
		t.Fatal(err)
	}
	if len(loads) != 1 || loads[0].Load != 180 {
		t.Errorf("loads = %+v, want only the in-window session with effort, at 6 × 30 = 180", loads)
	}
}

func TestWorkoutLogStore_DeloadSessions(t *testing.T) {
	pool, _, userID := deloadUser(t)
	ctx := context.Background()
	now := time.Now()
	formBreakdown := "form_breakdown"
	set := func(movement string, reps, rir int, reason *string) db.SetLogInput {
		return db.SetLogInput{MovementName: movement, SetNumber: 1, Weight: f64(100), WeightUnit: "lb",
			Reps: intPtr(reps), RIR: intPtr(rir), TargetRepsLo: intPtr(6), TargetRepsHi: intPtr(8),
			TargetRirLo: intPtr(1), TargetRirHi: intPtr(2), TerminationReason: reason}
	}
	logSession(t, pool, userID, now.Add(-20*24*time.Hour), nil, 600, []db.SetLogInput{set("Squat", 5, 0, &formBreakdown)})
	for i := 4; i >= 1; i-- {
		logSession(t, pool, userID, now.Add(-time.Duration(i)*24*time.Hour), nil, 600, []db.SetLogInput{set("Squat", 7, 1, nil)})
	}
	logSession(t, pool, userID, now.Add(-2*24*time.Hour), nil, 600, []db.SetLogInput{set("Row", 5, 0, nil)})
	current := logSession(t, pool, userID, now, nil, 600, []db.SetLogInput{
		set("Squat", 6, 2, nil),
		{MovementName: "Squat", SetNumber: 2, Weight: f64(100), WeightUnit: "lb", Reps: intPtr(4), RIR: intPtr(0),
			TargetRepsLo: intPtr(6), TargetRirLo: intPtr(1), TerminationReason: &formBreakdown},
	})

	sessions, err := db.NewWorkoutLogStore(pool).DeloadSessions(ctx, userID, current, 3)
	if err != nil {
		t.Fatal(err)
	}
	var ranked, breakdowns int
	for _, s := range sessions {
		if s.MovementKey != "name:squat" {
			t.Fatalf("session %+v: Row is not in the current log and must not be returned", s)
		}
		if s.Rank != nil {
			ranked++
		}
		if s.FormBreakdown {
			breakdowns++
		}
	}
	if ranked != 3 || breakdowns != 2 {
		t.Errorf("got %d ranked sessions and %d form breakdowns, want the last 3 and both breakdowns: %+v", ranked, breakdowns, sessions)
	}
	first := sessions[0]
	if first.WorkoutLogID != current || first.Rank == nil || *first.Rank != 1 || first.Reps == nil || *first.Reps != 4 || *first.RIR != 0 {
		t.Errorf("newest = %+v, want the current session's final working set (4 reps, RIR 0)", first)
	}
}
