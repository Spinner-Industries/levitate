package db_test

import (
	"context"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5"
)

func TestWorkoutStore_SetExerciseSets_HappyPath(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM workouts WHERE created_by=$1`, userID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
	})

	store := db.NewWorkoutStore(pool)
	w, err := store.Create(ctx, userID, "Sets Test Workout", "personalized", "youLead", "full", 60, 0, nil, nil)
	if err != nil {
		t.Fatalf("Create workout: %v", err)
	}

	reps10 := 10
	rpe7 := 7
	rpe8 := 8
	tempo := "21X1"
	ex, err := store.AddExercise(ctx, w.ID, userID,
		nil, "Squat", "Box Squat", "set", "main",
		nil, &reps10, nil, nil, "unilateral",
		nil, nil, nil, nil, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatalf("AddExercise: %v", err)
	}

	sets := []db.WorkoutExerciseSetInput{
		{SetIndex: 1, SetType: "warmup", RepsLo: &reps10, Tempo: &tempo},
		{SetIndex: 2, SetType: "working", RepsLo: &reps10, Tempo: &tempo, TargetRpeLo: &rpe7},
		{SetIndex: 3, SetType: "working", RepsLo: &reps10, Tempo: &tempo, TargetRpeLo: &rpe8},
	}

	result, err := store.SetExerciseSets(ctx, ex.ID, w.ID, userID, sets)
	if err != nil {
		t.Fatalf("SetExerciseSets: %v", err)
	}
	if len(result) != 3 {
		t.Fatalf("SetExerciseSets: got %d sets, want 3", len(result))
	}

	if result[0].SetIndex != 1 {
		t.Errorf("result[0].SetIndex: got %d, want 1", result[0].SetIndex)
	}
	if result[0].SetType != "warmup" {
		t.Errorf("result[0].SetType: got %q, want warmup", result[0].SetType)
	}
	if result[1].TargetRpeLo == nil || *result[1].TargetRpeLo != 7 {
		t.Errorf("result[1].TargetRpeLo: got %v, want 7", result[1].TargetRpeLo)
	}
	if result[2].TargetRpeLo == nil || *result[2].TargetRpeLo != 8 {
		t.Errorf("result[2].TargetRpeLo: got %v, want 8", result[2].TargetRpeLo)
	}

	// Replace with 1 set — verify old rows are gone.
	reps5 := 5
	result2, err := store.SetExerciseSets(ctx, ex.ID, w.ID, userID, []db.WorkoutExerciseSetInput{
		{SetIndex: 1, SetType: "working", RepsLo: &reps5},
	})
	if err != nil {
		t.Fatalf("SetExerciseSets (replace): %v", err)
	}
	if len(result2) != 1 {
		t.Errorf("after replace: got %d sets, want 1", len(result2))
	}
}

func TestWorkoutStore_SetExerciseSets_Clear(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM workouts WHERE created_by=$1`, userID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
	})

	store := db.NewWorkoutStore(pool)
	w, _ := store.Create(ctx, userID, "Clear Sets Workout", "personalized", "youLead", "full", 60, 0, nil, nil)
	reps := 10
	ex, _ := store.AddExercise(ctx, w.ID, userID,
		nil, "Squat", "Back Squat", "set", "main",
		nil, &reps, nil, nil, "unilateral",
		nil, nil, nil, nil, nil, nil, nil, nil, nil)

	// Add sets first.
	_, err := store.SetExerciseSets(ctx, ex.ID, w.ID, userID, []db.WorkoutExerciseSetInput{
		{SetIndex: 1, SetType: "working", RepsLo: &reps},
	})
	if err != nil {
		t.Fatalf("SetExerciseSets: %v", err)
	}

	// Clear by passing empty slice.
	cleared, err := store.SetExerciseSets(ctx, ex.ID, w.ID, userID, []db.WorkoutExerciseSetInput{})
	if err != nil {
		t.Fatalf("SetExerciseSets (clear): %v", err)
	}
	if len(cleared) != 0 {
		t.Errorf("after clear: got %d sets, want 0", len(cleared))
	}
}

