package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5/pgxpool"
)

// userWithEmail inserts a users row and a user_profiles row with the given
// email address. Returns the user UUID.
func userWithEmail(t *testing.T, pool *pgxpool.Pool, email string) string {
	t.Helper()
	ctx := context.Background()
	var id string
	if err := pool.QueryRow(ctx,
		`INSERT INTO users (email, password_hash) VALUES ($1, $2) RETURNING id`,
		email, "$2a$10$fakehashfortestingonly",
	).Scan(&id); err != nil {
		t.Fatalf("userWithEmail: insert user: %v", err)
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO user_profiles (id, name, email) VALUES ($1, $2, $3)`,
		id, "Test User", email,
	); err != nil {
		t.Fatalf("userWithEmail: insert profile: %v", err)
	}
	return id
}

// seedActiveCCR directly inserts an active coach-client relationship row.
func seedActiveCCR(t *testing.T, pool *pgxpool.Pool, coachUserID, clientUserID string) {
	t.Helper()
	_, err := pool.Exec(context.Background(),
		`INSERT INTO coach_client_relationships (coach_user_id, client_user_id, status, accepted_at)
		 VALUES ($1, $2, 'active', now())`,
		coachUserID, clientUserID,
	)
	if err != nil {
		t.Fatalf("seedActiveCCR: %v", err)
	}
}

// seedPendingCCR directly inserts a pending coach-client relationship row.
func seedPendingCCR(t *testing.T, pool *pgxpool.Pool, coachUserID, clientUserID string) string {
	t.Helper()
	var id string
	err := pool.QueryRow(context.Background(),
		`INSERT INTO coach_client_relationships (coach_user_id, client_user_id, status)
		 VALUES ($1, $2, 'pending') RETURNING id`,
		coachUserID, clientUserID,
	).Scan(&id)
	if err != nil {
		t.Fatalf("seedPendingCCR: %v", err)
	}
	return id
}

// ─── List ─────────────────────────────────────────────────────────────────────

func TestCCR_List_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/coach-client-relationships", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /coach-client-relationships (no token): got %d, want 401", resp.StatusCode)
	}
}

// A client asks a listed coach to connect. Accepting is the coach's, which
// the free app does not do, so the request stays pending.
func TestCCR_ClientRequestsApprovedCoachAndStaysPending(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "coach_profiles", "coach_client_relationships", "user_entitlements", "user_profiles", "users")

	coachID := testutil.UserWithProfile(t, pool, "user")
	clientID := testutil.UserWithProfile(t, pool, "user")
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO coach_profiles (id, is_listed, approved_at, approved_by) VALUES ($1, true, now(), $1)`, coachID); err != nil {
		t.Fatalf("seed coach profile: %v", err)
	}

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/marketplace/coaches/"+coachID+"/connect",
		testutil.SignedToken(t, clientID, testSecret), `{}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST coach connect: got %d, want 201", resp.StatusCode)
	}
	var created map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&created); err != nil {
		t.Fatalf("decode connect response: %v", err)
	}
	if created["status"] != "pending" || created["initiated_by"] != clientID {
		t.Fatalf("created relationship: %+v", created)
	}

	selfAccept := doRequest(t, "PUT", srv.URL+"/levitate/v1/coach-client-relationships/"+created["id"].(string),
		testutil.SignedToken(t, clientID, testSecret), `{"status":"active"}`)
	selfAccept.Body.Close()
	if selfAccept.StatusCode != http.StatusNotFound {
		t.Fatalf("client self-accept: got %d, want 404", selfAccept.StatusCode)
	}

	accept := doRequest(t, "PUT", srv.URL+"/levitate/v1/coach-client-relationships/"+created["id"].(string),
		testutil.SignedToken(t, coachID, testSecret), `{"status":"active"}`)
	accept.Body.Close()
	if accept.StatusCode != http.StatusNotFound {
		t.Fatalf("coach accept: got %d, want 404", accept.StatusCode)
	}
	var status string
	if err := pool.QueryRow(context.Background(),
		`SELECT status FROM coach_client_relationships WHERE id = $1`, created["id"],
	).Scan(&status); err != nil {
		t.Fatalf("read status: %v", err)
	}
	if status != "pending" {
		t.Errorf("status: got %q, want pending", status)
	}
}

func TestCCR_ClientRequest_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/marketplace/coaches/00000000-0000-0000-0000-000000000000/connect", "", `{}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("POST coach connect without token: got %d, want 401", resp.StatusCode)
	}
}

