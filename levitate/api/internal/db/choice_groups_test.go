package db_test

import (
	"context"
	"errors"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

func TestWorkoutStore_ChoiceMembershipInvariantAndAtomicDelete(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })
	store := db.NewWorkoutStore(pool)
	w, err := store.Create(ctx, userID, "Choice membership", "personalized", "youLead", "full", 60, 0, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	sectionID := w.ID
	if err := pool.QueryRow(ctx, `SELECT id FROM workout_sections WHERE workout_id=$1 AND lower(name)='main'`, w.ID).Scan(&sectionID); err != nil {
		t.Fatal(err)
	}
	var groupID, a, b string
	if err := pool.QueryRow(ctx, `INSERT INTO workout_supersets (workout_id,name,section,section_id,group_kind) VALUES ($1,'Either','main',$2,'choice') RETURNING id`, w.ID, sectionID).Scan(&groupID); err != nil {
		t.Fatal(err)
	}
	for i, dst := range []*string{&a, &b} {
		if err := pool.QueryRow(ctx, `INSERT INTO workout_exercises (workout_id,exercise_name,section,section_id,superset_id) VALUES ($1,$2,'main',$3,$4) RETURNING id`, w.ID, string(rune('A'+i)), sectionID, groupID).Scan(dst); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.DeleteExercise(ctx, a, w.ID, userID); !errors.Is(err, db.ErrChoiceGroupInvariant) {
		t.Fatalf("DeleteExercise: got %v, want choice invariant", err)
	}
	_, err = store.UpdateExercise(ctx, a, w.ID, userID, nil, "A", "A", "set", "main", nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, false, nil, nil)
	if !errors.Is(err, db.ErrChoiceGroupInvariant) {
		t.Fatalf("ungroup: got %v, want choice invariant", err)
	}
	var targetID string
	if err := pool.QueryRow(ctx, `INSERT INTO workout_supersets (workout_id,name,section,section_id) VALUES ($1,'Target','main',$2) RETURNING id`, w.ID, sectionID).Scan(&targetID); err != nil {
		t.Fatal(err)
	}
	_, err = store.UpdateExercise(ctx, a, w.ID, userID, nil, "A", "A", "set", "main", nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, &targetID, false, nil, nil)
	if !errors.Is(err, db.ErrChoiceGroupInvariant) {
		t.Fatalf("reassign: got %v, want choice invariant", err)
	}
	if err := store.DeleteSuperset(ctx, groupID, w.ID, userID); err != nil {
		t.Fatal(err)
	}
	var groupCount, groupedCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM workout_supersets WHERE id=$1`, groupID).Scan(&groupCount); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM workout_exercises WHERE workout_id=$1 AND superset_id IS NOT NULL`, w.ID).Scan(&groupedCount); err != nil {
		t.Fatal(err)
	}
	if groupCount != 0 || groupedCount != 0 {
		t.Fatalf("group=%d grouped=%d, want both zero", groupCount, groupedCount)
	}
}

func TestWorkoutStore_ChoiceRejectsOptionalExercise(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })
	store := db.NewWorkoutStore(pool)
	w, err := store.Create(ctx, userID, "Optional choice", "personalized", "youLead", "full", 60, 0, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	var sectionID, groupID, exerciseID string
	if err := pool.QueryRow(ctx, `SELECT id FROM workout_sections WHERE workout_id=$1 AND lower(name)='main'`, w.ID).Scan(&sectionID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO workout_supersets (workout_id,name,section,section_id,group_kind) VALUES ($1,'Either','main',$2,'choice') RETURNING id`, w.ID, sectionID).Scan(&groupID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO workout_exercises (workout_id,exercise_name,section,section_id,is_optional) VALUES ($1,'Optional','main',$2,true) RETURNING id`, w.ID, sectionID).Scan(&exerciseID); err != nil {
		t.Fatal(err)
	}
	_, err = store.UpdateExerciseWithSectionAndOptional(ctx, exerciseID, w.ID, userID, nil, "Optional", "Optional", "set", "main", nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, &groupID, true, false, nil, nil)
	if !errors.Is(err, db.ErrChoiceGroupOptionalExercise) {
		t.Fatalf("UpdateExercise: got %v", err)
	}
}

// A note logged against an exercise must not block deleting it from the
// workout: exercise_log_notes.exercise_id has no ON DELETE action.
func TestWorkoutStore_DeleteExerciseWithLoggedNote(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })
	store := db.NewWorkoutStore(pool)
	w, err := store.Create(ctx, userID, "Noted", "personalized", "youLead", "full", 60, 0, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	var sectionID, exerciseID, logID string
	if err := pool.QueryRow(ctx, `SELECT id FROM workout_sections WHERE workout_id=$1 AND lower(name)='main'`, w.ID).Scan(&sectionID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO workout_exercises (workout_id,exercise_name,section,section_id) VALUES ($1,'Deadlift','main',$2) RETURNING id`, w.ID, sectionID).Scan(&exerciseID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO workout_logs (workout_id,created_by,date) VALUES ($1,$2,now()) RETURNING id`, w.ID, userID).Scan(&logID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO exercise_log_notes (workout_log_id,exercise_id,movement_name,notes) VALUES ($1,$2,'Deadlift','felt heavy')`, logID, exerciseID); err != nil {
		t.Fatal(err)
	}

	if err := store.DeleteExercise(ctx, exerciseID, w.ID, userID); err != nil {
		t.Fatalf("DeleteExercise: %v", err)
	}
	var notes int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM exercise_log_notes WHERE workout_log_id=$1 AND exercise_id IS NULL AND notes='felt heavy'`, logID).Scan(&notes); err != nil {
		t.Fatal(err)
	}
	if notes != 1 {
		t.Errorf("note kept and detached = %d, want 1", notes)
	}
}
