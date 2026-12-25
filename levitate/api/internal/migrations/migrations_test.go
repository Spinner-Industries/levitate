package migrations_test

import (
	"context"
	"database/sql"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	authkitmigrations "github.com/Spinner-Industries/levitate/auth-kit/migrations"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/migrations"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

// TestUniqueVersionNumbers fails when two migration files share the same
// leading version number. Goose keys on that integer, so duplicates cause one
// file to be silently skipped (and, against an existing DB, a re-run/crash).
// Reads raw filenames from disk — NOT migrations.Files — so no embed shim can
// ever hide a duplicate. Works for both short integer (001) and 14-digit
// timestamp (20240101120000) prefixes.
func TestUniqueVersionNumbers(t *testing.T) {
	// os.ReadDir(".") CWD = package dir when run via go test, i.e. this migrations directory.
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read migrations dir: %v", err)
	}
	versionRE := regexp.MustCompile(`^(\d+)_`)
	seen := map[int64]string{}
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".sql") {
			continue
		}
		m := versionRE.FindStringSubmatch(name)
		if m == nil {
			t.Errorf("migration %q has no leading version number", name)
			continue
		}
		v, err := strconv.ParseInt(m[1], 10, 64)
		if err != nil {
			t.Errorf("migration %q: parse version %q: %v", name, m[1], err)
			continue
		}
		if prev, ok := seen[v]; ok {
			t.Errorf("duplicate migration version %d: %q and %q", v, prev, name)
		}
		seen[v] = name
	}

	// Sub-test: confirm the detection logic catches a synthetic timestamp collision.
	t.Run("detects_timestamp_collision", func(t *testing.T) {
		synthetic := []string{
			"20240101120000_first.sql",
			"20240101120000_second.sql",
		}
		seen2 := map[int64]string{}
		collisions := 0
		for _, name := range synthetic {
			m := versionRE.FindStringSubmatch(name)
			if m == nil {
				t.Fatalf("fixture %q has no version prefix", name)
			}
			v, err := strconv.ParseInt(m[1], 10, 64)
			if err != nil {
				t.Fatalf("parse version: %v", err)
			}
			if _, ok := seen2[v]; ok {
				collisions++
			}
			seen2[v] = name
		}
		if collisions == 0 {
			t.Error("expected collision to be detected for timestamp-format duplicates, but none found")
		}
	})
}

// TestOutOfOrderMigration verifies that allowMissing is enabled: a migration
// with a lower version (T1) that was absent when a higher-version migration
// (T2) was first applied gets picked up on the next Up run.
func TestOutOfOrderMigration(t *testing.T) {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL not set")
	}

	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	t.Cleanup(func() {
		goose.SetBaseFS(nil)
		goose.SetTableName("goose_db_version")
	})

	const tableName = "goose_test_allow_missing"

	// Clean up the tracking table and any test tables created by the migrations.
	defer func() {
		db.Exec("DROP TABLE IF EXISTS goose_test_allow_missing")
		db.Exec("DROP TABLE IF EXISTS _migtest_t1")
		db.Exec("DROP TABLE IF EXISTS _migtest_t2")
	}()

	// Preemptively drop any leftover state from a previous failed run.
	db.Exec("DROP TABLE IF EXISTS goose_test_allow_missing")
	db.Exec("DROP TABLE IF EXISTS _migtest_t1")
	db.Exec("DROP TABLE IF EXISTS _migtest_t2")

	newSQL := func(stmt string) []byte {
		return []byte("-- +goose Up\n" + stmt + "\n-- +goose Down\n")
	}

	// Step 1: apply only T2 (higher version).
	fsT2 := fstest.MapFS{
		"20240102000000_t2.sql": &fstest.MapFile{
			Data: newSQL("CREATE TABLE _migtest_t2 (id INT);"),
		},
	}
	goose.SetTableName(tableName)
	goose.SetBaseFS(fsT2)
	if err := goose.SetDialect("postgres"); err != nil {
		t.Fatalf("set dialect: %v", err)
	}
	if err := goose.UpContext(context.Background(), db, ".", goose.WithAllowMissing()); err != nil {
		t.Fatalf("apply T2: %v", err)
	}

	// Confirm T2 was actually recorded after step 1, so step 2 can't mask a silent failure.
	var t2Count int
	if err := db.QueryRow(
		"SELECT COUNT(*) FROM " + tableName + " WHERE version_id = 20240102000000 AND is_applied = TRUE",
	).Scan(&t2Count); err != nil {
		t.Fatalf("setup: query T2 applied: %v", err)
	}
	if t2Count == 0 {
		t.Fatal("setup: T2 was not applied in step 1")
	}

	// Step 2: add T1 (lower version) and run Up again — T1 is now out of order.
	fsBoth := fstest.MapFS{
		"20240101000000_t1.sql": &fstest.MapFile{
			Data: newSQL("CREATE TABLE _migtest_t1 (id INT);"),
		},
		"20240102000000_t2.sql": &fstest.MapFile{
			Data: newSQL("CREATE TABLE _migtest_t2 (id INT);"),
		},
	}
	goose.SetBaseFS(fsBoth)
	if err := goose.UpContext(context.Background(), db, ".", goose.WithAllowMissing()); err != nil {
		t.Fatalf("apply T1 out of order: %v", err)
	}

	// Assert T1 is recorded as applied.
	var count int
	if err := db.QueryRow(
		"SELECT COUNT(*) FROM " + tableName + " WHERE version_id = 20240101000000 AND is_applied = TRUE",
	).Scan(&count); err != nil {
		t.Fatalf("query applied versions: %v", err)
	}
	if count == 0 {
		t.Error("out-of-order migration T1 (version 20240101000000) was not applied")
	}
}

// TestNewMigrationScript verifies that new-migration.sh creates a correctly
// named, valid goose file. Runs without a database.
func TestNewMigrationScript(t *testing.T) {
	// CWD for go test = package dir (levitate/api/internal/migrations).
	// Repo root is four levels up.
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	script := filepath.Join(cwd, "..", "..", "..", "..", "levitate", "scripts", "new-migration.sh")
	if _, err := os.Stat(script); err != nil {
		t.Fatalf("script not found at %s: %v", script, err)
	}

	tmp := t.TempDir()
	out, err := exec.Command("bash", script, "add_test_column", tmp).CombinedOutput()
	if err != nil {
		t.Fatalf("script exited with error: %v\n%s", err, out)
	}

	entries, err := os.ReadDir(tmp)
	if err != nil {
		t.Fatalf("read output dir: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("expected 1 file, got %d: %v", len(entries), entries)
	}

	name := entries[0].Name()
	matched, _ := regexp.MatchString(`^\d{14}_add_test_column\.sql$`, name)
	if !matched {
		t.Errorf("filename %q does not match YYYYMMDDHHMMSS_add_test_column.sql", name)
	}

	content, err := os.ReadFile(filepath.Join(tmp, name))
	if err != nil {
		t.Fatalf("read file: %v", err)
	}
	body := string(content)
	if !strings.Contains(body, "-- +goose Up") {
		t.Error("generated file missing '-- +goose Up'")
	}
	if !strings.Contains(body, "-- +goose Down") {
		t.Error("generated file missing '-- +goose Down'")
	}
}

func TestBilateralDefaultTrueMigrationContract(t *testing.T) {
	matches, err := filepath.Glob("*_bilateral_default_true.sql")
	if err != nil {
		t.Fatalf("glob bilateral default migration: %v", err)
	}
	if len(matches) != 1 {
		t.Fatalf("expected one bilateral default migration, got %d", len(matches))
	}

	content, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatalf("read bilateral default migration: %v", err)
	}
	body := string(content)
	for _, required := range []string{
		"ALTER TABLE exercises ALTER COLUMN is_bilateral SET DEFAULT true",
		"ALTER TABLE workout_exercises ALTER COLUMN is_bilateral SET DEFAULT true",
		"ALTER TABLE exercises ALTER COLUMN is_bilateral SET DEFAULT false",
		"ALTER TABLE workout_exercises ALTER COLUMN is_bilateral SET DEFAULT false",
	} {
		if !strings.Contains(body, required) {
			t.Errorf("migration missing %q", required)
		}
	}
}

func TestLeastPrivilegeRolesMigrationContract(t *testing.T) {
	matches, err := filepath.Glob("*_least_privilege_database_roles.sql")
	if err != nil {
		t.Fatalf("glob migration: %v", err)
	}
	if len(matches) != 1 {
		t.Fatalf("expected one least-privilege roles migration, got %d", len(matches))
	}
	body, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatalf("read migration: %v", err)
	}
	sql := string(body)
	for _, required := range []string{
		"CREATE ROLE app_migrate LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS",
		"CREATE ROLE app_rw LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS",
		"GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO app_rw",
		"GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO app_rw",
		"REVOKE ALL ON TABLE goose_db_version, authkit_schema_migrations FROM app_rw",
		"ALTER DEFAULT PRIVILEGES FOR ROLE app_migrate IN SCHEMA public",
	} {
		if !strings.Contains(sql, required) {
			t.Errorf("migration missing %q", required)
		}
	}
}

func TestCreateUserReportsMigrationContract(t *testing.T) {
	matches, err := filepath.Glob("*_create_user_reports.sql")
	if err != nil {
		t.Fatalf("glob user reports migration: %v", err)
	}
	if len(matches) != 1 {
		t.Fatalf("expected one create_user_reports migration, got %d", len(matches))
	}

	content, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatalf("read user reports migration: %v", err)
	}
	body := string(content)
	for _, required := range []string{
		"CREATE TABLE IF NOT EXISTS user_reports",
		"reporter_user_id",
		"reported_user_id",
		"user_reports_distinct_users_check CHECK (reporter_user_id <> reported_user_id)",
		"coach_client_relationship_id",
		"UUID REFERENCES coach_client_relationships(id) ON DELETE SET NULL",
		"CREATE UNIQUE INDEX IF NOT EXISTS user_reports_one_open_per_pair_uidx",
		"ON user_reports (reporter_user_id, reported_user_id) WHERE status = 'open'",
		"resolution_action IN ('none', 'block')",
		"DROP TABLE IF EXISTS user_reports",
	} {
		if !strings.Contains(body, required) {
			t.Errorf("migration missing %q", required)
		}
	}
}

func TestCascadeWorkoutExerciseAlternativeMovementFKMigrationContract(t *testing.T) {
	matches, err := filepath.Glob("*_cascade_workout_exercise_alternative_movement_fk.sql")
	if err != nil {
		t.Fatalf("glob workout exercise alternative FK migration: %v", err)
	}
	if len(matches) != 1 {
		t.Fatalf("expected one workout exercise alternative FK migration, got %d", len(matches))
	}

	content, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatalf("read workout exercise alternative FK migration: %v", err)
	}
	body := string(content)
	for _, required := range []string{
		"DROP CONSTRAINT IF EXISTS workout_exercise_alternatives_movement_id_fkey",
		"FOREIGN KEY (movement_id) REFERENCES movements(id) ON DELETE CASCADE",
		"WorkoutExerciseAlternative.movementId",
		"non-optional",
	} {
		if !strings.Contains(body, required) {
			t.Errorf("migration missing %q", required)
		}
	}
}

