package db_test

import (
	"context"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

func TestResolveLaterality(t *testing.T) {
	str := func(v string) *string { return &v }
	yes, no := true, false
	for _, c := range []struct {
		name        string
		laterality  *string
		isBilateral *bool
		current     string
		want        string
	}{
		{"laterality wins over is_bilateral", str("left"), &yes, "bilateral", "left"},
		{"laterality wins on create", str("unilateral"), &yes, "", "unilateral"},
		{"is_bilateral true", nil, &yes, "left", "bilateral"},
		{"is_bilateral false keeps left", nil, &no, "left", "left"},
		{"is_bilateral false keeps right", nil, &no, "right", "right"},
		{"is_bilateral false keeps unilateral", nil, &no, "unilateral", "unilateral"},
		{"is_bilateral false from bilateral", nil, &no, "bilateral", "unilateral"},
		{"is_bilateral false on create", nil, &no, "", "unilateral"},
		{"neither on update keeps left", nil, nil, "left", "left"},
		{"neither on update keeps unilateral", nil, nil, "unilateral", "unilateral"},
		{"neither on create", nil, nil, "", "bilateral"},
	} {
		if got := db.ResolveLaterality(c.laterality, c.isBilateral, c.current); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func storedLaterality(t *testing.T, pool testutil.DBTX, table, id string) (string, bool) {
	t.Helper()
	var laterality string
	var isBilateral bool
	if err := pool.QueryRow(context.Background(),
		`SELECT laterality, is_bilateral FROM `+table+` WHERE id = $1`, id).Scan(&laterality, &isBilateral); err != nil {
		t.Fatalf("read %s %s: %v", table, id, err)
	}
	return laterality, isBilateral
}

func TestExerciseStore_LateralityWritesBothColumns(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM exercises WHERE created_by = $1`, userID)
		pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, userID)
	})
	store := db.NewExerciseStore(pool)
	check := func(step string, e db.Exercise, want string) {
		t.Helper()
		laterality, isBilateral := storedLaterality(t, pool, "exercises", e.ID)
		if laterality != want || isBilateral != (want == "bilateral") || e.Laterality != want || e.IsBilateral != (want == "bilateral") {
			t.Errorf("%s: stored %s/%v, returned %s/%v, want %s", step, laterality, isBilateral, e.Laterality, e.IsBilateral, want)
		}
	}
	unilateral, bilateral := "unilateral", "bilateral"
	yes, no := true, false

	e, err := store.CreateMine(ctx, userID, "Laterality Store Lunge", nil, "Lunge", "set",
		nil, nil, nil, nil, nil, nil, nil, "unilateral", nil, nil, nil, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	check("CreateMine", e, "unilateral")

	if e, err = store.UpdateMine(ctx, e.ID, userID, e.Name, nil, "Lunge", "set",
		nil, nil, nil, nil, nil, nil, nil, nil, &no, nil, nil, nil, "", nil); err != nil {
		t.Fatal(err)
	}
	check("UpdateMine is_bilateral=false", e, "unilateral")
	if e, err = store.UpdateMine(ctx, e.ID, userID, e.Name, nil, "Lunge", "set",
		nil, nil, nil, nil, nil, nil, nil, &bilateral, nil, nil, nil, nil, "", nil); err != nil {
		t.Fatal(err)
	}
	check("UpdateMine laterality", e, "bilateral")
	if e, err = store.AdminUpdate(ctx, e.ID, e.Name, nil, "Lunge", "set",
		nil, nil, nil, nil, nil, nil, nil, nil, &no, nil, nil, nil, "", nil, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	check("AdminUpdate is_bilateral=false", e, "unilateral")
	if e, err = store.AdminPatch(ctx, e.ID, nil, &yes, nil, nil, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	check("AdminPatch is_bilateral=true", e, "bilateral")
	if e, err = store.AdminPatch(ctx, e.ID, &unilateral, nil, nil, nil, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	check("AdminPatch laterality", e, "unilateral")
	movementName := "Split Squat"
	if e, err = store.AdminPatch(ctx, e.ID, nil, nil, nil, &movementName, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	check("AdminPatch other field", e, "unilateral")

	// Only its author may clone a private custom exercise (#3384).
	clone, err := store.CloneToMine(ctx, e.ID, userID)
	if err != nil {
		t.Fatal(err)
	}
	check("CloneToMine", clone, "unilateral")

	admin, err := store.AdminCreate(ctx, userID, "Laterality Store Squat", nil, "Squat", "set",
		nil, nil, nil, nil, nil, nil, nil, "bilateral", nil, nil, nil, "", nil, "pending", nil)
	if err != nil {
		t.Fatal(err)
	}
	check("AdminCreate", admin, "bilateral")
}

func TestWorkoutStore_LateralityWritesBothColumnsAndCopies(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM workouts WHERE created_by=$1`, userID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
	})
	store := db.NewWorkoutStore(pool)
	w, err := store.Create(ctx, userID, "Laterality Workout", "personalized", "youLead", "full", 60, 0, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	check := func(step string, e db.WorkoutExercise, want string) {
		t.Helper()
		laterality, isBilateral := storedLaterality(t, pool, "workout_exercises", e.ID)
		if laterality != want || isBilateral != (want == "bilateral") || e.Laterality != want || e.IsBilateral != (want == "bilateral") {
			t.Errorf("%s: stored %s/%v, returned %s/%v, want %s", step, laterality, isBilateral, e.Laterality, e.IsBilateral, want)
		}
	}
	yes, no := true, false

	e, err := store.AddExercise(ctx, w.ID, userID, nil, "Lunge", "Lunge", "set", "main",
		nil, nil, nil, nil, "left", nil, nil, nil, nil, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	check("AddExercise", e, "left")
	if e, err = store.UpdateExercise(ctx, e.ID, w.ID, userID, nil, "Lunge", "Lunge", "set", "main",
		nil, nil, nil, nil, nil, &no, nil, nil, nil, nil, nil, nil, nil, false, nil, nil); err != nil {
		t.Fatal(err)
	}
	check("UpdateExercise old client is_bilateral=false", e, "left")

	clone, err := store.Clone(ctx, w.ID, userID)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM workouts WHERE id=$1`, clone.ID) })
	if len(clone.Exercises) != 1 {
		t.Fatalf("clone has %d exercises, want 1", len(clone.Exercises))
	}
	check("Clone", clone.Exercises[0], "left")

	if e, err = store.UpdateExercise(ctx, e.ID, w.ID, userID, nil, "Lunge", "Lunge", "set", "main",
		nil, nil, nil, nil, nil, &yes, nil, nil, nil, nil, nil, nil, nil, false, nil, nil); err != nil {
		t.Fatal(err)
	}
	check("UpdateExercise is_bilateral=true", e, "bilateral")
}
