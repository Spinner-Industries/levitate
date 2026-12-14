package db_test

import (
	"context"
	"errors"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/ugc"
)

func TestUGCContentValidator_ValidateWorkout(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "workouts")
	ctx := context.Background()
	filter, err := ugc.New([]string{"prohibited phrase"})
	if err != nil {
		t.Fatal(err)
	}
	validator := db.NewUGCContentValidator(pool, filter)

	var cleanID, rejectedID string
	if err := pool.QueryRow(ctx, `INSERT INTO workouts (name) VALUES ('Clean workout') RETURNING id`).Scan(&cleanID); err != nil {
		t.Fatalf("seed clean workout: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO workouts (name, notes) VALUES ('Workout', 'contains prohibited phrase') RETURNING id`).Scan(&rejectedID); err != nil {
		t.Fatalf("seed rejected workout: %v", err)
	}

	if err := validator.ValidateWorkout(ctx, cleanID); err != nil {
		t.Fatalf("clean workout: %v", err)
	}
	if err := validator.ValidateWorkout(ctx, rejectedID); !errors.Is(err, db.ErrObjectionableUGC) {
		t.Fatalf("rejected workout: got %v, want ErrObjectionableUGC", err)
	}
}

func TestUGCContentValidator_RejectsProgressionEnrollmentAndRelationshipContent(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "progression_enrollments", "progressions", "workouts", "user_profiles", "users")
	ctx := context.Background()
	filter, err := ugc.New([]string{"prohibited phrase"})
	if err != nil {
		t.Fatal(err)
	}
	validator := db.NewUGCContentValidator(pool, filter)
	coachID := testutil.UserWithProfile(t, pool, "user")
	clientID := testutil.UserWithProfile(t, pool, "user")

	var progressionID string
	if err := pool.QueryRow(ctx, `INSERT INTO progressions (name, created_by) VALUES ('prohibited phrase', $1) RETURNING id`, coachID).Scan(&progressionID); err != nil {
		t.Fatalf("seed progression: %v", err)
	}
	if err := validator.ValidateProgression(ctx, progressionID); !errors.Is(err, db.ErrObjectionableUGC) {
		t.Fatalf("progression: got %v, want ErrObjectionableUGC", err)
	}

	var enrollmentID string
	if err := pool.QueryRow(ctx, `INSERT INTO progression_enrollments (user_id, progression_id) VALUES ($1, $2) RETURNING id`, clientID, progressionID).Scan(&enrollmentID); err != nil {
		t.Fatalf("seed enrollment: %v", err)
	}
	if err := validator.ValidateEnrollment(ctx, enrollmentID); !errors.Is(err, db.ErrObjectionableUGC) {
		t.Fatalf("enrollment: got %v, want ErrObjectionableUGC", err)
	}

	if err := validator.ValidateRelationship(ctx, coachID, clientID); !errors.Is(err, db.ErrObjectionableUGC) {
		t.Fatalf("relationship: got %v, want ErrObjectionableUGC", err)
	}
}