func TestCreateCatalogDeletionsMigrationContract(t *testing.T) {
	matches, err := filepath.Glob("*_create_catalog_deletions.sql")
	if err != nil {
		t.Fatalf("glob catalog deletions migration: %v", err)
	}
	if len(matches) != 1 {
		t.Fatalf("expected one catalog deletions migration, got %d", len(matches))
	}

	content, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatalf("read catalog deletions migration: %v", err)
	}
	body := string(content)
	for _, required := range []string{
		"CREATE TABLE IF NOT EXISTS catalog_deletions",
		"entity_type TEXT NOT NULL CHECK (entity_type IN ('exercise', 'movement', 'workout'))",
		"entity_id UUID NOT NULL",
		"deleted_by UUID NOT NULL",
		"deleted_at TIMESTAMPTZ NOT NULL DEFAULT now()",
		"dependent_row_counts JSONB NOT NULL DEFAULT '{}'::jsonb",
		"CHECK (jsonb_typeof(dependent_row_counts) = 'object')",
		"deletion_operation_id UUID NOT NULL",
		"CREATE INDEX IF NOT EXISTS catalog_deletions_operation_idx",
		"ON catalog_deletions (deletion_operation_id)",
		"DROP TABLE IF EXISTS catalog_deletions",
	} {
		if !strings.Contains(body, required) {
			t.Errorf("migration missing %q", required)
		}
	}

	if strings.Contains(body, "REFERENCES") {
		t.Error("audit migration must not contain foreign keys")
	}
	authoredColumnRE := regexp.MustCompile(`(?m)^\s*(name|description|content|snapshot)\s+`)
	if column := authoredColumnRE.FindString(body); column != "" {
		t.Errorf("audit migration contains authored-content column %q", strings.TrimSpace(column))
	}
}

func TestCatalogSuggestionsMigrationContract(t *testing.T) {
	matches, err := filepath.Glob("*_catalog_suggestions.sql")
	if err != nil {
		t.Fatalf("glob catalog suggestions migration: %v", err)
	}
	if len(matches) != 1 {
		t.Fatalf("expected one catalog suggestions migration, got %d", len(matches))
	}

	content, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatalf("read catalog suggestions migration: %v", err)
	}
	body := string(content)
	for _, required := range []string{
		"CREATE TABLE IF NOT EXISTS catalog_suggestions",
		"id UUID PRIMARY KEY",
		"entity_type TEXT CHECK (entity_type IN ('movement', 'exercise', 'workout'))",
		"operation TEXT CHECK (operation IN ('add', 'modify', 'delete', 'merge', 'approve'))",
		"entity_id UUID",
		"related_entity_id UUID",
		"payload JSONB",
		"rationale TEXT NOT NULL",
		"confidence TEXT CHECK (confidence IN ('mechanical', 'judgment'))",
		"status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected'))",
		"created_by UUID",
		"created_at TIMESTAMPTZ DEFAULT now()",
		"reviewed_by UUID",
		"reviewed_at TIMESTAMPTZ",
		"review_note TEXT",
		"CREATE INDEX IF NOT EXISTS catalog_suggestions_entity_status_idx",
		"ON catalog_suggestions (entity_type, entity_id, status)",
		"CREATE INDEX IF NOT EXISTS catalog_suggestions_status_idx",
		"ON catalog_suggestions (status)",
		"DROP TABLE IF EXISTS catalog_suggestions",
	} {
		if !strings.Contains(body, required) {
			t.Errorf("migration missing %q", required)
		}
	}
}

func TestCreateCatalogReviewsMigrationContract(t *testing.T) {
	matches, err := filepath.Glob("*_create_catalog_reviews.sql")
	if err != nil {
		t.Fatalf("glob catalog reviews migration: %v", err)
	}
	if len(matches) != 1 {
		t.Fatalf("expected one catalog reviews migration, got %d", len(matches))
	}

	content, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatalf("read catalog reviews migration: %v", err)
	}
	body := string(content)
	for _, required := range []string{
		"CREATE TABLE IF NOT EXISTS catalog_reviews",
		"id UUID PRIMARY KEY DEFAULT gen_random_uuid()",
		"entity_type TEXT NOT NULL CHECK (entity_type IN ('movement', 'exercise', 'workout'))",
		"entity_id UUID NOT NULL",
		"reviewed_at TIMESTAMPTZ NOT NULL DEFAULT now()",
		"model TEXT NOT NULL",
		"outcome TEXT NOT NULL CHECK (outcome IN ('no_change', 'suggested', 'dry_run'))",
		"suggestion_id UUID REFERENCES catalog_suggestions (id) ON DELETE SET NULL",
		"CREATE INDEX IF NOT EXISTS catalog_reviews_entity_reviewed_idx",
		"ON catalog_reviews (entity_type, entity_id, reviewed_at DESC)",
		"DROP TABLE IF EXISTS catalog_reviews",
	} {
		if !strings.Contains(body, required) {
			t.Errorf("migration missing %q", required)
		}
	}
}

func TestAdviseCatalogSuggestionOperationMigrationContract(t *testing.T) {
	matches, err := filepath.Glob("*_add_advise_catalog_suggestion_operation.sql")
	if err != nil {
		t.Fatalf("glob advise operation migration: %v", err)
	}
	if len(matches) != 1 {
		t.Fatalf("expected one advise operation migration, got %d", len(matches))
	}

	content, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatalf("read advise operation migration: %v", err)
	}
	up, down, found := strings.Cut(string(content), "-- +goose Down")
	if !found {
		t.Fatal("migration missing -- +goose Down")
	}
	for _, required := range []string{
		"DROP CONSTRAINT IF EXISTS catalog_suggestions_operation_check",
		"ADD CONSTRAINT catalog_suggestions_operation_check",
		"CHECK (operation IN ('add', 'modify', 'delete', 'merge', 'approve', 'advise'))",
	} {
		if !strings.Contains(up, required) {
			t.Errorf("Up missing %q", required)
		}
	}
	for _, required := range []string{
		"DROP CONSTRAINT IF EXISTS catalog_suggestions_operation_check",
		"CHECK (operation IN ('add', 'modify', 'delete', 'merge', 'approve'))",
	} {
		if !strings.Contains(down, required) {
			t.Errorf("Down missing %q", required)
		}
	}
}

func TestCatalogReviewsSchema(t *testing.T) {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL not set")
	}

	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	if err := authkitmigrations.Run(context.Background(), db); err != nil {
		t.Fatalf("auth-kit migrations: %v", err)
	}
	if err := migrations.Run(context.Background(), db); err != nil {
		t.Fatalf("app migrations: %v", err)
	}

	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("begin transaction: %v", err)
	}
	defer tx.Rollback()

	var indexExists bool
	if err := tx.QueryRow("SELECT to_regclass('catalog_reviews_entity_reviewed_idx') IS NOT NULL").Scan(&indexExists); err != nil {
		t.Fatalf("query index: %v", err)
	}
	if !indexExists {
		t.Error("index catalog_reviews_entity_reviewed_idx does not exist")
	}

	var suggestionID string
	if err := tx.QueryRow(`INSERT INTO catalog_suggestions (entity_type, operation, entity_id, rationale, confidence)
		VALUES ('movement', 'advise', gen_random_uuid(), 'migration advise test', 'judgment') RETURNING id`).Scan(&suggestionID); err != nil {
		t.Fatalf("insert advise suggestion: %v", err)
	}
	var reviewID string
	if err := tx.QueryRow(`INSERT INTO catalog_reviews (entity_type, entity_id, model, outcome, suggestion_id)
		VALUES ('movement', gen_random_uuid(), 'claude-test', 'suggested', $1) RETURNING id`, suggestionID).Scan(&reviewID); err != nil {
		t.Fatalf("insert review: %v", err)
	}
	if _, err := tx.Exec("DELETE FROM catalog_suggestions WHERE id = $1", suggestionID); err != nil {
		t.Fatalf("delete suggestion: %v", err)
	}
	var linked sql.NullString
	if err := tx.QueryRow("SELECT suggestion_id FROM catalog_reviews WHERE id = $1", reviewID).Scan(&linked); err != nil {
		t.Fatalf("query review: %v", err)
	}
	if linked.Valid {
		t.Errorf("suggestion_id after suggestion delete = %s, want NULL", linked.String)
	}

	expectConstraintFailure := func(name, query string) {
		t.Helper()
		if _, err := tx.Exec("SAVEPOINT " + name); err != nil {
			t.Fatalf("savepoint %s: %v", name, err)
		}
		if _, err := tx.Exec(query); err == nil {
			t.Errorf("%s: expected constraint violation", name)
		}
		if _, err := tx.Exec("ROLLBACK TO SAVEPOINT " + name); err != nil {
			t.Fatalf("rollback savepoint %s: %v", name, err)
		}
	}
	expectConstraintFailure("bad_entity_type", `INSERT INTO catalog_reviews (entity_type, entity_id, model, outcome)
		VALUES ('progression', gen_random_uuid(), 'claude-test', 'no_change')`)
	expectConstraintFailure("bad_outcome", `INSERT INTO catalog_reviews (entity_type, entity_id, model, outcome)
		VALUES ('movement', gen_random_uuid(), 'claude-test', 'approved')`)
	expectConstraintFailure("missing_model", `INSERT INTO catalog_reviews (entity_type, entity_id, outcome)
		VALUES ('movement', gen_random_uuid(), 'no_change')`)
	expectConstraintFailure("bad_operation", `INSERT INTO catalog_suggestions (entity_type, operation, rationale)
		VALUES ('movement', 'rename', 'migration bad operation test')`)
}

func TestCreateDeletedExercisesMigrationContract(t *testing.T) {
	matches, err := filepath.Glob("*_create_deleted_exercises.sql")
	if err != nil {
		t.Fatalf("glob deleted exercises migration: %v", err)
	}
	if len(matches) != 1 {
		t.Fatalf("expected one deleted exercises migration, got %d", len(matches))
	}

	content, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatalf("read deleted exercises migration: %v", err)
	}
	body := string(content)
	for _, required := range []string{
		"CREATE TABLE IF NOT EXISTS deleted_exercises",
		"exercise_id UUID NOT NULL",
		"name TEXT NOT NULL",
		"movement_id UUID",
		"movement_name TEXT NOT NULL",
		"created_by UUID",
		"deleted_by UUID NOT NULL",
		"deletion_operation_id UUID NOT NULL",
		"CREATE INDEX IF NOT EXISTS deleted_exercises_operation_idx",
		"ON deleted_exercises (deletion_operation_id)",
		"DROP TABLE IF EXISTS deleted_exercises",
	} {
		if !strings.Contains(body, required) {
			t.Errorf("migration missing %q", required)
		}
	}
	if strings.Contains(body, "REFERENCES") {
		t.Error("exercise archive must not depend on rows that can be deleted")
	}
}

func TestCreateDeletedMovementsMigrationContract(t *testing.T) {
	matches, err := filepath.Glob("*_create_deleted_movements.sql")
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 {
		t.Fatalf("expected one deleted movements migration, got %d", len(matches))
	}
	content, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatal(err)
	}
	body := string(content)
	for _, required := range []string{
		"ALTER TABLE deleted_exercises ALTER COLUMN soft_deleted_at DROP NOT NULL",
		"CREATE TABLE IF NOT EXISTS deleted_movements",
		"movement_id UUID NOT NULL",
		"name TEXT NOT NULL",
		"deleted_by UUID NOT NULL",
		"deletion_operation_id UUID NOT NULL",
		"CREATE INDEX IF NOT EXISTS deleted_movements_operation_idx",
		"ON deleted_movements (deletion_operation_id)",
		"DROP TABLE IF EXISTS deleted_movements",
	} {
		if !strings.Contains(body, required) {
			t.Errorf("migration missing %q", required)
		}
	}
	if strings.Contains(body, "REFERENCES") {
		t.Error("movement archive must not depend on rows that can be deleted")
	}
}