func TestCCR_ClientRequest_UnapprovedCoachNotFound(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "coach_profiles", "coach_client_relationships", "user_profiles", "users")
	coachID := testutil.UserWithProfile(t, pool, "user")
	clientID := testutil.UserWithProfile(t, pool, "user")
	if _, err := pool.Exec(context.Background(), `INSERT INTO coach_profiles (id, is_listed) VALUES ($1, true)`, coachID); err != nil {
		t.Fatalf("seed coach profile: %v", err)
	}
	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/marketplace/coaches/"+coachID+"/connect",
		testutil.SignedToken(t, clientID, testSecret), `{}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("POST unapproved coach connect: got %d, want 404", resp.StatusCode)
	}
}

func TestCCR_List_Empty(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "coach_client_relationships", "user_profiles", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/coach-client-relationships", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /coach-client-relationships: got %d, want 200", resp.StatusCode)
	}
	var items []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&items); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(items) != 0 {
		t.Errorf("expected empty list for new user, got %d items", len(items))
	}
}

func TestCCR_List_ReturnsBothRoles(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "coach_client_relationships", "user_profiles", "users")

	userID := testutil.UserWithProfile(t, pool, "user")
	token := testutil.SignedToken(t, userID, testSecret)
	// userID coaches one person and is coached by another; relationships from
	// before coaching left the free app can have either shape.
	seedActiveCCR(t, pool, userID, testutil.UserWithProfile(t, pool, "user"))
	seedActiveCCR(t, pool, testutil.UserWithProfile(t, pool, "user"), userID)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/coach-client-relationships", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /coach-client-relationships: got %d, want 200", resp.StatusCode)
	}
	var items []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&items); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(items) != 2 {
		t.Errorf("expected 2 relationships for user in both roles, got %d", len(items))
	}

	// unrelated user sees nothing
	thirdID := testutil.User(t, pool)
	thirdToken := testutil.SignedToken(t, thirdID, testSecret)
	resp2 := doRequest(t, "GET", srv.URL+"/levitate/v1/coach-client-relationships", thirdToken, "")
	defer resp2.Body.Close()
	var items2 []map[string]any
	json.NewDecoder(resp2.Body).Decode(&items2)
	if len(items2) != 0 {
		t.Errorf("unrelated user should see 0 relationships, got %d", len(items2))
	}
}

// ─── Update ───────────────────────────────────────────────────────────────────

func TestCCR_Update_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/coach-client-relationships/00000000-0000-0000-0000-000000000000",
		"", `{"status":"active"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("PUT /coach-client-relationships/{id} (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestCCR_Update_Accept(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "coach_client_relationships", "user_profiles", "users")

	n := time.Now().UnixNano()
	clientEmail := fmt.Sprintf("client-%d@example.com", n)

	coachID := testutil.UserWithProfile(t, pool, "basic")
	clientID := userWithEmail(t, pool, clientEmail)
	clientToken := testutil.SignedToken(t, clientID, testSecret)

	id := seedPendingCCR(t, pool, coachID, clientID)

	r2 := doRequest(t, "PUT", srv.URL+"/levitate/v1/coach-client-relationships/"+id, clientToken,
		`{"status":"active"}`)
	defer r2.Body.Close()

	if r2.StatusCode != http.StatusOK {
		t.Fatalf("accept: got %d, want 200", r2.StatusCode)
	}
	var updated map[string]any
	if err := json.NewDecoder(r2.Body).Decode(&updated); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if updated["id"] != id {
		t.Errorf("id: got %v, want %s", updated["id"], id)
	}
	if updated["status"] != "active" {
		t.Errorf("status: got %v, want active", updated["status"])
	}
}

func TestCCR_Update_Accept_BlockedUser(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_blocks", "coach_client_relationships", "user_entitlements", "user_profiles", "users")

	n := time.Now().UnixNano()
	coachID := userWithEmail(t, pool, fmt.Sprintf("coach-blocked-%d@example.com", n))
	clientID := userWithEmail(t, pool, fmt.Sprintf("client-blocked-%d@example.com", n))
	ccrID := seedPendingCCR(t, pool, coachID, clientID)
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO user_blocks (blocker_user_id, blocked_user_id) VALUES ($1, $2)`,
		clientID, coachID,
	); err != nil {
		t.Fatalf("seed user block: %v", err)
	}

	resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/coach-client-relationships/"+ccrID,
		testutil.SignedToken(t, clientID, testSecret), `{"status":"active"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("blocked relationship acceptance: got %d, want 409", resp.StatusCode)
	}
}

func TestCCR_Update_Accept_RejectsObjectionableRelationshipContent(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "workouts", "coach_client_relationships", "user_entitlements", "user_profiles", "users")
	n := time.Now().UnixNano()
	coachID := userWithEmail(t, pool, fmt.Sprintf("coach-ugc-%d@example.com", n))
	clientID := userWithEmail(t, pool, fmt.Sprintf("client-ugc-%d@example.com", n))
	ccrID := seedPendingCCR(t, pool, coachID, clientID)
	if _, err := pool.Exec(context.Background(), `INSERT INTO workouts (name, created_by) VALUES ('objectionable workout', $1)`, coachID); err != nil {
		t.Fatalf("seed workout: %v", err)
	}

	resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/coach-client-relationships/"+ccrID,
		testutil.SignedToken(t, clientID, testSecret), `{"status":"active"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("objectionable relationship content: got %d, want 422", resp.StatusCode)
	}
}

func TestCCR_Update_Decline(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "coach_client_relationships", "user_profiles", "users")

	n := time.Now().UnixNano()
	clientEmail := fmt.Sprintf("client-%d@example.com", n)

	coachID := testutil.UserWithProfile(t, pool, "basic")
	clientID := userWithEmail(t, pool, clientEmail)
	clientToken := testutil.SignedToken(t, clientID, testSecret)

	id := seedPendingCCR(t, pool, coachID, clientID)

	r2 := doRequest(t, "PUT", srv.URL+"/levitate/v1/coach-client-relationships/"+id, clientToken,
		`{"status":"declined"}`)
	defer r2.Body.Close()

	if r2.StatusCode != http.StatusOK {
		t.Fatalf("decline: got %d, want 200", r2.StatusCode)
	}
	var updated map[string]any
	json.NewDecoder(r2.Body).Decode(&updated)
	if updated["status"] != "declined" {
		t.Errorf("status: got %v, want declined", updated["status"])
	}
}

// Once the coach removes the relationship, the client cannot PUT it
// back to active (or declined) and so cannot reopen the coach's access.
func TestCCR_Update_CannotReopenRemovedRelationship(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "coach_client_relationships", "user_profiles", "users")

	n := time.Now().UnixNano()
	clientEmail := fmt.Sprintf("client-%d@example.com", n)

	coachID := testutil.UserWithProfile(t, pool, "basic")
	coachToken := testutil.SignedToken(t, coachID, testSecret)
	clientID := userWithEmail(t, pool, clientEmail)
	clientToken := testutil.SignedToken(t, clientID, testSecret)

	id := seedPendingCCR(t, pool, coachID, clientID)
	url := srv.URL + "/levitate/v1/coach-client-relationships/" + id

	r2 := doRequest(t, "PUT", url, clientToken, `{"status":"active"}`)
	defer r2.Body.Close()
	if r2.StatusCode != http.StatusOK {
		t.Fatalf("accept: got %d, want 200", r2.StatusCode)
	}

	r3 := doRequest(t, "PUT", url, clientToken, `{"status":"declined"}`)
	defer r3.Body.Close()
	if r3.StatusCode != http.StatusNotFound {
		t.Fatalf("decline active: got %d, want 404", r3.StatusCode)
	}

	r4 := doRequest(t, "PUT", url, coachToken, `{"status":"removed"}`)
	defer r4.Body.Close()
	if r4.StatusCode != http.StatusOK {
		t.Fatalf("remove: got %d, want 200", r4.StatusCode)
	}

	r5 := doRequest(t, "PUT", url, clientToken, `{"status":"active"}`)
	defer r5.Body.Close()
	if r5.StatusCode != http.StatusNotFound {
		t.Fatalf("re-accept removed: got %d, want 404", r5.StatusCode)
	}

	var status string
	if err := pool.QueryRow(context.Background(),
		`SELECT status FROM coach_client_relationships WHERE id = $1`, id,
	).Scan(&status); err != nil {
		t.Fatalf("read status: %v", err)
	}
	if status != "removed" {
		t.Errorf("status: got %q, want removed", status)
	}
}

func TestCCR_Update_InvalidStatus(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "coach_client_relationships", "user_profiles", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/coach-client-relationships/00000000-0000-0000-0000-000000000000",
		token, `{"status":"bogus"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("PUT invalid status: got %d, want 400", resp.StatusCode)
	}
}

