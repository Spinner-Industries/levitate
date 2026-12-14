package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

func TestUserBlocks_BlockRemovesRelationshipSurvivesArchivalAndPreventsInvites(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_blocks", "coach_profiles", "coach_client_relationships", "user_entitlements", "user_profiles", "users")
	ctx := context.Background()

	n := time.Now().UnixNano()
	coachEmail := fmt.Sprintf("block-coach-%d@example.com", n)
	clientEmail := fmt.Sprintf("block-client-%d@example.com", n)
	coachID := userWithEmail(t, pool, coachEmail)
	clientID := userWithEmail(t, pool, clientEmail)
	seedActiveCCR(t, pool, coachID, clientID)

	clientToken := testutil.SignedToken(t, clientID, testSecret)
	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/user-blocks", clientToken,
		fmt.Sprintf(`{"blocked_user_id":%q}`, coachID))
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("POST /user-blocks: got %d, want 204", resp.StatusCode)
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
		t.Fatalf("age relationship: %v", err)
	}
	if _, err := db.NewCoachClientRelationshipStore(pool).ArchiveTerminalRelationships(ctx); err != nil {
		t.Fatalf("archive relationship: %v", err)
	}

	var blockCount int
	if err := pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM user_blocks WHERE blocker_user_id = $1 AND blocked_user_id = $2`,
		clientID, coachID,
	).Scan(&blockCount); err != nil {
		t.Fatalf("count blocks: %v", err)
	}
	if blockCount != 1 {
		t.Fatalf("durable block count: got %d, want 1", blockCount)
	}

	// Neither can ask the other to connect, whichever of them is the listed coach.
	for _, id := range []string{coachID, clientID} {
		if _, err := pool.Exec(ctx,
			`INSERT INTO coach_profiles (id, is_listed, approved_at, approved_by) VALUES ($1, true, now(), $1)`, id,
		); err != nil {
			t.Fatalf("seed coach profile: %v", err)
		}
	}
	coachToken := testutil.SignedToken(t, coachID, testSecret)
	forward := doRequest(t, "POST", srv.URL+"/levitate/v1/marketplace/coaches/"+coachID+"/connect", clientToken, `{}`)
	defer forward.Body.Close()
	if forward.StatusCode != http.StatusConflict {
		t.Fatalf("blocked client-to-coach request: got %d, want 409", forward.StatusCode)
	}

	reverse := doRequest(t, "POST", srv.URL+"/levitate/v1/marketplace/coaches/"+clientID+"/connect", coachToken, `{}`)
	defer reverse.Body.Close()
	if reverse.StatusCode != http.StatusConflict {
		t.Fatalf("blocked request the other way: got %d, want 409", reverse.StatusCode)
	}
}

func TestUserBlocks_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/user-blocks", "",
		`{"blocked_user_id":"00000000-0000-0000-0000-000000000001"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("POST /user-blocks without token: got %d, want 401", resp.StatusCode)
	}
}

func TestUserBlocks_RejectsSelfBlock(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_blocks", "user_profiles", "users")

	userID := testutil.UserWithProfile(t, pool, "user")
	token := testutil.SignedToken(t, userID, testSecret)
	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/user-blocks", token,
		fmt.Sprintf(`{"blocked_user_id":%q}`, userID))
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("POST /user-blocks self-block: got %d, want 400", resp.StatusCode)
	}
}

func TestUserBlocks_ListAndUnblock(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_blocks", "user_follows", "user_profiles", "users")

	userID := testutil.UserWithProfile(t, pool, "user")
	blockedID := testutil.UserWithProfile(t, pool, "user")
	token := testutil.SignedToken(t, userID, testSecret)

	block := doRequest(t, "POST", srv.URL+"/levitate/v1/user-blocks", token,
		fmt.Sprintf(`{"blocked_user_id":%q}`, blockedID))
	block.Body.Close()
	if block.StatusCode != http.StatusNoContent {
		t.Fatalf("POST /user-blocks: got %d, want 204", block.StatusCode)
	}

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/user-blocks", token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /user-blocks: got %d, want 200", resp.StatusCode)
	}
	var list []db.BlockedUser
	if err := json.NewDecoder(resp.Body).Decode(&list); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(list) != 1 || list[0].User.ID != blockedID {
		t.Fatalf("GET /user-blocks: got %+v, want the blocked user", list)
	}

	// The blocked profile is hidden until the block is removed.
	hidden := doRequest(t, "GET", srv.URL+"/levitate/v1/users/"+blockedID, token, "")
	hidden.Body.Close()
	if hidden.StatusCode != http.StatusNotFound {
		t.Fatalf("GET blocked profile: got %d, want 404", hidden.StatusCode)
	}

	del := doRequest(t, "DELETE", srv.URL+"/levitate/v1/user-blocks/"+blockedID, token, "")
	del.Body.Close()
	if del.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE /user-blocks/{id}: got %d, want 204", del.StatusCode)
	}

	visible := doRequest(t, "GET", srv.URL+"/levitate/v1/users/"+blockedID, token, "")
	visible.Body.Close()
	if visible.StatusCode != http.StatusOK {
		t.Fatalf("GET unblocked profile: got %d, want 200", visible.StatusCode)
	}

	empty := doRequest(t, "GET", srv.URL+"/levitate/v1/user-blocks", token, "")
	defer empty.Body.Close()
	var after []db.BlockedUser
	if err := json.NewDecoder(empty.Body).Decode(&after); err != nil {
		t.Fatalf("decode empty list: %v", err)
	}
	if after == nil || len(after) != 0 {
		t.Fatalf("GET /user-blocks after unblock: got %+v, want []", after)
	}
}

func TestUserBlocks_UnblockNotFound(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_blocks", "user_profiles", "users")

	userID := testutil.UserWithProfile(t, pool, "user")
	otherID := testutil.UserWithProfile(t, pool, "user")
	token := testutil.SignedToken(t, userID, testSecret)

	for _, id := range []string{otherID, "not-a-uuid"} {
		resp := doRequest(t, "DELETE", srv.URL+"/levitate/v1/user-blocks/"+id, token, "")
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("DELETE /user-blocks/%s with no block: got %d, want 404", id, resp.StatusCode)
		}
	}
}

func TestUserBlocks_ListAndUnblockUnauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	list := doRequest(t, "GET", srv.URL+"/levitate/v1/user-blocks", "", "")
	list.Body.Close()
	if list.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /user-blocks without token: got %d, want 401", list.StatusCode)
	}
	del := doRequest(t, "DELETE", srv.URL+"/levitate/v1/user-blocks/00000000-0000-0000-0000-000000000001", "", "")
	del.Body.Close()
	if del.StatusCode != http.StatusUnauthorized {
		t.Fatalf("DELETE /user-blocks/{id} without token: got %d, want 401", del.StatusCode)
	}
}