func TestCreateDeletedWorkoutsMigrationContract(t *testing.T) {
	matches, err := filepath.Glob("*_create_deleted_workouts.sql")
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 {
		t.Fatalf("expected one deleted workouts migration, got %d", len(matches))
	}
	content, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatal(err)
	}
	body := string(content)
	for _, required := range []string{
		"CREATE TABLE IF NOT EXISTS deleted_workouts",
		"workout_id UUID NOT NULL",
		"name TEXT NOT NULL",
		"deleted_by UUID NOT NULL",
		"deletion_operation_id UUID NOT NULL",
		"CREATE INDEX IF NOT EXISTS deleted_workouts_operation_idx",
		"ON deleted_workouts (deletion_operation_id)",
		"DROP TABLE IF EXISTS deleted_workouts",
	} {
		if !strings.Contains(body, required) {
			t.Errorf("migration missing %q", required)
		}
	}
	if strings.Contains(body, "REFERENCES") {
		t.Error("workout archive must not depend on rows that can be deleted")
	}
}

func TestUserReportContentTargetMigrationContract(t *testing.T) {
	matches, err := filepath.Glob("*_add_content_target_to_user_reports.sql")
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 {
		t.Fatalf("expected one content-target migration, got %d", len(matches))
	}
	content, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatal(err)
	}
	body := string(content)
	for _, required := range []string{
		"ADD COLUMN IF NOT EXISTS content_type TEXT",
		"ADD COLUMN IF NOT EXISTS content_id UUID",
		"user_reports_content_target_check",
		"'workout', 'progression', 'scheduled_workout', 'workout_log'",
		"resolution_action IN ('none', 'block', 'remove_content')",
		"DROP COLUMN IF EXISTS content_id",
	} {
		if !strings.Contains(body, required) {
			t.Errorf("migration missing %q", required)
		}
	}
}

func TestAddWorkoutSectionsMigrationContract(t *testing.T) {
	matches, err := filepath.Glob("*_add_workout_sections.sql")
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 {
		t.Fatalf("expected one add-workout-sections migration, got %d", len(matches))
	}
	content, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatal(err)
	}
	body := string(content)
	for _, required := range []string{
		"CREATE TABLE IF NOT EXISTS workout_sections",
		"workout_id  UUID        NOT NULL REFERENCES workouts(id) ON DELETE CASCADE",
		"name        TEXT        NOT NULL",
		"sort_order  INT         NOT NULL DEFAULT 0",
		"CREATE UNIQUE INDEX IF NOT EXISTS workout_sections_workout_id_name_idx",
		"ON workout_sections(workout_id, lower(name))",
		"CREATE UNIQUE INDEX IF NOT EXISTS workout_sections_workout_id_id_idx",
		"ON workout_sections(workout_id, id)",
		"CREATE INDEX IF NOT EXISTS workout_sections_workout_id_idx",
		"ON workout_sections(workout_id)",
		"ADD COLUMN IF NOT EXISTS section_id UUID",
		"DROP CONSTRAINT IF EXISTS workout_exercises_section_check",
		"DROP CONSTRAINT IF EXISTS workout_supersets_section_check",
		"DROP COLUMN IF EXISTS section_id",
		"DROP TABLE IF EXISTS workout_sections",
	} {
		if !strings.Contains(body, required) {
			t.Errorf("migration missing %q", required)
		}
	}

	if strings.Contains(body, "section_id UUID NOT NULL") ||
		strings.Contains(body, "section_id UUID REFERENCES") {
		t.Error("section_id columns must remain nullable and must not have foreign keys yet")
	}
}

func TestBackfillWorkoutSectionsMigrationContract(t *testing.T) {
	matches, err := filepath.Glob("*_backfill_workout_sections.sql")
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 {
		t.Fatalf("expected one backfill-workout-sections migration, got %d", len(matches))
	}
	content, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatal(err)
	}
	body := string(content)
	for _, required := range []string{
		"CROSS JOIN (VALUES",
		"('Warmup', 0)",
		"('Main', 1)",
		"('Cooldown', 2)",
		"FROM workouts w",
		"ON CONFLICT (workout_id, lower(name)) DO NOTHING",
		"UPDATE workout_exercises we",
		"UPDATE workout_supersets ws",
		"sections.workout_id = we.workout_id",
		"sections.workout_id = ws.workout_id",
		"lower(sections.name) = lower(we.section)",
		"lower(sections.name) = lower(ws.section)",
	} {
		if !strings.Contains(body, required) {
			t.Errorf("migration missing %q", required)
		}
	}

	if strings.Contains(body, "SET NOT NULL") {
		t.Error("section_id columns must remain nullable during rollout")
	}
}

func TestHardenSectionAssignmentsMigrationContract(t *testing.T) {
	matches, err := filepath.Glob("*_harden_section_assignments.sql")
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 {
		t.Fatalf("expected one harden-section-assignments migration, got %d", len(matches))
	}
	content, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatal(err)
	}
	body := string(content)
	for _, required := range []string{
		"ON CONFLICT (workout_id, lower(name)) DO NOTHING",
		"UPDATE workout_exercises we",
		"UPDATE workout_supersets ws",
		"section assignments remain null after backfill",
		"ALTER COLUMN section_id SET NOT NULL",
		"workout_exercises_workout_section_fkey",
		"FOREIGN KEY (workout_id, section_id)",
		"REFERENCES workout_sections(workout_id, id)",
		"workout_supersets_workout_section_fkey",
	} {
		if !strings.Contains(body, required) {
			t.Errorf("migration missing %q", required)
		}
	}
	if strings.Contains(body, "FOREIGN KEY (section_id)") {
		t.Error("section assignments must use composite workout-scoped foreign keys")
	}
}

// TestRunAll verifies that the full migration chain applies cleanly against a
// real Postgres database. It mirrors the startup sequence in cmd/server/main.go
// so that duplicate version numbers, missing columns, or broken SQL are caught
// on every PR before they reach production.
func TestAddMovementSlotsMigrationContract(t *testing.T) {
	matches, err := filepath.Glob("*_add_movement_slots.sql")
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 {
		t.Fatalf("expected one add-movement-slots migration, got %d", len(matches))
	}
	content, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatal(err)
	}
	body := string(content)
	for _, required := range []string{
		"ADD COLUMN IF NOT EXISTS slot_kind TEXT NOT NULL DEFAULT 'exercise'",
		"DROP CONSTRAINT IF EXISTS workout_exercises_slot_kind_check",
		"CHECK (slot_kind IN ('exercise', 'movement'))",
		"ADD COLUMN IF NOT EXISTS default_exercise_id UUID REFERENCES exercises(id) ON DELETE SET NULL",
		"CREATE TABLE IF NOT EXISTS workout_exercise_set_loads",
		"REFERENCES workout_exercise_sets(id) ON DELETE CASCADE",
		"PRIMARY KEY (workout_exercise_set_id, equipment_type)",
		"CREATE TABLE IF NOT EXISTS workout_exercise_exclusions",
		"PRIMARY KEY (workout_exercise_id, exercise_id)",
		"ADD COLUMN IF NOT EXISTS chosen_exercise_id UUID REFERENCES exercises(id) ON DELETE SET NULL",
		"ADD COLUMN IF NOT EXISTS equipment_type TEXT",
	} {
		if !strings.Contains(body, required) {
			t.Errorf("migration missing %q", required)
		}
	}
}

// TestAddMovementSlotsMigrationReapplies runs the migration's Up block a
// second and third time over a migrated database: every statement must be
// idempotent, and existing rows must read back as plain exercises.
func TestAddMovementSlotsMigrationReapplies(t *testing.T) {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL not set")
	}
	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()
	if err := authkitmigrations.Run(context.Background(), db); err != nil {
		t.Fatalf("auth-kit migrations: %v", err)
	}
	if err := migrations.Run(context.Background(), db); err != nil {
		t.Fatalf("app migrations: %v", err)
	}

	matches, err := filepath.Glob("*_add_movement_slots.sql")
	if err != nil || len(matches) != 1 {
		t.Fatalf("add-movement-slots migration: %v %v", matches, err)
	}
	content, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatal(err)
	}
	up, _, _ := strings.Cut(string(content), "-- +goose Down")

	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	var workoutID, sectionID, exerciseID string
	if err := tx.QueryRow("INSERT INTO workouts (name) VALUES ('movement slot migration test') RETURNING id").Scan(&workoutID); err != nil {
		t.Fatalf("insert workout: %v", err)
	}
	if err := tx.QueryRow("INSERT INTO workout_sections (workout_id, name) VALUES ($1, 'Main') RETURNING id", workoutID).Scan(&sectionID); err != nil {
		t.Fatalf("insert section: %v", err)
	}
	if err := tx.QueryRow(
		"INSERT INTO workout_exercises (workout_id, section, section_id) VALUES ($1, 'main', $2) RETURNING id",
		workoutID, sectionID).Scan(&exerciseID); err != nil {
		t.Fatalf("insert exercise: %v", err)
	}
	for i := 0; i < 2; i++ {
		if _, err := tx.Exec(up); err != nil {
			t.Fatalf("re-apply %d: %v", i+1, err)
		}
	}
	var slotKind string
	if err := tx.QueryRow("SELECT slot_kind FROM workout_exercises WHERE id = $1", exerciseID).Scan(&slotKind); err != nil {
		t.Fatal(err)
	}
	if slotKind != "exercise" {
		t.Errorf("existing row slot_kind = %q, want exercise", slotKind)
	}
	if _, err := tx.Exec("UPDATE workout_exercises SET slot_kind = 'superset' WHERE id = $1", exerciseID); err == nil {
		t.Error("slot_kind accepted a value outside exercise/movement")
	}
}

func TestRunAll(t *testing.T) {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL not set")
	}

	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	if err := authkitmigrations.Run(context.Background(), db); err != nil {
		t.Fatalf("auth-kit migrations: %v", err)
	}

	if err := migrations.Run(context.Background(), db); err != nil {
		t.Fatalf("app migrations: %v", err)
	}
}

func TestWorkoutSectionsSchema(t *testing.T) {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL not set")
	}

	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	if err := authkitmigrations.Run(context.Background(), db); err != nil {
		t.Fatalf("auth-kit migrations: %v", err)
	}
	if err := migrations.Run(context.Background(), db); err != nil {
		t.Fatalf("app migrations: %v", err)
	}

	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("begin transaction: %v", err)
	}
	defer tx.Rollback()

	for _, relation := range []string{
		"workout_sections",
		"workout_sections_workout_id_name_idx",
		"workout_sections_workout_id_id_idx",
		"workout_sections_workout_id_idx",
	} {
		var exists bool
		if err := tx.QueryRow("SELECT to_regclass($1) IS NOT NULL", relation).Scan(&exists); err != nil {
			t.Fatalf("query relation %s: %v", relation, err)
		}
		if !exists {
			t.Errorf("relation %s does not exist", relation)
		}
	}

	for _, table := range []string{"workout_exercises", "workout_supersets"} {
		for column, wantNullable := range map[string]string{"section": "NO", "section_id": "NO"} {
			var nullable string
			err := tx.QueryRow(`
				SELECT is_nullable
				FROM information_schema.columns
				WHERE table_schema = current_schema()
				  AND table_name = $1
				  AND column_name = $2`, table, column).Scan(&nullable)
			if err != nil {
				t.Fatalf("query %s.%s: %v", table, column, err)
			}
			if nullable != wantNullable {
				t.Errorf("%s.%s is_nullable = %s, want %s", table, column, nullable, wantNullable)
			}
		}
	}

	var workoutID, otherWorkoutID string
	if err := tx.QueryRow("INSERT INTO workouts (name) VALUES ('migration section test') RETURNING id").Scan(&workoutID); err != nil {
		t.Fatalf("insert workout: %v", err)
	}
	if err := tx.QueryRow("INSERT INTO workouts (name) VALUES ('other migration section test') RETURNING id").Scan(&otherWorkoutID); err != nil {
		t.Fatalf("insert other workout: %v", err)
	}
	var sectionID string
	if err := tx.QueryRow("INSERT INTO workout_sections (workout_id, name) VALUES ($1, 'Strength') RETURNING id", workoutID).Scan(&sectionID); err != nil {
		t.Fatalf("insert section: %v", err)
	}
	if _, err := tx.Exec("INSERT INTO workout_exercises (workout_id, section, section_id) VALUES ($1, 'strength', $2)", workoutID, sectionID); err != nil {
		t.Fatalf("legacy exercise custom section: %v", err)
	}
	if _, err := tx.Exec("INSERT INTO workout_supersets (workout_id, section, section_id) VALUES ($1, 'strength', $2)", workoutID, sectionID); err != nil {
		t.Fatalf("legacy superset custom section: %v", err)
	}

	expectConstraintFailure := func(name, query string, args ...any) {
		t.Helper()
		if _, err := tx.Exec("SAVEPOINT " + name); err != nil {
			t.Fatalf("savepoint %s: %v", name, err)
		}
		if _, err := tx.Exec(query, args...); err == nil {
			t.Errorf("%s: expected constraint violation", name)
		}
		if _, err := tx.Exec("ROLLBACK TO SAVEPOINT " + name); err != nil {
			t.Fatalf("rollback savepoint %s: %v", name, err)
		}
	}
	expectConstraintFailure("exercise_null", "INSERT INTO workout_exercises (workout_id, section, section_id) VALUES ($1, 'strength', NULL)", workoutID)
	expectConstraintFailure("superset_null", "INSERT INTO workout_supersets (workout_id, section, section_id) VALUES ($1, 'strength', NULL)", workoutID)
	expectConstraintFailure("exercise_cross_workout", "INSERT INTO workout_exercises (workout_id, section, section_id) VALUES ($1, 'strength', $2)", otherWorkoutID, sectionID)
	expectConstraintFailure("superset_cross_workout", "INSERT INTO workout_supersets (workout_id, section, section_id) VALUES ($1, 'strength', $2)", otherWorkoutID, sectionID)
}

