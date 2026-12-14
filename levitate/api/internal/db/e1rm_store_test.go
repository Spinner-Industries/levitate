package db_test

import (
	"context"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

func TestE1RMStore_ByMovement(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id = ANY($1)`, []string{userID, otherID}) })

	logs := db.NewWorkoutLogStore(pool)
	working, warmup := "working", "warmup"
	for _, owner := range []string{userID, otherID} {
		if _, err := logs.Create(ctx, nil, owner, "youLead", 600, nil, nil, db.Readiness{}, nil, nil, []db.SetLogInput{
			{MovementName: "Bench", SetNumber: 1, Weight: f64(100), WeightUnit: "lb", Reps: intPtr(5), RIR: intPtr(1), SetType: &working},
			{MovementName: "Bench", SetNumber: 2, Weight: f64(300), WeightUnit: "lb", Reps: intPtr(5), RIR: intPtr(1), SetType: &warmup},
		}, nil); err != nil {
			t.Fatalf("Create: %v", err)
		}
	}

	got, err := db.NewE1RMStore(pool).ByMovement(ctx, userID, "lb")
	if err != nil {
		t.Fatalf("ByMovement: %v", err)
	}
	if len(got) != 1 || got[0].MovementName != "Bench" || got[0].Unit != "lb" || len(got[0].Sessions) != 1 {
		t.Fatalf("ByMovement = %+v, want one Bench session", got)
	}
	s := got[0].Sessions[0]
	if !approx(s.E1RM, 120) || s.QualifyingSets != 1 || s.Side != db.SideBoth {
		t.Errorf("session = %+v, want 120 from 1 qualifying set (warmup excluded)", s)
	}
}

func TestE1RMStore_ByMovement_Empty(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	got, err := db.NewE1RMStore(pool).ByMovement(ctx, userID, "kg")
	if err != nil || got == nil || len(got) != 0 {
		t.Errorf("ByMovement = %v, %v; want empty non-nil slice", got, err)
	}
}

// A set whose workout exercise was deleted (exercise_id SET NULL) and that has
// no movement name has no identity. It is skipped, and doesn't fail the whole
// list by scanning a NULL name.
func TestE1RMStore_ByMovement_SkipsSetsWithNoMovement(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	log, err := db.NewWorkoutLogStore(pool).Create(ctx, nil, userID, "youLead", 600, nil, nil, db.Readiness{}, nil, nil, []db.SetLogInput{
		{MovementName: "Bench", SetNumber: 1, Weight: f64(100), WeightUnit: "lb", Reps: intPtr(5), RIR: intPtr(1)},
		{MovementName: "Orphan", SetNumber: 2, Weight: f64(100), WeightUnit: "lb", Reps: intPtr(5), RIR: intPtr(1)},
	}, nil)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE set_logs SET movement_name = '', exercise_id = NULL, weight_unit = NULL
		WHERE workout_log_id = $1 AND set_number = 2`, log.ID); err != nil {
		t.Fatalf("orphan the set: %v", err)
	}

	got, err := db.NewE1RMStore(pool).ByMovement(ctx, userID, "lb")
	if err != nil {
		t.Fatalf("ByMovement: %v", err)
	}
	if len(got) != 1 || got[0].MovementName != "Bench" {
		t.Errorf("ByMovement = %+v, want only Bench", got)
	}
}
