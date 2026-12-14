package db_test

import (
	"context"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

func TestEntitlementStore_GetEntitlement_NoRows(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.UserWithProfile(t, pool, db.UserRoleUser)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewEntitlementStore(pool)
	e, err := store.GetEntitlement(ctx, userID, "features")
	if err != nil {
		t.Fatalf("GetEntitlement: %v", err)
	}
	if e != nil {
		t.Errorf("expected nil for no entitlements, got %+v", e)
	}
}

func TestEntitlementStore_GetEntitlement_HighestRank(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.UserWithProfile(t, pool, db.UserRoleUser)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewEntitlementStore(pool)

	if err := store.UpsertEntitlement(ctx, db.Entitlement{
		UserID: userID, Axis: "coaching", Tier: "4", Source: "purchase",
	}); err != nil {
		t.Fatalf("UpsertEntitlement 4/purchase: %v", err)
	}
	if err := store.UpsertEntitlement(ctx, db.Entitlement{
		UserID: userID, Axis: "coaching", Tier: "10", Source: "manual",
	}); err != nil {
		t.Fatalf("UpsertEntitlement 10/manual: %v", err)
	}

	e, err := store.GetEntitlement(ctx, userID, "coaching")
	if err != nil {
		t.Fatalf("GetEntitlement: %v", err)
	}
	if e == nil {
		t.Fatal("expected entitlement, got nil")
	}
	if e.Tier != "10" {
		t.Errorf("expected tier %q (highest rank), got %q", "10", e.Tier)
	}
}

func TestEntitlementStore_GetEntitlement_ExpiredIgnored(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.UserWithProfile(t, pool, db.UserRoleUser)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewEntitlementStore(pool)

	past := time.Now().Add(-24 * time.Hour)
	if err := store.UpsertEntitlement(ctx, db.Entitlement{
		UserID: userID, Axis: "features", Tier: "pro", Source: "purchase", ExpiresAt: &past,
	}); err != nil {
		t.Fatalf("UpsertEntitlement expired purchase: %v", err)
	}
	if err := store.UpsertEntitlement(ctx, db.Entitlement{
		UserID: userID, Axis: "features", Tier: "plus", Source: "manual",
	}); err != nil {
		t.Fatalf("UpsertEntitlement manual grant: %v", err)
	}

	e, err := store.GetEntitlement(ctx, userID, "features")
	if err != nil {
		t.Fatalf("GetEntitlement: %v", err)
	}
	if e == nil {
		t.Fatal("expected manual grant, got nil")
	}
	if e.Tier != "plus" {
		t.Errorf("expired purchase shadowing valid grant: expected %q, got %q", "plus", e.Tier)
	}
}

func TestEntitlementStore_UpsertEntitlement_UpdatesOnConflict(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.UserWithProfile(t, pool, db.UserRoleUser)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewEntitlementStore(pool)

	if err := store.UpsertEntitlement(ctx, db.Entitlement{
		UserID: userID, Axis: "ai", Tier: "limited", Source: "purchase",
	}); err != nil {
		t.Fatalf("initial upsert: %v", err)
	}
	if err := store.UpsertEntitlement(ctx, db.Entitlement{
		UserID: userID, Axis: "ai", Tier: "full", Source: "purchase",
	}); err != nil {
		t.Fatalf("upgrade upsert: %v", err)
	}

	e, err := store.GetEntitlement(ctx, userID, "ai")
	if err != nil {
		t.Fatalf("GetEntitlement: %v", err)
	}
	if e == nil || e.Tier != "full" {
		t.Errorf("expected tier %q after upgrade, got %v", "full", e)
	}
}

func TestEntitlementStore_ListEntitlements(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.UserWithProfile(t, pool, db.UserRoleUser)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewEntitlementStore(pool)

	future := time.Now().Add(30 * 24 * time.Hour)
	past := time.Now().Add(-24 * time.Hour)

	if err := store.UpsertEntitlement(ctx, db.Entitlement{
		UserID: userID, Axis: "features", Tier: "plus", Source: "purchase", ExpiresAt: &future,
	}); err != nil {
		t.Fatalf("upsert features: %v", err)
	}
	if err := store.UpsertEntitlement(ctx, db.Entitlement{
		UserID: userID, Axis: "ai", Tier: "limited", Source: "manual",
	}); err != nil {
		t.Fatalf("upsert ai: %v", err)
	}
	// Expired row — should not appear.
	if err := store.UpsertEntitlement(ctx, db.Entitlement{
		UserID: userID, Axis: "coaching", Tier: "4", Source: "purchase", ExpiresAt: &past,
	}); err != nil {
		t.Fatalf("upsert expired: %v", err)
	}

	list, err := store.ListEntitlements(ctx, userID)
	if err != nil {
		t.Fatalf("ListEntitlements: %v", err)
	}
	if len(list) != 2 {
		t.Errorf("expected 2 unexpired entitlements, got %d", len(list))
	}
	for _, e := range list {
		if e.UserID != userID {
			t.Errorf("unexpected user_id %q in result", e.UserID)
		}
	}
}

func TestEntitlementStore_ListEntitlements_Empty(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.UserWithProfile(t, pool, db.UserRoleUser)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewEntitlementStore(pool)
	list, err := store.ListEntitlements(ctx, userID)
	if err != nil {
		t.Fatalf("ListEntitlements: %v", err)
	}
	if len(list) != 0 {
		t.Errorf("expected empty slice, got %d items", len(list))
	}
}

func TestEntitlementStore_DeleteEntitlement(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.UserWithProfile(t, pool, db.UserRoleUser)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewEntitlementStore(pool)

	if err := store.UpsertEntitlement(ctx, db.Entitlement{
		UserID: userID, Axis: "features", Tier: "pro", Source: "purchase",
	}); err != nil {
		t.Fatalf("UpsertEntitlement: %v", err)
	}
	if err := store.DeleteEntitlement(ctx, userID, "features", "purchase"); err != nil {
		t.Fatalf("DeleteEntitlement: %v", err)
	}

	e, err := store.GetEntitlement(ctx, userID, "features")
	if err != nil {
		t.Fatalf("GetEntitlement after delete: %v", err)
	}
	if e != nil {
		t.Errorf("expected nil after delete, got %+v", e)
	}
}

func TestEntitlementStore_GetEntitlement_AdminMaxTier(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	// Admin with no purchased entitlements at all.
	userID := testutil.UserWithProfile(t, pool, db.UserRoleAdmin)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewEntitlementStore(pool)

	cases := map[string]string{"features": "plus", "ai": "full", "coaching": "25"}
	for axis, wantTier := range cases {
		e, err := store.GetEntitlement(ctx, userID, axis)
		if err != nil {
			t.Fatalf("GetEntitlement(%s): %v", axis, err)
		}
		if e == nil {
			t.Fatalf("axis %s: admin got nil entitlement, want tier %q", axis, wantTier)
		}
		if e.Tier != wantTier {
			t.Errorf("axis %s: got tier %q, want %q", axis, e.Tier, wantTier)
		}
		if e.Source != "admin" {
			t.Errorf("axis %s: got source %q, want %q", axis, e.Source, "admin")
		}
	}

	// An axis with no admin grant still resolves to nil (no synthetic entitlement).
	e, err := store.GetEntitlement(ctx, userID, "unknown-axis")
	if err != nil {
		t.Fatalf("GetEntitlement(unknown-axis): %v", err)
	}
	if e != nil {
		t.Errorf("unknown axis: got %+v, want nil", e)
	}
}

func TestEntitlementStore_GetEntitlement_AdminOverridesLowerPurchase(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.UserWithProfile(t, pool, db.UserRoleAdmin)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewEntitlementStore(pool)
	// Even with only a low real entitlement, admin resolves to the max tier.
	if err := store.UpsertEntitlement(ctx, db.Entitlement{
		UserID: userID, Axis: "features", Tier: "plus", Source: "purchase",
	}); err != nil {
		t.Fatalf("UpsertEntitlement: %v", err)
	}

	e, err := store.GetEntitlement(ctx, userID, "features")
	if err != nil {
		t.Fatalf("GetEntitlement: %v", err)
	}
	// pro is retired (ADR 064): the admin's implicit features tier is plus.
	if e == nil || e.Tier != "plus" || e.Source != "admin" {
		t.Fatalf("admin features: got %+v, want tier plus from admin", e)
	}
}

func TestEntitlementStore_GetEntitlement_NonAdminUnaffected(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.UserWithProfile(t, pool, db.UserRoleUser)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewEntitlementStore(pool)
	// A regular user with no AI entitlement still gets nil (403 path unchanged).
	e, err := store.GetEntitlement(ctx, userID, "ai")
	if err != nil {
		t.Fatalf("GetEntitlement: %v", err)
	}
	if e != nil {
		t.Errorf("non-admin ai: got %+v, want nil", e)
	}
}

func TestEntitlementStore_ListEntitlements_AdminOverlay(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.UserWithProfile(t, pool, db.UserRoleAdmin)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewEntitlementStore(pool)
	list, err := store.ListEntitlements(ctx, userID)
	if err != nil {
		t.Fatalf("ListEntitlements: %v", err)
	}

	got := map[string]string{}
	for _, e := range list {
		got[e.Axis] = e.Tier
		if e.Source != "admin" {
			t.Errorf("axis %s: source %q, want admin", e.Axis, e.Source)
		}
	}
	for axis, want := range map[string]string{"features": "plus", "ai": "full", "coaching": "25"} {
		if got[axis] != want {
			t.Errorf("axis %s: got %q, want %q", axis, got[axis], want)
		}
	}
}

// pro is retired (ADR 064): a stray row ranks as plus, never above it.
func TestTierRank_ProReadsAsPlus(t *testing.T) {
	if db.TierRank("features", "pro") != db.TierRank("features", "plus") {
		t.Errorf("pro rank %d, plus rank %d; want equal", db.TierRank("features", "pro"), db.TierRank("features", "plus"))
	}
	if db.TierRank("features", "plus") < 1 {
		t.Errorf("plus rank %d, want at least 1", db.TierRank("features", "plus"))
	}
}