func TestUserForeignKeyDeleteActions(t *testing.T) {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL not set")
	}

	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	if err := authkitmigrations.Run(context.Background(), db); err != nil {
		t.Fatalf("auth-kit migrations: %v", err)
	}
	if err := migrations.Run(context.Background(), db); err != nil {
		t.Fatalf("app migrations: %v", err)
	}

	const cascade = "CASCADE"
	const setNull = "SET NULL"
	expected := map[string]string{
		"ai_conversations.user_id":                    cascade,
		"ai_pending_actions.user_id":                  cascade,
		"ai_usage.user_id":                            cascade,
		"activities.user_id":                          cascade,
		"activity_post_comments.user_id":              cascade,
		"activity_post_reactions.user_id":             cascade,
		"activity_posts.user_id":                      cascade,
		"activity_tombstones.user_id":                 cascade,
		"amrap_checkpoints.user_id":                   cascade,
		"apple_credentials.user_id":                   cascade,
		"band_types.created_by":                       setNull,
		"bodyweight_entries.user_id":                  cascade,
		"bug_reports.user_id":                         cascade,
		"catalog_flags.flagged_by":                    cascade,
		"coach_client_relationships.client_user_id":   cascade,
		"coach_client_relationships.coach_user_id":    cascade,
		"coach_client_relationships.initiated_by":     cascade,
		"coach_messages.sender_id":                    cascade,
		"coach_notes.user_id":                         cascade,
		"coach_profiles.approved_by":                  setNull,
		"coach_profiles.id":                           cascade,
		"contributor_reputation.user_id":              cascade,
		"crash_reports.user_id":                       cascade,
		"deleted_media.deleted_by":                    setNull,
		"device_tokens.user_id":                       cascade,
		"deloads.user_id":                             cascade,
		"engine_suggestions.user_id":                  cascade,
		"exercise_pain_logs.user_id":                  cascade,
		"exercises.created_by":                        setNull,
		"exercise_families.created_by":                setNull,
		"exercise_family_aliases.created_by":          setNull,
		"fitness_goals.user_id":                       cascade,
		"fitness_plans.user_id":                       cascade,
		"google_credentials.user_id":                  cascade,
		"gyms.created_by":                             setNull,
		"gym_inventory.reviewed_by":                   setNull,
		"gym_inventory.submitted_by":                  setNull,
		"home_daily_messages.user_id":                 cascade,
		"invite_redemptions.redeemer_id":              cascade,
		"invites.inviter_id":                          cascade,
		"injuries.user_id":                            cascade,
		"integration_connections.user_id":             cascade,
		"integration_oauth_states.user_id":            cascade,
		"machine_types.created_by":                    setNull,
		"media_reviews.reviewed_by":                   setNull,
		"movement_relations.created_by":               cascade,
		"movement_revisions.created_by":               setNull,
		"movement_revisions.reviewed_by":              setNull,
		"movement_sources.added_by":                   setNull,
		"movement_votes.user_id":                      cascade,
		"pain_substitution_suggestions.user_id":       cascade,
		"personal_access_tokens.user_id":              cascade,
		"movements.created_by":                        setNull,
		"notification_outbox.actor_id":                cascade,
		"notification_outbox.user_id":                 cascade,
		"progression_enrollments.assigned_by_user_id": setNull,
		"progression_enrollments.user_id":             cascade,
		"progressions.created_by":                     setNull,
		"queued_workouts.user_id":                     cascade,
		"recurring_workouts.user_id":                  cascade,
		"scheduled_workouts.user_id":                  cascade,
		"studies.draft_requested_by":                  setNull,
		"studies.reviewed_by":                         setNull,
		"suggestion_decisions.user_id":                cascade,
		"together_participants.user_id":               cascade,
		"together_set_bumps.user_id":                  cascade,
		"together_set_events.user_id":                 cascade,
		"together_sessions.host_user_id":              cascade,
		"user_avatars.user_id":                        cascade,
		"user_badges.user_id":                         cascade,
		"user_follows.followee_id":                    cascade,
		"user_follows.follower_id":                    cascade,
		"user_blocks.blocked_user_id":                 cascade,
		"user_blocks.blocker_user_id":                 cascade,
		"user_documents.user_id":                      cascade,
		"user_entitlements.user_id":                   cascade,
		"user_exercise_sides.user_id":                 cascade,
		"user_profiles.id":                            cascade,
		"user_gyms.user_id":                           cascade,
		"user_reports.reported_user_id":               cascade,
		"user_reports.reporter_user_id":               cascade,
		"user_workout_library.assigned_by":            setNull,
		"user_workout_library.user_id":                cascade,
		"volume_escalations.user_id":                  cascade,
		"weekly_goals.user_id":                        cascade,
		"weekly_queue_items.user_id":                  cascade,
		"weekly_queue_seeded.user_id":                 cascade,
		"weekly_training_targets.user_id":             cascade,
		"workout_logs.created_by":                     setNull,
		"workout_shares.from_user_id":                 cascade,
		"workout_shares.to_user_id":                   cascade,
		"workouts.created_by":                         setNull,
	}

	rows, err := db.Query(`
		SELECT child.relname,
		       child_attribute.attname,
		       referenced.relname,
		       CASE fk.confdeltype
		           WHEN 'c' THEN 'CASCADE'
		           WHEN 'n' THEN 'SET NULL'
		           WHEN 'a' THEN 'NO ACTION'
		           WHEN 'r' THEN 'RESTRICT'
		           WHEN 'd' THEN 'SET DEFAULT'
		       END
		FROM pg_constraint AS fk
		JOIN pg_class AS child ON child.oid = fk.conrelid
		JOIN pg_namespace AS child_namespace ON child_namespace.oid = child.relnamespace
		JOIN pg_class AS referenced ON referenced.oid = fk.confrelid
		JOIN unnest(fk.conkey) AS child_key(attnum) ON true
		JOIN pg_attribute AS child_attribute
		  ON child_attribute.attrelid = child.oid
		 AND child_attribute.attnum = child_key.attnum
		WHERE fk.contype = 'f'
		  AND child_namespace.nspname = current_schema()
		  AND referenced.relname IN ('users', 'user_profiles')
		ORDER BY child.relname, child_attribute.attname`)
	if err != nil {
		t.Fatalf("query user foreign keys: %v", err)
	}
	defer rows.Close()

	seen := make(map[string]bool, len(expected))
	for rows.Next() {
		var table, column, referencedTable, deleteAction string
		if err := rows.Scan(&table, &column, &referencedTable, &deleteAction); err != nil {
			t.Fatalf("scan user foreign key: %v", err)
		}

		key := table + "." + column
		want, classified := expected[key]
		if !classified {
			t.Errorf("unclassified foreign key %s -> %s ON DELETE %s", key, referencedTable, deleteAction)
			continue
		}
		seen[key] = true
		t.Logf("%s -> %s: ON DELETE %s", key, referencedTable, deleteAction)
		if deleteAction != want {
			t.Errorf("%s: ON DELETE %s, want %s", key, deleteAction, want)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate user foreign keys: %v", err)
	}

	for key := range expected {
		if !seen[key] {
			t.Errorf("classified foreign key %s was not found", key)
		}
	}
}

// upStatements returns the individual statements of a migration's goose Up block.
func upStatements(t *testing.T, glob string) []string {
	t.Helper()
	matches, err := filepath.Glob(glob)
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 {
		t.Fatalf("expected one %s migration, got %d", glob, len(matches))
	}
	return fileUpStatements(t, matches[0])
}

// fileUpStatements returns the individual statements of the goose Up block in path.
func fileUpStatements(t *testing.T, path string) []string {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	up, _, _ := strings.Cut(string(content), "-- +goose Down")
	var stmts, lines []string
	flush := func() {
		for _, stmt := range strings.Split(strings.Join(lines, "\n"), ";") {
			if s := strings.TrimSpace(stmt); s != "" {
				stmts = append(stmts, s)
			}
		}
		lines = nil
	}
	var block []string
	inBlock := false
	for _, line := range strings.Split(up, "\n") {
		switch trimmed := strings.TrimSpace(line); {
		case trimmed == "-- +goose StatementBegin":
			flush()
			inBlock = true
		case trimmed == "-- +goose StatementEnd":
			stmts = append(stmts, strings.TrimSpace(strings.Join(block, "\n")))
			block = nil
			inBlock = false
		case strings.HasPrefix(trimmed, "--"):
		case inBlock:
			block = append(block, line)
		default:
			lines = append(lines, line)
		}
	}
	flush()
	return stmts
}

// TestLargeTableUpdatesAreBatched fails when a timestamped migration updates
// set_logs or workout_logs inside goose's transaction. Those tables hold every
// historical set and session, so one UPDATE over them holds a row lock on each
// matching row until the migration commits and blocks set logging for the
// length of a production deploy. Such a file must be NO TRANSACTION and commit
// its UPDATEs in batches.
func TestLargeTableUpdatesAreBatched(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	timestamped := regexp.MustCompile(`^\d{14}_.*\.sql$`)
	largeUpdate := regexp.MustCompile(`(?i)\bUPDATE\s+(set_logs|workout_logs)\b`)
	for _, e := range entries {
		if !timestamped.MatchString(e.Name()) {
			continue
		}
		content, err := os.ReadFile(e.Name())
		if err != nil {
			t.Fatal(err)
		}
		up, _, _ := strings.Cut(string(content), "-- +goose Down")
		if !largeUpdate.MatchString(up) {
			continue
		}
		if !strings.Contains(up, "-- +goose NO TRANSACTION") {
			t.Errorf("%s updates set_logs or workout_logs but is not -- +goose NO TRANSACTION", e.Name())
		}
		if !regexp.MustCompile(`(?i)\bCOMMIT\s*;`).MatchString(up) {
			t.Errorf("%s updates set_logs or workout_logs without committing in batches", e.Name())
		}
	}
}

// hotTableIndexRE matches a CREATE [UNIQUE] INDEX statement on a table every
// workout save writes to.
var hotTableIndexRE = regexp.MustCompile(`(?is)^CREATE\s+(UNIQUE\s+)?INDEX\b.*?\bON\s+(ONLY\s+)?(public\.)?(set_logs|workout_logs)\b`)

