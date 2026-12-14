package db_test

import (
	"context"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

func TestCoachMessageStore_SendListUnreadAndMarkRead(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "coach_messages", "coach_client_relationships", "user_profiles", "users")
	ctx := context.Background()
	coachID := testutil.UserWithProfile(t, pool, "user")
	clientID := testutil.UserWithProfile(t, pool, "user")
	var relationshipID string
	if err := pool.QueryRow(ctx,
		`INSERT INTO coach_client_relationships (coach_user_id, client_user_id, status, accepted_at)
		 VALUES ($1, $2, 'active', now()) RETURNING id`, coachID, clientID,
	).Scan(&relationshipID); err != nil {
		t.Fatalf("seed relationship: %v", err)
	}

	store := db.NewCoachMessageStore(pool)
	first, err := store.Send(ctx, relationshipID, coachID, "First")
	if err != nil {
		t.Fatalf("Send first: %v", err)
	}
	second, err := store.Send(ctx, relationshipID, clientID, "Second")
	if err != nil {
		t.Fatalf("Send second: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE coach_messages SET created_at = created_at - INTERVAL '1 minute' WHERE id = $1`, first.ID); err != nil {
		t.Fatalf("order first message: %v", err)
	}

	messages, unread, err := store.List(ctx, relationshipID, coachID, 1, 0)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(messages) != 1 || messages[0].ID != second.ID {
		t.Fatalf("newest page: got %+v, want %s", messages, second.ID)
	}
	if unread != 1 {
		t.Fatalf("unread: got %d, want 1", unread)
	}
	pageTwo, _, err := store.List(ctx, relationshipID, coachID, 1, 1)
	if err != nil {
		t.Fatalf("List page two: %v", err)
	}
	if len(pageTwo) != 1 || pageTwo[0].ID != first.ID {
		t.Fatalf("second page: got %+v, want %s", pageTwo, first.ID)
	}

	marked, err := store.MarkRead(ctx, relationshipID, coachID)
	if err != nil {
		t.Fatalf("MarkRead: %v", err)
	}
	if marked != 1 {
		t.Fatalf("marked: got %d, want 1", marked)
	}
	_, unread, err = store.List(ctx, relationshipID, coachID, 10, 0)
	if err != nil || unread != 0 {
		t.Fatalf("unread after mark: got %d, err=%v", unread, err)
	}
}

func TestCoachMessageStore_RejectsInactiveAndUnrelatedUsers(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "coach_messages", "coach_client_relationships", "user_profiles", "users")
	ctx := context.Background()
	coachID := testutil.UserWithProfile(t, pool, "user")
	clientID := testutil.UserWithProfile(t, pool, "user")
	otherID := testutil.UserWithProfile(t, pool, "user")
	var relationshipID string
	if err := pool.QueryRow(ctx,
		`INSERT INTO coach_client_relationships (coach_user_id, client_user_id, status)
		 VALUES ($1, $2, 'pending') RETURNING id`, coachID, clientID,
	).Scan(&relationshipID); err != nil {
		t.Fatalf("seed relationship: %v", err)
	}
	store := db.NewCoachMessageStore(pool)
	if _, err := store.Send(ctx, relationshipID, clientID, "Nope"); err == nil {
		t.Fatal("Send on pending relationship succeeded")
	}
	if _, _, err := store.List(ctx, relationshipID, otherID, 20, 0); err == nil {
		t.Fatal("List by unrelated user succeeded")
	}
	if _, err := store.MarkRead(ctx, relationshipID, otherID); err == nil {
		t.Fatal("MarkRead by unrelated user succeeded")
	}
}
