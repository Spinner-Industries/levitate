package db_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func checkpointUser(t *testing.T) (*pgxpool.Pool, *db.CheckpointStore, string) {
	t.Helper()
	pool := testutil.Connect(t)
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(context.Background(), `DELETE FROM users WHERE id=$1`, userID) })
	return pool, db.NewCheckpointStore(pool), userID
}

func sp(s string) *string { return &s }

var allConditionsMet = db.CheckpointResult{
	Reps: 10, LocalMinute: 600, FirstExercise: true, SameWarmup: true, SameEquipmentSetting: true, VolumeReduced: true,
}

// logSetAt logs one working set of movement, dated at.
func logSetAt(t *testing.T, pool *pgxpool.Pool, userID, movement string, at time.Time) {
	t.Helper()
	ctx := context.Background()
	log, err := db.NewWorkoutLogStore(pool).Create(ctx, nil, userID, "youLead", 600, nil, nil, db.Readiness{}, nil, nil, []db.SetLogInput{
		{MovementName: movement, SetNumber: 1, Weight: f64(100), WeightUnit: "lb", Reps: intPtr(5), RIR: intPtr(2)},
	}, nil)
	if err != nil {
		t.Fatalf("log set: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE workout_logs SET date=$1 WHERE id=$2`, at, log.ID); err != nil {
		t.Fatalf("backdate: %v", err)
	}
}

func TestCheckpointStore_ScheduleValidates(t *testing.T) {
	_, store, userID := checkpointUser(t)
	ctx := context.Background()
	when := time.Now().Add(72 * time.Hour)
	for _, tc := range []struct {
		req  db.CheckpointRequest
		want error
	}{
		{db.CheckpointRequest{Slot: "legs", MovementName: "Squat", Load: 100, LoadUnit: "kg", ScheduledFor: when}, db.ErrInvalidCheckpointSlot},
		{db.CheckpointRequest{Slot: "lower", MovementName: " ", Load: 100, LoadUnit: "kg", ScheduledFor: when}, db.ErrInvalidCheckpointMovement},
		{db.CheckpointRequest{Slot: "lower", MovementName: "Squat", Load: 0, LoadUnit: "kg", ScheduledFor: when}, db.ErrInvalidCheckpointLoad},
		{db.CheckpointRequest{Slot: "lower", MovementName: "Squat", Load: 100, LoadUnit: "st", ScheduledFor: when}, db.ErrInvalidCheckpointUnit},
		{db.CheckpointRequest{Slot: "lower", MovementName: "Squat", Load: 100, LoadUnit: "kg"}, db.ErrInvalidCheckpointDate},
	} {
		if _, err := store.Schedule(ctx, userID, tc.req); !errors.Is(err, tc.want) {
			t.Errorf("Schedule(%+v) = %v, want %v", tc.req, err, tc.want)
		}
	}
}

func TestCheckpointStore_OneScheduledPerSlot(t *testing.T) {
	_, store, userID := checkpointUser(t)
	ctx := context.Background()
	req := db.CheckpointRequest{Slot: "upper_pull", MovementName: "Row", Load: 60, LoadUnit: "kg", ScheduledFor: time.Now().Add(72 * time.Hour)}
	if _, err := store.Schedule(ctx, userID, req); err != nil {
		t.Fatalf("Schedule: %v", err)
	}
	if _, err := store.Schedule(ctx, userID, req); !errors.Is(err, db.ErrCheckpointAlreadyScheduled) {
		t.Errorf("second Schedule = %v, want ErrCheckpointAlreadyScheduled", err)
	}
}

func TestCheckpointStore_RecordThenNextInheritsProtocolAfterSixWeeks(t *testing.T) {
	_, store, userID := checkpointUser(t)
	ctx := context.Background()
	first := time.Now().AddDate(0, 0, -50)
	c, err := store.Schedule(ctx, userID, db.CheckpointRequest{
		Slot: "lower", MovementName: "Back Squat", Load: 100, LoadUnit: "kg",
		EquipmentSetting: sp("pins 4"), Warmup: sp("bar x10, 60x5, 80x3"), ScheduledFor: first,
	})
	if err != nil {
		t.Fatalf("Schedule: %v", err)
	}
	r := allConditionsMet
	r.PerformedAt = first
	done, err := store.Record(ctx, c.ID, userID, r)
	if err != nil {
		t.Fatalf("Record: %v", err)
	}
	if done.Status != "completed" || *done.Reps != 10 || !done.Comparable || len(done.Warnings) != 0 {
		t.Errorf("recorded = %+v, want a comparable 10-rep result", done)
	}

	// Inside six weeks of the last: refused.
	if _, err := store.Schedule(ctx, userID, db.CheckpointRequest{Slot: "lower", ScheduledFor: first.AddDate(0, 0, 41)}); !errors.Is(err, db.ErrCheckpointTooSoon) {
		t.Errorf("Schedule at 41 days = %v, want ErrCheckpointTooSoon", err)
	}
	// A different load breaks comparability: refused.
	if _, err := store.Schedule(ctx, userID, db.CheckpointRequest{Slot: "lower", Load: 105, LoadUnit: "kg", ScheduledFor: time.Now()}); !errors.Is(err, db.ErrCheckpointProtocolChanged) {
		t.Errorf("Schedule at a new load = %v, want ErrCheckpointProtocolChanged", err)
	}
	next, err := store.Schedule(ctx, userID, db.CheckpointRequest{Slot: "lower", ScheduledFor: time.Now()})
	if err != nil {
		t.Fatalf("Schedule after six weeks: %v", err)
	}
	if next.MovementName != "Back Squat" || next.Load != 100 || next.LoadUnit != "kg" || next.EquipmentSetting != "pins 4" || next.Warmup != "bar x10, 60x5, 80x3" {
		t.Errorf("next = %+v, want the first checkpoint's protocol", next)
	}

	// Recording before six weeks is refused too (a backdated result).
	early := allConditionsMet
	early.PerformedAt = first.AddDate(0, 0, 30)
	if _, err := store.Record(ctx, next.ID, userID, early); !errors.Is(err, db.ErrCheckpointTooSoon) {
		t.Errorf("Record at 30 days = %v, want ErrCheckpointTooSoon", err)
	}

	list, err := store.List(ctx, userID)
	if err != nil || len(list) != 2 {
		t.Fatalf("List = %v, %v; want 2", list, err)
	}
}

func TestCheckpointStore_RecordWarnsAndRecordsNothingUntilAcknowledged(t *testing.T) {
	_, store, userID := checkpointUser(t)
	ctx := context.Background()
	c, err := store.Schedule(ctx, userID, db.CheckpointRequest{Slot: "upper_push", MovementName: "Bench", Load: 80, LoadUnit: "kg", ScheduledFor: time.Now()})
	if err != nil {
		t.Fatalf("Schedule: %v", err)
	}
	r := allConditionsMet
	r.FirstExercise = false
	_, err = store.Record(ctx, c.ID, userID, r)
	var conditions *db.CheckpointConditionsError
	if !errors.As(err, &conditions) || len(conditions.Warnings) != 1 || conditions.Warnings[0] != "not_first_exercise" {
		t.Fatalf("Record = %v, want a not_first_exercise conditions error", err)
	}
	list, _ := store.List(ctx, userID)
	if len(list) != 1 || list[0].Status != "scheduled" {
		t.Fatalf("after a warning: %+v, want the checkpoint still scheduled", list)
	}

	r.AcknowledgeWarnings = true
	done, err := store.Record(ctx, c.ID, userID, r)
	if err != nil {
		t.Fatalf("acknowledged Record: %v", err)
	}
	if done.Comparable || len(done.Warnings) != 1 || done.Warnings[0] != "not_first_exercise" {
		t.Errorf("acknowledged = %+v, want kept with its warning, not comparable", done)
	}
	if _, err := store.Record(ctx, c.ID, userID, r); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("recording twice = %v, want ErrNoRows", err)
	}
}