// TestHotTableIndexesBuildConcurrently fails when a timestamped migration
// builds an index on set_logs or workout_logs without CONCURRENTLY in a
// `-- +goose NO TRANSACTION` file. A plain build takes a SHARE lock that
// blocks every insert and update on the table until it finishes.
func TestHotTableIndexesBuildConcurrently(t *testing.T) {
	paths, err := filepath.Glob("[0-9][0-9][0-9][0-9][0-9][0-9][0-9][0-9][0-9][0-9][0-9][0-9][0-9][0-9]_*.sql")
	if err != nil {
		t.Fatal(err)
	}
	concurrentlyRE := regexp.MustCompile(`(?i)^CREATE\s+(UNIQUE\s+)?INDEX\s+CONCURRENTLY\b`)
	noTxRE := regexp.MustCompile(`(?m)^--\s*\+goose\s+NO\s+TRANSACTION\s*$`)
	found := 0
	for _, path := range paths {
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		noTx := noTxRE.Match(content)
		for _, stmt := range fileUpStatements(t, path) {
			if !hotTableIndexRE.MatchString(stmt) {
				continue
			}
			found++
			if !concurrentlyRE.MatchString(stmt) {
				t.Errorf("%s: index build is not CONCURRENTLY: %s", path, stmt)
			}
			if !noTx {
				t.Errorf("%s: builds an index on a hot table but is not marked -- +goose NO TRANSACTION", path)
			}
		}
	}
	if found == 0 {
		t.Error("found no index builds on set_logs or workout_logs; the matcher is broken")
	}
}

func TestAddRepsInReserveMigrationContract(t *testing.T) {
	stmts := upStatements(t, "*_add_reps_in_reserve.sql")
	for _, stmt := range stmts {
		if strings.Contains(strings.ToUpper(stmt), "DROP") {
			t.Errorf("Up block must not drop anything (RPE is kept permanently): %s", stmt)
		}
	}
}

// TestAddRepsInReserveBackfill re-applies the Up block to rows that carry only
// RPE, as every pre-migration row does, and checks the conversion: RIR clamps to
// 0–5 and the prescription bounds invert. Re-applying also proves idempotency.
// The set_logs backfill commits in batches, which Postgres refuses inside a
// transaction block, so the fixtures are committed and deleted afterwards.
func TestAddRepsInReserveBackfill(t *testing.T) {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL not set")
	}

	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	if err := authkitmigrations.Run(context.Background(), db); err != nil {
		t.Fatalf("auth-kit migrations: %v", err)
	}
	if err := migrations.Run(context.Background(), db); err != nil {
		t.Fatalf("app migrations: %v", err)
	}

	var logID string
	if err := db.QueryRow("INSERT INTO workout_logs DEFAULT VALUES RETURNING id").Scan(&logID); err != nil {
		t.Fatalf("insert workout log: %v", err)
	}
	defer db.Exec("DELETE FROM workout_logs WHERE id = $1", logID)
	if _, err := db.Exec(`
		INSERT INTO set_logs (workout_log_id, movement_name, set_number, rpe, rpe_right, rir, rir_right)
		VALUES ($1, 'rir backfill', 1, 8, 9, NULL, NULL),
		       ($1, 'rir backfill', 2, 3, NULL, NULL, NULL),
		       ($1, 'rir backfill', 3, NULL, NULL, NULL, NULL),
		       ($1, 'rir backfill', 4, 7, 0, NULL, NULL)`, logID); err != nil {
		t.Fatalf("insert set logs: %v", err)
	}

	var workoutID, sectionID, exerciseID string
	if err := db.QueryRow("INSERT INTO workouts (name) VALUES ('rir backfill') RETURNING id").Scan(&workoutID); err != nil {
		t.Fatalf("insert workout: %v", err)
	}
	defer db.Exec("DELETE FROM workouts WHERE id = $1", workoutID)
	if err := db.QueryRow("INSERT INTO workout_sections (workout_id, name) VALUES ($1, 'Main') RETURNING id", workoutID).Scan(&sectionID); err != nil {
		t.Fatalf("insert section: %v", err)
	}
	if err := db.QueryRow("INSERT INTO workout_exercises (workout_id, section, section_id) VALUES ($1, 'main', $2) RETURNING id", workoutID, sectionID).Scan(&exerciseID); err != nil {
		t.Fatalf("insert exercise: %v", err)
	}
	if _, err := db.Exec(`
		INSERT INTO workout_exercise_sets (workout_exercise_id, set_index, target_rpe_lo, target_rpe_hi, target_rir_lo, target_rir_hi)
		VALUES ($1, 1, 7, 9, NULL, NULL),
		       ($1, 2, 8, NULL, NULL, NULL),
		       ($1, 3, NULL, NULL, NULL, NULL)`, exerciseID); err != nil {
		t.Fatalf("insert prescriptions: %v", err)
	}

	for _, stmt := range upStatements(t, "*_add_reps_in_reserve.sql") {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("re-apply %q: %v", stmt, err)
		}
	}

	render := func(v sql.NullInt64) string {
		if !v.Valid {
			return "null"
		}
		return strconv.FormatInt(v.Int64, 10)
	}

	rows, err := db.Query(`SELECT rir, rir_right FROM set_logs WHERE workout_log_id = $1 ORDER BY set_number`, logID)
	if err != nil {
		t.Fatalf("query set logs: %v", err)
	}
	var gotLogs []string
	for rows.Next() {
		var rir, rirRight sql.NullInt64
		if err := rows.Scan(&rir, &rirRight); err != nil {
			t.Fatalf("scan: %v", err)
		}
		gotLogs = append(gotLogs, render(rir)+"/"+render(rirRight))
	}
	rows.Close()
	// rpe_right = 0 is an old client's "unset" placeholder, not effort.
	if want := "2/1,5/null,null/null,3/null"; strings.Join(gotLogs, ",") != want {
		t.Errorf("set_logs rir/rir_right = %s, want %s", strings.Join(gotLogs, ","), want)
	}

	rows, err = db.Query(`SELECT target_rir_lo, target_rir_hi FROM workout_exercise_sets WHERE workout_exercise_id = $1 ORDER BY set_index`, exerciseID)
	if err != nil {
		t.Fatalf("query prescriptions: %v", err)
	}
	var gotSets []string
	for rows.Next() {
		var lo, hi sql.NullInt64
		if err := rows.Scan(&lo, &hi); err != nil {
			t.Fatalf("scan: %v", err)
		}
		gotSets = append(gotSets, render(lo)+"-"+render(hi))
	}
	rows.Close()
	// RPE 7–9 is RIR 1–3: the bounds invert.
	if want := "1-3,null-2,null-null"; strings.Join(gotSets, ",") != want {
		t.Errorf("target_rir_lo-hi = %s, want %s", strings.Join(gotSets, ","), want)
	}

	var missing int
	if err := db.QueryRow(`
		SELECT (SELECT COUNT(*) FROM set_logs WHERE rpe > 0 AND rir IS NULL)
		     + (SELECT COUNT(*) FROM set_logs WHERE rpe_right > 0 AND rir_right IS NULL)
		     + (SELECT COUNT(*) FROM workout_exercise_sets WHERE target_rpe_hi > 0 AND target_rir_lo IS NULL)
		     + (SELECT COUNT(*) FROM workout_exercise_sets WHERE target_rpe_lo > 0 AND target_rir_hi IS NULL)`,
	).Scan(&missing); err != nil {
		t.Fatalf("count unbackfilled rows: %v", err)
	}
	if missing != 0 {
		t.Errorf("%d RPE values have no RIR after the backfill", missing)
	}
}

func TestAddLoggedSetTargetsMigrationContract(t *testing.T) {
	stmts := upStatements(t, "*_add_logged_set_targets.sql")
	body := strings.Join(stmts, "\n")
	for _, required := range []string{
		"ALTER TABLE workout_exercise_sets ADD COLUMN IF NOT EXISTS target_weight DOUBLE PRECISION",
		"ALTER TABLE workout_exercise_sets ADD COLUMN IF NOT EXISTS target_weight_unit TEXT",
		"ALTER TABLE set_logs ADD COLUMN IF NOT EXISTS target_weight DOUBLE PRECISION",
		"ALTER TABLE set_logs ADD COLUMN IF NOT EXISTS target_reps_lo INT",
		"ALTER TABLE set_logs ADD COLUMN IF NOT EXISTS target_reps_hi INT",
		"ALTER TABLE set_logs ADD COLUMN IF NOT EXISTS target_rir_lo INT",
		"ALTER TABLE set_logs ADD COLUMN IF NOT EXISTS target_rir_hi INT",
	} {
		if !strings.Contains(body, required) {
			t.Errorf("migration missing %q", required)
		}
	}
	// Existing logs have no snapshot to recover; a backfill joining back to the
	// current prescription would invent one.
	if strings.Contains(strings.ToUpper(body), "UPDATE") {
		t.Error("Up block must not backfill set_logs targets from current prescriptions")
	}
}

func TestAddSetTerminationReasonMigrationContract(t *testing.T) {
	body := strings.Join(upStatements(t, "*_add_set_termination_reason.sql"), "\n")
	if !strings.Contains(body, "ALTER TABLE set_logs ADD COLUMN IF NOT EXISTS termination_reason TEXT") {
		t.Error("migration must add a nullable termination_reason column idempotently")
	}
	if strings.Contains(strings.ToUpper(body), "NOT NULL") {
		t.Error("termination_reason must stay nullable")
	}
	for _, reason := range []string{"hit_target", "too_easy", "form_breakdown", "pain", "out_of_time", "equipment_unavailable"} {
		if !strings.Contains(body, "'"+reason+"'") {
			t.Errorf("CHECK constraint missing %q", reason)
		}
	}
}

func TestAddSessionRPEMigrationContract(t *testing.T) {
	body := strings.Join(upStatements(t, "*_add_session_rpe.sql"), "\n")
	if !strings.Contains(body, "ALTER TABLE workout_logs ADD COLUMN IF NOT EXISTS session_rpe SMALLINT") {
		t.Error("migration must add a nullable session_rpe column idempotently")
	}
	if strings.Contains(strings.ToUpper(body), "NOT NULL") {
		t.Error("session_rpe must stay nullable")
	}
	if !strings.Contains(body, "session_rpe BETWEEN 0 AND 10") {
		t.Error("session_rpe must be checked to the 0–10 scale")
	}
	if strings.Contains(body, "session_load") {
		t.Error("session load is derived, not stored")
	}
}

func TestAddReadinessCheckInMigrationContract(t *testing.T) {
	body := strings.Join(upStatements(t, "*_add_readiness_check_in.sql"), "\n")
	for _, column := range []string{"readiness_sleep", "readiness_soreness", "readiness_energy"} {
		if !strings.Contains(body, "ALTER TABLE workout_logs ADD COLUMN IF NOT EXISTS "+column+" SMALLINT") {
			t.Errorf("migration must add a nullable %s column idempotently", column)
		}
		if !strings.Contains(body, column+" BETWEEN 1 AND 5") {
			t.Errorf("%s must be checked to the 1–5 scale", column)
		}
	}
	if strings.Contains(strings.ToUpper(body), "NOT NULL") {
		t.Error("readiness columns must stay nullable")
	}
}

func TestAddSetLogSetTypeMigrationContract(t *testing.T) {
	body := strings.Join(upStatements(t, "*_add_set_log_set_type.sql"), "\n")
	if !strings.Contains(body, "ALTER TABLE set_logs ADD COLUMN IF NOT EXISTS set_type TEXT") {
		t.Error("migration must add a nullable set_logs.set_type column idempotently")
	}
	if strings.Contains(strings.ToUpper(body), "NOT NULL") {
		t.Error("set_type must stay nullable: older clients and existing rows have none")
	}
	if strings.Contains(strings.ToUpper(body), "UPDATE") {
		t.Error("existing rows must not be backfilled from today's (mutable) prescriptions")
	}
}

