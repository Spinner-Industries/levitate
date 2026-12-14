package handlers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5/pgxpool"
)

type inviteResp struct {
	Code    string `json:"code"`
	MaxUses int    `json:"max_uses"`
	Uses    int    `json:"uses"`
	Grants  []struct {
		Axis string `json:"axis"`
		Tier string `json:"tier"`
	} `json:"grants"`
	ExpiresAt   time.Time `json:"expires_at"`
	Redemptions []struct {
		User struct {
			ID string `json:"id"`
		} `json:"user"`
	} `json:"redemptions"`
}

type redeemResp struct {
	Code    string `json:"code"`
	Inviter struct {
		ID           string  `json:"id"`
		FollowStatus *string `json:"follow_status"`
	} `json:"inviter"`
	Grants []struct {
		Axis string `json:"axis"`
		Tier string `json:"tier"`
	} `json:"grants"`
}

func truncateInvites(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	testutil.Truncate(t, pool, "invite_redemptions", "invites", "user_follows", "user_blocks", "user_entitlements", "user_profiles", "users")
}

func createInvite(t *testing.T, url, token, body string, wantStatus int) inviteResp {
	t.Helper()
	resp := doRequest(t, http.MethodPost, url+"/levitate/v1/invites", token, body)
	defer resp.Body.Close()
	if resp.StatusCode != wantStatus {
		t.Fatalf("POST /invites %s: got %d, want %d", body, resp.StatusCode, wantStatus)
	}
	var inv inviteResp
	if wantStatus == http.StatusCreated {
		if err := json.NewDecoder(resp.Body).Decode(&inv); err != nil {
			t.Fatal(err)
		}
	}
	return inv
}

func redeemInvite(t *testing.T, url, token, code string, wantStatus int) redeemResp {
	t.Helper()
	resp := doRequest(t, http.MethodPost, url+"/levitate/v1/invites/redeem", token, `{"code":"`+code+`"}`)
	defer resp.Body.Close()
	if resp.StatusCode != wantStatus {
		t.Fatalf("POST /invites/redeem %q: got %d, want %d", code, resp.StatusCode, wantStatus)
	}
	var r redeemResp
	if wantStatus == http.StatusOK {
		if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
			t.Fatal(err)
		}
	}
	return r
}

func listInvites(t *testing.T, url, token string) []inviteResp {
	t.Helper()
	resp := doRequest(t, http.MethodGet, url+"/levitate/v1/invites", token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /invites: got %d, want 200", resp.StatusCode)
	}
	var invites []inviteResp
	if err := json.NewDecoder(resp.Body).Decode(&invites); err != nil {
		t.Fatal(err)
	}
	return invites
}

func entitlementTier(t *testing.T, pool *pgxpool.Pool, userID, axis, source string) string {
	t.Helper()
	var tier string
	_ = pool.QueryRow(context.Background(),
		`SELECT tier FROM user_entitlements WHERE user_id = $1 AND axis = $2 AND source = $3`, userID, axis, source,
	).Scan(&tier)
	return tier
}

// ── POST /invites ────────────────────────────────────────────────────────────

func TestCreateInvite_Defaults(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateInvites(t, pool)
	_, token := socialUser(t, pool)

	inv := createInvite(t, srv.URL, token, "", http.StatusCreated)
	if len(inv.Code) != 8 || inv.MaxUses != 1 || inv.Uses != 0 || inv.Grants == nil || len(inv.Grants) != 0 || inv.Redemptions == nil {
		t.Fatalf("default invite: %+v", inv)
	}
	if d := time.Until(inv.ExpiresAt); d < 29*24*time.Hour || d > 31*24*time.Hour {
		t.Errorf("default expires_at %v is not ~30 days out", inv.ExpiresAt)
	}

	expiresAt := time.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)
	inv = createInvite(t, srv.URL, token, `{"max_uses":5,"expires_at":"`+expiresAt+`"}`, http.StatusCreated)
	if inv.MaxUses != 5 || inv.ExpiresAt.UTC().Format(time.RFC3339) != expiresAt {
		t.Errorf("custom invite: %+v", inv)
	}
}

