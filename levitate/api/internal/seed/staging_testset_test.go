package seed_test

import (
	"context"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/seed"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testset"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// The staging seed names only exercises the public test set has (#3199), so
// it works on a database built from the public tree as well as on staging's.
func TestRunStagingPersonas_UsesOnlyTestSetExercises(t *testing.T) {
	pool := testutil.Connect(t)
	cleanup(t, pool)
	t.Cleanup(func() { cleanup(t, pool) })
	ctx := context.Background()

	if err := seed.RunStagingPersonas(ctx, pool); err != nil {
		t.Fatalf("RunStagingPersonas: %v", err)
	}

	rows, err := pool.Query(ctx, `
		SELECT name FROM (
			SELECT movement_name AS name FROM set_logs
			WHERE workout_log_id::text LIKE '20600000-%'
			UNION
			SELECT exercise_name FROM workout_exercises
			WHERE workout_id::text LIKE '20600000-%'
		) seeded
		WHERE name NOT IN (SELECT name FROM exercises WHERE id::text LIKE $1)`, testset.IDPrefix+"%")
	if err != nil {
		t.Fatalf("query seeded names: %v", err)
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		t.Errorf("the staging seed names %q, which the test set does not have", name)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
}