func TestAddExerciseFamiliesMigrationContract(t *testing.T) {
	stmts := upStatements(t, "*_add_exercise_families.sql")
	body := strings.Join(stmts, ";\n")
	for _, required := range []string{
		"CREATE TABLE IF NOT EXISTS exercise_families",
		"ON exercise_families (LOWER(name), movement_id) NULLS NOT DISTINCT",
		"ADD COLUMN IF NOT EXISTS family_id UUID REFERENCES exercise_families(id) ON DELETE SET NULL",
		"CHECK (slot_kind IN ('exercise', 'movement', 'family'))",
	} {
		if !strings.Contains(body, required) {
			t.Errorf("migration missing %q", required)
		}
	}
	for _, stmt := range stmts {
		if strings.HasPrefix(stmt, "UPDATE exercises") && !strings.Contains(stmt, "family_id IS NULL") {
			t.Errorf("backfill update must only touch exercises without a family: %s", stmt)
		}
	}
}

// TestAddExerciseFamiliesBackfill re-applies the Up block twice to exercises
// written without a family, as every pre-migration row was, and checks the
// grouping: catalog exercises share a family by name and movement, a private
// exercise named like a catalog one joins it, and the rest get private
// families. Re-applying also proves idempotency.
func TestAddExerciseFamiliesBackfill(t *testing.T) {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL not set")
	}
	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()
	if err := authkitmigrations.Run(context.Background(), db); err != nil {
		t.Fatalf("auth-kit migrations: %v", err)
	}
	if err := migrations.Run(context.Background(), db); err != nil {
		t.Fatalf("app migrations: %v", err)
	}

	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()

	sfx := strconv.FormatInt(time.Now().UnixNano(), 36)
	var userID, movementID string
	if err := tx.QueryRow(`INSERT INTO users (email) VALUES ($1) RETURNING id`, "families-"+sfx+"@example.com").Scan(&userID); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	if err := tx.QueryRow(`INSERT INTO movements (name) VALUES ($1) RETURNING id`, "Hinge "+sfx).Scan(&movementID); err != nil {
		t.Fatalf("insert movement: %v", err)
	}
	ids := map[string]string{}
	for _, ex := range []struct {
		key, name, weightType, status string
		custom, onMovement            bool
	}{
		{"barbell", "RDL " + sfx, "barbell", "approved", false, true},
		{"dumbbell", "rdl " + sfx + " ", "dumbbell", "pending", false, true},
		{"loose", "RDL " + sfx, "kettlebell", "approved", false, false},
		{"mine", "Rdl " + sfx, "kettlebell", "private", true, true},
		{"own", "Own Hinge " + sfx, "kettlebell", "private", true, true},
		{"own2", "own hinge " + sfx, "dumbbell", "pending", true, true},
	} {
		var mv *string
		if ex.onMovement {
			mv = &movementID
		}
		var createdBy *string
		if ex.custom {
			createdBy = &userID
		}
		var id string
		if err := tx.QueryRow(`
			INSERT INTO exercises (name, movement_id, resistance_type, weight_type, is_custom, catalog_status, created_by)
			VALUES ($1, $2, 'weight', $3, $4, $5, $6) RETURNING id`,
			ex.name, mv, ex.weightType, ex.custom, ex.status, createdBy,
		).Scan(&id); err != nil {
			t.Fatalf("insert %s: %v", ex.key, err)
		}
		ids[ex.key] = id
	}
	if _, err := tx.Exec(`UPDATE exercises SET family_id = NULL WHERE id = ANY($1)`, []string{
		ids["barbell"], ids["dumbbell"], ids["loose"], ids["mine"], ids["own"], ids["own2"],
	}); err != nil {
		t.Fatal(err)
	}

	content, err := os.ReadFile(mustGlobOne(t, "*_add_exercise_families.sql"))
	if err != nil {
		t.Fatal(err)
	}
	up, _, _ := strings.Cut(string(content), "-- +goose Down")
	for i := 0; i < 2; i++ {
		if _, err := tx.Exec(up); err != nil {
			t.Fatalf("re-apply %d: %v", i+1, err)
		}
	}

	type family struct {
		id, name, status string
		movementID       sql.NullString
		custom           bool
		createdBy        sql.NullString
	}
	familyOf := func(key string) family {
		t.Helper()
		var f family
		if err := tx.QueryRow(`
			SELECT f.id, f.name, f.catalog_status, f.movement_id, f.is_custom, f.created_by
			FROM exercises e JOIN exercise_families f ON f.id = e.family_id WHERE e.id = $1`, ids[key],
		).Scan(&f.id, &f.name, &f.status, &f.movementID, &f.custom, &f.createdBy); err != nil {
			t.Fatalf("family of %s: %v", key, err)
		}
		return f
	}

	catalog := familyOf("barbell")
	if catalog.custom || catalog.status != "approved" || catalog.movementID.String != movementID {
		t.Errorf("catalog family = %+v, want approved catalog family on the movement", catalog)
	}
	if !strings.EqualFold(catalog.name, "RDL "+sfx) || strings.TrimSpace(catalog.name) != catalog.name {
		t.Errorf("catalog family name = %q, want the trimmed exercise name", catalog.name)
	}
	if got := familyOf("dumbbell"); got.id != catalog.id {
		t.Errorf("dumbbell version family = %s, want the catalog family %s", got.id, catalog.id)
	}
	if got := familyOf("mine"); got.id != catalog.id {
		t.Errorf("private exercise named like a catalog one is in %s (%s), want the catalog family %s", got.id, got.name, catalog.id)
	}
	loose := familyOf("loose")
	if loose.id == catalog.id || loose.movementID.Valid || loose.custom {
		t.Errorf("movement-less exercise family = %+v, want its own catalog family without a movement", loose)
	}
	own := familyOf("own")
	if !own.custom || own.status != "private" || own.createdBy.String != userID || own.movementID.String != movementID {
		t.Errorf("private family = %+v, want the user's private family on the movement", own)
	}
	if got := familyOf("own2"); got.id != own.id {
		t.Errorf("user's second version family = %s, want their private family %s", got.id, own.id)
	}

	var families int
	if err := tx.QueryRow(`SELECT count(*) FROM exercise_families WHERE LOWER(name) IN (LOWER($1), LOWER($2))`,
		"RDL "+sfx, "Own Hinge "+sfx).Scan(&families); err != nil {
		t.Fatal(err)
	}
	if families != 3 {
		t.Errorf("%d families after two re-runs, want 3", families)
	}
	var orphans int
	if err := tx.QueryRow(`SELECT count(*) FROM exercises WHERE family_id IS NULL`).Scan(&orphans); err != nil {
		t.Fatal(err)
	}
	if orphans != 0 {
		t.Errorf("%d exercises have no family after the backfill", orphans)
	}

	// Movement-less catalog families are unique by name too.
	if _, err := tx.Exec(`SAVEPOINT dup`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`INSERT INTO exercise_families (name) VALUES ($1)`, "rdl "+sfx); err == nil {
		t.Error("a second movement-less catalog family with the same name was accepted")
	}
	if _, err := tx.Exec(`ROLLBACK TO SAVEPOINT dup`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`UPDATE workout_exercises SET slot_kind = 'family' WHERE false`); err != nil {
		t.Errorf("slot_kind check rejects family: %v", err)
	}
}

func mustGlobOne(t *testing.T, glob string) string {
	t.Helper()
	matches, err := filepath.Glob(glob)
	if err != nil || len(matches) != 1 {
		t.Fatalf("%s: %v %v", glob, matches, err)
	}
	return matches[0]
}

func TestAddBodyAreaSlotsMigrationContract(t *testing.T) {
	body := strings.Join(upStatements(t, "*_add_body_area_slots.sql"), ";\n")
	for _, required := range []string{
		"ADD COLUMN IF NOT EXISTS muscle_groups TEXT[]",
		"CHECK (slot_kind IN ('exercise', 'movement', 'family', 'body_area'))",
	} {
		if !strings.Contains(body, required) {
			t.Errorf("migration missing %q", required)
		}
	}
}

func TestAddStudiesMigrationContract(t *testing.T) {
	body := strings.Join(upStatements(t, "*_add_studies.sql"), ";\n")
	for _, required := range []string{
		"CREATE TABLE IF NOT EXISTS studies",
		"CREATE TABLE IF NOT EXISTS study_tags",
		"CHECK (doi IS NOT NULL OR pmid IS NOT NULL)",
		"USING GIN (search_vector)",
	} {
		if !strings.Contains(body, required) {
			t.Errorf("migration missing %q", required)
		}
	}
	if strings.Contains(strings.ToLower(body), "abstract") {
		t.Error("studies must not store abstracts")
	}
}

func TestAddStudiesMigrationReapplies(t *testing.T) {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL not set")
	}
	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()
	if err := authkitmigrations.Run(context.Background(), db); err != nil {
		t.Fatalf("auth-kit migrations: %v", err)
	}
	if err := migrations.Run(context.Background(), db); err != nil {
		t.Fatalf("app migrations: %v", err)
	}

	matches, err := filepath.Glob("*_add_studies.sql")
	if err != nil || len(matches) != 1 {
		t.Fatalf("add-studies migration: %v %v", matches, err)
	}
	content, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatal(err)
	}
	up, _, _ := strings.Cut(string(content), "-- +goose Down")

	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for i := 0; i < 2; i++ {
		if _, err := tx.Exec(up); err != nil {
			t.Fatalf("re-apply %d: %v", i+1, err)
		}
	}
	if _, err := tx.Exec(`INSERT INTO studies (title, published_on, article_url) VALUES ('No id', '2024-01-01', 'x')`); err == nil {
		t.Error("studies accepted a row with neither a DOI nor a PMID")
	}
}

func TestAddLateralityMigrationContract(t *testing.T) {
	stmts := upStatements(t, "*_add_laterality.sql")
	body := strings.Join(stmts, ";\n")
	for _, required := range []string{
		"ALTER TABLE exercises ADD COLUMN IF NOT EXISTS laterality TEXT NOT NULL DEFAULT 'bilateral'",
		"ALTER TABLE workout_exercises ADD COLUMN IF NOT EXISTS laterality TEXT NOT NULL DEFAULT 'bilateral'",
		"conname = 'exercises_laterality_check'",
		"conname = 'workout_exercises_laterality_check'",
		"CHECK (laterality IN ('bilateral', 'unilateral'))",
		"CHECK (laterality IN ('bilateral', 'unilateral', 'left', 'right'))",
	} {
		if !strings.Contains(body, required) {
			t.Errorf("migration missing %q", required)
		}
	}
	for _, stmt := range stmts {
		upper := strings.ToUpper(stmt)
		if strings.Contains(upper, "DROP") {
			t.Errorf("Up block must not drop anything (is_bilateral is kept): %s", stmt)
		}
		if strings.Contains(upper, "UPDATED_AT") {
			t.Errorf("backfill must not touch updated_at: %s", stmt)
		}
	}
}

