package db_test

import (
	"context"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5"
)

func TestCoachProfileStore_ApprovalGatesMarketplace(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "coach_profiles", "user_profiles", "users")
	ctx := context.Background()
	coachID := testutil.UserWithProfile(t, pool, "user")
	adminID := testutil.UserWithProfile(t, pool, "admin")

	store := db.NewCoachProfileStore(pool)
	profile, err := store.Create(ctx, coachID, "Strength coach", []string{"Strength", "Mobility"}, nil, true, false, adminID)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if profile.ApprovedAt != nil {
		t.Fatal("new unapproved profile has approved_at")
	}
	adminProfiles, err := store.ListAll(ctx)
	if err != nil {
		t.Fatalf("ListAll: %v", err)
	}
	if len(adminProfiles) != 1 || adminProfiles[0].ID != coachID || adminProfiles[0].ApprovedAt != nil {
		t.Fatalf("ListAll unapproved profile: got %+v", adminProfiles)
	}

	profiles, err := store.ListApproved(ctx)
	if err != nil {
		t.Fatalf("ListApproved before approval: %v", err)
	}
	if len(profiles) != 0 {
		t.Fatalf("ListApproved before approval: got %d profiles, want 0", len(profiles))
	}
	if _, err := store.GetApproved(ctx, coachID); err != pgx.ErrNoRows {
		t.Fatalf("GetApproved before approval: got %v, want pgx.ErrNoRows", err)
	}

	profile, err = store.Update(ctx, coachID, "Updated bio", []string{"Strength"}, nil, true, true, adminID)
	if err != nil {
		t.Fatalf("Update approve: %v", err)
	}
	if profile.ApprovedAt == nil || profile.ApprovedBy == nil || *profile.ApprovedBy != adminID {
		t.Fatalf("approval metadata: approved_at=%v approved_by=%v", profile.ApprovedAt, profile.ApprovedBy)
	}

	profiles, err = store.ListApproved(ctx)
	if err != nil {
		t.Fatalf("ListApproved after approval: %v", err)
	}
	if len(profiles) != 1 || profiles[0].ID != coachID {
		t.Fatalf("ListApproved after approval: got %+v", profiles)
	}
	if _, err := store.GetApproved(ctx, coachID); err != nil {
		t.Fatalf("GetApproved after approval: %v", err)
	}

	if _, err := store.Update(ctx, coachID, "Updated bio", []string{"Strength"}, nil, true, false, adminID); err != nil {
		t.Fatalf("Update unapprove: %v", err)
	}
	if _, err := store.GetApproved(ctx, coachID); err != pgx.ErrNoRows {
		t.Fatalf("GetApproved after unapproval: got %v, want pgx.ErrNoRows", err)
	}
}
