package testset_test

import (
	"context"
	"database/sql"
	"maps"
	"slices"
	"strings"
	"testing"

	authkitmigrations "github.com/Spinner-Industries/levitate/auth-kit/migrations"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/migrations"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testset"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	_ "github.com/jackc/pgx/v5/stdlib"
)

// lookups are the only rows the public migrations insert (#3199): enum-like
// lists the API and apps read. Everything else in a fresh database is the
// test set.
var lookups = map[string]int{
	"equipment":        9,
	"muscles":          50,
	"resistance_types": 4,
	"sports":           20,
	"weight_types":     9,
}

// testSetRows is what testset.sql inserts, by table.
var testSetRows = map[string]int{
	"users":             3,
	"user_profiles":     3,
	"movements":         6,
	"movement_muscles":  10,
	"exercise_families": 9,
	"exercises":         9,
	"workouts":          2,
	"workout_sections":  4,
	"workout_exercises": 8,
	"progressions":      1,
}

func TestEveryInsertIsIdempotent(t *testing.T) {
	inserts := strings.Count(testset.SQL, "INSERT INTO")
	if inserts == 0 || strings.Count(testset.SQL, "ON CONFLICT DO NOTHING") != inserts {
		t.Errorf("%d inserts; each needs ON CONFLICT DO NOTHING", inserts)
	}
}

func TestFreshPublicDatabaseHoldsOnlyTheTestSet(t *testing.T) {
	db, err := sql.Open("pgx", testutil.FreshDatabase(t))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	ctx := context.Background()
	if err := authkitmigrations.Run(ctx, db); err != nil {
		t.Fatalf("auth-kit migrations: %v", err)
	}
	if err := migrations.Run(ctx, db); err != nil {
		t.Fatalf("app migrations: %v", err)
	}
	// Twice: a second load changes nothing.
	for range 2 {
		if err := testset.Load(ctx, db); err != nil {
			t.Fatalf("Load: %v", err)
		}
	}

	want := maps.Clone(lookups)
	maps.Copy(want, testSetRows)
	got := map[string]int{}
	rows, err := db.QueryContext(ctx, `
		SELECT table_name FROM information_schema.tables
		WHERE table_schema = 'public' AND table_type = 'BASE TABLE'
		  AND table_name NOT IN ('goose_db_version', 'authkit_schema_migrations')`)
	if err != nil {
		t.Fatalf("list tables: %v", err)
	}
	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatalf("scan: %v", err)
		}
		tables = append(tables, name)
	}
	rows.Close()
	for _, table := range tables {
		var n int
		if err := db.QueryRowContext(ctx, `SELECT count(*) FROM "`+table+`"`).Scan(&n); err != nil {
			t.Fatalf("count %s: %v", table, err)
		}
		if n > 0 {
			got[table] = n
		}
	}
	for _, table := range slices.Sorted(maps.Keys(want)) {
		if got[table] != want[table] {
			t.Errorf("%s: %d rows, want %d", table, got[table], want[table])
		}
	}
	for _, table := range slices.Sorted(maps.Keys(got)) {
		if _, ok := want[table]; !ok {
			t.Errorf("%s: %d rows a fresh public database should not have", table, got[table])
		}
	}

	// Every test-set row is one of ours.
	for _, table := range []string{"users", "movements", "exercise_families", "exercises", "workouts", "progressions"} {
		var foreign int
		if err := db.QueryRowContext(ctx,
			`SELECT count(*) FROM "`+table+`" WHERE id::text NOT LIKE $1`, testset.IDPrefix+"%",
		).Scan(&foreign); err != nil {
			t.Fatalf("ids in %s: %v", table, err)
		}
		if foreign != 0 {
			t.Errorf("%s: %d rows outside the test set", table, foreign)
		}
	}
}

func TestCheckTestDatabase(t *testing.T) {
	db, err := sql.Open("pgx", testutil.FreshDatabase(t))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	ctx := context.Background()
	if err := authkitmigrations.Run(ctx, db); err != nil {
		t.Fatalf("auth-kit migrations: %v", err)
	}
	if err := migrations.Run(ctx, db); err != nil {
		t.Fatalf("app migrations: %v", err)
	}

	if err := testset.CheckTestDatabase(ctx, db); err != nil {
		t.Errorf("fresh database: %v", err)
	}

	// A user of its own and no test set: a real deployment.
	if _, err := db.ExecContext(ctx,
		`INSERT INTO users (id, apple_id, email) VALUES ('11111111-0000-0000-0000-000000000001', 'real', 'real@example.invalid')`,
	); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	if err := testset.CheckTestDatabase(ctx, db); err == nil {
		t.Error("database with real users and no test set: want an error")
	}

	// A local stack already holding the test set may gain users of its own.
	if err := testset.Load(ctx, db); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if err := testset.CheckTestDatabase(ctx, db); err != nil {
		t.Errorf("database already holding the test set: %v", err)
	}
}