// TestAddLateralityMigrationReapplies re-applies the Up block twice to one-sided
// and two-sided rows: one-sided rows become unilateral, nothing else changes,
// updated_at is left alone, and the CHECK constraints reject unknown values.
func TestAddLateralityMigrationReapplies(t *testing.T) {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL not set")
	}
	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()
	if err := authkitmigrations.Run(context.Background(), db); err != nil {
		t.Fatalf("auth-kit migrations: %v", err)
	}
	if err := migrations.Run(context.Background(), db); err != nil {
		t.Fatalf("app migrations: %v", err)
	}

	content, err := os.ReadFile(mustGlobOne(t, "*_add_laterality.sql"))
	if err != nil {
		t.Fatal(err)
	}
	up, _, _ := strings.Cut(string(content), "-- +goose Down")

	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()

	stamp := "2020-01-01T00:00:00Z"
	var oneSidedEx, twoSidedEx string
	for _, ex := range []struct {
		id        *string
		name      string
		bilateral bool
	}{
		{&oneSidedEx, "Laterality Lunge", false},
		{&twoSidedEx, "Laterality Squat", true},
	} {
		if err := tx.QueryRow(`
			INSERT INTO exercises (name, is_bilateral, laterality, updated_at)
			VALUES ($1, $2, 'bilateral', $3) RETURNING id`,
			ex.name, ex.bilateral, stamp).Scan(ex.id); err != nil {
			t.Fatalf("insert exercise %s: %v", ex.name, err)
		}
	}
	var workoutID, sectionID, oneSidedWE, twoSidedWE string
	if err := tx.QueryRow("INSERT INTO workouts (name) VALUES ('laterality migration test') RETURNING id").Scan(&workoutID); err != nil {
		t.Fatalf("insert workout: %v", err)
	}
	if err := tx.QueryRow("INSERT INTO workout_sections (workout_id, name) VALUES ($1, 'Main') RETURNING id", workoutID).Scan(&sectionID); err != nil {
		t.Fatalf("insert section: %v", err)
	}
	for _, we := range []struct {
		id        *string
		bilateral bool
	}{
		{&oneSidedWE, false},
		{&twoSidedWE, true},
	} {
		if err := tx.QueryRow(`
			INSERT INTO workout_exercises (workout_id, section, section_id, is_bilateral, laterality, updated_at)
			VALUES ($1, 'main', $2, $3, 'bilateral', $4) RETURNING id`,
			workoutID, sectionID, we.bilateral, stamp).Scan(we.id); err != nil {
			t.Fatalf("insert workout exercise: %v", err)
		}
	}

	for i := 0; i < 2; i++ {
		if _, err := tx.Exec(up); err != nil {
			t.Fatalf("re-apply %d: %v", i+1, err)
		}
	}

	for _, row := range []struct {
		table, id, want string
	}{
		{"exercises", oneSidedEx, "unilateral"},
		{"exercises", twoSidedEx, "bilateral"},
		{"workout_exercises", oneSidedWE, "unilateral"},
		{"workout_exercises", twoSidedWE, "bilateral"},
	} {
		var laterality string
		var unchanged bool
		if err := tx.QueryRow(
			"SELECT laterality, updated_at = $2::timestamptz FROM "+row.table+" WHERE id = $1",
			row.id, stamp).Scan(&laterality, &unchanged); err != nil {
			t.Fatal(err)
		}
		if laterality != row.want {
			t.Errorf("%s %s laterality = %q, want %q", row.table, row.id, laterality, row.want)
		}
		if !unchanged {
			t.Errorf("%s %s updated_at was changed by the backfill", row.table, row.id)
		}
	}

	if _, err := tx.Exec("SAVEPOINT bad_exercise"); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec("UPDATE exercises SET laterality = 'left' WHERE id = $1", oneSidedEx); err == nil {
		t.Error("exercises.laterality accepted 'left'")
	}
	if _, err := tx.Exec("ROLLBACK TO SAVEPOINT bad_exercise"); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec("UPDATE workout_exercises SET laterality = 'left' WHERE id = $1", oneSidedWE); err != nil {
		t.Errorf("workout_exercises.laterality rejected 'left': %v", err)
	}
	if _, err := tx.Exec("UPDATE workout_exercises SET laterality = 'both' WHERE id = $1", oneSidedWE); err == nil {
		t.Error("workout_exercises.laterality accepted 'both'")
	}
}

func TestPruneEmptyCatalogWorkoutSections(t *testing.T) {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL not set")
	}
	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()
	if err := authkitmigrations.Run(context.Background(), db); err != nil {
		t.Fatalf("auth-kit migrations: %v", err)
	}
	if err := migrations.Run(context.Background(), db); err != nil {
		t.Fatalf("app migrations: %v", err)
	}

	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()

	// Each workout gets Warmup (one exercise), Main (one superset only) and
	// an empty Cooldown.
	seed := func(name, workoutType, status string) string {
		t.Helper()
		var workoutID, warmupID, mainID string
		if err := tx.QueryRow(`INSERT INTO workouts (name, workout_type, catalog_status) VALUES ($1, $2, $3) RETURNING id`,
			name, workoutType, status).Scan(&workoutID); err != nil {
			t.Fatalf("insert workout %s: %v", name, err)
		}
		if err := tx.QueryRow(`INSERT INTO workout_sections (workout_id, name, sort_order) VALUES ($1, 'Warmup', 0) RETURNING id`, workoutID).Scan(&warmupID); err != nil {
			t.Fatalf("insert warmup: %v", err)
		}
		if err := tx.QueryRow(`INSERT INTO workout_sections (workout_id, name, sort_order) VALUES ($1, 'Main', 1) RETURNING id`, workoutID).Scan(&mainID); err != nil {
			t.Fatalf("insert main: %v", err)
		}
		if _, err := tx.Exec(`INSERT INTO workout_sections (workout_id, name, sort_order) VALUES ($1, 'Cooldown', 2)`, workoutID); err != nil {
			t.Fatalf("insert cooldown: %v", err)
		}
		if _, err := tx.Exec(`INSERT INTO workout_exercises (workout_id, section, section_id) VALUES ($1, 'warmup', $2)`, workoutID, warmupID); err != nil {
			t.Fatalf("insert exercise: %v", err)
		}
		if _, err := tx.Exec(`INSERT INTO workout_supersets (workout_id, section, section_id) VALUES ($1, 'main', $2)`, workoutID, mainID); err != nil {
			t.Fatalf("insert superset: %v", err)
		}
		return workoutID
	}
	approved := seed("prune approved catalog", "professional", "approved")
	pending := seed("prune pending catalog", "professional", "pending")
	personal := seed("prune personal", "personalized", "approved")

	for i := 0; i < 2; i++ {
		for _, stmt := range upStatements(t, "*_prune_empty_catalog_workout_sections.sql") {
			if _, err := tx.Exec(stmt); err != nil {
				t.Fatalf("apply %d %q: %v", i+1, stmt, err)
			}
		}
	}

	sections := func(workoutID string) string {
		t.Helper()
		var names string
		if err := tx.QueryRow(`SELECT string_agg(name, ',' ORDER BY sort_order) FROM workout_sections WHERE workout_id = $1`, workoutID).Scan(&names); err != nil {
			t.Fatalf("query sections: %v", err)
		}
		return names
	}
	for _, tc := range []struct {
		label, workoutID, want string
	}{
		{"approved catalog workout", approved, "Warmup,Main"},
		{"pending catalog workout", pending, "Warmup,Main,Cooldown"},
		{"personal workout", personal, "Warmup,Main,Cooldown"},
	} {
		if got := sections(tc.workoutID); got != tc.want {
			t.Errorf("%s sections = %s, want %s", tc.label, got, tc.want)
		}
	}
}

// TestAddOnboardingFieldsBackfill re-applies the Up block and checks the
// grandfathering: an account that accepted Terms before the migration is
// onboarded as of that acceptance, while one that accepted after it, one that
// has not accepted, and one already onboarded are left alone. Re-applying
// also proves idempotency.
func TestAddOnboardingFieldsBackfill(t *testing.T) {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL not set")
	}

	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	if err := authkitmigrations.Run(context.Background(), db); err != nil {
		t.Fatalf("auth-kit migrations: %v", err)
	}
	if err := migrations.Run(context.Background(), db); err != nil {
		t.Fatalf("app migrations: %v", err)
	}

	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("begin transaction: %v", err)
	}
	defer tx.Rollback()

	const (
		existing  = "00000000-0000-0000-2364-000000000001"
		newer     = "00000000-0000-0000-2364-000000000002"
		noTerms   = "00000000-0000-0000-2364-000000000003"
		onboarded = "00000000-0000-0000-2364-000000000004"
	)
	if _, err := tx.Exec(`
		INSERT INTO users (id, email) VALUES
			('` + existing + `', 'onboarding-existing@example.com'),
			('` + newer + `', 'onboarding-newer@example.com'),
			('` + noTerms + `', 'onboarding-no-terms@example.com'),
			('` + onboarded + `', 'onboarding-done@example.com');
		INSERT INTO user_profiles (id, name, email, role, terms_accepted_at, onboarding_completed_at) VALUES
			('` + existing + `', 'Existing', 'onboarding-existing@example.com', 'user', '2026-09-01 12:00:00+00', NULL),
			('` + newer + `', 'Newer', 'onboarding-newer@example.com', 'user', now(), NULL),
			('` + noTerms + `', 'No Terms', 'onboarding-no-terms@example.com', 'user', NULL, NULL),
			('` + onboarded + `', 'Onboarded', 'onboarding-done@example.com', 'user', '2026-09-01 12:00:00+00', '2026-10-01 12:00:00+00')`); err != nil {
		t.Fatalf("insert profiles: %v", err)
	}

	for _, stmt := range upStatements(t, "*_add_onboarding_fields.sql") {
		if _, err := tx.Exec(stmt); err != nil {
			t.Fatalf("re-apply %q: %v", stmt, err)
		}
	}

	onboardedAt := func(id string) string {
		t.Helper()
		var at sql.NullTime
		if err := tx.QueryRow(`SELECT onboarding_completed_at FROM user_profiles WHERE id = $1`, id).Scan(&at); err != nil {
			t.Fatalf("query %s: %v", id, err)
		}
		if !at.Valid {
			return "null"
		}
		return at.Time.UTC().Format(time.RFC3339)
	}

	if got, want := onboardedAt(existing), "2026-09-01T12:00:00Z"; got != want {
		t.Errorf("existing account onboarding_completed_at = %s, want its terms acceptance %s", got, want)
	}
	if got := onboardedAt(newer); got != "null" {
		t.Errorf("account accepting Terms after the migration onboarding_completed_at = %s, want null", got)
	}
	if got := onboardedAt(noTerms); got != "null" {
		t.Errorf("account without Terms onboarding_completed_at = %s, want null", got)
	}
	if got, want := onboardedAt(onboarded), "2026-10-01T12:00:00Z"; got != want {
		t.Errorf("onboarded account onboarding_completed_at = %s, want unchanged %s", got, want)
	}
}

func TestReplaceUserTypeDownMigrationContract(t *testing.T) {
	matches, err := filepath.Glob("*_replace_user_type_with_role_entitlements_ai_usage.sql")
	if err != nil || len(matches) != 1 {
		t.Fatalf("replace-user-type migration: %v %v", matches, err)
	}
	content, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatal(err)
	}
	_, down, _ := strings.Cut(string(content), "-- +goose Down")
	read := strings.Index(down, "FROM user_entitlements")
	drop := strings.Index(down, "DROP TABLE IF EXISTS user_entitlements")
	if read < 0 || drop < 0 || read > drop {
		t.Errorf("Down must read user_entitlements (at %d) before dropping it (at %d)", read, drop)
	}
}

