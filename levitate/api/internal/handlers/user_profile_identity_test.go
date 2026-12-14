package handlers_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5/pgxpool"
)

// pngBytes is a PNG signature padded to n bytes: enough for content sniffing.
func pngBytes(n int) []byte {
	b := make([]byte, n)
	copy(b, "\x89PNG\r\n\x1a\n")
	return b
}

func socialUser(t *testing.T, pool *pgxpool.Pool) (string, string) {
	t.Helper()
	id := testutil.UserWithProfile(t, pool, "user")
	grantFeaturesPlus(t, pool, id)
	return id, testutil.SignedToken(t, id, testSecret)
}

func truncateIdentity(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	testutil.Truncate(t, pool, "user_avatars", "user_blocks", "user_entitlements", "user_profiles", "users")
}

func setHandle(t *testing.T, pool *pgxpool.Pool, userID, handle, displayName string) {
	t.Helper()
	if _, err := pool.Exec(context.Background(),
		`UPDATE user_profiles SET handle = $2, display_name = $3 WHERE id = $1`, userID, handle, displayName,
	); err != nil {
		t.Fatalf("set handle: %v", err)
	}
}

func blockUser(t *testing.T, pool *pgxpool.Pool, blocker, blocked string) {
	t.Helper()
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO user_blocks (blocker_user_id, blocked_user_id) VALUES ($1, $2)`, blocker, blocked,
	); err != nil {
		t.Fatalf("block: %v", err)
	}
}

func putAvatar(t *testing.T, url, token, contentType string, body []byte) *http.Response {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPut, url+"/levitate/v1/me/avatar", bytes.NewReader(body))
	req.Header.Set("Content-Type", contentType)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("PUT /me/avatar: %v", err)
	}
	return resp
}

// ── PATCH /me ────────────────────────────────────────────────────────────────

func TestPatchMe_SetsIdentityFields(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateIdentity(t, pool)
	_, token := socialUser(t, pool)

	resp := doRequest(t, http.MethodPatch, srv.URL+"/levitate/v1/me", token,
		`{"handle":" @Lift_Queen ","display_name":"  Queen of Lifts ","bio":"Squats.","follow_approval":false,"activity_visibility":"private"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PATCH /me: got %d, want 200", resp.StatusCode)
	}
	var p struct {
		Handle             *string `json:"handle"`
		DisplayName        *string `json:"display_name"`
		Bio                *string `json:"bio"`
		FollowApproval     bool    `json:"follow_approval"`
		ActivityVisibility string  `json:"activity_visibility"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&p); err != nil {
		t.Fatal(err)
	}
	if p.Handle == nil || *p.Handle != "lift_queen" {
		t.Errorf("handle: got %v, want lift_queen", p.Handle)
	}
	if p.DisplayName == nil || *p.DisplayName != "Queen of Lifts" {
		t.Errorf("display_name: got %v, want trimmed", p.DisplayName)
	}
	if p.Bio == nil || *p.Bio != "Squats." {
		t.Errorf("bio: got %v", p.Bio)
	}
	if p.FollowApproval {
		t.Error("follow_approval: got true, want false")
	}
	if p.ActivityVisibility != "private" {
		t.Errorf("activity_visibility: got %q, want private", p.ActivityVisibility)
	}

	// Leaving fields out keeps them; an empty display_name clears it.
	resp2 := doRequest(t, http.MethodPatch, srv.URL+"/levitate/v1/me", token, `{"display_name":""}`)
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("PATCH /me clear: got %d, want 200", resp2.StatusCode)
	}
	p.DisplayName = nil
	if err := json.NewDecoder(resp2.Body).Decode(&p); err != nil {
		t.Fatal(err)
	}
	if p.DisplayName != nil {
		t.Errorf("display_name: got %q, want cleared", *p.DisplayName)
	}
	if p.Handle == nil || *p.Handle != "lift_queen" || p.Bio == nil || p.FollowApproval {
		t.Errorf("untouched fields changed: handle %v bio %v follow_approval %v", p.Handle, p.Bio, p.FollowApproval)
	}
}

func TestPatchMe_DefaultsFollowApprovalOn(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateIdentity(t, pool)
	_, token := socialUser(t, pool)

	resp := doRequest(t, http.MethodPatch, srv.URL+"/levitate/v1/me", token, `{"handle":"newbie"}`)
	defer resp.Body.Close()
	var p struct {
		FollowApproval     bool   `json:"follow_approval"`
		ActivityVisibility string `json:"activity_visibility"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&p); err != nil {
		t.Fatal(err)
	}
	if !p.FollowApproval || p.ActivityVisibility != "followers" {
		t.Errorf("defaults: got follow_approval %v visibility %q, want true followers", p.FollowApproval, p.ActivityVisibility)
	}
}

