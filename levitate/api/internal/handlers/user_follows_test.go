package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5/pgxpool"
)

type followResp struct {
	ID         string `json:"id"`
	FollowerID string `json:"follower_id"`
	FolloweeID string `json:"followee_id"`
	Status     string `json:"status"`
}

type followListResp struct {
	Users []struct {
		ID string `json:"id"`
	} `json:"users"`
	Total int `json:"total"`
}

func truncateFollows(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	testutil.Truncate(t, pool, "user_follows", "user_avatars", "user_blocks", "user_entitlements", "user_profiles", "users")
}

func setFollowApproval(t *testing.T, pool *pgxpool.Pool, userID string, on bool) {
	t.Helper()
	if _, err := pool.Exec(context.Background(),
		`UPDATE user_profiles SET follow_approval = $2 WHERE id = $1`, userID, on,
	); err != nil {
		t.Fatalf("set follow_approval: %v", err)
	}
}

func follow(t *testing.T, url, token, userID string, wantStatus int) followResp {
	t.Helper()
	resp := doRequest(t, http.MethodPost, url+"/levitate/v1/users/"+userID+"/follow", token, "")
	defer resp.Body.Close()
	if resp.StatusCode != wantStatus {
		t.Fatalf("POST /users/%s/follow: got %d, want %d", userID, resp.StatusCode, wantStatus)
	}
	var f followResp
	if wantStatus < 300 {
		if err := json.NewDecoder(resp.Body).Decode(&f); err != nil {
			t.Fatal(err)
		}
	}
	return f
}

func followCounts(t *testing.T, url, token, userID string) (int, int, *string) {
	t.Helper()
	resp := doRequest(t, http.MethodGet, url+"/levitate/v1/users/"+userID, token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /users/%s: got %d, want 200", userID, resp.StatusCode)
	}
	var p struct {
		FollowerCount  int     `json:"follower_count"`
		FollowingCount int     `json:"following_count"`
		FollowStatus   *string `json:"follow_status"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&p); err != nil {
		t.Fatal(err)
	}
	return p.FollowerCount, p.FollowingCount, p.FollowStatus
}

func followList(t *testing.T, url, token, path string, wantStatus int) followListResp {
	t.Helper()
	resp := doRequest(t, http.MethodGet, url+"/levitate/v1/users/"+path, token, "")
	defer resp.Body.Close()
	if resp.StatusCode != wantStatus {
		t.Fatalf("GET /users/%s: got %d, want %d", path, resp.StatusCode, wantStatus)
	}
	var l followListResp
	if wantStatus == http.StatusOK {
		if err := json.NewDecoder(resp.Body).Decode(&l); err != nil {
			t.Fatal(err)
		}
	}
	return l
}

func incomingRequests(t *testing.T, url, token string) []struct {
	ID   string `json:"id"`
	User struct {
		ID string `json:"id"`
	} `json:"user"`
} {
	t.Helper()
	resp := doRequest(t, http.MethodGet, url+"/levitate/v1/follow-requests", token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /follow-requests: got %d, want 200", resp.StatusCode)
	}
	var reqs []struct {
		ID   string `json:"id"`
		User struct {
			ID string `json:"id"`
		} `json:"user"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&reqs); err != nil {
		t.Fatal(err)
	}
	return reqs
}

// ── Follow with approval on / off ────────────────────────────────────────────

