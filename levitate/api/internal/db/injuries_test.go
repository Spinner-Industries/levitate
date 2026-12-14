package db_test

import (
	"context"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// insertTestExercise inserts a minimal workout + workout_exercise and returns the workout_exercise UUID.
func insertTestExercise(t *testing.T, db testutil.DBTX) string {
	t.Helper()
	var workoutID, sectionID, id string
	if err := db.QueryRow(context.Background(),
		`INSERT INTO workouts (name) VALUES ('Test Workout') RETURNING id`,
	).Scan(&workoutID); err != nil {
		t.Fatalf("insertTestExercise (workout): %v", err)
	}
	if err := db.QueryRow(context.Background(),
		`INSERT INTO workout_sections (workout_id, name, sort_order) VALUES ($1, 'Main', 0) RETURNING id`,
		workoutID,
	).Scan(&sectionID); err != nil {
		t.Fatalf("insertTestExercise (section): %v", err)
	}
	if err := db.QueryRow(context.Background(),
		`INSERT INTO workout_exercises (workout_id, exercise_name, section_id) VALUES ($1, 'Test Exercise', $2) RETURNING id`,
		workoutID, sectionID,
	).Scan(&id); err != nil {
		t.Fatalf("insertTestExercise (exercise): %v", err)
	}
	return id
}

// ── injuries ──────────────────────────────────────────────────────────────────

// TestInjuries_Insert verifies a row can be inserted with all required fields.
func TestInjuries_Insert(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.WithTx(t, pool)
	ctx := context.Background()

	userID := testutil.User(t, tx)

	var id string
	err := tx.QueryRow(ctx,
		`INSERT INTO injuries (user_id, name, body_part, injury_type)
		 VALUES ($1, $2, $3, $4)
		 RETURNING id`,
		userID, "Left knee", "knee", "strain",
	).Scan(&id)
	if err != nil {
		t.Fatalf("insert injury: %v", err)
	}
	if id == "" {
		t.Fatal("expected non-empty id")
	}
}

// TestInjuries_NotesDefault verifies notes defaults to empty string.
func TestInjuries_NotesDefault(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.WithTx(t, pool)
	ctx := context.Background()

	userID := testutil.User(t, tx)

	var notes string
	if err := tx.QueryRow(ctx,
		`INSERT INTO injuries (user_id, name, body_part, injury_type)
		 VALUES ($1, $2, $3, $4)
		 RETURNING notes`,
		userID, "Shoulder", "shoulder", "tendinitis",
	).Scan(&notes); err != nil {
		t.Fatalf("insert: %v", err)
	}
	if notes != "" {
		t.Errorf("notes default: got %q, want ''", notes)
	}
}

// TestInjuries_CreatedAtDefault verifies created_at is populated automatically.
func TestInjuries_CreatedAtDefault(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.WithTx(t, pool)
	ctx := context.Background()

	userID := testutil.User(t, tx)
	before := time.Now().Add(-time.Second)

	var createdAt time.Time
	if err := tx.QueryRow(ctx,
		`INSERT INTO injuries (user_id, name, body_part, injury_type)
		 VALUES ($1, $2, $3, $4)
		 RETURNING created_at`,
		userID, "Hip", "hip", "bursitis",
	).Scan(&createdAt); err != nil {
		t.Fatalf("insert: %v", err)
	}
	if createdAt.Before(before) {
		t.Errorf("created_at: got %v, want >= %v", createdAt, before)
	}
}

// TestInjuries_UserIDForeignKey verifies a non-existent user_id is rejected.
func TestInjuries_UserIDForeignKey(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.WithTx(t, pool)
	ctx := context.Background()

	_, err := tx.Exec(ctx,
		`INSERT INTO injuries (user_id, name, body_part, injury_type)
		 VALUES ('00000000-0000-0000-0000-000000000000', 'Bad', 'knee', 'strain')`,
	)
	if err == nil {
		t.Fatal("expected FK violation for non-existent user_id, got nil")
	}
}

// TestInjuries_NameNotNull verifies name NOT NULL constraint.
func TestInjuries_NameNotNull(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.WithTx(t, pool)
	ctx := context.Background()

	userID := testutil.User(t, tx)

	_, err := tx.Exec(ctx,
		`INSERT INTO injuries (user_id, body_part, injury_type)
		 VALUES ($1, 'knee', 'strain')`,
		userID,
	)
	if err == nil {
		t.Fatal("expected NOT NULL violation for missing name, got nil")
	}
}

// ── exercise_pain_logs ────────────────────────────────────────────────────────

// TestExercisePainLogs_Insert verifies a row can be inserted with required fields.
func TestExercisePainLogs_Insert(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.WithTx(t, pool)
	ctx := context.Background()

	userID := testutil.User(t, tx)
	exerciseID := insertTestExercise(t, tx)

	var injuryID string
	if err := tx.QueryRow(ctx,
		`INSERT INTO injuries (user_id, name, body_part, injury_type)
		 VALUES ($1, 'Left knee', 'knee', 'strain') RETURNING id`,
		userID,
	).Scan(&injuryID); err != nil {
		t.Fatalf("insert injury: %v", err)
	}

	var logID string
	err := tx.QueryRow(ctx,
		`INSERT INTO exercise_pain_logs (user_id, injury_id, exercise_id, pain_level)
		 VALUES ($1, $2, $3, 5)
		 RETURNING id`,
		userID, injuryID, exerciseID,
	).Scan(&logID)
	if err != nil {
		t.Fatalf("insert exercise_pain_log: %v", err)
	}
	if logID == "" {
		t.Fatal("expected non-empty id")
	}
}

// TestExercisePainLogs_NotesDefault verifies notes defaults to empty string.
func TestExercisePainLogs_NotesDefault(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.WithTx(t, pool)
	ctx := context.Background()

	userID := testutil.User(t, tx)
	exerciseID := insertTestExercise(t, tx)

	var injuryID string
	tx.QueryRow(ctx,
		`INSERT INTO injuries (user_id, name, body_part, injury_type)
		 VALUES ($1, 'Elbow', 'elbow', 'tendinitis') RETURNING id`,
		userID,
	).Scan(&injuryID) //nolint

	var notes string
	if err := tx.QueryRow(ctx,
		`INSERT INTO exercise_pain_logs (user_id, injury_id, exercise_id, pain_level)
		 VALUES ($1, $2, $3, 3) RETURNING notes`,
		userID, injuryID, exerciseID,
	).Scan(&notes); err != nil {
		t.Fatalf("insert: %v", err)
	}
	if notes != "" {
		t.Errorf("notes default: got %q, want ''", notes)
	}
}

// TestExercisePainLogs_LoggedAtDefault verifies logged_at is populated automatically.
func TestExercisePainLogs_LoggedAtDefault(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.WithTx(t, pool)
	ctx := context.Background()

	userID := testutil.User(t, tx)
	exerciseID := insertTestExercise(t, tx)
	before := time.Now().Add(-time.Second)

	var injuryID string
	tx.QueryRow(ctx,
		`INSERT INTO injuries (user_id, name, body_part, injury_type)
		 VALUES ($1, 'Wrist', 'wrist', 'sprain') RETURNING id`,
		userID,
	).Scan(&injuryID) //nolint

	var loggedAt time.Time
	if err := tx.QueryRow(ctx,
		`INSERT INTO exercise_pain_logs (user_id, injury_id, exercise_id, pain_level)
		 VALUES ($1, $2, $3, 7) RETURNING logged_at`,
		userID, injuryID, exerciseID,
	).Scan(&loggedAt); err != nil {
		t.Fatalf("insert: %v", err)
	}
	if loggedAt.Before(before) {
		t.Errorf("logged_at: got %v, want >= %v", loggedAt, before)
	}
}

// TestExercisePainLogs_PainLevelTooLow verifies CHECK(pain_level BETWEEN 1 AND 10).
func TestExercisePainLogs_PainLevelTooLow(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.WithTx(t, pool)
	ctx := context.Background()

	userID := testutil.User(t, tx)
	exerciseID := insertTestExercise(t, tx)

	var injuryID string
	tx.QueryRow(ctx,
		`INSERT INTO injuries (user_id, name, body_part, injury_type)
		 VALUES ($1, 'Ankle', 'ankle', 'sprain') RETURNING id`,
		userID,
	).Scan(&injuryID) //nolint

	_, err := tx.Exec(ctx,
		`INSERT INTO exercise_pain_logs (user_id, injury_id, exercise_id, pain_level)
		 VALUES ($1, $2, $3, 0)`,
		userID, injuryID, exerciseID,
	)
	if err == nil {
		t.Fatal("expected CHECK violation for pain_level=0, got nil")
	}
}

// TestExercisePainLogs_PainLevelTooHigh verifies CHECK(pain_level BETWEEN 1 AND 10).
func TestExercisePainLogs_PainLevelTooHigh(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.WithTx(t, pool)
	ctx := context.Background()

	userID := testutil.User(t, tx)
	exerciseID := insertTestExercise(t, tx)

	var injuryID string
	tx.QueryRow(ctx,
		`INSERT INTO injuries (user_id, name, body_part, injury_type)
		 VALUES ($1, 'Foot', 'foot', 'fracture') RETURNING id`,
		userID,
	).Scan(&injuryID) //nolint

	_, err := tx.Exec(ctx,
		`INSERT INTO exercise_pain_logs (user_id, injury_id, exercise_id, pain_level)
		 VALUES ($1, $2, $3, 11)`,
		userID, injuryID, exerciseID,
	)
	if err == nil {
		t.Fatal("expected CHECK violation for pain_level=11, got nil")
	}
}

// TestExercisePainLogs_PainLevelBoundaries verifies 1 and 10 are valid.
func TestExercisePainLogs_PainLevelBoundaries(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.WithTx(t, pool)
	ctx := context.Background()

	userID := testutil.User(t, tx)
	exerciseID := insertTestExercise(t, tx)

	var injuryID string
	tx.QueryRow(ctx,
		`INSERT INTO injuries (user_id, name, body_part, injury_type)
		 VALUES ($1, 'Back', 'lower_back', 'strain') RETURNING id`,
		userID,
	).Scan(&injuryID) //nolint

	for _, level := range []int{1, 10} {
		_, err := tx.Exec(ctx,
			`INSERT INTO exercise_pain_logs (user_id, injury_id, exercise_id, pain_level)
			 VALUES ($1, $2, $3, $4)`,
			userID, injuryID, exerciseID, level,
		)
		if err != nil {
			t.Errorf("pain_level=%d should be valid, got error: %v", level, err)
		}
	}
}

// TestExercisePainLogs_WorkoutLogIDNullable verifies workout_log_id can be NULL.
func TestExercisePainLogs_WorkoutLogIDNullable(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.WithTx(t, pool)
	ctx := context.Background()

	userID := testutil.User(t, tx)
	exerciseID := insertTestExercise(t, tx)

	var injuryID string
	tx.QueryRow(ctx,
		`INSERT INTO injuries (user_id, name, body_part, injury_type)
		 VALUES ($1, 'Neck', 'neck', 'strain') RETURNING id`,
		userID,
	).Scan(&injuryID) //nolint

	var workoutLogID *string
	if err := tx.QueryRow(ctx,
		`INSERT INTO exercise_pain_logs (user_id, injury_id, exercise_id, pain_level, workout_log_id)
		 VALUES ($1, $2, $3, 4, NULL)
		 RETURNING workout_log_id`,
		userID, injuryID, exerciseID,
	).Scan(&workoutLogID); err != nil {
		t.Fatalf("insert with NULL workout_log_id: %v", err)
	}
	if workoutLogID != nil {
		t.Errorf("workout_log_id: want nil, got %v", workoutLogID)
	}
}

// TestExercisePainLogs_InjuryForeignKey verifies non-existent injury_id is rejected.
func TestExercisePainLogs_InjuryForeignKey(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.WithTx(t, pool)
	ctx := context.Background()

	userID := testutil.User(t, tx)
	exerciseID := insertTestExercise(t, tx)

	_, err := tx.Exec(ctx,
		`INSERT INTO exercise_pain_logs (user_id, injury_id, exercise_id, pain_level)
		 VALUES ($1, '00000000-0000-0000-0000-000000000000', $2, 5)`,
		userID, exerciseID,
	)
	if err == nil {
		t.Fatal("expected FK violation for non-existent injury_id, got nil")
	}
}

// TestExercisePainLogs_ExerciseForeignKey verifies non-existent exercise_id is rejected.
func TestExercisePainLogs_ExerciseForeignKey(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.WithTx(t, pool)
	ctx := context.Background()

	userID := testutil.User(t, tx)

	var injuryID string
	tx.QueryRow(ctx,
		`INSERT INTO injuries (user_id, name, body_part, injury_type)
		 VALUES ($1, 'Upper back', 'upper_back', 'strain') RETURNING id`,
		userID,
	).Scan(&injuryID) //nolint

	_, err := tx.Exec(ctx,
		`INSERT INTO exercise_pain_logs (user_id, injury_id, exercise_id, pain_level)
		 VALUES ($1, $2, '00000000-0000-0000-0000-000000000000', 5)`,
		userID, injuryID,
	)
	if err == nil {
		t.Fatal("expected FK violation for non-existent exercise_id, got nil")
	}
}
