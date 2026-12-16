package db_test

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
)

func TestSetExerciseOptional_ChangesOnlyTheFlag(t *testing.T) {
	f := newMoveFixture(t)
	ex := f.exercise(f.a, "Main", "Squat", "", 0)
	if _, err := f.pool.Exec(f.ctx, `UPDATE workout_exercises SET notes='Keep me', video_url='https://example.com/v.mp4' WHERE id=$1`, ex); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(f.ctx, `INSERT INTO workout_exercise_sets (workout_exercise_id, set_index, set_type, reps_lo) VALUES ($1, 0, 'working', 5), ($1, 1, 'working', 5)`, ex); err != nil {
		t.Fatal(err)
	}

	if err := f.store.SetExerciseOptional(f.ctx, ex, f.a, f.userID, true); err != nil {
		t.Fatalf("SetExerciseOptional: %v", err)
	}
	e := findExercise(f.detail(f.a), ex)
	if e == nil || !e.IsOptional || len(e.Sets) != 2 || e.Notes == nil || *e.Notes != "Keep me" {
		t.Errorf("after making optional = %+v, want optional with its sets and notes", e)
	}
	var video *string
	if err := f.pool.QueryRow(f.ctx, `SELECT video_url FROM workout_exercises WHERE id=$1`, ex).Scan(&video); err != nil || video == nil {
		t.Errorf("video_url = %v (%v), want it kept", video, err)
	}
	if err := f.store.SetExerciseOptional(f.ctx, ex, f.a, f.userID, false); err != nil {
		t.Fatal(err)
	}
	if e := findExercise(f.detail(f.a), ex); e == nil || e.IsOptional {
		t.Errorf("after making required = %+v, want required", e)
	}
}

func TestSetExerciseOptional_Rules(t *testing.T) {
	f := newMoveFixture(t)
	choice := f.group(f.a, "Main", "choice", 1)
	member := f.exercise(f.a, "Main", "Option", choice, 0)
	if err := f.store.SetExerciseOptional(f.ctx, member, f.a, f.userID, true); !errors.Is(err, db.ErrChoiceGroupOptionalExercise) {
		t.Errorf("optional choice member: err = %v, want ErrChoiceGroupOptionalExercise", err)
	}
	ex := f.exercise(f.b, "Main", "Row", "", 0)
	if err := f.store.SetExerciseOptional(f.ctx, ex, f.a, f.userID, true); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("exercise of another workout: err = %v, want ErrNoRows", err)
	}
	if err := f.store.SetExerciseOptional(f.ctx, ex, f.b, "00000000-0000-0000-0000-000000000000", true); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("someone else's workout: err = %v, want ErrNoRows", err)
	}
	if _, err := f.pool.Exec(f.ctx, `INSERT INTO workouts (name, workout_type, created_by, root_id, version)
		SELECT name, workout_type, created_by, root_id, version + 1 FROM workouts WHERE id=$1`, f.b); err != nil {
		t.Fatal(err)
	}
	if err := f.store.SetExerciseOptional(f.ctx, ex, f.b, f.userID, true); !errors.Is(err, db.ErrStaleWorkoutVersion) {
		t.Errorf("stale workout: err = %v, want ErrStaleWorkoutVersion", err)
	}
}