func TestFollow_ApprovalOn_RequestThenAccept(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateFollows(t, pool)
	fanID, fanToken := socialUser(t, pool)
	starID, starToken := socialUser(t, pool) // follow_approval defaults on

	f := follow(t, srv.URL, fanToken, starID, http.StatusCreated)
	if f.Status != "pending" || f.FollowerID != fanID || f.FolloweeID != starID {
		t.Fatalf("follow with approval on: got %+v, want pending", f)
	}
	if followers, _, status := followCounts(t, srv.URL, fanToken, starID); followers != 0 || status == nil || *status != "pending" {
		t.Errorf("pending follow: follower_count %d follow_status %v, want 0 pending", followers, status)
	}

	reqs := incomingRequests(t, srv.URL, starToken)
	if len(reqs) != 1 || reqs[0].ID != f.ID || reqs[0].User.ID != fanID {
		t.Fatalf("GET /follow-requests: got %+v, want the fan's request", reqs)
	}

	resp := doRequest(t, http.MethodPost, srv.URL+"/levitate/v1/follow-requests/"+f.ID+"/accept", starToken, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("accept: got %d, want 200", resp.StatusCode)
	}
	var accepted followResp
	if err := json.NewDecoder(resp.Body).Decode(&accepted); err != nil {
		t.Fatal(err)
	}
	if accepted.Status != "active" {
		t.Errorf("accepted status: got %q, want active", accepted.Status)
	}
	if reqs := incomingRequests(t, srv.URL, starToken); len(reqs) != 0 {
		t.Errorf("requests after accept: got %d, want 0", len(reqs))
	}
	if followers, _, status := followCounts(t, srv.URL, fanToken, starID); followers != 1 || status == nil || *status != "active" {
		t.Errorf("after accept: follower_count %d follow_status %v, want 1 active", followers, status)
	}
}

func TestFollow_ApprovalOff_ActiveImmediately(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateFollows(t, pool)
	_, fanToken := socialUser(t, pool)
	expertID, expertToken := socialUser(t, pool)
	setFollowApproval(t, pool, expertID, false)

	f := follow(t, srv.URL, fanToken, expertID, http.StatusCreated)
	if f.Status != "active" {
		t.Fatalf("follow with approval off: got %q, want active", f.Status)
	}
	if reqs := incomingRequests(t, srv.URL, expertToken); len(reqs) != 0 {
		t.Errorf("approval off leaves a request: %+v", reqs)
	}
}

func TestFollow_DuplicateIsIdempotent(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateFollows(t, pool)
	_, fanToken := socialUser(t, pool)
	expertID, _ := socialUser(t, pool)
	setFollowApproval(t, pool, expertID, false)

	first := follow(t, srv.URL, fanToken, expertID, http.StatusCreated)
	second := follow(t, srv.URL, fanToken, expertID, http.StatusOK)
	if second.ID != first.ID || second.Status != "active" {
		t.Errorf("duplicate follow: got %+v, want the first %+v", second, first)
	}
	if followers, _, _ := followCounts(t, srv.URL, fanToken, expertID); followers != 1 {
		t.Errorf("follower_count after duplicate: got %d, want 1", followers)
	}
}

func TestFollow_Refusals(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateFollows(t, pool)
	meID, meToken := socialUser(t, pool)
	blockerID, _ := socialUser(t, pool)
	blockedID, _ := socialUser(t, pool)
	blockUser(t, pool, blockerID, meID)
	blockUser(t, pool, meID, blockedID)

	follow(t, srv.URL, meToken, meID, http.StatusBadRequest)
	follow(t, srv.URL, meToken, "00000000-0000-0000-0000-000000000000", http.StatusNotFound)
	follow(t, srv.URL, meToken, "not-a-uuid", http.StatusNotFound)
	follow(t, srv.URL, meToken, blockerID, http.StatusNotFound)
	follow(t, srv.URL, meToken, blockedID, http.StatusNotFound)
}

func TestFollow_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	for _, c := range []struct{ method, path string }{
		{http.MethodPost, "/users/00000000-0000-0000-0000-000000000000/follow"},
		{http.MethodDelete, "/users/00000000-0000-0000-0000-000000000000/follow"},
		{http.MethodGet, "/users/00000000-0000-0000-0000-000000000000/followers"},
		{http.MethodGet, "/users/00000000-0000-0000-0000-000000000000/following"},
		{http.MethodGet, "/follow-requests"},
		{http.MethodPost, "/follow-requests/00000000-0000-0000-0000-000000000000/accept"},
		{http.MethodPost, "/follow-requests/00000000-0000-0000-0000-000000000000/decline"},
	} {
		resp := doRequest(t, c.method, srv.URL+"/levitate/v1"+c.path, "", "")
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s %s without token: got %d, want 401", c.method, c.path, resp.StatusCode)
		}
	}
}