func TestReplaceUserTypeDownRestoresUserType(t *testing.T) {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL not set")
	}
	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()
	if err := authkitmigrations.Run(context.Background(), db); err != nil {
		t.Fatalf("auth-kit migrations: %v", err)
	}
	if err := migrations.Run(context.Background(), db); err != nil {
		t.Fatalf("app migrations: %v", err)
	}

	matches, err := filepath.Glob("*_replace_user_type_with_role_entitlements_ai_usage.sql")
	if err != nil || len(matches) != 1 {
		t.Fatalf("replace-user-type migration: %v %v", matches, err)
	}
	content, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatal(err)
	}
	_, down, _ := strings.Cut(string(content), "-- +goose Down")

	// Runs this Down alone against a fully migrated schema, skipping the later
	// Downs on purpose; nothing later has a foreign key on role or user_entitlements.
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()

	newProfile := func(name, role string) string {
		t.Helper()
		var id string
		if err := tx.QueryRow(
			"INSERT INTO users (email, password_hash) VALUES ($1, 'x') RETURNING id",
			name+"-"+strconv.FormatInt(time.Now().UnixNano(), 10)+"@example.com").Scan(&id); err != nil {
			t.Fatalf("insert user %s: %v", name, err)
		}
		if _, err := tx.Exec(
			"INSERT INTO user_profiles (id, name, role) VALUES ($1, $2, $3)", id, name, role); err != nil {
			t.Fatalf("insert profile %s: %v", name, err)
		}
		return id
	}
	entitleUntil := func(userID, axis, tier string, expiresAt *time.Time) {
		t.Helper()
		if _, err := tx.Exec(
			"INSERT INTO user_entitlements (user_id, axis, tier, expires_at) VALUES ($1, $2, $3, $4)",
			userID, axis, tier, expiresAt); err != nil {
			t.Fatalf("insert entitlement: %v", err)
		}
	}
	entitle := func(userID, axis, tier string) { entitleUntil(userID, axis, tier, nil) }

	free := newProfile("free", "user")
	basic := newProfile("basic", "user")
	entitle(basic, "features", "plus")
	entitle(basic, "ai", "limited")
	pro := newProfile("pro", "user")
	entitle(pro, "features", "pro")
	entitle(pro, "ai", "full")
	// A Pro user after retire_pro_features_tier rewrote features/pro to plus.
	retiredPro := newProfile("retired-pro", "user")
	entitle(retiredPro, "features", "plus")
	entitle(retiredPro, "ai", "full")
	expired := newProfile("expired", "user")
	past := time.Now().Add(-24 * time.Hour)
	entitleUntil(expired, "features", "plus", &past)
	entitleUntil(expired, "ai", "limited", &past)
	admin := newProfile("admin", "admin")

	if _, err := tx.Exec(down); err != nil {
		t.Fatalf("apply Down: %v", err)
	}

	for id, want := range map[string]string{
		free: "free", basic: "basic", pro: "pro", retiredPro: "pro", expired: "free", admin: "admin",
	} {
		var got string
		if err := tx.QueryRow("SELECT user_type::text FROM user_profiles WHERE id = $1", id).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("user_type = %q, want %q", got, want)
		}
	}
	var def string
	if err := tx.QueryRow(`SELECT column_default FROM information_schema.columns
		WHERE table_name = 'user_profiles' AND column_name = 'user_type'`).Scan(&def); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(def, "'pro'") {
		t.Errorf("user_type default = %q, want 'pro'", def)
	}
}

func TestFreeFormWorkoutLogDownKeepsUserData(t *testing.T) {
	content, err := os.ReadFile("20260706090136_add_free_form_workout_log.sql")
	if err != nil {
		t.Fatal(err)
	}
	_, down, found := strings.Cut(string(content), "-- +goose Down")
	if !found {
		t.Fatal("migration missing -- +goose Down")
	}
	if strings.Contains(strings.ToUpper(down), "DELETE FROM") {
		t.Error("Down must not delete free-form workout logs (set_logs cascade from them)")
	}

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL not set")
	}
	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()
	if err := authkitmigrations.Run(context.Background(), db); err != nil {
		t.Fatalf("auth-kit migrations: %v", err)
	}
	if err := migrations.Run(context.Background(), db); err != nil {
		t.Fatalf("app migrations: %v", err)
	}

	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	var logID string
	if err := tx.QueryRow("INSERT INTO workout_logs DEFAULT VALUES RETURNING id").Scan(&logID); err != nil {
		t.Fatalf("insert free-form log: %v", err)
	}
	if _, err := tx.Exec("INSERT INTO set_logs (workout_log_id, set_number) VALUES ($1, 1)", logID); err != nil {
		t.Fatalf("insert set log: %v", err)
	}
	if _, err := tx.Exec(down); err != nil {
		t.Fatalf("run Down: %v", err)
	}
	var logs, sets int
	if err := tx.QueryRow("SELECT COUNT(*) FROM workout_logs WHERE id = $1", logID).Scan(&logs); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow("SELECT COUNT(*) FROM set_logs WHERE workout_log_id = $1", logID).Scan(&sets); err != nil {
		t.Fatal(err)
	}
	if logs != 1 || sets != 1 {
		t.Errorf("after Down: %d free-form logs, %d set logs; want 1 and 1", logs, sets)
	}
}

func TestMuscleBodyRegionKeepsDroppedMuscles(t *testing.T) {
	content, err := os.ReadFile("20261016181944_add_muscle_body_region.sql")
	if err != nil {
		t.Fatal(err)
	}
	up, down, found := strings.Cut(string(content), "-- +goose Down")
	if !found {
		t.Fatal("migration missing -- +goose Down")
	}
	copyMuscles := strings.Index(up, "INSERT INTO muscles_dropped_for_body_region")
	copyLinks := strings.Index(up, "INSERT INTO movement_muscles_dropped_for_body_region")
	del := strings.Index(up, "DELETE FROM muscles")
	if copyMuscles < 0 || copyLinks < 0 || del < 0 || copyMuscles > del || copyLinks > del {
		t.Errorf("Up must copy muscles (at %d) and links (at %d) before deleting (at %d)", copyMuscles, copyLinks, del)
	}
	if !strings.Contains(down, "FROM muscles_dropped_for_body_region") ||
		!strings.Contains(down, "FROM movement_muscles_dropped_for_body_region") {
		t.Error("Down must restore muscles and links from the copy tables")
	}
}

// TestMuscleBodyRegionDownRestoresDroppedMuscles rolls the migration back,
// links a movement to the legacy 'legs' muscle, re-applies the Up (which
// deletes it) and rolls back again: 'legs', its link and an unlinked muscle
// the Up also deleted come back with their ids.
func TestMuscleBodyRegionDownRestoresDroppedMuscles(t *testing.T) {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL not set")
	}
	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()
	if err := authkitmigrations.Run(context.Background(), db); err != nil {
		t.Fatalf("auth-kit migrations: %v", err)
	}
	if err := migrations.Run(context.Background(), db); err != nil {
		t.Fatalf("app migrations: %v", err)
	}

	content, err := os.ReadFile("20261016181944_add_muscle_body_region.sql")
	if err != nil {
		t.Fatal(err)
	}
	_, down, _ := strings.Cut(string(content), "-- +goose Down")

	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()

	if _, err := tx.Exec(down); err != nil {
		t.Fatalf("first Down: %v", err)
	}
	var movementID, legsID, orphanID string
	if err := tx.QueryRow(`INSERT INTO movements (name, category, is_custom, catalog_status)
		VALUES ('Body Region Rollback 3090', 'Legs', false, 'approved') RETURNING id`).Scan(&movementID); err != nil {
		t.Fatalf("insert movement: %v", err)
	}
	if err := tx.QueryRow(`INSERT INTO muscles (name, muscle_group) VALUES ('legs', 'Legs')
		ON CONFLICT (name) DO UPDATE SET muscle_group = EXCLUDED.muscle_group RETURNING id`).Scan(&legsID); err != nil {
		t.Fatalf("insert legs: %v", err)
	}
	if err := tx.QueryRow(`INSERT INTO muscles (name, muscle_group) VALUES ('Orphan 3090', 'Other') RETURNING id`).Scan(&orphanID); err != nil {
		t.Fatalf("insert orphan: %v", err)
	}
	if _, err := tx.Exec(`INSERT INTO movement_muscles (movement_id, muscle_id, is_primary) VALUES ($1, $2, false)`,
		movementID, legsID); err != nil {
		t.Fatalf("link legs: %v", err)
	}

	for _, stmt := range upStatements(t, "*_add_muscle_body_region.sql") {
		// Other tests leave linked muscles the Up can't map in the shared
		// database, so stop short of SET NOT NULL; the Down doesn't need it.
		if strings.Contains(stmt, "SET NOT NULL") {
			continue
		}
		if _, err := tx.Exec(stmt); err != nil {
			t.Fatalf("apply %q: %v", stmt, err)
		}
	}
	var left int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM muscles WHERE id IN ($1, $2)`, legsID, orphanID).Scan(&left); err != nil {
		t.Fatal(err)
	}
	if left != 0 {
		t.Fatalf("after Up: %d of legs/orphan left, want 0", left)
	}

	if _, err := tx.Exec(down); err != nil {
		t.Fatalf("second Down: %v", err)
	}
	var restored string
	if err := tx.QueryRow(`
		SELECT string_agg(name || ':' || muscle_group, ',' ORDER BY name COLLATE "C")
		FROM muscles WHERE id IN ($1, $2)`, legsID, orphanID).Scan(&restored); err != nil {
		t.Fatal(err)
	}
	if want := "Orphan 3090:Other,legs:Legs"; restored != want {
		t.Errorf("restored muscles = %q, want %q", restored, want)
	}
	var isPrimary bool
	if err := tx.QueryRow(`SELECT is_primary FROM movement_muscles WHERE movement_id = $1 AND muscle_id = $2`,
		movementID, legsID).Scan(&isPrimary); err != nil {
		t.Fatalf("legs link not restored: %v", err)
	}
	if isPrimary {
		t.Error("restored legs link is_primary = true, want false")
	}
	var copies sql.NullString
	if err := tx.QueryRow(`SELECT to_regclass('muscles_dropped_for_body_region')::text`).Scan(&copies); err != nil {
		t.Fatal(err)
	}
	if copies.Valid {
		t.Error("Down left muscles_dropped_for_body_region in place")
	}
}

func TestCreateDeletedMovementsDownBackfillsSoftDeletedAt(t *testing.T) {
	content, err := os.ReadFile("20260914002853_create_deleted_movements.sql")
	if err != nil {
		t.Fatal(err)
	}
	_, down, found := strings.Cut(string(content), "-- +goose Down")
	if !found {
		t.Fatal("migration missing -- +goose Down")
	}
	backfill := strings.Index(down, "UPDATE deleted_exercises SET soft_deleted_at")
	setNotNull := strings.Index(down, "SET NOT NULL")
	if backfill < 0 || setNotNull < 0 || backfill > setNotNull {
		t.Errorf("Down must backfill soft_deleted_at (at %d) before SET NOT NULL (at %d)", backfill, setNotNull)
	}

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL not set")
	}
	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()
	if err := authkitmigrations.Run(context.Background(), db); err != nil {
		t.Fatalf("auth-kit migrations: %v", err)
	}
	if err := migrations.Run(context.Background(), db); err != nil {
		t.Fatalf("app migrations: %v", err)
	}

	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	// What a cascade movement delete writes for a live exercise.
	var id string
	if err := tx.QueryRow(`
		INSERT INTO deleted_exercises (
			exercise_id, name, movement_name, exercise_type, is_bilateral, is_custom,
			catalog_status, created_at, updated_at, soft_deleted_at, deleted_by, deletion_operation_id
		) VALUES (gen_random_uuid(), 'live', '[deleted movement]', 'set', true, false,
			'approved', now(), now(), NULL, gen_random_uuid(), gen_random_uuid())
		RETURNING id`).Scan(&id); err != nil {
		t.Fatalf("insert archived live exercise: %v", err)
	}
	if _, err := tx.Exec(down); err != nil {
		t.Fatalf("run Down: %v", err)
	}
	var backfilled bool
	if err := tx.QueryRow(
		"SELECT soft_deleted_at = deleted_at FROM deleted_exercises WHERE id = $1", id).Scan(&backfilled); err != nil {
		t.Fatalf("archived row after Down: %v", err)
	}
	if !backfilled {
		t.Error("Down must set soft_deleted_at to the archive time")
	}
}
