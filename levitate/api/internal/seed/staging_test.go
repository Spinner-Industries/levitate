package seed_test

import (
	"context"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/seed"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// personaIDs must stay in sync with staging.go.
var personaIDs = []string{
	"00000000-0000-0000-0000-000000000001",
	"00000000-0000-0000-0000-000000000002",
	"00000000-0000-0000-0000-000000000003",
	"00000000-0000-0000-0000-000000000004",
	"00000000-0000-0000-0000-000000000005",
}

func cleanup(t *testing.T, pool testutil.DBTX) {
	t.Helper()
	_, err := pool.Exec(context.Background(), `
		DELETE FROM users WHERE id = ANY($1::uuid[])`, personaIDs)
	if err != nil {
		t.Logf("cleanup: %v", err)
	}
	// Seeded workouts and logs outlive their users (created_by is SET NULL).
	for _, table := range []string{"workouts", "workout_logs"} {
		if _, err := pool.Exec(context.Background(), `DELETE FROM `+table+` WHERE id::text LIKE '20600000-%'`); err != nil {
			t.Logf("cleanup %s: %v", table, err)
		}
	}
}

func TestRunStagingPersonas_CreatesAllPersonas(t *testing.T) {
	pool := testutil.Connect(t)
	cleanup(t, pool)
	t.Cleanup(func() { cleanup(t, pool) })

	if err := seed.RunStagingPersonas(context.Background(), pool); err != nil {
		t.Fatalf("RunStagingPersonas: %v", err)
	}

	// All 5 users must exist.
	var count int
	if err := pool.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM users WHERE id = ANY($1::uuid[])`, personaIDs,
	).Scan(&count); err != nil {
		t.Fatalf("count users: %v", err)
	}
	if count != 5 {
		t.Errorf("users count: got %d, want 5", count)
	}

	// All 5 profiles must exist.
	if err := pool.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM user_profiles WHERE id = ANY($1::uuid[])`, personaIDs,
	).Scan(&count); err != nil {
		t.Fatalf("count profiles: %v", err)
	}
	if count != 5 {
		t.Errorf("user_profiles count: got %d, want 5", count)
	}
}

func TestRunStagingPersonas_RolesCorrect(t *testing.T) {
	pool := testutil.Connect(t)
	cleanup(t, pool)
	t.Cleanup(func() { cleanup(t, pool) })

	if err := seed.RunStagingPersonas(context.Background(), pool); err != nil {
		t.Fatalf("RunStagingPersonas: %v", err)
	}

	cases := []struct {
		id   string
		role string
	}{
		{"00000000-0000-0000-0000-000000000001", "user"},
		{"00000000-0000-0000-0000-000000000002", "user"},
		{"00000000-0000-0000-0000-000000000003", "user"},
		{"00000000-0000-0000-0000-000000000004", "admin"},
		{"00000000-0000-0000-0000-000000000005", "user"},
	}
	for _, c := range cases {
		var role string
		if err := pool.QueryRow(context.Background(),
			`SELECT role FROM user_profiles WHERE id = $1`, c.id,
		).Scan(&role); err != nil {
			t.Errorf("profile %s: %v", c.id, err)
			continue
		}
		if role != c.role {
			t.Errorf("profile %s: role got %q, want %q", c.id, role, c.role)
		}
	}
}

func TestRunStagingPersonas_EntitlementsCorrect(t *testing.T) {
	pool := testutil.Connect(t)
	cleanup(t, pool)
	t.Cleanup(func() { cleanup(t, pool) })

	if err := seed.RunStagingPersonas(context.Background(), pool); err != nil {
		t.Fatalf("RunStagingPersonas: %v", err)
	}

	// free (0001): no entitlements.
	var count int
	if err := pool.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM user_entitlements WHERE user_id = '00000000-0000-0000-0000-000000000001'`,
	).Scan(&count); err != nil {
		t.Fatalf("free entitlements: %v", err)
	}
	if count != 0 {
		t.Errorf("free: entitlements got %d, want 0", count)
	}

	// basic (0002): features=plus, ai=limited.
	checkEntitlement(t, pool, "00000000-0000-0000-0000-000000000002", "features", "plus")
	checkEntitlement(t, pool, "00000000-0000-0000-0000-000000000002", "ai", "limited")

	// pro (0003): features=plus, ai=full, coaching=5.
	checkEntitlement(t, pool, "00000000-0000-0000-0000-000000000003", "features", "plus")
	checkEntitlement(t, pool, "00000000-0000-0000-0000-000000000003", "ai", "full")
	checkEntitlement(t, pool, "00000000-0000-0000-0000-000000000003", "coaching", "5")

	// admin (0004): features=plus, ai=full.
	checkEntitlement(t, pool, "00000000-0000-0000-0000-000000000004", "features", "plus")
	checkEntitlement(t, pool, "00000000-0000-0000-0000-000000000004", "ai", "full")

	// coach (0005): coaching=10.
	checkEntitlement(t, pool, "00000000-0000-0000-0000-000000000005", "coaching", "10")
}

func TestRunStagingPersonas_Idempotent(t *testing.T) {
	pool := testutil.Connect(t)
	cleanup(t, pool)
	t.Cleanup(func() { cleanup(t, pool) })

	for i := 0; i < 3; i++ {
		if err := seed.RunStagingPersonas(context.Background(), pool); err != nil {
			t.Fatalf("run %d: %v", i+1, err)
		}
	}

	var count int
	if err := pool.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM users WHERE id = ANY($1::uuid[])`, personaIDs,
	).Scan(&count); err != nil {
		t.Fatalf("count: %v", err)
	}
	if count != 5 {
		t.Errorf("idempotent run: users got %d, want 5", count)
	}
}