func TestCCR_Update_WrongUser(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "coach_client_relationships", "user_profiles", "users")

	n := time.Now().UnixNano()
	clientEmail := fmt.Sprintf("client-%d@example.com", n)

	coachID := testutil.UserWithProfile(t, pool, "basic")
	clientID := userWithEmail(t, pool, clientEmail)

	id := seedPendingCCR(t, pool, coachID, clientID)

	thirdID := testutil.User(t, pool)
	thirdToken := testutil.SignedToken(t, thirdID, testSecret)

	r2 := doRequest(t, "PUT", srv.URL+"/levitate/v1/coach-client-relationships/"+id, thirdToken,
		`{"status":"active"}`)
	defer r2.Body.Close()

	if r2.StatusCode != http.StatusNotFound {
		t.Fatalf("PUT by unrelated user: got %d, want 404", r2.StatusCode)
	}
}

// ─── Capacity enforcement ─────────────────────────────────────────────────────

func TestCCR_Update_Accept_CoachWithoutEntitlement(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "coach_client_relationships", "user_entitlements", "user_profiles", "users")

	n := time.Now().UnixNano()
	coachID := userWithEmail(t, pool, fmt.Sprintf("coach-%d@example.com", n))
	clientID := userWithEmail(t, pool, fmt.Sprintf("client-%d@example.com", n))
	ccrID := seedPendingCCR(t, pool, coachID, clientID)
	clientToken := testutil.SignedToken(t, clientID, testSecret)

	resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/coach-client-relationships/"+ccrID,
		clientToken, `{"status":"active"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT active (coach without entitlement): got %d, want 200", resp.StatusCode)
	}
}

func TestCCR_Update_Accept_CoachAtCapacity(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "coach_client_relationships", "user_profiles", "users")

	n := time.Now().UnixNano()
	coachID := userWithEmail(t, pool, fmt.Sprintf("coach-%d@example.com", n))

	// Seed 25 active clients to fill capacity.
	for i := 0; i < 25; i++ {
		clientID := userWithEmail(t, pool, fmt.Sprintf("active-client%d-%d@example.com", i, n))
		seedActiveCCR(t, pool, coachID, clientID)
	}

	// Seed a pending invite for a 26th client (bypassing the HTTP Create which would also block).
	pendingClientID := userWithEmail(t, pool, fmt.Sprintf("pending-client-%d@example.com", n))
	ccrID := seedPendingCCR(t, pool, coachID, pendingClientID)
	pendingToken := testutil.SignedToken(t, pendingClientID, testSecret)

	// 26th client tries to accept → coach is at capacity → 409.
	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/coach-client-relationships/"+ccrID,
		pendingToken, `{"status":"active"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("PUT active (coach at capacity): got %d, want 409", resp.StatusCode)
	}
}