func TestWorkoutStore_SetExerciseSets_WrongUser(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	ownerID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM workouts WHERE created_by=$1`, ownerID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, ownerID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, otherID)
	})

	store := db.NewWorkoutStore(pool)
	w, _ := store.Create(ctx, ownerID, "Auth Test Workout", "personalized", "youLead", "full", 60, 0, nil, nil)
	reps := 5
	ex, _ := store.AddExercise(ctx, w.ID, ownerID,
		nil, "Deadlift", "Deadlift", "set", "main",
		nil, &reps, nil, nil, "unilateral",
		nil, nil, nil, nil, nil, nil, nil, nil, nil)

	_, err := store.SetExerciseSets(ctx, ex.ID, w.ID, otherID, []db.WorkoutExerciseSetInput{
		{SetIndex: 1, SetType: "working", RepsLo: &reps},
	})
	if err != pgx.ErrNoRows {
		t.Errorf("SetExerciseSets wrong user: got %v, want ErrNoRows", err)
	}
}

func TestWorkoutStore_GetWithExercises_IncludesSets(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM workouts WHERE created_by=$1`, userID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
	})

	store := db.NewWorkoutStore(pool)
	w, _ := store.Create(ctx, userID, "Get With Sets", "personalized", "youLead", "full", 60, 0, nil, nil)
	reps := 8
	ex, _ := store.AddExercise(ctx, w.ID, userID,
		nil, "Press", "Bench Press", "set", "main",
		nil, &reps, nil, nil, "unilateral",
		nil, nil, nil, nil, nil, nil, nil, nil, nil)

	rpe := 7
	_, err := store.SetExerciseSets(ctx, ex.ID, w.ID, userID, []db.WorkoutExerciseSetInput{
		{SetIndex: 1, SetType: "working", RepsLo: &reps, TargetRpeLo: &rpe},
	})
	if err != nil {
		t.Fatalf("SetExerciseSets: %v", err)
	}

	detail, err := store.GetWithExercises(ctx, w.ID, userID)
	if err != nil {
		t.Fatalf("GetWithExercises: %v", err)
	}
	if len(detail.Exercises) != 1 {
		t.Fatalf("expected 1 exercise, got %d", len(detail.Exercises))
	}
	gotSets := detail.Exercises[0].Sets
	if len(gotSets) != 1 {
		t.Fatalf("expected 1 set, got %d", len(gotSets))
	}
	if gotSets[0].TargetRpeLo == nil || *gotSets[0].TargetRpeLo != 7 {
		t.Errorf("set TargetRpeLo: got %v, want 7", gotSets[0].TargetRpeLo)
	}
}

func TestWorkoutStore_GetWithExercises_SetsEmptyWhenNone(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM workouts WHERE created_by=$1`, userID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
	})

	store := db.NewWorkoutStore(pool)
	w, _ := store.Create(ctx, userID, "No Per-Set Workout", "personalized", "youLead", "full", 60, 0, nil, nil)
	reps := 10
	_, _ = store.AddExercise(ctx, w.ID, userID,
		nil, "Lunge", "Lunge", "set", "main",
		nil, &reps, nil, nil, "unilateral",
		nil, nil, nil, nil, nil, nil, nil, nil, nil)

	detail, err := store.GetWithExercises(ctx, w.ID, userID)
	if err != nil {
		t.Fatalf("GetWithExercises: %v", err)
	}
	if len(detail.Exercises) != 1 {
		t.Fatalf("expected 1 exercise, got %d", len(detail.Exercises))
	}
	// Sets should be non-nil empty slice (for consistent JSON output).
	if detail.Exercises[0].Sets == nil {
		t.Error("Sets should be non-nil empty slice, got nil")
	}
	if len(detail.Exercises[0].Sets) != 0 {
		t.Errorf("Sets should be empty, got %d", len(detail.Exercises[0].Sets))
	}
}
