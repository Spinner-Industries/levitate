package db_test

import (
	"context"
	"errors"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5"
)

func TestUserProfileStore_AcceptTerms(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.UserWithProfile(t, pool, "user")
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewUserProfileStore(pool)
	before, err := store.Get(ctx, userID)
	if err != nil {
		t.Fatalf("Get before AcceptTerms: %v", err)
	}
	if before.TermsAcceptedAt != nil {
		t.Fatalf("terms accepted before acceptance: got %v, want nil", before.TermsAcceptedAt)
	}

	accepted, err := store.AcceptTerms(ctx, userID)
	if err != nil {
		t.Fatalf("AcceptTerms: %v", err)
	}
	if accepted.TermsAcceptedAt == nil {
		t.Fatal("terms_accepted_at: got nil, want timestamp")
	}

	after, err := store.Get(ctx, userID)
	if err != nil {
		t.Fatalf("Get after AcceptTerms: %v", err)
	}
	if after.TermsAcceptedAt == nil {
		t.Fatal("persisted terms_accepted_at: got nil, want timestamp")
	}
}

func TestUserProfileStore_Upsert_DefaultRole(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewUserProfileStore(pool)
	p, err := store.Upsert(ctx, userID, "Test User", "test@example.com")
	if err != nil {
		t.Fatalf("Upsert: %v", err)
	}
	if p.Role != db.UserRoleUser {
		t.Errorf("new user role: got %q, want %q", p.Role, db.UserRoleUser)
	}
}

func TestUserProfileStore_NewUser_NoEntitlements(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewUserProfileStore(pool)
	if _, err := store.Upsert(ctx, userID, "Test User", "test@example.com"); err != nil {
		t.Fatalf("Upsert: %v", err)
	}

	var count int
	if err := pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM user_entitlements WHERE user_id = $1`, userID,
	).Scan(&count); err != nil {
		t.Fatalf("count entitlements: %v", err)
	}
	if count != 0 {
		t.Errorf("new user entitlements: got %d, want 0", count)
	}
}

func TestUserProfileStore_SetOnboarding(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.UserWithProfile(t, pool, "user")
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewUserProfileStore(pool)
	focus := "strength"
	saved, err := store.SetOnboarding(ctx, userID, &focus, false)
	if err != nil {
		t.Fatalf("SetOnboarding without completion: %v", err)
	}
	if saved.TrainingFocus == nil || *saved.TrainingFocus != "strength" {
		t.Errorf("training_focus: got %v, want strength", saved.TrainingFocus)
	}
	if saved.OnboardingCompletedAt != nil {
		t.Errorf("onboarding_completed_at without completion: got %v, want nil", saved.OnboardingCompletedAt)
	}

	completed, err := store.SetOnboarding(ctx, userID, &focus, true)
	if err != nil {
		t.Fatalf("SetOnboarding with completion: %v", err)
	}
	if completed.OnboardingCompletedAt == nil {
		t.Fatal("onboarding_completed_at: got nil, want timestamp")
	}

	// Completing again keeps the first time; a nil focus clears it.
	again, err := store.SetOnboarding(ctx, userID, nil, true)
	if err != nil {
		t.Fatalf("SetOnboarding again: %v", err)
	}
	if again.TrainingFocus != nil {
		t.Errorf("training_focus after nil: got %q, want nil", *again.TrainingFocus)
	}
	if again.OnboardingCompletedAt == nil || !again.OnboardingCompletedAt.Equal(*completed.OnboardingCompletedAt) {
		t.Errorf("onboarding_completed_at: got %v, want unchanged %v", again.OnboardingCompletedAt, completed.OnboardingCompletedAt)
	}

	fetched, err := store.Get(ctx, userID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if fetched.OnboardingCompletedAt == nil || !fetched.OnboardingCompletedAt.Equal(*completed.OnboardingCompletedAt) {
		t.Errorf("persisted onboarding_completed_at: got %v, want %v", fetched.OnboardingCompletedAt, completed.OnboardingCompletedAt)
	}
}

func TestUserProfileStore_SetOnboarding_NoProfile(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	if _, err := db.NewUserProfileStore(pool).SetOnboarding(ctx, userID, nil, true); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("SetOnboarding without a profile: got %v, want pgx.ErrNoRows", err)
	}
}
