package db_test

import (
	"context"
	"math"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

func TestPersonalRecordStore_ByExercise(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id = ANY($1)`, []string{userID, otherID}) })

	logs := db.NewWorkoutLogStore(pool)
	create := func(owner string, sets ...db.SetLogInput) string {
		t.Helper()
		log, err := logs.Create(ctx, nil, owner, "youLead", 600, nil, nil, db.Readiness{}, nil, nil, sets, nil)
		if err != nil {
			t.Fatalf("Create: %v", err)
		}
		return log.ID
	}
	km, mi, furlong := "km", "mi", "furlong"

	// 220 lb × 3 @ RIR 2 is 99.79 kg with a qualifying e1RM of 116.42 kg.
	first := create(userID,
		db.SetLogInput{MovementName: "Bench", SetNumber: 1, Weight: f64(220), WeightUnit: "lb", Reps: intPtr(3), RIR: intPtr(2)},
		db.SetLogInput{MovementName: "Plank", SetNumber: 1, DurationSeconds: intPtr(60), DurationSecondsRight: intPtr(90)},
		db.SetLogInput{MovementName: "Run", SetNumber: 1, Distance: f64(2), DistanceUnit: &km},
		db.SetLogInput{MovementName: "Run", SetNumber: 2, Distance: f64(2), DistanceUnit: &mi},
		db.SetLogInput{MovementName: "Run", SetNumber: 3, Distance: f64(100), DistanceUnit: &furlong},
		db.SetLogInput{MovementName: "Row Erg", SetNumber: 1, Distance: f64(2), DistanceUnit: &km},
		db.SetLogInput{MovementName: "Deadlift", SetNumber: 1, Weight: f64(140), WeightUnit: "kg", Reps: intPtr(1), DurationSeconds: intPtr(30)},
		db.SetLogInput{MovementName: "Single-arm Row", SetNumber: 1, Weight: f64(20), WeightUnit: "kg", Reps: intPtr(8), RIR: intPtr(2),
			WeightRight: f64(30), RepsRight: intPtr(6), RIRRight: intPtr(2)},
	)
	// 100 kg × 5 without RIR would estimate 116.67 and 100 kg × 10 @ RIR 3
	// (13 effective reps) 133.33 — both beat 116.42, so both must be excluded.
	second := create(userID,
		db.SetLogInput{MovementName: "Bench", SetNumber: 1, Weight: f64(100), WeightUnit: "kg", Reps: intPtr(5)},
		db.SetLogInput{MovementName: "Bench", SetNumber: 2, Weight: f64(100), WeightUnit: "kg", Reps: intPtr(10), RIR: intPtr(3)},
	)
	create(otherID,
		db.SetLogInput{MovementName: "Bench", SetNumber: 1, Weight: f64(300), WeightUnit: "kg", Reps: intPtr(12), RIR: intPtr(0)},
		db.SetLogInput{MovementName: "Squat", SetNumber: 1, Weight: f64(200), WeightUnit: "kg", Reps: intPtr(5)},
	)

	got, err := db.NewPersonalRecordStore(pool).ByExercise(ctx, userID)
	if err != nil {
		t.Fatalf("ByExercise: %v", err)
	}
	byKey := map[string]db.ExerciseRecords{}
	for _, r := range got {
		byKey[r.HistoryKey] = r
	}
	if len(got) != 6 {
		t.Fatalf("ByExercise returned %d keys, want 6 (other user's Squat excluded): %+v", len(got), got)
	}
	setID := func(logID, movement string, n int) string {
		t.Helper()
		var id string
		if err := pool.QueryRow(ctx, `SELECT id FROM set_logs WHERE workout_log_id = $1 AND movement_name = $2 AND set_number = $3`,
			logID, movement, n).Scan(&id); err != nil {
			t.Fatalf("set id: %v", err)
		}
		return id
	}

	bench := byKey["name:bench"]
	if bench.MovementName != "Bench" {
		t.Errorf("bench movement_name = %q", bench.MovementName)
	}
	wantRecord(t, "bench weight", bench.Weight, 100, "kg")
	if bench.Weight != nil && bench.Weight.SetID != setID(second, "Bench", 1) {
		t.Errorf("bench weight set_id = %s, want the earliest 100 kg set %s", bench.Weight.SetID, setID(second, "Bench", 1))
	}
	wantRecord(t, "bench e1rm", bench.E1RM, 220*0.45359237*(1+5.0/30), "kg")
	if bench.E1RM != nil && bench.E1RM.SetID != setID(first, "Bench", 1) {
		t.Errorf("bench e1rm set_id = %s, want the qualifying lb set %s", bench.E1RM.SetID, setID(first, "Bench", 1))
	}
	wantRecord(t, "bench volume", bench.Volume, 1500, "kg")
	if bench.Volume != nil && (bench.Volume.WorkoutLogID != second || bench.Volume.SetID != "") {
		t.Errorf("bench volume = %+v, want workout_log_id %s and no set_id", bench.Volume, second)
	}
	wantLadder(t, "bench", bench.RepLadder, []db.RepLadderEntry{{WeightKg: 99.79, Reps: 3}, {WeightKg: 100, Reps: 10}})
	if bench.Duration != nil || bench.Distance != nil {
		t.Errorf("bench duration/distance = %+v / %+v, want none", bench.Duration, bench.Distance)
	}

	row := byKey["name:single-arm row"]
	wantRecord(t, "row weight", row.Weight, 30, "kg")
	wantRecord(t, "row e1rm", row.E1RM, 30*(1+8.0/30), "kg")
	wantRecord(t, "row volume", row.Volume, 20*8+30*6, "kg")
	wantLadder(t, "row", row.RepLadder, []db.RepLadderEntry{{WeightKg: 20, Reps: 8}, {WeightKg: 30, Reps: 6}})

	plank := byKey["name:plank"]
	wantRecord(t, "plank duration", plank.Duration, 90, "s")
	if plank.Weight != nil || plank.Volume != nil || len(plank.RepLadder) != 0 {
		t.Errorf("plank = %+v, want only a duration", plank)
	}

	run := byKey["name:run"]
	wantRecord(t, "run distance", run.Distance, 2*1609.344, "m")
	if run.Distance != nil && run.Distance.SetID != setID(first, "Run", 2) {
		t.Errorf("run distance set_id = %s, want the mi set %s (furlong excluded)", run.Distance.SetID, setID(first, "Run", 2))
	}
	wantRecord(t, "row erg distance", byKey["name:row erg"].Distance, 2000, "m")

	deadlift := byKey["name:deadlift"]
	wantRecord(t, "deadlift weight", deadlift.Weight, 140, "kg")
	if deadlift.Duration != nil {
		t.Errorf("deadlift duration = %+v, want none without timer history", deadlift.Duration)
	}
}

func TestPersonalRecordStore_ByExercise_Empty(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	got, err := db.NewPersonalRecordStore(pool).ByExercise(ctx, userID)
	if err != nil || got == nil || len(got) != 0 {
		t.Errorf("ByExercise = %v, %v; want empty non-nil slice", got, err)
	}
}

func wantRecord(t *testing.T, label string, got *db.PersonalRecord, value float64, unit string) {
	t.Helper()
	if got == nil {
		t.Errorf("%s: missing, want %v %s", label, value, unit)
		return
	}
	if math.Abs(got.Value-value) > 1e-6 || got.Unit != unit || got.AchievedAt.IsZero() {
		t.Errorf("%s = %+v, want %v %s", label, *got, value, unit)
	}
}

func wantLadder(t *testing.T, label string, got, want []db.RepLadderEntry) {
	t.Helper()
	if len(got) != len(want) {
		t.Errorf("%s rep_ladder = %+v, want %+v", label, got, want)
		return
	}
	for i := range want {
		if math.Abs(got[i].WeightKg-want[i].WeightKg) > 1e-9 || got[i].Reps != want[i].Reps {
			t.Errorf("%s rep_ladder = %+v, want %+v", label, got, want)
			return
		}
	}
}

// A set with no movement identity (exercise deleted, no name) is skipped rather
// than failing every record with a NULL-name scan error.
func TestPersonalRecordStore_ByExercise_SkipsSetsWithNoMovement(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	log, err := db.NewWorkoutLogStore(pool).Create(ctx, nil, userID, "youLead", 600, nil, nil, db.Readiness{}, nil, nil, []db.SetLogInput{
		{MovementName: "Bench", SetNumber: 1, Weight: f64(100), WeightUnit: "kg", Reps: intPtr(5), RIR: intPtr(1)},
		{MovementName: "Orphan", SetNumber: 2, Weight: f64(100), WeightUnit: "kg", Reps: intPtr(5), RIR: intPtr(1)},
	}, nil)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE set_logs SET movement_name = '', exercise_id = NULL
		WHERE workout_log_id = $1 AND set_number = 2`, log.ID); err != nil {
		t.Fatalf("orphan the set: %v", err)
	}

	got, err := db.NewPersonalRecordStore(pool).ByExercise(ctx, userID)
	if err != nil {
		t.Fatalf("ByExercise: %v", err)
	}
	if len(got) != 1 || got[0].HistoryKey != "name:bench" {
		t.Errorf("ByExercise = %+v, want only Bench", got)
	}
}
