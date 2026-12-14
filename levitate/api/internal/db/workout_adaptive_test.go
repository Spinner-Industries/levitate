package db_test

import (
	"context"
	"errors"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5"
)

// ADR 031 Task 14: workout origin and the adaptive opt-in flag.

func adaptiveTestUser(t *testing.T) (*db.WorkoutStore, context.Context, string) {
	t.Helper()
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM workouts WHERE created_by=$1`, userID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
	})
	return db.NewWorkoutStore(pool), ctx, userID
}

func TestWorkoutStore_OriginDefaults(t *testing.T) {
	store, ctx, userID := adaptiveTestUser(t)

	cases := []struct {
		name, workoutType, origin string
		wantAdaptive              bool
	}{
		{"origin user", "personalized", "user", false},
		{"origin ai", "personalized", "ai", true},
		{"origin marketplace", "personalized", "marketplace", false},
		{"origin coach", "personalized", "coach", false},
	}
	for _, tc := range cases {
		w, err := store.CreateWithOrigin(ctx, userID, tc.name, tc.workoutType, "youLead", "full", tc.origin, 60, 0, nil, nil)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if w.Origin != tc.origin || w.AdaptiveEnabled != tc.wantAdaptive {
			t.Errorf("%s: origin=%q adaptive=%v, want %q %v", tc.name, w.Origin, w.AdaptiveEnabled, tc.origin, tc.wantAdaptive)
		}
	}

	w, err := store.Create(ctx, userID, "plain create", "personalized", "youLead", "full", 60, 0, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if w.Origin != "user" || w.AdaptiveEnabled {
		t.Errorf("Create: origin=%q adaptive=%v, want user false", w.Origin, w.AdaptiveEnabled)
	}
	listing, err := store.Create(ctx, userID, "adaptive listing test", "professional", "youLead", "full", 60, 0, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if listing.Origin != "marketplace" || listing.AdaptiveEnabled {
		t.Errorf("professional Create: origin=%q adaptive=%v, want marketplace false", listing.Origin, listing.AdaptiveEnabled)
	}

	if _, err := store.CreateWithOrigin(ctx, userID, "bad origin", "personalized", "youLead", "full", "robot", 60, 0, nil, nil); !errors.Is(err, db.ErrInvalidWorkoutOrigin) {
		t.Errorf("invalid origin: got %v, want ErrInvalidWorkoutOrigin", err)
	}
}

func TestWorkoutStore_UpdateKeepsOriginAndAdaptive(t *testing.T) {
	store, ctx, userID := adaptiveTestUser(t)
	w, err := store.CreateWithOrigin(ctx, userID, "AI plan", "personalized", "youLead", "full", "ai", 60, 0, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	next, err := store.Update(ctx, w.ID, userID, "AI plan v2", "youLead", "full", 60, 0, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if next.Version != 2 || next.Origin != "ai" || !next.AdaptiveEnabled {
		t.Errorf("new version = v%d origin=%q adaptive=%v, want v2 ai true", next.Version, next.Origin, next.AdaptiveEnabled)
	}
}

func TestWorkoutStore_SetAdaptiveUpdatesEveryVersion(t *testing.T) {
	store, ctx, userID := adaptiveTestUser(t)
	w, err := store.Create(ctx, userID, "Lineage", "personalized", "youLead", "full", 60, 0, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	v2, err := store.Update(ctx, w.ID, userID, "Lineage", "youLead", "full", 90, 0, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.SetAdaptive(ctx, v2.ID, userID, true, false); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{w.ID, v2.ID} {
		d, err := store.GetWithExercises(ctx, id, userID)
		if err != nil {
			t.Fatal(err)
		}
		if !d.AdaptiveEnabled {
			t.Errorf("version %d not opted in", d.Version)
		}
	}
}

func TestRequireAdaptiveWrite(t *testing.T) {
	store, ctx, userID := adaptiveTestUser(t)
	pool := testutil.Connect(t)
	otherID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, otherID) })

	ai, err := store.CreateWithOrigin(ctx, userID, "AI writable", "personalized", "youLead", "full", "ai", 60, 0, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	coach, err := store.CreateWithOrigin(ctx, userID, "Coach copy", "personalized", "youLead", "full", "coach", 60, 0, nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	check := func(workoutID, user string) error {
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		_, err = db.RequireAdaptiveWrite(ctx, tx, workoutID, user)
		return err
	}
	if err := check(ai.ID, userID); err != nil {
		t.Errorf("AI workout: got %v, want writable", err)
	}
	if err := check(coach.ID, userID); !errors.Is(err, db.ErrAdaptiveWriteNotAllowed) {
		t.Errorf("coach copy before opt-in: got %v, want ErrAdaptiveWriteNotAllowed", err)
	}
	if err := check(ai.ID, otherID); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("another user's workout: got %v, want ErrNoRows", err)
	}

	if _, _, err := store.SetAdaptive(ctx, coach.ID, userID, true, false); !errors.Is(err, db.ErrAdaptiveConfirmationRequired) {
		t.Fatalf("unconfirmed coach opt-in: got %v, want ErrAdaptiveConfirmationRequired", err)
	}
	if err := check(coach.ID, userID); !errors.Is(err, db.ErrAdaptiveWriteNotAllowed) {
		t.Errorf("coach copy after unconfirmed opt-in: got %v, want ErrAdaptiveWriteNotAllowed", err)
	}
	if _, _, err := store.SetAdaptive(ctx, coach.ID, userID, true, true); err != nil {
		t.Fatal(err)
	}
	if err := check(coach.ID, userID); err != nil {
		t.Errorf("coach copy after confirmed opt-in: got %v, want writable", err)
	}

	if _, _, err := store.SetAdaptive(ctx, ai.ID, userID, false, false); err != nil {
		t.Fatal(err)
	}
	if err := check(ai.ID, userID); !errors.Is(err, db.ErrAdaptiveWriteNotAllowed) {
		t.Errorf("AI workout after opt-out: got %v, want ErrAdaptiveWriteNotAllowed", err)
	}
}

func TestWorkouts_ProfessionalRowCannotBeAdaptive(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.WithTx(t, pool)
	ctx := context.Background()
	_, err := tx.Exec(ctx, `INSERT INTO workouts (name, workout_type, adaptive_enabled) VALUES ('listing', 'professional', true)`)
	if err == nil {
		t.Fatal("inserting an adaptive professional workout succeeded; want check violation")
	}
}