func TestFollow_FreeUserAllowed(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateFollows(t, pool)
	freeID := testutil.UserWithProfile(t, pool, "user")
	targetID, _ := socialUser(t, pool)

	follow(t, srv.URL, testutil.SignedToken(t, freeID, testSecret), targetID, http.StatusCreated)
}

// ── Unfollow, decline ────────────────────────────────────────────────────────

func TestUnfollow(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateFollows(t, pool)
	_, fanToken := socialUser(t, pool)
	expertID, _ := socialUser(t, pool)
	setFollowApproval(t, pool, expertID, false)
	follow(t, srv.URL, fanToken, expertID, http.StatusCreated)

	for i := 0; i < 2; i++ { // the second removes nothing and is still a 204
		resp := doRequest(t, http.MethodDelete, srv.URL+"/levitate/v1/users/"+expertID+"/follow", fanToken, "")
		resp.Body.Close()
		if resp.StatusCode != http.StatusNoContent {
			t.Fatalf("DELETE /users/{id}/follow #%d: got %d, want 204", i+1, resp.StatusCode)
		}
	}
	if followers, _, status := followCounts(t, srv.URL, fanToken, expertID); followers != 0 || status != nil {
		t.Errorf("after unfollow: follower_count %d follow_status %v, want 0 nil", followers, status)
	}

	bad := doRequest(t, http.MethodDelete, srv.URL+"/levitate/v1/users/nope/follow", fanToken, "")
	bad.Body.Close()
	if bad.StatusCode != http.StatusNotFound {
		t.Errorf("DELETE /users/nope/follow: got %d, want 404", bad.StatusCode)
	}
}

func TestFollowRequest_Decline(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateFollows(t, pool)
	_, fanToken := socialUser(t, pool)
	starID, starToken := socialUser(t, pool)
	f := follow(t, srv.URL, fanToken, starID, http.StatusCreated)

	// Only the followee can answer a request.
	for _, action := range []string{"accept", "decline"} {
		resp := doRequest(t, http.MethodPost, srv.URL+"/levitate/v1/follow-requests/"+f.ID+"/"+action, fanToken, "")
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("follower %ss own request: got %d, want 404", action, resp.StatusCode)
		}
	}

	resp := doRequest(t, http.MethodPost, srv.URL+"/levitate/v1/follow-requests/"+f.ID+"/decline", starToken, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("decline: got %d, want 204", resp.StatusCode)
	}
	if reqs := incomingRequests(t, srv.URL, starToken); len(reqs) != 0 {
		t.Errorf("requests after decline: got %d, want 0", len(reqs))
	}
	if _, _, status := followCounts(t, srv.URL, fanToken, starID); status != nil {
		t.Errorf("follow_status after decline: got %q, want nil", *status)
	}

	for _, path := range []string{f.ID + "/decline", f.ID + "/accept", "nope/accept"} {
		again := doRequest(t, http.MethodPost, srv.URL+"/levitate/v1/follow-requests/"+path, starToken, "")
		again.Body.Close()
		if again.StatusCode != http.StatusNotFound {
			t.Errorf("POST /follow-requests/%s: got %d, want 404", path, again.StatusCode)
		}
	}
}

// ── Blocks ───────────────────────────────────────────────────────────────────

func TestBlock_SeversFollowsBothWays(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateFollows(t, pool)
	aID, aToken := socialUser(t, pool)
	bID, bToken := socialUser(t, pool)
	setFollowApproval(t, pool, bID, false)
	follow(t, srv.URL, aToken, bID, http.StatusCreated) // active
	follow(t, srv.URL, bToken, aID, http.StatusCreated) // pending: a's approval is on

	resp := doRequest(t, http.MethodPost, srv.URL+"/levitate/v1/user-blocks", bToken, fmt.Sprintf(`{"blocked_user_id":%q}`, aID))
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("POST /user-blocks: got %d, want 204", resp.StatusCode)
	}

	var rows int
	if err := pool.QueryRow(context.Background(),
		`SELECT count(*) FROM user_follows WHERE follower_id IN ($1, $2) OR followee_id IN ($1, $2)`, aID, bID,
	).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 0 {
		t.Errorf("follows after block: got %d rows, want 0", rows)
	}
	follow(t, srv.URL, aToken, bID, http.StatusNotFound)
	follow(t, srv.URL, bToken, aID, http.StatusNotFound)
}