func TestPatchMe_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, http.MethodPatch, srv.URL+"/levitate/v1/me", "", `{"handle":"someone"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("PATCH /me without token: got %d, want 401", resp.StatusCode)
	}
}

func TestPatchMe_FreeUserAllowed(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateIdentity(t, pool)
	id := testutil.UserWithProfile(t, pool, "user")

	resp := doRequest(t, http.MethodPatch, srv.URL+"/levitate/v1/me", testutil.SignedToken(t, id, testSecret), `{"handle":"freebie"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PATCH /me as a free user: got %d, want 200", resp.StatusCode)
	}
}

func TestPatchMe_Validation(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateIdentity(t, pool)
	_, token := socialUser(t, pool)

	for name, body := range map[string]string{
		"handle too short":    `{"handle":"ab"}`,
		"handle too long":     fmt.Sprintf(`{"handle":%q}`, strings.Repeat("a", 31)),
		"handle punctuation":  `{"handle":"lift.queen"}`,
		"handle space":        `{"handle":"lift queen"}`,
		"handle empty":        `{"handle":""}`,
		"display_name long":   fmt.Sprintf(`{"display_name":%q}`, strings.Repeat("é", 51)),
		"bio long":            fmt.Sprintf(`{"bio":%q}`, strings.Repeat("b", 161)),
		"visibility unknown":  `{"activity_visibility":"public"}`,
		"follow_approval str": `{"follow_approval":"yes"}`,
	} {
		t.Run(name, func(t *testing.T) {
			resp := doRequest(t, http.MethodPatch, srv.URL+"/levitate/v1/me", token, body)
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusBadRequest {
				t.Fatalf("PATCH /me %s: got %d, want 400", body, resp.StatusCode)
			}
		})
	}
}

func TestPatchMe_TakenHandleIsConflictCaseInsensitively(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateIdentity(t, pool)
	_, aliceToken := socialUser(t, pool)
	_, bobToken := socialUser(t, pool)

	first := doRequest(t, http.MethodPatch, srv.URL+"/levitate/v1/me", aliceToken, `{"handle":"alice"}`)
	first.Body.Close()
	if first.StatusCode != http.StatusOK {
		t.Fatalf("alice claims handle: got %d, want 200", first.StatusCode)
	}

	taken := doRequest(t, http.MethodPatch, srv.URL+"/levitate/v1/me", bobToken, `{"handle":"ALICE"}`)
	taken.Body.Close()
	if taken.StatusCode != http.StatusConflict {
		t.Fatalf("bob claims ALICE: got %d, want 409", taken.StatusCode)
	}

	again := doRequest(t, http.MethodPatch, srv.URL+"/levitate/v1/me", aliceToken, `{"handle":"Alice"}`)
	again.Body.Close()
	if again.StatusCode != http.StatusOK {
		t.Fatalf("alice re-sets her own handle: got %d, want 200", again.StatusCode)
	}
}