func TestCCR_List_ExcludesExpiredPending(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "coach_client_relationships", "user_profiles", "users")

	n := time.Now().UnixNano()
	coachID := userWithEmail(t, pool, fmt.Sprintf("coach-%d@example.com", n))
	coachToken := testutil.SignedToken(t, coachID, testSecret)
	clientEmail := fmt.Sprintf("client-%d@example.com", n)
	clientID := userWithEmail(t, pool, clientEmail)

	ccrID := seedPendingCCR(t, pool, coachID, clientID)

	// Wind back invited_at so expires_at (invited_at + 30 days) is in the past.
	_, err := pool.Exec(context.Background(),
		`UPDATE coach_client_relationships SET invited_at = NOW() - INTERVAL '31 days' WHERE id = $1`,
		ccrID,
	)
	if err != nil {
		t.Fatalf("update invited_at: %v", err)
	}

	// List should return 0 items — expired pending is excluded.
	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/coach-client-relationships", coachToken, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /coach-client-relationships: got %d, want 200", resp.StatusCode)
	}
	var items []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&items); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(items) != 0 {
		t.Errorf("expected expired pending to be excluded, got %d items", len(items))
	}
}

func TestCCR_Update_Accept_ExpiredInvite(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "coach_client_relationships", "user_profiles", "users")

	n := time.Now().UnixNano()
	coachID := userWithEmail(t, pool, fmt.Sprintf("coach-%d@example.com", n))
	clientEmail := fmt.Sprintf("client-%d@example.com", n)
	clientID := userWithEmail(t, pool, clientEmail)
	clientToken := testutil.SignedToken(t, clientID, testSecret)

	ccrID := seedPendingCCR(t, pool, coachID, clientID)

	// Expire the invite.
	_, err := pool.Exec(context.Background(),
		`UPDATE coach_client_relationships SET invited_at = NOW() - INTERVAL '31 days' WHERE id = $1`,
		ccrID,
	)
	if err != nil {
		t.Fatalf("expire invite: %v", err)
	}

	// Client tries to accept expired invite → should be blocked.
	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/coach-client-relationships/"+ccrID,
		clientToken, `{"status":"active"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound && resp.StatusCode != http.StatusConflict {
		t.Fatalf("accept expired invite: got %d, want 404 or 409", resp.StatusCode)
	}
}

// ─── Non-parties always get 404 from PUT ─────────────────────────────────────

func TestCCR_Update_Accept_NonPartyAlwaysNotFound(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	cases := []struct {
		name  string
		setup func(t *testing.T, coachID, clientID, ccrID string)
	}{
		{"expired invite", func(t *testing.T, _, _, ccrID string) {
			if _, err := pool.Exec(context.Background(),
				`UPDATE coach_client_relationships SET invited_at = NOW() - INTERVAL '31 days' WHERE id = $1`,
				ccrID); err != nil {
				t.Fatalf("expire invite: %v", err)
			}
		}},
		{"coach at capacity", func(t *testing.T, coachID, _, _ string) {
			n := time.Now().UnixNano()
			for i := 0; i < 25; i++ {
				seedActiveCCR(t, pool, coachID, userWithEmail(t, pool, fmt.Sprintf("active%d-%d@example.com", i, n)))
			}
		}},
		{"suspended client", func(t *testing.T, _, clientID, _ string) {
			if _, err := pool.Exec(context.Background(),
				`UPDATE user_profiles SET suspended_at = now() WHERE id = $1`, clientID); err != nil {
				t.Fatalf("suspend client: %v", err)
			}
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			testutil.Truncate(t, pool, "coach_client_relationships", "user_entitlements", "user_profiles", "users")

			n := time.Now().UnixNano()
			coachID := userWithEmail(t, pool, fmt.Sprintf("coach-%d@example.com", n))
			clientID := userWithEmail(t, pool, fmt.Sprintf("client-%d@example.com", n))
			ccrID := seedPendingCCR(t, pool, coachID, clientID)
			tc.setup(t, coachID, clientID, ccrID)

			thirdID := userWithEmail(t, pool, fmt.Sprintf("third-%d@example.com", n))
			thirdToken := testutil.SignedToken(t, thirdID, testSecret)

			resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/coach-client-relationships/"+ccrID,
				thirdToken, `{"status":"active"}`)
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusNotFound {
				t.Fatalf("PUT active by non-party (%s): got %d, want 404", tc.name, resp.StatusCode)
			}
		})
	}
}

func TestCCR_Update_Accept_MalformedIDIsNotFound(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "coach_client_relationships", "user_profiles", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/coach-client-relationships/not-a-uuid",
		token, `{"status":"active"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("PUT active malformed id: got %d, want 404", resp.StatusCode)
	}
}

