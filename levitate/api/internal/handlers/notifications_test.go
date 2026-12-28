package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	pushTokenA = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	pushTokenB = "fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210"
)

func truncateNotifications(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	testutil.Truncate(t, pool, "notification_outbox", "device_tokens", "coach_messages", "coach_client_relationships",
		"workout_shares", "activity_post_comments", "activity_post_reactions", "activity_posts",
		"exercise_log_notes", "set_logs", "workout_logs",
		"user_follows", "user_avatars", "user_blocks", "user_entitlements", "user_profiles", "users")
}

func putDevice(t *testing.T, url, token, deviceToken, body string, wantStatus int) {
	t.Helper()
	resp := doRequest(t, http.MethodPut, url+"/levitate/v1/devices/"+deviceToken, token, body)
	resp.Body.Close()
	if resp.StatusCode != wantStatus {
		t.Fatalf("PUT /devices/%s %s: got %d, want %d", deviceToken, body, resp.StatusCode, wantStatus)
	}
}

type outboxRow struct {
	Kind    string
	ActorID string
	Data    map[string]string
}

func outbox(t *testing.T, pool *pgxpool.Pool, userID string) []outboxRow {
	t.Helper()
	rows, err := pool.Query(context.Background(),
		`SELECT kind, actor_id::text, data FROM notification_outbox WHERE user_id = $1 ORDER BY created_at, kind`, userID)
	if err != nil {
		t.Fatal(err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (outboxRow, error) {
		var r outboxRow
		err := row.Scan(&r.Kind, &r.ActorID, &r.Data)
		return r, err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func kindsOf(rows []outboxRow) []string {
	kinds := []string{}
	for _, r := range rows {
		kinds = append(kinds, r.Kind)
	}
	return kinds
}

// ── Devices ──────────────────────────────────────────────────────────────────

func TestNotifications_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodPut, "/devices/" + pushTokenA, ""},
		{http.MethodDelete, "/devices/" + pushTokenA, ""},
		{http.MethodGet, "/me/notification-prefs", ""},
		{http.MethodPatch, "/me/notification-prefs", `{"comments":false}`},
	} {
		resp := doRequest(t, tc.method, srv.URL+"/levitate/v1"+tc.path, "", tc.body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s %s without a token: got %d, want 401", tc.method, tc.path, resp.StatusCode)
		}
	}
}

func TestDevices_RegisterMoveAndDelete(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateNotifications(t, pool)
	// Devices are not behind features ≥ plus: coach messages push too.
	aliceID := testutil.UserWithProfile(t, pool, "user")
	aliceToken := testutil.SignedToken(t, aliceID, testSecret)
	bobID, bobToken := socialUser(t, pool)

	resp := doRequest(t, http.MethodPut, srv.URL+"/levitate/v1/devices/"+pushTokenA, aliceToken, `{"environment":"sandbox"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /devices: got %d, want 200", resp.StatusCode)
	}
	var d struct {
		Token       string `json:"token"`
		Environment string `json:"environment"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&d); err != nil || d.Token != pushTokenA || d.Environment != "sandbox" {
		t.Fatalf("PUT /devices body: %+v, %v", d, err)
	}

	// Without a body it is a production token; upper case is the same token.
	putDevice(t, srv.URL, bobToken, "0123456789ABCDEF0123456789ABCDEF0123456789ABCDEF0123456789ABCDEF", "", http.StatusOK)
	var owner, env string
	if err := pool.QueryRow(context.Background(),
		`SELECT user_id::text, environment FROM device_tokens WHERE token = $1`, pushTokenA,
	).Scan(&owner, &env); err != nil || owner != bobID || env != "production" {
		t.Fatalf("token after Bob registered it: owner %s env %s, %v; want Bob, production", owner, env, err)
	}

	// Alice no longer has it, so her delete leaves it; Bob's removes it.
	for _, tc := range []struct {
		token string
		left  int
	}{{aliceToken, 1}, {bobToken, 0}} {
		resp := doRequest(t, http.MethodDelete, srv.URL+"/levitate/v1/devices/"+pushTokenA, tc.token, "")
		resp.Body.Close()
		if resp.StatusCode != http.StatusNoContent {
			t.Fatalf("DELETE /devices: got %d, want 204", resp.StatusCode)
		}
		var n int
		pool.QueryRow(context.Background(), `SELECT count(*) FROM device_tokens`).Scan(&n)
		if n != tc.left {
			t.Errorf("tokens left: got %d, want %d", n, tc.left)
		}
	}
}

func TestDevices_BundleID(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateNotifications(t, pool)
	_, token := socialUser(t, pool)

	// The same token each time: a registration replaces what the last stored.
	for _, tc := range []struct{ body, want string }{
		{`{"environment":"production","bundle_id":"ScotSpinner.Levitate"}`, "ScotSpinner.Levitate"},
		{`{"bundle_id":"com.example.not-on-any-list"}`, "com.example.not-on-any-list"},
		{`{"environment":"production"}`, ""},
		{`{"bundle_id":"ScotSpinner.Levitate"}`, "ScotSpinner.Levitate"},
		{`{"bundle_id":""}`, ""},
		{"", ""},
	} {
		resp := doRequest(t, http.MethodPut, srv.URL+"/levitate/v1/devices/"+pushTokenA, token, tc.body)
		var d struct {
			BundleID *string `json:"bundle_id"`
		}
		err := json.NewDecoder(resp.Body).Decode(&d)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK || err != nil {
			t.Fatalf("PUT /devices %s: got %d, %v; want 200", tc.body, resp.StatusCode, err)
		}
		var stored *string
		if err := pool.QueryRow(context.Background(),
			`SELECT bundle_id FROM device_tokens WHERE token = $1`, pushTokenA).Scan(&stored); err != nil {
			t.Fatal(err)
		}
		for name, got := range map[string]*string{"response": d.BundleID, "stored": stored} {
			if (got == nil) != (tc.want == "") || (got != nil && *got != tc.want) {
				t.Errorf("PUT /devices %s: %s bundle ID %v, want %q", tc.body, name, got, tc.want)
			}
		}
	}
}

func TestDevices_InvalidInput(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateNotifications(t, pool)
	_, token := socialUser(t, pool)

	putDevice(t, srv.URL, token, "not-a-token", "", http.StatusBadRequest)
	putDevice(t, srv.URL, token, "abc", "", http.StatusBadRequest)
	putDevice(t, srv.URL, token, pushTokenA, `{"environment":"staging"}`, http.StatusBadRequest)
	putDevice(t, srv.URL, token, pushTokenA, `not json`, http.StatusBadRequest)
	putDevice(t, srv.URL, token, pushTokenA, `{"bundle_id":7}`, http.StatusBadRequest)
	resp := doRequest(t, http.MethodDelete, srv.URL+"/levitate/v1/devices/not-a-token", token, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("DELETE /devices/not-a-token: got %d, want 400", resp.StatusCode)
	}
}

// ── Preferences ──────────────────────────────────────────────────────────────

func getPrefs(t *testing.T, url, token string) map[string]bool {
	t.Helper()
	resp := doRequest(t, http.MethodGet, url+"/levitate/v1/me/notification-prefs", token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /me/notification-prefs: got %d, want 200", resp.StatusCode)
	}
	var prefs map[string]bool
	if err := json.NewDecoder(resp.Body).Decode(&prefs); err != nil {
		t.Fatal(err)
	}
	return prefs
}

func TestNotificationPrefs_GetAndPatch(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateNotifications(t, pool)
	_, token := socialUser(t, pool)

	prefs := getPrefs(t, srv.URL, token)
	for _, group := range []string{"follows", "fist_bumps", "comments", "shares", "coach_messages", "together"} {
		if on, ok := prefs[group]; !ok || !on {
			t.Errorf("default %s: %v (present %v), want on", group, on, ok)
		}
	}

	resp := doRequest(t, http.MethodPatch, srv.URL+"/levitate/v1/me/notification-prefs", token, `{"comments":false,"shares":false}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PATCH /me/notification-prefs: got %d, want 200", resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(&prefs); err != nil {
		t.Fatal(err)
	}
	if prefs["comments"] || prefs["shares"] || !prefs["follows"] {
		t.Errorf("PATCH response: %v", prefs)
	}
	if prefs := getPrefs(t, srv.URL, token); prefs["comments"] || prefs["shares"] || !prefs["fist_bumps"] {
		t.Errorf("GET after PATCH: %v", prefs)
	}
}

func TestNotificationPrefs_InvalidInput(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateNotifications(t, pool)
	_, token := socialUser(t, pool)

	for _, body := range []string{`{"marketing":true}`, `{"comments":"no"}`, `[true]`, `nope`} {
		resp := doRequest(t, http.MethodPatch, srv.URL+"/levitate/v1/me/notification-prefs", token, body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("PATCH %s: got %d, want 400", body, resp.StatusCode)
		}
	}
	if prefs := getPrefs(t, srv.URL, token); !prefs["comments"] {
		t.Errorf("a rejected PATCH changed prefs: %v", prefs)
	}
}

// ── Outbox writes from the events ────────────────────────────────────────────

func TestOutbox_FollowRequestAcceptAndNewFollower(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateNotifications(t, pool)
	fanID, fanToken := socialUser(t, pool)
	starID, starToken := socialUser(t, pool) // follow_approval on
	expertID, expertToken := socialUser(t, pool)
	setFollowApproval(t, pool, expertID, false)
	putDevice(t, srv.URL, fanToken, pushTokenA, "", http.StatusOK)
	putDevice(t, srv.URL, starToken, pushTokenB, "", http.StatusOK)
	putDevice(t, srv.URL, expertToken, "ab"+pushTokenB[2:], "", http.StatusOK)

	f := follow(t, srv.URL, fanToken, starID, http.StatusCreated)
	follow(t, srv.URL, fanToken, starID, http.StatusOK) // asking again sends nothing more
	got := outbox(t, pool, starID)
	if len(got) != 1 || got[0].Kind != "follow_request" || got[0].ActorID != fanID || got[0].Data["follow_id"] != f.ID {
		t.Fatalf("star's outbox after the request: %+v", got)
	}

	resp := doRequest(t, http.MethodPost, srv.URL+"/levitate/v1/follow-requests/"+f.ID+"/accept", starToken, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("accept: got %d", resp.StatusCode)
	}
	if got := outbox(t, pool, fanID); len(got) != 1 || got[0].Kind != "follow_accepted" || got[0].ActorID != starID {
		t.Fatalf("fan's outbox after accept: %+v", got)
	}

	follow(t, srv.URL, fanToken, expertID, http.StatusCreated)
	if got := kindsOf(outbox(t, pool, expertID)); len(got) != 1 || got[0] != "new_follower" {
		t.Errorf("expert's outbox: %v, want [new_follower]", got)
	}
}

func TestOutbox_RespectsPrefsAndNeedsADevice(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateNotifications(t, pool)
	_, fanToken := socialUser(t, pool)
	quietID, quietToken := socialUser(t, pool)
	noDeviceID, _ := socialUser(t, pool)
	putDevice(t, srv.URL, quietToken, pushTokenA, "", http.StatusOK)
	resp := doRequest(t, http.MethodPatch, srv.URL+"/levitate/v1/me/notification-prefs", quietToken, `{"follows":false}`)
	resp.Body.Close()

	follow(t, srv.URL, fanToken, quietID, http.StatusCreated)
	follow(t, srv.URL, fanToken, noDeviceID, http.StatusCreated)
	if got := outbox(t, pool, quietID); len(got) != 0 {
		t.Errorf("follows off, still enqueued: %+v", got)
	}
	if got := outbox(t, pool, noDeviceID); len(got) != 0 {
		t.Errorf("no device, still enqueued: %+v", got)
	}
}

func TestOutbox_FistBumpAndComment(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateNotifications(t, pool)
	authorID, authorToken := socialUser(t, pool)
	fanID, fanToken := socialUser(t, pool)
	activeFollow(t, pool, fanID, authorID, "active")
	putDevice(t, srv.URL, authorToken, pushTokenA, "", http.StatusOK)
	post := logAndPost(t, srv.URL, authorToken)

	react(t, srv.URL, fanToken, post.ID, http.StatusCreated)
	react(t, srv.URL, fanToken, post.ID, http.StatusOK)         // already bumped: nothing more
	react(t, srv.URL, authorToken, post.ID, http.StatusCreated) // own post: no push
	c := addComment(t, srv.URL, fanToken, post.ID, "Strong session", http.StatusCreated)
	addComment(t, srv.URL, authorToken, post.ID, "Thanks", http.StatusCreated)

	got := outbox(t, pool, authorID)
	if len(got) != 2 {
		t.Fatalf("author's outbox: %+v, want a fist bump and a comment", got)
	}
	byKind := map[string]outboxRow{}
	for _, r := range got {
		byKind[r.Kind] = r
	}
	if r := byKind["fist_bump"]; r.ActorID != fanID || r.Data["post_id"] != post.ID {
		t.Errorf("fist bump row: %+v", r)
	}
	if r := byKind["comment"]; r.ActorID != fanID || r.Data["post_id"] != post.ID || r.Data["comment_id"] != c.ID {
		t.Errorf("comment row: %+v", r)
	}
}

func TestOutbox_WorkoutShare(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateNotifications(t, pool)
	senderID, senderToken := socialUser(t, pool)
	friendID, friendToken := socialUser(t, pool)
	mutualFollow(t, pool, senderID, friendID)
	putDevice(t, srv.URL, friendToken, pushTokenA, "", http.StatusOK)
	workoutID := createNamedWorkout(t, srv.URL, senderToken, "Push day")

	body := fmt.Sprintf(`{"to_user_id":%q}`, friendID)
	s := shareWorkout(t, srv.URL, senderToken, workoutID, body, http.StatusCreated)
	shareWorkout(t, srv.URL, senderToken, workoutID, body, http.StatusOK) // still pending: nothing more
	got := outbox(t, pool, friendID)
	if len(got) != 1 || got[0].Kind != "workout_share" || got[0].ActorID != senderID || got[0].Data["share_id"] != s.ID {
		t.Fatalf("friend's outbox: %+v", got)
	}
}

func TestOutbox_CoachMessage(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateNotifications(t, pool)
	coachID := testutil.UserWithProfile(t, pool, "user")
	clientID := testutil.UserWithProfile(t, pool, "user")
	coachToken := testutil.SignedToken(t, coachID, testSecret)
	clientToken := testutil.SignedToken(t, clientID, testSecret)
	var relationshipID string
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO coach_client_relationships (coach_user_id, client_user_id, status, accepted_at)
		 VALUES ($1, $2, 'active', now()) RETURNING id`, coachID, clientID,
	).Scan(&relationshipID); err != nil {
		t.Fatalf("seed relationship: %v", err)
	}
	putDevice(t, srv.URL, clientToken, pushTokenA, "", http.StatusOK)

	resp := doRequest(t, http.MethodPost, srv.URL+"/levitate/v1/coach-client-relationships/"+relationshipID+"/messages", coachToken, `{"body":"Great work today"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("send message: got %d, want 201", resp.StatusCode)
	}
	var m struct {
		ID string `json:"id"`
	}
	json.NewDecoder(resp.Body).Decode(&m)
	got := outbox(t, pool, clientID)
	if len(got) != 1 || got[0].Kind != "coach_message" || got[0].ActorID != coachID ||
		got[0].Data["relationship_id"] != relationshipID || got[0].Data["message_id"] != m.ID {
		t.Fatalf("client's outbox: %+v", got)
	}
	if got := outbox(t, pool, coachID); len(got) != 0 {
		t.Errorf("sender's own outbox: %+v", got)
	}
}
