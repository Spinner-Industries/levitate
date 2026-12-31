package db_test

import (
	"context"
	"errors"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5"
)

func TestUserBlockStore_BlockRemovesRelationshipSurvivesArchivalAndPreventsInvites(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "user_blocks", "coach_client_relationships", "user_profiles", "users")
	ctx := context.Background()

	coachID := testutil.UserWithProfile(t, pool, "user")
	clientID := testutil.UserWithProfile(t, pool, "user")
	if _, err := pool.Exec(ctx,
		`INSERT INTO coach_client_relationships (coach_user_id, client_user_id, status, accepted_at)
		 VALUES ($1, $2, 'active', now())`, coachID, clientID,
	); err != nil {
		t.Fatalf("seed active relationship: %v", err)
	}

	blockStore := db.NewUserBlockStore(pool)
	if err := blockStore.Block(ctx, clientID, coachID); err != nil {
		t.Fatalf("Block: %v", err)
	}

	var status string
	if err := pool.QueryRow(ctx,
		`SELECT status FROM coach_client_relationships
		 WHERE coach_user_id = $1 AND client_user_id = $2`, coachID, clientID,
	).Scan(&status); err != nil {
		t.Fatalf("read relationship status: %v", err)
	}
	if status != "removed" {
		t.Errorf("relationship status: got %q, want removed", status)
	}

	if _, err := pool.Exec(ctx,
		`UPDATE coach_client_relationships SET updated_at = now() - INTERVAL '91 days'
		 WHERE coach_user_id = $1 AND client_user_id = $2`, coachID, clientID,
	); err != nil {
		t.Fatalf("age removed relationship: %v", err)
	}
	relStore := db.NewCoachClientRelationshipStore(pool)
	if _, err := relStore.ArchiveTerminalRelationships(ctx); err != nil {
		t.Fatalf("ArchiveTerminalRelationships: %v", err)
	}

	var blockExists bool
	if err := pool.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM user_blocks WHERE blocker_user_id = $1 AND blocked_user_id = $2)`,
		clientID, coachID,
	).Scan(&blockExists); err != nil {
		t.Fatalf("check durable block: %v", err)
	}
	if !blockExists {
		t.Fatal("block was removed when relationship was archived")
	}

	if _, err := relStore.CreateClientRequestWithCapacityCheck(ctx, coachID, clientID, 1); !errors.Is(err, db.ErrUserBlocked) {
		t.Fatalf("coach-to-client invitation: got %v, want ErrUserBlocked", err)
	}
	if _, err := relStore.CreateClientRequestWithCapacityCheck(ctx, clientID, coachID, 1); !errors.Is(err, db.ErrUserBlocked) {
		t.Fatalf("client-to-coach invitation: got %v, want ErrUserBlocked", err)
	}
}

func TestUserBlockStore_SecondBlockNotifiesAdminsAndListsForReview(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "notification_outbox", "device_tokens", "user_reports", "user_blocks", "user_profiles", "users")
	ctx := context.Background()
	blockedID := testutil.UserWithProfile(t, pool, "user")
	firstID := testutil.UserWithProfile(t, pool, "user")
	secondID := testutil.UserWithProfile(t, pool, "user")
	onceBlockedID := testutil.UserWithProfile(t, pool, "user")
	adminID := testutil.UserWithProfile(t, pool, "admin")
	if _, err := db.NewNotificationStore(pool).RegisterDevice(ctx, adminID,
		"dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd", db.DeviceEnvironmentProduction, nil); err != nil {
		t.Fatal(err)
	}
	adminOutbox := func() []map[string]string {
		t.Helper()
		rows, err := pool.Query(ctx,
			`SELECT data FROM notification_outbox WHERE user_id = $1 AND kind = 'user_blocked' ORDER BY created_at`, adminID)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var out []map[string]string
		for rows.Next() {
			var data map[string]string
			if err := rows.Scan(&data); err != nil {
				t.Fatal(err)
			}
			out = append(out, data)
		}
		return out
	}
	store := db.NewUserBlockStore(pool)

	// One block is not a report: nothing is sent, and it is not listed.
	if err := store.Block(ctx, firstID, blockedID); err != nil {
		t.Fatal(err)
	}
	if err := store.Block(ctx, firstID, onceBlockedID); err != nil {
		t.Fatal(err)
	}
	if got := adminOutbox(); len(got) != 0 {
		t.Fatalf("after one block: %v, want nothing", got)
	}
	if accounts, err := store.ListBlockedForReview(ctx); err != nil || len(accounts) != 0 {
		t.Fatalf("ListBlockedForReview after single blocks: %+v, %v; want none", accounts, err)
	}

	if err := store.Block(ctx, secondID, blockedID); err != nil {
		t.Fatal(err)
	}
	// Blocking again changes nothing and sends nothing more.
	if err := store.Block(ctx, secondID, blockedID); err != nil {
		t.Fatal(err)
	}
	got := adminOutbox()
	if len(got) != 1 || got[0]["blocked_user_id"] != blockedID || got[0]["block_count"] != "2" {
		t.Fatalf("after a second person's block: %v, want one notification for 2 blocks", got)
	}

	// An open report lists the reported account even with a single block.
	if _, err := db.NewUserReportStore(pool).Create(ctx, secondID, onceBlockedID, nil, "profile", "abuse"); err != nil {
		t.Fatal(err)
	}
	accounts, err := store.ListBlockedForReview(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(accounts) != 2 {
		t.Fatalf("ListBlockedForReview: got %+v, want two accounts", accounts)
	}
	byID := map[string]db.BlockedAccount{}
	for _, a := range accounts {
		byID[a.UserID] = a
	}
	multi := byID[blockedID]
	if multi.BlockCount != 2 || len(multi.Blocks) != 2 ||
		multi.Blocks[0].BlockerUserID != secondID || multi.Blocks[1].BlockerUserID != firstID ||
		multi.Blocks[0].CreatedAt.IsZero() {
		t.Errorf("blocked twice: %+v, want two blocks, newest first", multi)
	}
	if reported := byID[onceBlockedID]; reported.BlockCount != 1 || len(reported.Blocks) != 1 {
		t.Errorf("reported account blocked once: %+v", reported)
	}
}

func TestUserBlockStore_ListAndUnblock(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "user_blocks", "user_follows", "user_profiles", "users")
	ctx := context.Background()

	userID := testutil.UserWithProfile(t, pool, "user")
	first := testutil.UserWithProfile(t, pool, "user")
	second := testutil.UserWithProfile(t, pool, "user")
	other := testutil.UserWithProfile(t, pool, "user")

	if _, err := pool.Exec(ctx,
		`INSERT INTO user_follows (follower_id, followee_id, status, accepted_at) VALUES ($1, $2, 'active', now())`,
		userID, first,
	); err != nil {
		t.Fatalf("seed follow: %v", err)
	}

	store := db.NewUserBlockStore(pool)
	if list, err := store.List(ctx, userID); err != nil || len(list) != 0 {
		t.Fatalf("List before blocking: got %v, %v; want empty", list, err)
	}
	for _, id := range []string{first, second} {
		if err := store.Block(ctx, userID, id); err != nil {
			t.Fatalf("Block: %v", err)
		}
	}
	// Someone else's block of the user is not on the user's list.
	if err := store.Block(ctx, other, userID); err != nil {
		t.Fatalf("Block by other: %v", err)
	}
	if _, err := pool.Exec(ctx,
		`UPDATE user_blocks SET created_at = now() - INTERVAL '1 day' WHERE blocked_user_id = $1`, first,
	); err != nil {
		t.Fatalf("age block: %v", err)
	}

	list, err := store.List(ctx, userID)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 2 || list[0].User.ID != second || list[1].User.ID != first {
		t.Fatalf("List: got %+v, want [second, first]", list)
	}

	if err := store.Unblock(ctx, userID, first); err != nil {
		t.Fatalf("Unblock: %v", err)
	}
	if err := store.Unblock(ctx, userID, first); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("Unblock again: got %v, want pgx.ErrNoRows", err)
	}
	list, err = store.List(ctx, userID)
	if err != nil {
		t.Fatalf("List after unblock: %v", err)
	}
	if len(list) != 1 || list[0].User.ID != second {
		t.Fatalf("List after unblock: got %+v, want [second]", list)
	}

	// Unblocking does not restore the follow the block removed.
	var follows int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM user_follows WHERE follower_id = $1 AND followee_id = $2`, userID, first,
	).Scan(&follows); err != nil {
		t.Fatalf("count follows: %v", err)
	}
	if follows != 0 {
		t.Errorf("follows after unblock: got %d, want 0", follows)
	}
}
