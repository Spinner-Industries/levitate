package db_test

import (
	"context"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5"
)

func createTestMovementDB(t *testing.T, pool testutil.DBTX, name string) string {
	t.Helper()
	var id string
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO movements (name) VALUES ($1) RETURNING id`, name,
	).Scan(&id); err != nil {
		t.Fatalf("createTestMovementDB(%q): %v", name, err)
	}
	return id
}

func TestWorkoutStore_SetExerciseAlternatives_HappyPath(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM workouts WHERE created_by=$1`, userID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
	})

	store := db.NewWorkoutStore(pool)
	w, err := store.Create(ctx, userID, "Alternatives Test Workout", "personalized", "youLead", "full", 60, 0, nil, nil)
	if err != nil {
		t.Fatalf("Create workout: %v", err)
	}

	reps := 10
	ex, err := store.AddExercise(ctx, w.ID, userID,
		nil, "Lat Pulldown", "Supinated Lat Pulldown", "set", "main",
		nil, &reps, nil, nil, "unilateral",
		nil, nil, nil, nil, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatalf("AddExercise: %v", err)
	}

	movID := createTestMovementDB(t, pool, "Strict Pull Up Store Test")

	note := "use band if needed"
	alts := []db.WorkoutExerciseAlternativeInput{
		{MovementID: movID, MovementName: "Strict Pull Up Store Test", SortOrder: 0, Notes: &note},
	}

	result, err := store.SetExerciseAlternatives(ctx, ex.ID, w.ID, userID, alts)
	if err != nil {
		t.Fatalf("SetExerciseAlternatives: %v", err)
	}
	if len(result) != 1 {
		t.Fatalf("got %d alternatives, want 1", len(result))
	}
	if result[0].MovementName != "Strict Pull Up Store Test" {
		t.Errorf("MovementName: got %q, want Strict Pull Up Store Test", result[0].MovementName)
	}
	if result[0].Notes == nil || *result[0].Notes != "use band if needed" {
		t.Errorf("Notes: got %v, want 'use band if needed'", result[0].Notes)
	}

	// Replace with a different set — verify old rows are gone.
	movID2 := createTestMovementDB(t, pool, "Chin Up Store Test")
	result2, err := store.SetExerciseAlternatives(ctx, ex.ID, w.ID, userID, []db.WorkoutExerciseAlternativeInput{
		{MovementID: movID2, MovementName: "Chin Up Store Test", SortOrder: 0},
	})
	if err != nil {
		t.Fatalf("SetExerciseAlternatives (replace): %v", err)
	}
	if len(result2) != 1 {
		t.Errorf("after replace: got %d alternatives, want 1", len(result2))
	}
	if result2[0].MovementName != "Chin Up Store Test" {
		t.Errorf("after replace: MovementName got %q, want Chin Up Store Test", result2[0].MovementName)
	}
}