func TestCheckpointStore_TrainedRecently(t *testing.T) {
	pool, store, userID := checkpointUser(t)
	ctx := context.Background()
	suffix := uuid.NewString()[:8]
	squat, legPress, curl := "Squat "+suffix, "Leg Press "+suffix, "Curl "+suffix
	var quadID string
	if err := pool.QueryRow(ctx, `INSERT INTO muscles (name, body_region) VALUES ($1, 'quadriceps') RETURNING id`, "Quad "+suffix).Scan(&quadID); err != nil {
		t.Fatalf("muscle: %v", err)
	}
	for _, name := range []string{squat, legPress} {
		if _, err := pool.Exec(ctx,
			`WITH m AS (INSERT INTO movements (name) VALUES ($1) RETURNING id)
			 INSERT INTO movement_muscles (movement_id, muscle_id, is_primary) SELECT id, $2, true FROM m`, name, quadID); err != nil {
			t.Fatalf("movement %s: %v", name, err)
		}
	}
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM movements WHERE name = ANY($1)`, []string{squat, legPress})
		pool.Exec(ctx, `DELETE FROM muscles WHERE id=$1`, quadID)
	})
	at := time.Now()

	trained := func() bool {
		t.Helper()
		got, err := store.TrainedRecently(ctx, userID, squat, at)
		if err != nil {
			t.Fatalf("TrainedRecently: %v", err)
		}
		return got
	}
	if trained() {
		t.Error("no history: want rested")
	}
	logSetAt(t, pool, userID, curl, at.Add(-24*time.Hour))
	logSetAt(t, pool, userID, squat, at.Add(-49*time.Hour))
	logSetAt(t, pool, userID, legPress, at.Add(-time.Hour)) // the checkpoint's own session
	if trained() {
		t.Error("unrelated muscle, a squat 49h ago, and today's session: want rested")
	}
	logSetAt(t, pool, userID, legPress, at.Add(-30*time.Hour))
	if !trained() {
		t.Error("leg press (same primary muscle) 30h ago: want insufficient rest")
	}
}

func TestCheckpointStore_TrainedRecently_SameMovementByName(t *testing.T) {
	pool, store, userID := checkpointUser(t)
	ctx := context.Background()
	at := time.Now()
	logSetAt(t, pool, userID, "uncatalogued press", at.Add(-20*time.Hour))
	got, err := store.TrainedRecently(ctx, userID, "Uncatalogued Press", at)
	if err != nil || !got {
		t.Errorf("TrainedRecently = %v, %v; want true for the same movement 20h ago", got, err)
	}
}

func TestCheckpointStore_Cancel(t *testing.T) {
	pool, store, userID := checkpointUser(t)
	ctx := context.Background()
	c, err := store.Schedule(ctx, userID, db.CheckpointRequest{Slot: "lower", MovementName: "Squat", Load: 100, LoadUnit: "kg", ScheduledFor: time.Now()})
	if err != nil {
		t.Fatalf("Schedule: %v", err)
	}
	otherID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, otherID) })
	if err := store.Cancel(ctx, c.ID, otherID); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("Cancel by another user = %v, want ErrNoRows", err)
	}
	if err := store.Cancel(ctx, c.ID, userID); err != nil {
		t.Fatalf("Cancel: %v", err)
	}
	if err := store.Cancel(ctx, c.ID, userID); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("Cancel twice = %v, want ErrNoRows", err)
	}
}