func TestPatchMe_UGCFilterRejectsBio(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateIdentity(t, pool)
	_, token := socialUser(t, pool)

	resp := doRequest(t, http.MethodPatch, srv.URL+"/levitate/v1/me", token, `{"bio":"objectionable"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("PATCH /me with a filtered bio: got %d, want 422", resp.StatusCode)
	}
}

// ── Avatars ──────────────────────────────────────────────────────────────────

func TestAvatar_PutGetDelete(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateIdentity(t, pool)
	ownerID, ownerToken := socialUser(t, pool)
	_, viewerToken := socialUser(t, pool)
	avatarURL := srv.URL + "/levitate/v1/users/" + ownerID + "/avatar"

	img := pngBytes(2048)
	put := putAvatar(t, srv.URL, ownerToken, "image/png", img)
	put.Body.Close()
	if put.StatusCode != http.StatusNoContent {
		t.Fatalf("PUT /me/avatar: got %d, want 204", put.StatusCode)
	}

	get := doRequest(t, http.MethodGet, avatarURL, viewerToken, "")
	defer get.Body.Close()
	if get.StatusCode != http.StatusOK {
		t.Fatalf("GET avatar: got %d, want 200", get.StatusCode)
	}
	if ct := get.Header.Get("Content-Type"); ct != "image/png" {
		t.Errorf("Content-Type: got %q, want image/png", ct)
	}
	etag := get.Header.Get("ETag")
	if etag == "" || get.Header.Get("Cache-Control") == "" {
		t.Errorf("cache headers: ETag %q Cache-Control %q", etag, get.Header.Get("Cache-Control"))
	}
	var got bytes.Buffer
	got.ReadFrom(get.Body)
	if !bytes.Equal(got.Bytes(), img) {
		t.Errorf("avatar body: got %d bytes, want the %d uploaded", got.Len(), len(img))
	}

	req, _ := http.NewRequest(http.MethodGet, avatarURL, nil)
	req.Header.Set("Authorization", "Bearer "+viewerToken)
	req.Header.Set("If-None-Match", etag)
	notModified, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	notModified.Body.Close()
	if notModified.StatusCode != http.StatusNotModified {
		t.Errorf("GET avatar with If-None-Match: got %d, want 304", notModified.StatusCode)
	}

	// A new image changes the ETag.
	replace := putAvatar(t, srv.URL, ownerToken, "image/jpeg", []byte("\xff\xd8\xff\xe0 jpeg"))
	replace.Body.Close()
	if replace.StatusCode != http.StatusNoContent {
		t.Fatalf("PUT /me/avatar jpeg: got %d, want 204", replace.StatusCode)
	}
	again := doRequest(t, http.MethodGet, avatarURL, viewerToken, "")
	again.Body.Close()
	if again.Header.Get("ETag") == etag || again.Header.Get("Content-Type") != "image/jpeg" {
		t.Errorf("replaced avatar: ETag %q (was %q), Content-Type %q", again.Header.Get("ETag"), etag, again.Header.Get("Content-Type"))
	}

	del := doRequest(t, http.MethodDelete, srv.URL+"/levitate/v1/me/avatar", ownerToken, "")
	del.Body.Close()
	if del.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE /me/avatar: got %d, want 204", del.StatusCode)
	}
	gone := doRequest(t, http.MethodGet, avatarURL, viewerToken, "")
	gone.Body.Close()
	if gone.StatusCode != http.StatusNotFound {
		t.Errorf("GET deleted avatar: got %d, want 404", gone.StatusCode)
	}
}

func TestAvatar_SizeLimit(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateIdentity(t, pool)
	_, token := socialUser(t, pool)

	atLimit := putAvatar(t, srv.URL, token, "image/png", pngBytes(200*1024))
	atLimit.Body.Close()
	if atLimit.StatusCode != http.StatusNoContent {
		t.Fatalf("PUT 200 KB avatar: got %d, want 204", atLimit.StatusCode)
	}

	tooBig := putAvatar(t, srv.URL, token, "image/png", pngBytes(200*1024+1))
	tooBig.Body.Close()
	if tooBig.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("PUT 200 KB + 1 avatar: got %d, want 413", tooBig.StatusCode)
	}
}

func TestAvatar_RejectsOtherTypes(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateIdentity(t, pool)
	_, token := socialUser(t, pool)

	gif := putAvatar(t, srv.URL, token, "image/gif", []byte("GIF89a"))
	gif.Body.Close()
	if gif.StatusCode != http.StatusUnsupportedMediaType {
		t.Errorf("PUT image/gif: got %d, want 415", gif.StatusCode)
	}

	html := putAvatar(t, srv.URL, token, "image/png", []byte("<html><script></script></html>"))
	html.Body.Close()
	if html.StatusCode != http.StatusBadRequest {
		t.Errorf("PUT HTML declared as PNG: got %d, want 400", html.StatusCode)
	}

	empty := putAvatar(t, srv.URL, token, "image/png", nil)
	empty.Body.Close()
	if empty.StatusCode != http.StatusBadRequest {
		t.Errorf("PUT empty avatar: got %d, want 400", empty.StatusCode)
	}
}

func TestAvatar_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	put := putAvatar(t, srv.URL, "", "image/png", pngBytes(64))
	put.Body.Close()
	if put.StatusCode != http.StatusUnauthorized {
		t.Errorf("PUT /me/avatar without token: got %d, want 401", put.StatusCode)
	}
	del := doRequest(t, http.MethodDelete, srv.URL+"/levitate/v1/me/avatar", "", "")
	del.Body.Close()
	if del.StatusCode != http.StatusUnauthorized {
		t.Errorf("DELETE /me/avatar without token: got %d, want 401", del.StatusCode)
	}
	get := doRequest(t, http.MethodGet, srv.URL+"/levitate/v1/users/00000000-0000-0000-0000-000000000000/avatar", "", "")
	get.Body.Close()
	if get.StatusCode != http.StatusUnauthorized {
		t.Errorf("GET avatar without token: got %d, want 401", get.StatusCode)
	}
}

func TestAvatar_HiddenAcrossABlock(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateIdentity(t, pool)
	ownerID, ownerToken := socialUser(t, pool)
	viewerID, viewerToken := socialUser(t, pool)

	put := putAvatar(t, srv.URL, ownerToken, "image/png", pngBytes(64))
	put.Body.Close()
	blockUser(t, pool, ownerID, viewerID)

	resp := doRequest(t, http.MethodGet, srv.URL+"/levitate/v1/users/"+ownerID+"/avatar", viewerToken, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("GET avatar of a user who blocked the viewer: got %d, want 404", resp.StatusCode)
	}
}

// ── GET /users/{id} ──────────────────────────────────────────────────────────

func TestGetPublicProfile(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateIdentity(t, pool)
	targetID, _ := socialUser(t, pool)
	_, viewerToken := socialUser(t, pool)
	setHandle(t, pool, targetID, "coach_k", "Coach K")

	resp := doRequest(t, http.MethodGet, srv.URL+"/levitate/v1/users/"+targetID, viewerToken, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /users/{id}: got %d, want 200", resp.StatusCode)
	}
	var p map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&p); err != nil {
		t.Fatal(err)
	}
	if p["id"] != targetID || p["handle"] != "coach_k" || p["display_name"] != "Coach K" || p["follow_approval"] != true {
		t.Errorf("public profile: got %v", p)
	}
	for _, private := range []string{"email", "name", "role", "suspended_at", "activity_visibility"} {
		if _, ok := p[private]; ok {
			t.Errorf("public profile exposes %q", private)
		}
	}
}

func TestGetPublicProfile_NotFound(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateIdentity(t, pool)
	viewerID, viewerToken := socialUser(t, pool)
	blockerID, _ := socialUser(t, pool)
	blockedID, _ := socialUser(t, pool)
	suspendedID, _ := socialUser(t, pool)
	blockUser(t, pool, blockerID, viewerID)
	blockUser(t, pool, viewerID, blockedID)
	if _, err := pool.Exec(context.Background(), `UPDATE user_profiles SET suspended_at = now() WHERE id = $1`, suspendedID); err != nil {
		t.Fatal(err)
	}

	for name, id := range map[string]string{
		"unknown":            "00000000-0000-0000-0000-000000000000",
		"not a uuid":         "nope",
		"blocked the viewer": blockerID,
		"blocked by viewer":  blockedID,
		"suspended":          suspendedID,
	} {
		resp := doRequest(t, http.MethodGet, srv.URL+"/levitate/v1/users/"+id, viewerToken, "")
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("GET /users/{id} %s: got %d, want 404", name, resp.StatusCode)
		}
	}
}

func TestGetPublicProfile_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, http.MethodGet, srv.URL+"/levitate/v1/users/00000000-0000-0000-0000-000000000000", "", "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /users/{id} without token: got %d, want 401", resp.StatusCode)
	}
}

// ── GET /users/search ────────────────────────────────────────────────────────

func searchHandles(t *testing.T, url, token, q string) []string {
	t.Helper()
	resp := doRequest(t, http.MethodGet, url+"/levitate/v1/users/search?q="+q, token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /users/search?q=%s: got %d, want 200", q, resp.StatusCode)
	}
	var results []struct {
		Handle string `json:"handle"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&results); err != nil {
		t.Fatal(err)
	}
	handles := []string{}
	for _, r := range results {
		handles = append(handles, r.Handle)
	}
	return handles
}

