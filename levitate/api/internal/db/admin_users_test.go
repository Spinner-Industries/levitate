package db_test

import (
	"context"
	"errors"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5"
)

// onlyAdmin makes adminID the sole admin inside tx, whatever other tests have
// committed.
func onlyAdmin(t *testing.T, tx pgx.Tx) string {
	t.Helper()
	if _, err := tx.Exec(context.Background(), `UPDATE user_profiles SET role = 'user' WHERE role = 'admin'`); err != nil {
		t.Fatal(err)
	}
	return testutil.UserWithProfile(t, tx, "admin")
}

func strPtr(s string) *string { return &s }
func boolPtr(b bool) *bool    { return &b }

func TestAdminUserStore_ListSearchesNameAndEmail(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.WithTx(t, pool)
	ctx := context.Background()
	id := testutil.UserWithProfile(t, tx, "user")
	if _, err := tx.Exec(ctx, `UPDATE user_profiles SET name = 'Zebediah Quux' WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	store := db.NewAdminUserStore(tx)

	users, total, err := store.List(ctx, "zebediah q", 10, 0)
	if err != nil || total != 1 || len(users) != 1 || users[0].ID != id || users[0].SignInMethod != "password" {
		t.Fatalf("List = %+v total=%d err=%v", users, total, err)
	}
	users, total, err = store.List(ctx, "zebediah q", 10, 1)
	if err != nil || total != 1 || len(users) != 0 {
		t.Fatalf("List past the end = %+v total=%d err=%v", users, total, err)
	}
	// A user without a profile row is still listed, as a plain user.
	bare := testutil.User(t, tx)
	var email string
	if err := tx.QueryRow(ctx, `SELECT email FROM users WHERE id = $1`, bare).Scan(&email); err != nil {
		t.Fatal(err)
	}
	users, _, err = store.List(ctx, email, 10, 0)
	if err != nil || len(users) != 1 || users[0].Role != db.UserRoleUser || users[0].Email != email {
		t.Fatalf("profile-less user = %+v err=%v", users, err)
	}
}

// % and _ in a search match themselves, not every user.
func TestAdminUserStore_ListMatchesWildcardsLiterally(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.WithTx(t, pool)
	ctx := context.Background()
	literal := testutil.UserWithProfile(t, tx, "user")
	lookalike := testutil.UserWithProfile(t, tx, "user")
	if _, err := tx.Exec(ctx, `UPDATE user_profiles SET name = 'Zebediah_100%Quux' WHERE id = $1`, literal); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `UPDATE user_profiles SET name = 'ZebediahX100xyzQuux' WHERE id = $1`, lookalike); err != nil {
		t.Fatal(err)
	}
	store := db.NewAdminUserStore(tx)

	// '_' and '%' are ILIKE wildcards; a search for them must match only
	// names that contain them.
	for _, q := range []string{"zebediah_", "100%quux", "zebediah_100%"} {
		users, total, err := store.List(ctx, q, 10, 0)
		if err != nil || total != 1 || len(users) != 1 || users[0].ID != literal {
			t.Fatalf("List(%q) = %+v total=%d err=%v", q, users, total, err)
		}
	}
	users, total, err := store.List(ctx, "zebediahx100x_", 10, 0)
	if err != nil || total != 0 || len(users) != 0 {
		t.Fatalf("List(x_) = %+v total=%d err=%v", users, total, err)
	}
}

func TestAdminUserStore_UpdateWritesOneAuditRowPerChange(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.WithTx(t, pool)
	ctx := context.Background()
	actorID := testutil.UserWithProfile(t, tx, "admin")
	targetID := testutil.UserWithProfile(t, tx, "user")
	store := db.NewAdminUserStore(tx)

	err := store.Update(ctx, actorID, targetID, db.AdminUserUpdate{
		Name: strPtr("Renamed"), Role: strPtr("admin"), Suspended: boolPtr(true), SuspensionReason: strPtr("Abuse"),
	})
	if err != nil {
		t.Fatal(err)
	}
	detail, err := store.Get(ctx, targetID)
	if err != nil {
		t.Fatal(err)
	}
	if detail.Name != "Renamed" || detail.Role != "admin" || detail.SuspendedAt == nil || *detail.SuspensionReason != "Abuse" {
		t.Fatalf("detail = %+v", detail)
	}
	actions := map[string]bool{}
	for _, action := range detail.Actions {
		actions[action.Action] = true
	}
	if len(detail.Actions) != 3 || !actions["name_change"] || !actions["role_change"] || !actions["suspend"] {
		t.Fatalf("actions = %+v", detail.Actions)
	}

	// Re-suspending with the same reason changes nothing and writes nothing.
	if err := store.Update(ctx, actorID, targetID, db.AdminUserUpdate{Suspended: boolPtr(true), SuspensionReason: strPtr("Abuse")}); err != nil {
		t.Fatal(err)
	}
	if detail, _ = store.Get(ctx, targetID); len(detail.Actions) != 3 {
		t.Fatalf("no-op update wrote audit rows: %+v", detail.Actions)
	}
}

// A suspension or a role change revokes the user's sessions (#3389); a rename
// or a lifted suspension leaves them alone.
func TestAdminUserStore_UpdateBumpsTokenGeneration(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.WithTx(t, pool)
	ctx := context.Background()
	actorID := testutil.UserWithProfile(t, tx, "admin")
	targetID := testutil.UserWithProfile(t, tx, "user")
	store := db.NewAdminUserStore(tx)
	generation := func() int64 {
		t.Helper()
		var g int64
		if err := tx.QueryRow(ctx, `SELECT token_generation FROM users WHERE id = $1`, targetID).Scan(&g); err != nil {
			t.Fatal(err)
		}
		return g
	}

	for _, step := range []struct {
		name   string
		update db.AdminUserUpdate
		want   int64
	}{
		{"rename", db.AdminUserUpdate{Name: strPtr("Renamed")}, 0},
		{"role change", db.AdminUserUpdate{Role: strPtr("admin")}, 1},
		{"suspend", db.AdminUserUpdate{Suspended: boolPtr(true), SuspensionReason: strPtr("Abuse")}, 2},
		{"unsuspend", db.AdminUserUpdate{Suspended: boolPtr(false)}, 2},
	} {
		if err := store.Update(ctx, actorID, targetID, step.update); err != nil {
			t.Fatalf("%s: %v", step.name, err)
		}
		if got := generation(); got != step.want {
			t.Fatalf("after %s: token_generation = %d, want %d", step.name, got, step.want)
		}
	}
}

func TestAdminUserStore_UpdateGuardRails(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.WithTx(t, pool)
	ctx := context.Background()
	adminID := onlyAdmin(t, tx)
	store := db.NewAdminUserStore(tx)

	if err := store.Update(ctx, adminID, adminID, db.AdminUserUpdate{Role: strPtr("user")}); !errors.Is(err, db.ErrAdminSelfTarget) {
		t.Fatalf("self demote = %v, want ErrAdminSelfTarget", err)
	}
	if err := store.Update(ctx, adminID, adminID, db.AdminUserUpdate{Suspended: boolPtr(true), SuspensionReason: strPtr("x")}); !errors.Is(err, db.ErrAdminSelfTarget) {
		t.Fatalf("self suspend = %v, want ErrAdminSelfTarget", err)
	}
	// The store does not check the actor's own role, so a non-admin actor can
	// stand in for a request that reaches the last admin.
	actorID := testutil.UserWithProfile(t, tx, "user")
	if err := store.Update(ctx, actorID, adminID, db.AdminUserUpdate{Role: strPtr("user")}); !errors.Is(err, db.ErrLastAdmin) {
		t.Fatalf("demote last admin = %v, want ErrLastAdmin", err)
	}
	if err := store.Update(ctx, actorID, "00000000-0000-0000-0000-000000000000", db.AdminUserUpdate{Name: strPtr("Ghost")}); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("missing user = %v, want ErrNoRows", err)
	}

	secondAdmin := testutil.UserWithProfile(t, tx, "admin")
	if err := store.Update(ctx, secondAdmin, adminID, db.AdminUserUpdate{Role: strPtr("user")}); err != nil {
		t.Fatalf("demote with another admin left = %v", err)
	}
}

func TestGuardLastAdmin(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.WithTx(t, pool)
	ctx := context.Background()
	adminID := onlyAdmin(t, tx)
	userID := testutil.UserWithProfile(t, tx, "user")

	if err := db.GuardLastAdmin(ctx, tx, adminID); !errors.Is(err, db.ErrLastAdmin) {
		t.Fatalf("last admin = %v, want ErrLastAdmin", err)
	}
	if err := db.GuardLastAdmin(ctx, tx, userID); err != nil {
		t.Fatalf("non-admin target = %v", err)
	}
	testutil.UserWithProfile(t, tx, "admin")
	if err := db.GuardLastAdmin(ctx, tx, adminID); err != nil {
		t.Fatalf("two admins = %v", err)
	}
}

func TestInsertAdminUserActionOutlivesTheUser(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.WithTx(t, pool)
	ctx := context.Background()
	actorID := testutil.UserWithProfile(t, tx, "admin")
	targetID := testutil.UserWithProfile(t, tx, "user")
	if err := db.InsertAdminUserAction(ctx, tx, actorID, targetID, "gone@example.com", "delete", map[string]any{"apple_revocation": "not_apple"}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{targetID, actorID} {
		if _, err := tx.Exec(ctx, `DELETE FROM users WHERE id = $1`, id); err != nil {
			t.Fatal(err)
		}
	}
	actions, err := db.NewAdminUserStore(tx).ListActions(ctx, targetID)
	if err != nil || len(actions) != 1 || actions[0].Action != "delete" || actions[0].ActorEmail != nil {
		t.Fatalf("actions = %+v err=%v", actions, err)
	}
}

func entitlementAuditCount(t *testing.T, tx pgx.Tx, targetID string) int {
	t.Helper()
	var n int
	if err := tx.QueryRow(context.Background(),
		`SELECT count(*) FROM admin_user_actions WHERE target_user_id = $1 AND action = 'entitlement'`, targetID,
	).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestAdminUserStore_SetAndRevokeEntitlements(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.WithTx(t, pool)
	ctx := context.Background()
	actorID := testutil.UserWithProfile(t, tx, "admin")
	// A user with no profile row yet still gets one, since entitlements need it.
	targetID := testutil.User(t, tx)
	store := db.NewAdminUserStore(tx)

	if err := store.SetEntitlements(ctx, actorID, targetID, []db.EntitlementGrant{
		{Axis: "features", Tier: "plus"}, {Axis: "coaching", Tier: "10"},
	}); err != nil {
		t.Fatal(err)
	}
	if n := entitlementAuditCount(t, tx, targetID); n != 2 {
		t.Fatalf("audit rows = %d, want 2", n)
	}
	// Re-sending the same grants changes nothing and audits nothing.
	if err := store.SetEntitlements(ctx, actorID, targetID, []db.EntitlementGrant{{Axis: "features", Tier: "plus"}}); err != nil {
		t.Fatal(err)
	}
	if n := entitlementAuditCount(t, tx, targetID); n != 2 {
		t.Fatalf("audit rows after no-op = %d, want 2", n)
	}

	detail, err := store.Get(ctx, targetID)
	if err != nil {
		t.Fatal(err)
	}
	if len(detail.EntitlementRows) != 2 || len(detail.EffectiveEntitlements) != 2 ||
		detail.EntitlementRows[0].Axis != "coaching" || detail.EntitlementRows[0].Source != "admin" {
		t.Fatalf("detail entitlements = %+v / %+v", detail.EntitlementRows, detail.EffectiveEntitlements)
	}

	if err := store.RevokeEntitlement(ctx, actorID, targetID, "features"); err != nil {
		t.Fatal(err)
	}
	// Revoking an axis with no admin row is a no-op.
	if err := store.RevokeEntitlement(ctx, actorID, targetID, "ai"); err != nil {
		t.Fatal(err)
	}
	if n := entitlementAuditCount(t, tx, targetID); n != 3 {
		t.Fatalf("audit rows after revoke = %d, want 3", n)
	}

	missing := "00000000-0000-0000-0000-000000000000"
	if err := store.SetEntitlements(ctx, actorID, missing, []db.EntitlementGrant{{Axis: "ai", Tier: "full"}}); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("SetEntitlements on missing user = %v, want ErrNoRows", err)
	}
	if err := store.RevokeEntitlement(ctx, actorID, missing, "ai"); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("RevokeEntitlement on missing user = %v, want ErrNoRows", err)
	}
}

func TestAdminUserStore_ListIncludesEffectiveEntitlements(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.WithTx(t, pool)
	ctx := context.Background()
	actorID := testutil.UserWithProfile(t, tx, "admin")
	granted := testutil.UserWithProfile(t, tx, "user")
	plain := testutil.UserWithProfile(t, tx, "user")
	for id, name := range map[string]string{granted: "Tiered Quokka", plain: "Plain Quokka"} {
		if _, err := tx.Exec(ctx, `UPDATE user_profiles SET name = $2 WHERE id = $1`, id, name); err != nil {
			t.Fatal(err)
		}
	}
	store := db.NewAdminUserStore(tx)
	if err := store.SetEntitlements(ctx, actorID, granted, []db.EntitlementGrant{{Axis: "features", Tier: "plus"}}); err != nil {
		t.Fatal(err)
	}

	users, total, err := store.List(ctx, "quokka", 10, 0)
	if err != nil || total != 2 {
		t.Fatalf("List = %+v total=%d err=%v", users, total, err)
	}
	for _, user := range users {
		switch user.ID {
		case granted:
			if len(user.EffectiveEntitlements) != 1 || user.EffectiveEntitlements[0].Tier != "plus" || user.EffectiveEntitlements[0].Source != "admin" {
				t.Fatalf("granted user's tiers = %+v", user.EffectiveEntitlements)
			}
		case plain:
			if user.EffectiveEntitlements == nil || len(user.EffectiveEntitlements) != 0 {
				t.Fatalf("plain user's tiers = %#v, want an empty list", user.EffectiveEntitlements)
			}
		}
	}
}