// ─── Having a coach stays, being one leaves ──────────────────────────────

// A client whose coach assigned a workout before coaching left the free app still has the coach,
// the workout on their calendar and in reach, and their end of the thread.
func TestCCR_ClientKeepsCoachAssignedWorkoutAndThread(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "coach_messages", "scheduled_workouts", "workouts", "coach_client_relationships", "user_profiles", "users")
	ctx := context.Background()

	coachID := testutil.UserWithProfile(t, pool, "user")
	clientID := testutil.UserWithProfile(t, pool, "user")
	if _, err := pool.Exec(ctx, `UPDATE user_profiles SET name = 'Casey Coach' WHERE id = $1`, coachID); err != nil {
		t.Fatalf("name coach: %v", err)
	}
	var relationshipID, workoutID string
	if err := pool.QueryRow(ctx,
		`INSERT INTO coach_client_relationships (coach_user_id, client_user_id, initiated_by, status, accepted_at)
		 VALUES ($1, $2, $1, 'active', now()) RETURNING id`, coachID, clientID,
	).Scan(&relationshipID); err != nil {
		t.Fatalf("seed relationship: %v", err)
	}
	if err := pool.QueryRow(ctx,
		`INSERT INTO workouts (name, created_by) VALUES ('Assigned Push', $1) RETURNING id`, coachID,
	).Scan(&workoutID); err != nil {
		t.Fatalf("seed workout: %v", err)
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO scheduled_workouts (user_id, workout_id, date) VALUES ($1, $2, CURRENT_DATE + 1)`, clientID, workoutID,
	); err != nil {
		t.Fatalf("seed assignment: %v", err)
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO coach_messages (relationship_id, sender_id, body) VALUES ($1, $2, 'Welcome aboard')`, relationshipID, coachID,
	); err != nil {
		t.Fatalf("seed message: %v", err)
	}
	clientToken := testutil.SignedToken(t, clientID, testSecret)
	base := srv.URL + "/levitate/v1"

	relResp := doRequest(t, "GET", base+"/coach-client-relationships", clientToken, "")
	defer relResp.Body.Close()
	var relationships []map[string]any
	if err := json.NewDecoder(relResp.Body).Decode(&relationships); err != nil {
		t.Fatalf("decode relationships: %v", err)
	}
	if relResp.StatusCode != http.StatusOK || len(relationships) != 1 ||
		relationships[0]["coach_user_id"] != coachID || relationships[0]["status"] != "active" {
		t.Fatalf("client's coach: got %d %+v", relResp.StatusCode, relationships)
	}

	schedResp := doRequest(t, "GET", base+"/scheduled-workouts", clientToken, "")
	defer schedResp.Body.Close()
	var scheduled []map[string]any
	if err := json.NewDecoder(schedResp.Body).Decode(&scheduled); err != nil {
		t.Fatalf("decode schedule: %v", err)
	}
	if schedResp.StatusCode != http.StatusOK || len(scheduled) != 1 || scheduled[0]["workout_id"] != workoutID ||
		scheduled[0]["assigned_by_coach"] != true || scheduled[0]["coach_name"] != "Casey Coach" ||
		scheduled[0]["coach_client_relationship_id"] != relationshipID {
		t.Fatalf("assigned workout on the schedule: got %d %+v", schedResp.StatusCode, scheduled)
	}

	workoutResp := doRequest(t, "GET", base+"/my-workouts/"+workoutID, clientToken, "")
	workoutResp.Body.Close()
	if workoutResp.StatusCode != http.StatusOK {
		t.Fatalf("GET assigned workout: got %d, want 200", workoutResp.StatusCode)
	}

	thread := base + "/coach-client-relationships/" + relationshipID + "/messages"
	listResp := doRequest(t, "GET", thread, clientToken, "")
	defer listResp.Body.Close()
	var page struct {
		Messages    []map[string]any `json:"messages"`
		UnreadCount int              `json:"unread_count"`
	}
	if err := json.NewDecoder(listResp.Body).Decode(&page); err != nil {
		t.Fatalf("decode thread: %v", err)
	}
	if listResp.StatusCode != http.StatusOK || len(page.Messages) != 1 || page.Messages[0]["body"] != "Welcome aboard" || page.UnreadCount != 1 {
		t.Fatalf("client's thread: got %d %+v", listResp.StatusCode, page)
	}
	sendResp := doRequest(t, "POST", thread, clientToken, `{"body":"Thanks!"}`)
	sendResp.Body.Close()
	if sendResp.StatusCode != http.StatusCreated {
		t.Fatalf("client sends a message: got %d, want 201", sendResp.StatusCode)
	}
}

