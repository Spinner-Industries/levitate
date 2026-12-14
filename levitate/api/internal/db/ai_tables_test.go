package db_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// TestAIConversations_InsertAndSelect verifies the ai_conversations table exists,
// accepts inserts with the expected defaults, and returns the stored messages.
func TestAIConversations_InsertAndSelect(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM ai_conversations WHERE user_id = $1`, userID)
		pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, userID)
	})

	var id string
	var messages []byte
	var createdAt, updatedAt time.Time

	err := pool.QueryRow(ctx, `
		INSERT INTO ai_conversations (user_id, messages)
		VALUES ($1, $2)
		RETURNING id, messages, created_at, updated_at`,
		userID, `[{"role":"user","content":"Hello"}]`,
	).Scan(&id, &messages, &createdAt, &updatedAt)
	if err != nil {
		t.Fatalf("insert ai_conversations: %v", err)
	}
	if id == "" {
		t.Fatal("expected non-empty id")
	}
	var parsed []map[string]string
	if err := json.Unmarshal(messages, &parsed); err != nil {
		t.Fatalf("unmarshal messages: %v", err)
	}
	if len(parsed) != 1 {
		t.Fatalf("messages: expected 1 element, got %d", len(parsed))
	}
	if parsed[0]["role"] != "user" {
		t.Errorf("messages[0].role: got %q, want %q", parsed[0]["role"], "user")
	}
	if parsed[0]["content"] != "Hello" {
		t.Errorf("messages[0].content: got %q, want %q", parsed[0]["content"], "Hello")
	}
	if createdAt.IsZero() {
		t.Error("created_at: expected non-zero")
	}
	if updatedAt.IsZero() {
		t.Error("updated_at: expected non-zero")
	}
}

// TestAIConversations_DefaultMessages verifies messages defaults to '[]' when omitted.
func TestAIConversations_DefaultMessages(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM ai_conversations WHERE user_id = $1`, userID)
		pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, userID)
	})

	var messages []byte
	err := pool.QueryRow(ctx, `
		INSERT INTO ai_conversations (user_id) VALUES ($1) RETURNING messages`,
		userID,
	).Scan(&messages)
	if err != nil {
		t.Fatalf("insert with default messages: %v", err)
	}
	if string(messages) != `[]` {
		t.Errorf("default messages: got %q, want %q", messages, `[]`)
	}
}

// TestAIPendingActions_InsertAndSelect verifies the ai_pending_actions table
// accepts inserts and that status defaults to 'pending'.
func TestAIPendingActions_InsertAndSelect(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM ai_pending_actions WHERE user_id = $1`, userID)
		pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, userID)
	})

	var id, status string
	var actionData []byte
	var createdAt, expiresAt time.Time

	err := pool.QueryRow(ctx, `
		INSERT INTO ai_pending_actions (user_id, action_type, action_data, description)
		VALUES ($1, $2, $3, $4)
		RETURNING id, status, action_data, created_at, expires_at`,
		userID, "create_workout", `{"name":"Push Day"}`, "Create a push day workout",
	).Scan(&id, &status, &actionData, &createdAt, &expiresAt)
	if err != nil {
		t.Fatalf("insert ai_pending_actions: %v", err)
	}
	if id == "" {
		t.Fatal("expected non-empty id")
	}
	if status != "pending" {
		t.Errorf("default status: got %q, want %q", status, "pending")
	}
	var parsedAction map[string]string
	if err := json.Unmarshal(actionData, &parsedAction); err != nil {
		t.Fatalf("unmarshal action_data: %v", err)
	}
	if parsedAction["name"] != "Push Day" {
		t.Errorf("action_data.name: got %q, want %q", parsedAction["name"], "Push Day")
	}
	if createdAt.IsZero() {
		t.Error("created_at: expected non-zero")
	}
	if expiresAt.IsZero() {
		t.Error("expires_at: expected non-zero")
	}
	// expires_at should be approximately 10 minutes after created_at.
	diff := expiresAt.Sub(createdAt)
	if diff < 9*time.Minute || diff > 11*time.Minute {
		t.Errorf("expires_at - created_at: got %v, want ~10m", diff)
	}
}

// TestAIPendingActions_MultiplePerUser verifies multiple pending actions per user
// are allowed (no UNIQUE constraint on user_id).
func TestAIPendingActions_MultiplePerUser(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM ai_pending_actions WHERE user_id = $1`, userID)
		pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, userID)
	})

	for _, actionType := range []string{"create_workout", "schedule_workout"} {
		if _, err := pool.Exec(ctx, `
			INSERT INTO ai_pending_actions (user_id, action_type, action_data, description)
			VALUES ($1, $2, $3, $4)`,
			userID, actionType, `{}`, "test action",
		); err != nil {
			t.Fatalf("insert %s: %v", actionType, err)
		}
	}

	var count int
	pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM ai_pending_actions WHERE user_id = $1`, userID,
	).Scan(&count)
	if count != 2 {
		t.Errorf("expected 2 pending actions, got %d", count)
	}
}

// TestAIPendingActions_IndexExists verifies the (user_id, status) index exists
// by checking the pg_indexes catalog.
func TestAIPendingActions_IndexExists(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()

	var exists bool
	err := pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM pg_indexes
			WHERE tablename = 'ai_pending_actions'
			AND indexname = 'ai_pending_actions_user_status_idx'
		)`).Scan(&exists)
	if err != nil {
		t.Fatalf("check index: %v", err)
	}
	if !exists {
		t.Error("expected index ai_pending_actions_user_status_idx to exist")
	}
}