func TestCreateInvite_GrantsAreAdminOnly(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateInvites(t, pool)
	_, userToken := socialUser(t, pool)
	adminID := testutil.UserWithProfile(t, pool, "admin")
	adminToken := testutil.SignedToken(t, adminID, testSecret)

	grants := `{"grants":[{"axis":"features","tier":"plus"},{"axis":"coaching","tier":"4"}]}`
	createInvite(t, srv.URL, userToken, grants, http.StatusForbidden)
	inv := createInvite(t, srv.URL, adminToken, grants, http.StatusCreated)
	if len(inv.Grants) != 2 || inv.Grants[1].Axis != "coaching" || inv.Grants[1].Tier != "4" {
		t.Errorf("admin invite grants: %+v", inv.Grants)
	}
	// An empty list is no grants, so any inviter may send it.
	createInvite(t, srv.URL, userToken, `{"grants":[]}`, http.StatusCreated)
}

func TestCreateInvite_InvalidInput(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateInvites(t, pool)
	adminID := testutil.UserWithProfile(t, pool, "admin")
	adminToken := testutil.SignedToken(t, adminID, testSecret)

	for _, body := range []string{
		`{"max_uses":0}`,
		`{"max_uses":101}`,
		`{"expires_at":"2020-01-01T00:00:00Z"}`,
		`{"grants":[{"axis":"features","tier":"gold"}]}`,
		`{"grants":[{"axis":"features","tier":"pro"}]}`,
		`{"grants":[{"axis":"storage","tier":"plus"}]}`,
		`{"grants":[{"axis":"ai","tier":"full"},{"axis":"ai","tier":"limited"}]}`,
		`{"code":"ABCDEFGH"}`,
		`not json`,
	} {
		createInvite(t, srv.URL, adminToken, body, http.StatusBadRequest)
	}
}

func TestCreateInvite_FreeUserAllowed(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateInvites(t, pool)
	freeID := testutil.UserWithProfile(t, pool, "user")
	token := testutil.SignedToken(t, freeID, testSecret)

	createInvite(t, srv.URL, token, "", http.StatusCreated)
	createInvite(t, srv.URL, token, `{"grants":[{"axis":"features","tier":"plus"}]}`, http.StatusForbidden)
}

func TestInvites_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	for _, c := range []struct{ method, path, body string }{
		{http.MethodPost, "/invites", ""},
		{http.MethodGet, "/invites", ""},
		{http.MethodDelete, "/invites/ABCDEFGH", ""},
		{http.MethodPost, "/invites/redeem", `{"code":"ABCDEFGH"}`},
	} {
		resp := doRequest(t, c.method, srv.URL+"/levitate/v1"+c.path, "", c.body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s %s without a token: got %d, want 401", c.method, c.path, resp.StatusCode)
		}
	}
}

// ── GET /invites, DELETE /invites/{code} ─────────────────────────────────────

func TestListAndDeleteInvites(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateInvites(t, pool)
	_, inviterToken := socialUser(t, pool)
	friendID, friendToken := socialUser(t, pool)

	first := createInvite(t, srv.URL, inviterToken, `{"max_uses":3}`, http.StatusCreated)
	second := createInvite(t, srv.URL, inviterToken, "", http.StatusCreated)
	redeemInvite(t, srv.URL, friendToken, first.Code, http.StatusOK)

	invites := listInvites(t, srv.URL, inviterToken)
	if len(invites) != 2 || invites[0].Code != second.Code || invites[1].Code != first.Code {
		t.Fatalf("GET /invites: got %+v, want newest first", invites)
	}
	if invites[1].Uses != 1 || len(invites[1].Redemptions) != 1 || invites[1].Redemptions[0].User.ID != friendID {
		t.Errorf("redeemed invite: %+v", invites[1])
	}
	if mine := listInvites(t, srv.URL, friendToken); len(mine) != 0 {
		t.Errorf("GET /invites for someone else: got %d invites, want 0", len(mine))
	}

	resp := doRequest(t, http.MethodDelete, srv.URL+"/levitate/v1/invites/"+first.Code, friendToken, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("DELETE someone else's invite: got %d, want 404", resp.StatusCode)
	}
	resp = doRequest(t, http.MethodDelete, srv.URL+"/levitate/v1/invites/not-a-code", inviterToken, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("DELETE a malformed code: got %d, want 404", resp.StatusCode)
	}
	resp = doRequest(t, http.MethodDelete, srv.URL+"/levitate/v1/invites/"+first.Code, inviterToken, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE own invite: got %d, want 204", resp.StatusCode)
	}
	if invites := listInvites(t, srv.URL, inviterToken); len(invites) != 1 || invites[0].Code != second.Code {
		t.Errorf("GET /invites after delete: %+v", invites)
	}
	_, otherToken := socialUser(t, pool)
	redeemInvite(t, srv.URL, otherToken, first.Code, http.StatusNotFound)
}