// No user can do what only a coach did: invite a client, delete a
// relationship, accept a client's request, or read or write a client's
// calendar, logs and programs.
func TestCCR_NoUserCanActAsCoach(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "scheduled_workouts", "progression_enrollments", "progressions", "workout_logs", "workouts",
		"coach_profiles", "coach_client_relationships", "user_profiles", "users")
	ctx := context.Background()

	n := time.Now().UnixNano()
	coachID := testutil.UserWithProfile(t, pool, "user")
	clientID := userWithEmail(t, pool, fmt.Sprintf("client-%d@example.com", n))
	invitedEmail := fmt.Sprintf("invited-%d@example.com", n)
	userWithEmail(t, pool, invitedEmail)
	requesterID := testutil.UserWithProfile(t, pool, "user")
	seedActiveCCR(t, pool, coachID, clientID)
	var activeID, requestID, workoutID, progressionID, enrollmentID string
	if err := pool.QueryRow(ctx,
		`SELECT id FROM coach_client_relationships WHERE coach_user_id = $1 AND client_user_id = $2`, coachID, clientID,
	).Scan(&activeID); err != nil {
		t.Fatalf("read relationship: %v", err)
	}
	if err := pool.QueryRow(ctx,
		`INSERT INTO coach_client_relationships (coach_user_id, client_user_id, initiated_by)
		 VALUES ($1, $2, $2) RETURNING id`, coachID, requesterID,
	).Scan(&requestID); err != nil {
		t.Fatalf("seed client request: %v", err)
	}
	if err := pool.QueryRow(ctx,
		`INSERT INTO workouts (name, created_by) VALUES ('Coach plan', $1) RETURNING id`, coachID,
	).Scan(&workoutID); err != nil {
		t.Fatalf("seed workout: %v", err)
	}
	if err := pool.QueryRow(ctx,
		`INSERT INTO progressions (name, created_by, structure) VALUES ('Coach block', $1, '{}') RETURNING id`, coachID,
	).Scan(&progressionID); err != nil {
		t.Fatalf("seed progression: %v", err)
	}
	if err := pool.QueryRow(ctx,
		`INSERT INTO progression_enrollments (user_id, progression_id, start_date) VALUES ($1, $2, CURRENT_DATE) RETURNING id`,
		clientID, progressionID,
	).Scan(&enrollmentID); err != nil {
		t.Fatalf("seed enrollment: %v", err)
	}
	coachToken := testutil.SignedToken(t, coachID, testSecret)
	base := srv.URL + "/levitate/v1"
	client := "/clients/" + clientID

	for _, c := range []struct{ method, path, body string }{
		{"POST", "/coach-client-relationships", fmt.Sprintf(`{"client_email":%q}`, invitedEmail)},
		{"DELETE", "/coach-client-relationships/" + activeID, ""},
		{"GET", client + "/scheduled-workouts", ""},
		{"POST", client + "/scheduled-workouts", fmt.Sprintf(`{"workout_id":%q,"date":"2026-12-20"}`, workoutID)},
		{"GET", client + "/workout-logs", ""},
		{"GET", client + "/workout-logs/" + zeroID, ""},
		{"GET", client + "/progression-enrollments", ""},
		{"POST", client + "/progression-enrollments", fmt.Sprintf(`{"progression_id":%q,"start_date":"2026-12-20"}`, progressionID)},
		{"POST", client + "/progression-enrollments/" + enrollmentID + "/schedule-week", `{"week_number":1,"assignments":[]}`},
	} {
		resp := doRequest(t, c.method, base+c.path, coachToken, c.body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound && resp.StatusCode != http.StatusMethodNotAllowed {
			t.Errorf("%s %s: got %d, want 404 or 405", c.method, c.path, resp.StatusCode)
		}
	}

	accept := doRequest(t, "PUT", base+"/coach-client-relationships/"+requestID, coachToken, `{"status":"active"}`)
	accept.Body.Close()
	if accept.StatusCode != http.StatusNotFound {
		t.Errorf("coach accepts a client's request: got %d, want 404", accept.StatusCode)
	}

	var relationships, live, scheduled, enrollments int
	if err := pool.QueryRow(ctx,
		`SELECT count(*), count(*) FILTER (WHERE (id = $1 AND status = 'active') OR (id = $2 AND status = 'pending'))
		 FROM coach_client_relationships`, activeID, requestID,
	).Scan(&relationships, &live); err != nil {
		t.Fatalf("count relationships: %v", err)
	}
	if relationships != 2 || live != 2 {
		t.Errorf("relationships: got %d (%d unchanged), want the active one and the pending request untouched", relationships, live)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM scheduled_workouts WHERE user_id = $1`, clientID).Scan(&scheduled); err != nil {
		t.Fatalf("count schedule: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM progression_enrollments WHERE user_id = $1`, clientID).Scan(&enrollments); err != nil {
		t.Fatalf("count enrollments: %v", err)
	}
	if scheduled != 0 || enrollments != 1 {
		t.Errorf("client's calendar and programs: got %d scheduled, %d enrollments, want 0 and 1", scheduled, enrollments)
	}
}