func TestRunStagingPersonas_PersonaEmailsMatchImpersonateHandler(t *testing.T) {
	pool := testutil.Connect(t)
	cleanup(t, pool)
	t.Cleanup(func() { cleanup(t, pool) })

	if err := seed.RunStagingPersonas(context.Background(), pool); err != nil {
		t.Fatalf("RunStagingPersonas: %v", err)
	}

	// Verify each email the impersonate handler looks up actually resolves to a user.
	personaEmails := []string{
		"persona.free@staging.internal",
		"persona.basic@staging.internal",
		"persona.pro@staging.internal",
		"persona.admin@staging.internal",
		"persona.coach@staging.internal",
	}
	for _, email := range personaEmails {
		var id string
		if err := pool.QueryRow(context.Background(),
			`SELECT id FROM users WHERE email = $1`, email,
		).Scan(&id); err != nil {
			t.Errorf("email %q not found: %v", email, err)
		}
	}
}

// A row squatting on a persona email under a different UUID used to abort the
// seed on auth-kit's partial unique index (email WHERE apple_id IS NULL AND
// email != ''), which main.go turns into log.Fatalf — the server never starts.
func TestRunStagingPersonas_EmailHeldByAnotherUser(t *testing.T) {
	pool := testutil.Connect(t)
	cleanup(t, pool)

	const squatterID = "11111111-2222-3333-4444-555555555555"
	dropSquatter := func() {
		if _, err := pool.Exec(context.Background(),
			`DELETE FROM users WHERE id = $1`, squatterID); err != nil {
			t.Logf("cleanup squatter: %v", err)
		}
	}
	dropSquatter()
	t.Cleanup(func() { cleanup(t, pool); dropSquatter() })

	// Pre-existing user holding one of the persona emails.
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO users (id, email) VALUES ($1, 'persona.pro@staging.internal')`,
		squatterID,
	); err != nil {
		t.Fatalf("insert squatter: %v", err)
	}

	if err := seed.RunStagingPersonas(context.Background(), pool); err != nil {
		t.Fatalf("RunStagingPersonas with squatted email: %v", err)
	}

	// The persona owns the email...
	var id string
	if err := pool.QueryRow(context.Background(),
		`SELECT id FROM users WHERE email = 'persona.pro@staging.internal'`,
	).Scan(&id); err != nil {
		t.Fatalf("persona email lookup: %v", err)
	}
	if id != "00000000-0000-0000-0000-000000000003" {
		t.Errorf("persona.pro email owned by %s, want the fixed persona UUID", id)
	}

	// ...and the squatter is renamed, not deleted (its data cascades off users.id).
	var squatterEmail string
	if err := pool.QueryRow(context.Background(),
		`SELECT email FROM users WHERE id = $1`, squatterID,
	).Scan(&squatterEmail); err != nil {
		t.Fatalf("squatter should still exist: %v", err)
	}
	if squatterEmail == "persona.pro@staging.internal" {
		t.Errorf("squatter still holds the persona email: %q", squatterEmail)
	}
}

func checkEntitlement(t *testing.T, pool testutil.DBTX, userID, axis, wantTier string) {
	t.Helper()
	var tier string
	if err := pool.QueryRow(context.Background(),
		`SELECT tier FROM user_entitlements
		 WHERE user_id = $1 AND axis = $2 AND source = 'seed'
		   AND (expires_at IS NULL OR expires_at > NOW())`,
		userID, axis,
	).Scan(&tier); err != nil {
		t.Errorf("entitlement(%s, %s): %v", userID, axis, err)
		return
	}
	if tier != wantTier {
		t.Errorf("entitlement(%s, %s): got %q, want %q", userID, axis, tier, wantTier)
	}
}