func TestWorkoutStore_SetExerciseAlternatives_Clear(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM workouts WHERE created_by=$1`, userID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
	})

	store := db.NewWorkoutStore(pool)
	w, _ := store.Create(ctx, userID, "Clear Alternatives Store", "personalized", "youLead", "full", 60, 0, nil, nil)
	reps := 10
	ex, _ := store.AddExercise(ctx, w.ID, userID,
		nil, "Pulldown", "Lat Pulldown", "set", "main",
		nil, &reps, nil, nil, "unilateral",
		nil, nil, nil, nil, nil, nil, nil, nil, nil)

	movID := createTestMovementDB(t, pool, "Pull Up Clear")
	_, err := store.SetExerciseAlternatives(ctx, ex.ID, w.ID, userID, []db.WorkoutExerciseAlternativeInput{
		{MovementID: movID, MovementName: "Pull Up Clear", SortOrder: 0},
	})
	if err != nil {
		t.Fatalf("SetExerciseAlternatives: %v", err)
	}

	cleared, err := store.SetExerciseAlternatives(ctx, ex.ID, w.ID, userID, []db.WorkoutExerciseAlternativeInput{})
	if err != nil {
		t.Fatalf("SetExerciseAlternatives (clear): %v", err)
	}
	if len(cleared) != 0 {
		t.Errorf("after clear: got %d alternatives, want 0", len(cleared))
	}
}

func TestWorkoutStore_SetExerciseAlternatives_WrongUser(t *testing.T) {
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
	w, _ := store.Create(ctx, ownerID, "Auth Test Alt Workout", "personalized", "youLead", "full", 60, 0, nil, nil)
	reps := 5
	ex, _ := store.AddExercise(ctx, w.ID, ownerID,
		nil, "Deadlift", "Deadlift", "set", "main",
		nil, &reps, nil, nil, "unilateral",
		nil, nil, nil, nil, nil, nil, nil, nil, nil)

	movID := createTestMovementDB(t, pool, "RDL Wrong User")
	_, err := store.SetExerciseAlternatives(ctx, ex.ID, w.ID, otherID, []db.WorkoutExerciseAlternativeInput{
		{MovementID: movID, MovementName: "RDL Wrong User", SortOrder: 0},
	})
	if err != pgx.ErrNoRows {
		t.Errorf("SetExerciseAlternatives wrong user: got %v, want ErrNoRows", err)
	}
}

func TestWorkoutStore_GetWithExercises_IncludesAlternatives(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM workouts WHERE created_by=$1`, userID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
	})

	store := db.NewWorkoutStore(pool)
	w, _ := store.Create(ctx, userID, "Get With Alts", "personalized", "youLead", "full", 60, 0, nil, nil)
	reps := 8
	ex, _ := store.AddExercise(ctx, w.ID, userID,
		nil, "Pulldown", "Lat Pulldown", "set", "main",
		nil, &reps, nil, nil, "unilateral",
		nil, nil, nil, nil, nil, nil, nil, nil, nil)

	movID := createTestMovementDB(t, pool, "Pull Up GetWith")
	_, err := store.SetExerciseAlternatives(ctx, ex.ID, w.ID, userID, []db.WorkoutExerciseAlternativeInput{
		{MovementID: movID, MovementName: "Pull Up GetWith", SortOrder: 0},
	})
	if err != nil {
		t.Fatalf("SetExerciseAlternatives: %v", err)
	}

	detail, err := store.GetWithExercises(ctx, w.ID, userID)
	if err != nil {
		t.Fatalf("GetWithExercises: %v", err)
	}
	if len(detail.Exercises) != 1 {
		t.Fatalf("expected 1 exercise, got %d", len(detail.Exercises))
	}
	gotAlts := detail.Exercises[0].Alternatives
	if len(gotAlts) != 1 {
		t.Fatalf("expected 1 alternative, got %d", len(gotAlts))
	}
	if gotAlts[0].MovementName != "Pull Up GetWith" {
		t.Errorf("MovementName: got %q, want Pull Up GetWith", gotAlts[0].MovementName)
	}
}

func TestWorkoutStore_GetWithExercises_AlternativesEmptyWhenNone(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM workouts WHERE created_by=$1`, userID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
	})

	store := db.NewWorkoutStore(pool)
	w, _ := store.Create(ctx, userID, "No Alts Workout", "personalized", "youLead", "full", 60, 0, nil, nil)
	reps := 10
	_, _ = store.AddExercise(ctx, w.ID, userID,
		nil, "Press", "Bench Press", "set", "main",
		nil, &reps, nil, nil, "unilateral",
		nil, nil, nil, nil, nil, nil, nil, nil, nil)

	detail, err := store.GetWithExercises(ctx, w.ID, userID)
	if err != nil {
		t.Fatalf("GetWithExercises: %v", err)
	}
	if len(detail.Exercises) != 1 {
		t.Fatalf("expected 1 exercise, got %d", len(detail.Exercises))
	}
	if detail.Exercises[0].Alternatives == nil {
		t.Error("Alternatives should be non-nil empty slice, got nil")
	}
	if len(detail.Exercises[0].Alternatives) != 0 {
		t.Errorf("Alternatives should be empty, got %d", len(detail.Exercises[0].Alternatives))
	}
}
