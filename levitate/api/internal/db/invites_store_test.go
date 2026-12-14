package db_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5"
)

func inviteEntitlement(t *testing.T, tx pgx.Tx, userID, axis string) string {
	t.Helper()
	var tier string
	err := tx.QueryRow(context.Background(),
		`SELECT tier FROM user_entitlements WHERE user_id = $1 AND axis = $2 AND source = 'invite'`, userID, axis,
	).Scan(&tier)
	if errors.Is(err, pgx.ErrNoRows) {
		return ""
	}
	if err != nil {
		t.Fatal(err)
	}
	return tier
}

func followStatus(t *testing.T, tx pgx.Tx, followerID, followeeID string) string {
	t.Helper()
	var status string
	err := tx.QueryRow(context.Background(),
		`SELECT status FROM user_follows WHERE follower_id = $1 AND followee_id = $2`, followerID, followeeID,
	).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return ""
	}
	if err != nil {
		t.Fatal(err)
	}
	return status
}

func TestInviteStore_CreateListDelete(t *testing.T) {
	ctx := context.Background()
	tx := testutil.WithTx(t, testutil.Connect(t))
	store := db.NewInviteStore(tx)
	inviterID := testutil.UserWithProfile(t, tx, "user")
	friendID := testutil.UserWithProfile(t, tx, "user")
	expiresAt := time.Now().Add(time.Hour).Truncate(time.Microsecond)

	inv, err := store.Create(ctx, inviterID, nil, 2, expiresAt)
	if err != nil || !db.ValidInviteCode(inv.Code) || inv.MaxUses != 2 || inv.Uses != 0 || !inv.ExpiresAt.Equal(expiresAt) ||
		inv.Grants == nil || len(inv.Grants) != 0 {
		t.Fatalf("Create: %+v, %v", inv, err)
	}
	if _, err := store.Create(ctx, inviterID, []db.InviteGrant{{Axis: "features", Tier: "plus"}}, 1, expiresAt); !errors.Is(err, db.ErrInviteGrantsAdminOnly) {
		t.Fatalf("Create with grants by a user: got %v, want ErrInviteGrantsAdminOnly", err)
	}
	if _, err := store.Redeem(ctx, friendID, inv.Code); err != nil {
		t.Fatalf("Redeem: %v", err)
	}

	invites, err := store.List(ctx, inviterID)
	if err != nil || len(invites) != 1 || invites[0].Uses != 1 || len(invites[0].Redemptions) != 1 ||
		invites[0].Redemptions[0].User.ID != friendID {
		t.Fatalf("List: %+v, %v", invites, err)
	}
	if mine, err := store.List(ctx, friendID); err != nil || len(mine) != 0 {
		t.Fatalf("List of someone with no invites: %+v, %v", mine, err)
	}

	if err := store.Delete(ctx, friendID, inv.Code); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("Delete by someone else: got %v, want pgx.ErrNoRows", err)
	}
	if err := store.Delete(ctx, inviterID, inv.Code); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := store.Redeem(ctx, testutil.UserWithProfile(t, tx, "user"), inv.Code); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("Redeem a deleted invite: got %v, want pgx.ErrNoRows", err)
	}
	if followStatus(t, tx, friendID, inviterID) != db.FollowStatusActive {
		t.Error("deleting the invite removed the follow it made")
	}
}

func TestInviteStore_RedeemAppliesGrantsAndFollows(t *testing.T) {
	ctx := context.Background()
	tx := testutil.WithTx(t, testutil.Connect(t))
	store := db.NewInviteStore(tx)
	adminID := testutil.UserWithProfile(t, tx, "admin")
	friendID := testutil.UserWithProfile(t, tx, "user")
	// A pending request from the friend is accepted by redeeming.
	if _, err := tx.Exec(ctx,
		`INSERT INTO user_follows (follower_id, followee_id, status) VALUES ($1, $2, 'pending')`, friendID, adminID,
	); err != nil {
		t.Fatal(err)
	}

	inv, err := store.Create(ctx, adminID, []db.InviteGrant{{Axis: "features", Tier: "plus"}, {Axis: "coaching", Tier: "10"}},
		1, time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	redeemed, err := store.Redeem(ctx, friendID, inv.Code)
	if err != nil || redeemed.Inviter.ID != adminID || len(redeemed.Grants) != 2 ||
		redeemed.Inviter.FollowStatus == nil || *redeemed.Inviter.FollowStatus != db.FollowStatusActive {
		t.Fatalf("Redeem: %+v, %v", redeemed, err)
	}
	if got := inviteEntitlement(t, tx, friendID, "features"); got != "plus" {
		t.Errorf("features invite tier: got %q, want plus", got)
	}
	if got := inviteEntitlement(t, tx, friendID, "coaching"); got != "10" {
		t.Errorf("coaching invite tier: got %q, want 10", got)
	}
	if followStatus(t, tx, friendID, adminID) != db.FollowStatusActive || followStatus(t, tx, adminID, friendID) != db.FollowStatusActive {
		t.Error("redeeming did not make active follows both ways")
	}

	// A later invite with a lower tier does not downgrade the invite row.
	lower, err := store.Create(ctx, adminID, []db.InviteGrant{{Axis: "coaching", Tier: "4"}}, 1, time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Redeem(ctx, friendID, lower.Code); err != nil {
		t.Fatalf("Redeem a second invite: %v", err)
	}
	if got := inviteEntitlement(t, tx, friendID, "coaching"); got != "10" {
		t.Errorf("coaching invite tier after a lower invite: got %q, want 10", got)
	}
}

func TestInviteStore_RedeemRefusals(t *testing.T) {
	ctx := context.Background()
	tx := testutil.WithTx(t, testutil.Connect(t))
	store := db.NewInviteStore(tx)
	inviterID := testutil.UserWithProfile(t, tx, "user")
	firstID := testutil.UserWithProfile(t, tx, "user")
	secondID := testutil.UserWithProfile(t, tx, "user")

	inv, err := store.Create(ctx, inviterID, nil, 1, time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Redeem(ctx, inviterID, inv.Code); !errors.Is(err, db.ErrInviteOwn) {
		t.Errorf("Redeem own invite: got %v, want ErrInviteOwn", err)
	}
	if _, err := store.Redeem(ctx, firstID, inv.Code); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Redeem(ctx, firstID, inv.Code); !errors.Is(err, db.ErrInviteAlreadyRedeemed) {
		t.Errorf("Redeem twice: got %v, want ErrInviteAlreadyRedeemed", err)
	}
	if _, err := store.Redeem(ctx, secondID, inv.Code); !errors.Is(err, db.ErrInviteUsedUp) {
		t.Errorf("Redeem past max_uses: got %v, want ErrInviteUsedUp", err)
	}

	expired, err := store.Create(ctx, inviterID, nil, 1, time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `UPDATE invites SET expires_at = now() - interval '1 minute' WHERE code = $1`, expired.Code); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Redeem(ctx, secondID, expired.Code); !errors.Is(err, db.ErrInviteExpired) {
		t.Errorf("Redeem expired: got %v, want ErrInviteExpired", err)
	}

	blocked, err := store.Create(ctx, inviterID, nil, 1, time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO user_blocks (blocker_user_id, blocked_user_id) VALUES ($1, $2)`, inviterID, secondID); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Redeem(ctx, secondID, blocked.Code); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("Redeem across a block: got %v, want pgx.ErrNoRows", err)
	}
	if _, err := store.Redeem(ctx, secondID, "ZZZZZZZZ"); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("Redeem unknown code: got %v, want pgx.ErrNoRows", err)
	}
}
