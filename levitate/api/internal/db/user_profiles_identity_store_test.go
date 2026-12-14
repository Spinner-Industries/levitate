package db_test

import (
	"context"
	"errors"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5"
)

func TestNormalizeHandle(t *testing.T) {
	for raw, want := range map[string]struct {
		handle string
		ok     bool
	}{
		"Lift_Queen":                      {"lift_queen", true},
		" @Coach9 ":                       {"coach9", true},
		"abc":                             {"abc", true},
		"ab":                              {"ab", false},
		"a.b.c":                           {"a.b.c", false},
		"has space":                       {"has space", false},
		"ünïcode":                         {"ünïcode", false},
		"":                                {"", false},
		"@@doubled":                       {"@doubled", false},
		"thirty_chars_exactly_123456789":  {"thirty_chars_exactly_123456789", true},
		"thirty_one_chars_is_too_long_xx": {"thirty_one_chars_is_too_long_xx", false},
	} {
		handle, ok := db.NormalizeHandle(raw)
		if handle != want.handle || ok != want.ok {
			t.Errorf("NormalizeHandle(%q) = %q, %v; want %q, %v", raw, handle, ok, want.handle, want.ok)
		}
	}
}

func identityUser(t *testing.T) (*db.UserProfileStore, string) {
	t.Helper()
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.UserWithProfile(t, pool, "user")
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })
	return db.NewUserProfileStore(pool), userID
}

func TestUserProfileStore_UpdateIdentity(t *testing.T) {
	ctx := context.Background()
	store, aliceID := identityUser(t)
	_, bobID := identityUser(t)

	handle := "store_alice"
	name := "Alice"
	visibility := "private"
	p, err := store.UpdateIdentity(ctx, aliceID, db.IdentityUpdate{Handle: &handle, DisplayName: &name, ActivityVisibility: &visibility})
	if err != nil {
		t.Fatalf("UpdateIdentity: %v", err)
	}
	if p.Handle == nil || *p.Handle != handle || p.DisplayName == nil || *p.DisplayName != name ||
		p.ActivityVisibility != "private" || !p.FollowApproval || p.Bio != nil {
		t.Errorf("UpdateIdentity result: %+v", p)
	}

	empty := ""
	off := false
	p, err = store.UpdateIdentity(ctx, aliceID, db.IdentityUpdate{DisplayName: &empty, FollowApproval: &off})
	if err != nil {
		t.Fatalf("UpdateIdentity clear: %v", err)
	}
	if p.DisplayName != nil || p.FollowApproval || p.Handle == nil || p.ActivityVisibility != "private" {
		t.Errorf("partial update: %+v", p)
	}

	// The index is on lower(handle), so a handle written in another case is
	// still taken.
	upper := "STORE_ALICE"
	if _, err := store.UpdateIdentity(ctx, bobID, db.IdentityUpdate{Handle: &upper}); !errors.Is(err, db.ErrHandleTaken) {
		t.Fatalf("UpdateIdentity taken handle: got %v, want ErrHandleTaken", err)
	}

	if _, err := store.UpdateIdentity(ctx, "00000000-0000-0000-0000-000000000000", db.IdentityUpdate{}); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("UpdateIdentity without a profile: got %v, want pgx.ErrNoRows", err)
	}
}

func TestUserProfileStore_PublicProfileAndSearchRespectBlocks(t *testing.T) {
	ctx := context.Background()
	store, viewerID := identityUser(t)
	_, targetID := identityUser(t)
	handle := "store_search_target"
	if _, err := store.UpdateIdentity(ctx, targetID, db.IdentityUpdate{Handle: &handle}); err != nil {
		t.Fatal(err)
	}

	if p, err := store.GetPublic(ctx, viewerID, targetID); err != nil || p.Handle == nil || *p.Handle != handle {
		t.Fatalf("GetPublic: %+v, %v", p, err)
	}
	results, err := store.SearchPublic(ctx, viewerID, "store_search", 20)
	if err != nil || len(results) != 1 || results[0].ID != targetID {
		t.Fatalf("SearchPublic: %+v, %v", results, err)
	}

	if err := db.NewUserBlockStore(testutil.Connect(t)).Block(ctx, targetID, viewerID); err != nil {
		t.Fatal(err)
	}
	if _, err := store.GetPublic(ctx, viewerID, targetID); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("GetPublic across a block: got %v, want pgx.ErrNoRows", err)
	}
	results, err = store.SearchPublic(ctx, viewerID, "store_search", 20)
	if err != nil || len(results) != 0 {
		t.Errorf("SearchPublic across a block: %+v, %v", results, err)
	}
}

func TestUserProfileStore_Avatar(t *testing.T) {
	ctx := context.Background()
	store, ownerID := identityUser(t)
	_, viewerID := identityUser(t)

	if _, err := store.GetAvatar(ctx, viewerID, ownerID); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("GetAvatar before upload: got %v, want pgx.ErrNoRows", err)
	}
	if err := store.SetAvatar(ctx, ownerID, "image/png", []byte("\x89PNG one")); err != nil {
		t.Fatalf("SetAvatar: %v", err)
	}
	first, err := store.GetAvatar(ctx, viewerID, ownerID)
	if err != nil || first.ContentType != "image/png" || string(first.Data) != "\x89PNG one" || first.ETag == "" {
		t.Fatalf("GetAvatar: %+v, %v", first, err)
	}
	if err := store.SetAvatar(ctx, ownerID, "image/png", []byte("\x89PNG two")); err != nil {
		t.Fatalf("SetAvatar replace: %v", err)
	}
	second, err := store.GetAvatar(ctx, viewerID, ownerID)
	if err != nil || second.ETag == first.ETag {
		t.Fatalf("replaced avatar ETag: %q (was %q), %v", second.ETag, first.ETag, err)
	}
	profile, err := store.Get(ctx, ownerID)
	if err != nil || profile.AvatarUpdatedAt == nil {
		t.Errorf("profile avatar_updated_at: %+v, %v", profile.AvatarUpdatedAt, err)
	}

	if err := store.DeleteAvatar(ctx, ownerID); err != nil {
		t.Fatalf("DeleteAvatar: %v", err)
	}
	if _, err := store.GetAvatar(ctx, viewerID, ownerID); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("GetAvatar after delete: got %v, want pgx.ErrNoRows", err)
	}
}
