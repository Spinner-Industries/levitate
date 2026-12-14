package db_test

import (
	"context"
	"errors"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5"
)

func TestUserFollowStore_RequestAcceptListsAndUnfollow(t *testing.T) {
	ctx := context.Background()
	pool := testutil.Connect(t)
	store := db.NewUserFollowStore(pool)
	_, fanID := identityUser(t)
	_, starID := identityUser(t)

	f, created, err := store.Follow(ctx, fanID, starID)
	if err != nil || !created || f.Status != db.FollowStatusPending || f.AcceptedAt != nil {
		t.Fatalf("Follow: %+v created %v, %v; want a new pending follow", f, created, err)
	}
	again, created, err := store.Follow(ctx, fanID, starID)
	if err != nil || created || again.ID != f.ID {
		t.Fatalf("Follow again: %+v created %v, %v; want the same row", again, created, err)
	}

	reqs, err := store.IncomingRequests(ctx, starID)
	if err != nil || len(reqs) != 1 || reqs[0].ID != f.ID || reqs[0].User.ID != fanID {
		t.Fatalf("IncomingRequests: %+v, %v", reqs, err)
	}
	if _, err := store.Accept(ctx, fanID, f.ID); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("Accept by the follower: got %v, want pgx.ErrNoRows", err)
	}
	if _, _, err := store.Followers(ctx, fanID, starID, 50, 0); !errors.Is(err, db.ErrFollowListsPrivate) {
		t.Errorf("Followers of a private profile while pending: got %v, want ErrFollowListsPrivate", err)
	}

	accepted, err := store.Accept(ctx, starID, f.ID)
	if err != nil || accepted.Status != db.FollowStatusActive || accepted.AcceptedAt == nil {
		t.Fatalf("Accept: %+v, %v", accepted, err)
	}
	followers, total, err := store.Followers(ctx, fanID, starID, 50, 0)
	if err != nil || total != 1 || len(followers) != 1 || followers[0].ID != fanID {
		t.Fatalf("Followers: %+v total %d, %v", followers, total, err)
	}
	following, total, err := store.Following(ctx, fanID, fanID, 50, 0)
	if err != nil || total != 1 || len(following) != 1 || following[0].ID != starID || following[0].FollowerCount != 1 {
		t.Fatalf("Following: %+v total %d, %v", following, total, err)
	}

	if err := store.Unfollow(ctx, fanID, starID); err != nil {
		t.Fatalf("Unfollow: %v", err)
	}
	if _, total, err := store.Followers(ctx, starID, starID, 50, 0); err != nil || total != 0 {
		t.Errorf("Followers after Unfollow: total %d, %v", total, err)
	}
	if _, _, err := store.Followers(ctx, fanID, "00000000-0000-0000-0000-000000000000", 50, 0); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("Followers of an unknown profile: got %v, want pgx.ErrNoRows", err)
	}
}

func TestUserFollowStore_ApprovalOffAndDecline(t *testing.T) {
	ctx := context.Background()
	pool := testutil.Connect(t)
	store := db.NewUserFollowStore(pool)
	profiles, fanID := identityUser(t)
	_, expertID := identityUser(t)
	off := false
	if _, err := profiles.UpdateIdentity(ctx, expertID, db.IdentityUpdate{FollowApproval: &off}); err != nil {
		t.Fatal(err)
	}

	f, _, err := store.Follow(ctx, fanID, expertID)
	if err != nil || f.Status != db.FollowStatusActive || f.AcceptedAt == nil {
		t.Fatalf("Follow with approval off: %+v, %v", f, err)
	}
	if err := store.Decline(ctx, expertID, f.ID); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("Decline an active follow: got %v, want pgx.ErrNoRows", err)
	}

	// The fan's profile requires approval, so the expert's follow is a request.
	back, _, err := store.Follow(ctx, expertID, fanID)
	if err != nil || back.Status != db.FollowStatusPending {
		t.Fatalf("Follow back: %+v, %v", back, err)
	}
	if err := store.Decline(ctx, fanID, back.ID); err != nil {
		t.Fatalf("Decline: %v", err)
	}
	if reqs, err := store.IncomingRequests(ctx, fanID); err != nil || len(reqs) != 0 {
		t.Errorf("IncomingRequests after Decline: %+v, %v", reqs, err)
	}
}

func TestUserBlockStore_BlockSeversFollows(t *testing.T) {
	ctx := context.Background()
	pool := testutil.Connect(t)
	store := db.NewUserFollowStore(pool)
	_, aID := identityUser(t)
	_, bID := identityUser(t)
	if _, _, err := store.Follow(ctx, aID, bID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.Follow(ctx, bID, aID); err != nil {
		t.Fatal(err)
	}

	if err := db.NewUserBlockStore(pool).Block(ctx, aID, bID); err != nil {
		t.Fatalf("Block: %v", err)
	}
	var rows int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM user_follows WHERE follower_id IN ($1, $2) AND followee_id IN ($1, $2)`, aID, bID,
	).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 0 {
		t.Errorf("follows after Block: got %d, want 0", rows)
	}
	if _, _, err := store.Follow(ctx, bID, aID); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("Follow across a block: got %v, want pgx.ErrNoRows", err)
	}
}