func TestSearchUsers(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateIdentity(t, pool)
	_, viewerToken := socialUser(t, pool)
	liftID, _ := socialUser(t, pool)
	lifterID, _ := socialUser(t, pool)
	runnerID, _ := socialUser(t, pool)
	noHandleID, _ := socialUser(t, pool)
	setHandle(t, pool, liftID, "lift", "Pat")
	setHandle(t, pool, lifterID, "lifter", "Sam")
	setHandle(t, pool, runnerID, "runner", "Big Lifter Energy")
	if _, err := pool.Exec(context.Background(), `UPDATE user_profiles SET display_name = 'Lift Ghost' WHERE id = $1`, noHandleID); err != nil {
		t.Fatal(err)
	}

	got := searchHandles(t, srv.URL, viewerToken, "%40LIFT")
	want := []string{"lift", "lifter", "runner"} // exact handle first, then by handle
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("search @LIFT: got %v, want %v", got, want)
	}

	if got := searchHandles(t, srv.URL, viewerToken, "li_t"); len(got) != 0 {
		t.Errorf("search li_t treats _ as a wildcard: got %v", got)
	}
}

func TestSearchUsers_ExcludesBlockedUsers(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateIdentity(t, pool)
	viewerID, viewerToken := socialUser(t, pool)
	blockedID, _ := socialUser(t, pool)
	blockerID, _ := socialUser(t, pool)
	visibleID, _ := socialUser(t, pool)
	setHandle(t, pool, blockedID, "squat_blocked", "")
	setHandle(t, pool, blockerID, "squat_blocker", "")
	setHandle(t, pool, visibleID, "squat_friend", "")
	blockUser(t, pool, viewerID, blockedID)
	blockUser(t, pool, blockerID, viewerID)

	got := searchHandles(t, srv.URL, viewerToken, "squat")
	if strings.Join(got, ",") != "squat_friend" {
		t.Errorf("search squat: got %v, want only squat_friend", got)
	}
}

func TestSearchUsers_RequiresQuery(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateIdentity(t, pool)
	_, token := socialUser(t, pool)

	resp := doRequest(t, http.MethodGet, srv.URL+"/levitate/v1/users/search?q=%20", token, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("GET /users/search with a blank q: got %d, want 400", resp.StatusCode)
	}
}

func TestSearchUsers_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, http.MethodGet, srv.URL+"/levitate/v1/users/search?q=a", "", "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /users/search without token: got %d, want 401", resp.StatusCode)
	}
}
