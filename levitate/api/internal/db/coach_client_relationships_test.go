package db_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// seedInvite inserts a coach's pending invite to clientID, the only kind of
// pending relationship a client can accept. Returns the relationship id.
func seedInvite(t *testing.T, pool *pgxpool.Pool, coachID, clientID string) string {
	t.Helper()
	var id string
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO coach_client_relationships (coach_user_id, client_user_id, initiated_by)
		 VALUES ($1, $2, $1) RETURNING id`,
		coachID, clientID,
	).Scan(&id); err != nil {
		t.Fatalf("seed invite: %v", err)
	}
	return id
}

func TestArchiveTerminalRelationships_DeletesOldTerminalRows(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "coach_client_relationships", "user_profiles", "users")
	ctx := context.Background()

	coachID := testutil.UserWithProfile(t, pool, "user")
	client1ID := testutil.UserWithProfile(t, pool, "user")
	client2ID := testutil.UserWithProfile(t, pool, "user")
	client3ID := testutil.UserWithProfile(t, pool, "user")
	client4ID := testutil.UserWithProfile(t, pool, "user")

	// Old declined row (>90 days) — should be deleted.
	var declinedOldID string
	if err := pool.QueryRow(ctx,
		`INSERT INTO coach_client_relationships (coach_user_id, client_user_id, status, updated_at)
		 VALUES ($1, $2, 'declined', NOW() - INTERVAL '91 days') RETURNING id`,
		coachID, client1ID,
	).Scan(&declinedOldID); err != nil {
		t.Fatalf("insert old declined: %v", err)
	}

	// Old removed row (>90 days) — should be deleted.
	var removedOldID string
	if err := pool.QueryRow(ctx,
		`INSERT INTO coach_client_relationships (coach_user_id, client_user_id, status, updated_at)
		 VALUES ($1, $2, 'removed', NOW() - INTERVAL '95 days') RETURNING id`,
		coachID, client2ID,
	).Scan(&removedOldID); err != nil {
		t.Fatalf("insert old removed: %v", err)
	}

	// Recent declined row (<90 days) — must NOT be deleted.
	var declinedRecentID string
	if err := pool.QueryRow(ctx,
		`INSERT INTO coach_client_relationships (coach_user_id, client_user_id, status, updated_at)
		 VALUES ($1, $2, 'declined', NOW() - INTERVAL '10 days') RETURNING id`,
		coachID, client3ID,
	).Scan(&declinedRecentID); err != nil {
		t.Fatalf("insert recent declined: %v", err)
	}

	// Old active row — must NOT be deleted regardless of age.
	var activeOldID string
	if err := pool.QueryRow(ctx,
		`INSERT INTO coach_client_relationships (coach_user_id, client_user_id, status, accepted_at, updated_at)
		 VALUES ($1, $2, 'active', NOW() - INTERVAL '120 days', NOW() - INTERVAL '120 days') RETURNING id`,
		coachID, client4ID,
	).Scan(&activeOldID); err != nil {
		t.Fatalf("insert old active: %v", err)
	}

	store := db.NewCoachClientRelationshipStore(pool)
	n, err := store.ArchiveTerminalRelationships(ctx)
	if err != nil {
		t.Fatalf("ArchiveTerminalRelationships: %v", err)
	}
	if n != 2 {
		t.Errorf("archived count: got %d, want 2", n)
	}

	// Old terminal rows must be gone.
	for _, id := range []string{declinedOldID, removedOldID} {
		var exists bool
		if err := pool.QueryRow(ctx,
			`SELECT EXISTS(SELECT 1 FROM coach_client_relationships WHERE id = $1)`, id,
		).Scan(&exists); err != nil {
			t.Fatalf("check row %s: %v", id, err)
		}
		if exists {
			t.Errorf("row %s should have been deleted", id)
		}
	}

	// Recent declined and active rows must still be present.
	for _, id := range []string{declinedRecentID, activeOldID} {
		var exists bool
		if err := pool.QueryRow(ctx,
			`SELECT EXISTS(SELECT 1 FROM coach_client_relationships WHERE id = $1)`, id,
		).Scan(&exists); err != nil {
			t.Fatalf("check row %s: %v", id, err)
		}
		if !exists {
			t.Errorf("row %s should still exist but was deleted", id)
		}
	}
}

func TestArchiveTerminalRelationships_NoRows(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "coach_client_relationships", "user_profiles", "users")
	ctx := context.Background()

	store := db.NewCoachClientRelationshipStore(pool)
	n, err := store.ArchiveTerminalRelationships(ctx)
	if err != nil {
		t.Fatalf("ArchiveTerminalRelationships: %v", err)
	}
	if n != 0 {
		t.Errorf("expected 0 archived rows, got %d", n)
	}
}

func TestCoachClientRelationshipStore_GetByID_Found(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "coach_client_relationships", "user_profiles", "users")
	ctx := context.Background()

	coachID := testutil.UserWithProfile(t, pool, "user")
	clientID := testutil.UserWithProfile(t, pool, "user")

	store := db.NewCoachClientRelationshipStore(pool)
	id := seedInvite(t, pool, coachID, clientID)

	got, err := store.GetByID(ctx, id)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if got.ID != id {
		t.Errorf("id: got %q, want %q", got.ID, id)
	}
	if got.CoachUserID != coachID {
		t.Errorf("coach_user_id: got %q, want %q", got.CoachUserID, coachID)
	}
	if got.ClientUserID != clientID {
		t.Errorf("client_user_id: got %q, want %q", got.ClientUserID, clientID)
	}
	if got.Status != "pending" {
		t.Errorf("status: got %q, want %q", got.Status, "pending")
	}
}

func TestCoachClientRelationshipStore_GetByID_NotFound(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "coach_client_relationships", "user_profiles", "users")
	ctx := context.Background()

	store := db.NewCoachClientRelationshipStore(pool)
	got, err := store.GetByID(ctx, "00000000-0000-0000-0000-000000000000")
	if err == nil {
		t.Fatal("GetByID with nonexistent id: expected error, got nil")
	}
	if got != nil {
		t.Errorf("GetByID with nonexistent id: expected nil result, got %+v", got)
	}
}

// ── CreateClientRequestWithCapacityCheck ───────────────────────────────────────────────────

func TestCreateClientRequestWithCapacityCheck_BelowCapacity(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "coach_client_relationships", "user_profiles", "users")
	ctx := context.Background()

	coachID := testutil.UserWithProfile(t, pool, "user")
	client1ID := testutil.UserWithProfile(t, pool, "user")
	client2ID := testutil.UserWithProfile(t, pool, "user")

	store := db.NewCoachClientRelationshipStore(pool)

	// Seed one active relationship so the coach has 1 of cap=2.
	if _, err := pool.Exec(ctx,
		`INSERT INTO coach_client_relationships (coach_user_id, client_user_id, status, accepted_at)
		 VALUES ($1, $2, 'active', now())`,
		coachID, client1ID,
	); err != nil {
		t.Fatalf("seed active: %v", err)
	}

	// cap=2, count=1 → should succeed.
	r, err := store.CreateClientRequestWithCapacityCheck(ctx, coachID, client2ID, 2)
	if err != nil {
		t.Fatalf("CreateClientRequestWithCapacityCheck below cap: unexpected error: %v", err)
	}
	if r.CoachUserID != coachID {
		t.Errorf("coach_user_id: got %q, want %q", r.CoachUserID, coachID)
	}
	if r.ClientUserID != client2ID {
		t.Errorf("client_user_id: got %q, want %q", r.ClientUserID, client2ID)
	}
	if r.Status != "pending" {
		t.Errorf("status: got %q, want 'pending'", r.Status)
	}
}

func TestCreateClientRequestWithCapacityCheck_AtCapacity(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "coach_client_relationships", "user_profiles", "users")
	ctx := context.Background()

	coachID := testutil.UserWithProfile(t, pool, "user")
	client1ID := testutil.UserWithProfile(t, pool, "user")
	client2ID := testutil.UserWithProfile(t, pool, "user")

	store := db.NewCoachClientRelationshipStore(pool)

	// Seed one active relationship so the coach is already at cap=1.
	if _, err := pool.Exec(ctx,
		`INSERT INTO coach_client_relationships (coach_user_id, client_user_id, status, accepted_at)
		 VALUES ($1, $2, 'active', now())`,
		coachID, client1ID,
	); err != nil {
		t.Fatalf("seed active: %v", err)
	}

	// cap=1, count=1 → must return ErrCapacityReached.
	_, err := store.CreateClientRequestWithCapacityCheck(ctx, coachID, client2ID, 1)
	if !errors.Is(err, db.ErrCapacityReached) {
		t.Fatalf("CreateClientRequestWithCapacityCheck at cap: got %v, want ErrCapacityReached", err)
	}
}

func TestCreateClientRequestWithCapacityCheck_ReusesEndedRelationship(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status string
		age    string
	}{
		{"removed", "removed", "1 day"},
		{"declined", "declined", "1 day"},
		{"expired pending", "pending", "31 days"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pool := testutil.Connect(t)
			testutil.Truncate(t, pool, "coach_client_relationships", "user_profiles", "users")
			ctx := context.Background()

			coachID := testutil.UserWithProfile(t, pool, "user")
			clientID := testutil.UserWithProfile(t, pool, "user")

			var oldID string
			if err := pool.QueryRow(ctx,
				`INSERT INTO coach_client_relationships
				     (coach_user_id, client_user_id, initiated_by, status, invited_at, accepted_at)
				 VALUES ($1, $2, $2, $3, NOW() - $4::INTERVAL, NOW() - $4::INTERVAL) RETURNING id`,
				coachID, clientID, tc.status, tc.age,
			).Scan(&oldID); err != nil {
				t.Fatalf("seed %s: %v", tc.status, err)
			}

			store := db.NewCoachClientRelationshipStore(pool)
			r, err := store.CreateClientRequestWithCapacityCheck(ctx, coachID, clientID, 1)
			if err != nil {
				t.Fatalf("CreateClientRequestWithCapacityCheck: %v", err)
			}
			if r.ID != oldID {
				t.Errorf("id: got %q, want reused %q", r.ID, oldID)
			}
			if r.Status != "pending" {
				t.Errorf("status: got %q, want pending", r.Status)
			}
			if r.AcceptedAt != nil {
				t.Errorf("accepted_at: got %v, want nil", r.AcceptedAt)
			}
			if r.InitiatedBy == nil || *r.InitiatedBy != clientID {
				t.Errorf("initiated_by: got %v, want %s", r.InitiatedBy, clientID)
			}
			if time.Since(r.InvitedAt) > time.Minute {
				t.Errorf("invited_at: got %v, want now", r.InvitedAt)
			}
		})
	}
}

func TestCreateClientRequestWithCapacityCheck_LiveRelationshipExists(t *testing.T) {
	for _, status := range []string{"pending", "active"} {
		t.Run(status, func(t *testing.T) {
			pool := testutil.Connect(t)
			testutil.Truncate(t, pool, "coach_client_relationships", "user_profiles", "users")
			ctx := context.Background()

			coachID := testutil.UserWithProfile(t, pool, "user")
			clientID := testutil.UserWithProfile(t, pool, "user")
			if _, err := pool.Exec(ctx,
				`INSERT INTO coach_client_relationships (coach_user_id, client_user_id, status)
				 VALUES ($1, $2, $3)`,
				coachID, clientID, status,
			); err != nil {
				t.Fatalf("seed %s: %v", status, err)
			}

			store := db.NewCoachClientRelationshipStore(pool)
			_, err := store.CreateClientRequestWithCapacityCheck(ctx, coachID, clientID, 2)
			if !errors.Is(err, db.ErrRelationshipExists) {
				t.Fatalf("CreateClientRequestWithCapacityCheck: got %v, want ErrRelationshipExists", err)
			}
		})
	}
}

// ── UpdateWithCapacityCheck ───────────────────────────────────────────────────

func TestCreateClientRequestWithCapacityCheck_SetsClientInitiator(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "coach_client_relationships", "user_profiles", "users")
	ctx := context.Background()
	coachID := testutil.UserWithProfile(t, pool, "user")
	clientID := testutil.UserWithProfile(t, pool, "user")
	store := db.NewCoachClientRelationshipStore(pool)

	relationship, err := store.CreateClientRequestWithCapacityCheck(ctx, coachID, clientID, 1)
	if err != nil {
		t.Fatalf("CreateClientRequestWithCapacityCheck: %v", err)
	}
	if relationship.InitiatedBy == nil || *relationship.InitiatedBy != clientID {
		t.Fatalf("initiated_by: got %v, want %s", relationship.InitiatedBy, clientID)
	}
}

func TestUpdateWithCapacityCheck_BelowCapacity(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "coach_client_relationships", "user_profiles", "users")
	ctx := context.Background()

	coachID := testutil.UserWithProfile(t, pool, "user")
	client1ID := testutil.UserWithProfile(t, pool, "user")
	client2ID := testutil.UserWithProfile(t, pool, "user")

	store := db.NewCoachClientRelationshipStore(pool)

	// Seed one active relationship (count=1) and one pending invite to accept.
	if _, err := pool.Exec(ctx,
		`INSERT INTO coach_client_relationships (coach_user_id, client_user_id, status, accepted_at)
		 VALUES ($1, $2, 'active', now())`,
		coachID, client1ID,
	); err != nil {
		t.Fatalf("seed active: %v", err)
	}
	pendingID := seedInvite(t, pool, coachID, client2ID)

	// cap=2, count=1 → accepting should succeed.
	r, err := store.UpdateWithCapacityCheck(ctx, pendingID, coachID, client2ID, "active", 2)
	if err != nil {
		t.Fatalf("UpdateWithCapacityCheck below cap: unexpected error: %v", err)
	}
	if r.Status != "active" {
		t.Errorf("status: got %q, want 'active'", r.Status)
	}
}

func TestUpdateWithCapacityCheck_AtCapacity(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "coach_client_relationships", "user_profiles", "users")
	ctx := context.Background()

	coachID := testutil.UserWithProfile(t, pool, "user")
	client1ID := testutil.UserWithProfile(t, pool, "user")
	client2ID := testutil.UserWithProfile(t, pool, "user")

	store := db.NewCoachClientRelationshipStore(pool)

	// Seed one active relationship so the coach is already at cap=1.
	if _, err := pool.Exec(ctx,
		`INSERT INTO coach_client_relationships (coach_user_id, client_user_id, status, accepted_at)
		 VALUES ($1, $2, 'active', now())`,
		coachID, client1ID,
	); err != nil {
		t.Fatalf("seed active: %v", err)
	}
	pendingID := seedInvite(t, pool, coachID, client2ID)

	// cap=1, count=1 → must return ErrCapacityReached.
	_, err := store.UpdateWithCapacityCheck(ctx, pendingID, coachID, client2ID, "active", 1)
	if !errors.Is(err, db.ErrCapacityReached) {
		t.Fatalf("UpdateWithCapacityCheck at cap: got %v, want ErrCapacityReached", err)
	}
}

func TestUpdateWithCapacityCheck_RejectsBlockedPair(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "user_blocks", "coach_client_relationships", "user_profiles", "users")
	ctx := context.Background()
	coachID := testutil.UserWithProfile(t, pool, "user")
	clientID := testutil.UserWithProfile(t, pool, "user")
	store := db.NewCoachClientRelationshipStore(pool)

	pendingID := seedInvite(t, pool, coachID, clientID)
	if _, err := pool.Exec(ctx,
		`INSERT INTO user_blocks (blocker_user_id, blocked_user_id) VALUES ($1, $2)`,
		clientID, coachID,
	); err != nil {
		t.Fatalf("seed block: %v", err)
	}

	_, err := store.UpdateWithCapacityCheck(ctx, pendingID, coachID, clientID, "active", 1)
	if !errors.Is(err, db.ErrUserBlocked) {
		t.Fatalf("UpdateWithCapacityCheck blocked pair: got %v, want ErrUserBlocked", err)
	}
}

// #3036: only a pending relationship can be accepted or declined, so the
// non-initiating party cannot reopen one that was removed or declined, or
// decline one that is already active.
func TestCCRUpdate_AcceptOrDeclineRequiresPending(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "coach_client_relationships", "user_profiles", "users")
	ctx := context.Background()
	store := db.NewCoachClientRelationshipStore(pool)

	for _, from := range []string{"removed", "declined", "active"} {
		for _, to := range []string{"active", "declined"} {
			t.Run(from+"->"+to, func(t *testing.T) {
				coachID := testutil.UserWithProfile(t, pool, "user")
				clientID := testutil.UserWithProfile(t, pool, "user")
				var id string
				if err := pool.QueryRow(ctx,
					`INSERT INTO coach_client_relationships (coach_user_id, client_user_id, initiated_by, status)
					 VALUES ($1, $2, $1, $3) RETURNING id`,
					coachID, clientID, from,
				).Scan(&id); err != nil {
					t.Fatalf("seed %s: %v", from, err)
				}

				var err error
				if to == "active" {
					_, err = store.UpdateWithCapacityCheck(ctx, id, coachID, clientID, to, 100)
				} else {
					_, err = store.Update(ctx, id, clientID, to)
				}
				if !errors.Is(err, pgx.ErrNoRows) {
					t.Fatalf("%s -> %s: got %v, want pgx.ErrNoRows", from, to, err)
				}

				var status string
				if err := pool.QueryRow(ctx,
					`SELECT status FROM coach_client_relationships WHERE id = $1`, id,
				).Scan(&status); err != nil {
					t.Fatalf("read status: %v", err)
				}
				if status != from {
					t.Errorf("status: got %q, want %q unchanged", status, from)
				}
			})
		}
	}
}

func TestCCRUpdate_RemoveActive(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "coach_client_relationships", "user_profiles", "users")
	ctx := context.Background()
	store := db.NewCoachClientRelationshipStore(pool)

	coachID := testutil.UserWithProfile(t, pool, "user")
	clientID := testutil.UserWithProfile(t, pool, "user")
	var id string
	if err := pool.QueryRow(ctx,
		`INSERT INTO coach_client_relationships (coach_user_id, client_user_id, initiated_by, status, accepted_at)
		 VALUES ($1, $2, $1, 'active', now()) RETURNING id`,
		coachID, clientID,
	).Scan(&id); err != nil {
		t.Fatalf("seed active: %v", err)
	}

	r, err := store.Update(ctx, id, coachID, "removed")
	if err != nil {
		t.Fatalf("remove active: %v", err)
	}
	if r.Status != "removed" {
		t.Errorf("status: got %q, want 'removed'", r.Status)
	}
}

// ADR 069: only the client accepts, and only a coach's invite. Accepting a
// client's request is the coach's, which the free app does not do.
func TestUpdateWithCapacityCheck_OnlyTheClientAcceptsACoachsInvite(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "coach_client_relationships", "user_profiles", "users")
	ctx := context.Background()
	store := db.NewCoachClientRelationshipStore(pool)

	coachID := testutil.UserWithProfile(t, pool, "user")
	clientID := testutil.UserWithProfile(t, pool, "user")
	request, err := store.CreateClientRequestWithCapacityCheck(ctx, coachID, clientID, 25)
	if err != nil {
		t.Fatalf("client request: %v", err)
	}
	for _, userID := range []string{coachID, clientID} {
		if _, err := store.UpdateWithCapacityCheck(ctx, request.ID, coachID, userID, "active", 25); !errors.Is(err, pgx.ErrNoRows) {
			t.Errorf("accept a client's request as %s: got %v, want pgx.ErrNoRows", userID, err)
		}
	}

	otherClientID := testutil.UserWithProfile(t, pool, "user")
	inviteID := seedInvite(t, pool, coachID, otherClientID)
	if _, err := store.UpdateWithCapacityCheck(ctx, inviteID, coachID, coachID, "active", 25); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("coach accepts own invite: got %v, want pgx.ErrNoRows", err)
	}
	r, err := store.UpdateWithCapacityCheck(ctx, inviteID, coachID, otherClientID, "active", 25)
	if err != nil {
		t.Fatalf("client accepts invite: %v", err)
	}
	if r.Status != "active" {
		t.Errorf("status: got %q, want active", r.Status)
	}
}