// ── POST /invites/redeem ─────────────────────────────────────────────────────

func TestRedeemInvite_AdminGrantsReachAFreeUser(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateInvites(t, pool)
	adminID := testutil.UserWithProfile(t, pool, "admin")
	adminToken := testutil.SignedToken(t, adminID, testSecret)
	freeID := testutil.UserWithProfile(t, pool, "user")
	freeToken := testutil.SignedToken(t, freeID, testSecret)

	inv := createInvite(t, srv.URL, adminToken,
		`{"grants":[{"axis":"features","tier":"plus"},{"axis":"coaching","tier":"4"}]}`, http.StatusCreated)
	// Lower case with stray spaces, as typed.
	typed := "  " + string([]byte{inv.Code[0] | 0x20}) + inv.Code[1:] + " "
	r := redeemInvite(t, srv.URL, freeToken, typed, http.StatusOK)
	if r.Code != inv.Code || r.Inviter.ID != adminID || r.Inviter.FollowStatus == nil || *r.Inviter.FollowStatus != "active" || len(r.Grants) != 2 {
		t.Fatalf("redeem: %+v", r)
	}
	if got := entitlementTier(t, pool, freeID, "features", "invite"); got != "plus" {
		t.Errorf("features invite entitlement: got %q, want plus", got)
	}
	if got := entitlementTier(t, pool, freeID, "coaching", "invite"); got != "4" {
		t.Errorf("coaching invite entitlement: got %q, want 4", got)
	}
	// The grant opens the social routes to the invitee, and the follows are
	// active both ways.
	if _, _, status := followCounts(t, srv.URL, freeToken, adminID); status == nil || *status != "active" {
		t.Errorf("invitee's follow of the inviter: %v, want active", status)
	}
	if _, _, status := followCounts(t, srv.URL, adminToken, freeID); status == nil || *status != "active" {
		t.Errorf("inviter's follow of the invitee: %v, want active", status)
	}
}

func TestRedeemInvite_Refusals(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateInvites(t, pool)
	inviterID, inviterToken := socialUser(t, pool)
	_, firstToken := socialUser(t, pool)
	secondID, secondToken := socialUser(t, pool)

	inv := createInvite(t, srv.URL, inviterToken, "", http.StatusCreated)
	redeemInvite(t, srv.URL, inviterToken, inv.Code, http.StatusBadRequest)
	redeemInvite(t, srv.URL, firstToken, inv.Code, http.StatusOK)
	redeemInvite(t, srv.URL, firstToken, inv.Code, http.StatusConflict)
	redeemInvite(t, srv.URL, secondToken, inv.Code, http.StatusGone)

	expired := createInvite(t, srv.URL, inviterToken, "", http.StatusCreated)
	if _, err := pool.Exec(context.Background(),
		`UPDATE invites SET expires_at = now() - interval '1 minute' WHERE code = $1`, expired.Code); err != nil {
		t.Fatal(err)
	}
	redeemInvite(t, srv.URL, secondToken, expired.Code, http.StatusGone)

	blocked := createInvite(t, srv.URL, inviterToken, "", http.StatusCreated)
	blockUser(t, pool, secondID, inviterID)
	redeemInvite(t, srv.URL, secondToken, blocked.Code, http.StatusNotFound)

	redeemInvite(t, srv.URL, secondToken, "ZZZZZZZZ", http.StatusNotFound)
	redeemInvite(t, srv.URL, secondToken, "nope", http.StatusNotFound)
	redeemInvite(t, srv.URL, secondToken, "", http.StatusBadRequest)
}