// ── Lists ────────────────────────────────────────────────────────────────────

func TestFollowLists_CountsMatchAndPaginate(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateFollows(t, pool)
	expertID, expertToken := socialUser(t, pool)
	setFollowApproval(t, pool, expertID, false)
	fans := map[string]bool{}
	for i := 0; i < 3; i++ {
		fanID, fanToken := socialUser(t, pool)
		follow(t, srv.URL, fanToken, expertID, http.StatusCreated)
		fans[fanID] = true
	}
	otherID, _ := socialUser(t, pool)
	setFollowApproval(t, pool, otherID, false)
	follow(t, srv.URL, expertToken, otherID, http.StatusCreated)
	_, viewerToken := socialUser(t, pool)

	followers, following, _ := followCounts(t, srv.URL, viewerToken, expertID)
	all := followList(t, srv.URL, viewerToken, expertID+"/followers", http.StatusOK)
	if followers != 3 || all.Total != 3 || len(all.Users) != 3 {
		t.Fatalf("followers: count %d, list total %d with %d users; want 3", followers, all.Total, len(all.Users))
	}
	for _, u := range all.Users {
		if !fans[u.ID] {
			t.Errorf("followers lists %s, not a fan", u.ID)
		}
	}
	out := followList(t, srv.URL, viewerToken, expertID+"/following", http.StatusOK)
	if following != 1 || out.Total != 1 || len(out.Users) != 1 || out.Users[0].ID != otherID {
		t.Errorf("following: count %d, list %+v; want 1 (%s)", following, out, otherID)
	}

	page := followList(t, srv.URL, viewerToken, expertID+"/followers?limit=2&offset=2", http.StatusOK)
	if page.Total != 3 || len(page.Users) != 1 {
		t.Errorf("second page: total %d with %d users, want 3 with 1", page.Total, len(page.Users))
	}
	followList(t, srv.URL, viewerToken, expertID+"/followers?limit=0", http.StatusBadRequest)
	followList(t, srv.URL, viewerToken, expertID+"/followers?offset=-1", http.StatusBadRequest)
	followList(t, srv.URL, viewerToken, "00000000-0000-0000-0000-000000000000/followers", http.StatusNotFound)
}

func TestFollowLists_PrivateProfile(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateFollows(t, pool)
	privateID, privateToken := socialUser(t, pool) // follow_approval on
	_, strangerToken := socialUser(t, pool)
	friendID, friendToken := socialUser(t, pool)
	f := follow(t, srv.URL, friendToken, privateID, http.StatusCreated)

	// A pending follower is still a stranger.
	followList(t, srv.URL, friendToken, privateID+"/followers", http.StatusForbidden)

	resp := doRequest(t, http.MethodPost, srv.URL+"/levitate/v1/follow-requests/"+f.ID+"/accept", privateToken, "")
	resp.Body.Close()

	followList(t, srv.URL, strangerToken, privateID+"/followers", http.StatusForbidden)
	followList(t, srv.URL, strangerToken, privateID+"/following", http.StatusForbidden)
	if l := followList(t, srv.URL, friendToken, privateID+"/followers", http.StatusOK); l.Total != 1 || l.Users[0].ID != friendID {
		t.Errorf("friend reads followers: got %+v", l)
	}
	if l := followList(t, srv.URL, privateToken, privateID+"/followers", http.StatusOK); l.Total != 1 {
		t.Errorf("owner reads followers: got %+v", l)
	}
}
