package handlers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5/pgxpool"
)

// levelUser is a user holding one entitlement row on axis at tier, or none
// when axis is "".
func levelUser(t *testing.T, pool *pgxpool.Pool, axis, tier string) string {
	t.Helper()
	id := testutil.UserWithProfile(t, pool, "user")
	if axis != "" {
		if _, err := pool.Exec(context.Background(),
			`INSERT INTO user_entitlements (user_id, axis, tier, source) VALUES ($1, $2, $3, 'test')`,
			id, axis, tier,
		); err != nil {
			t.Fatalf("seed %s entitlement: %v", axis, err)
		}
	}
	return id
}

func statusOf(t *testing.T, srvURL, method, path, token, body string) int {
	t.Helper()
	resp := doRequest(t, method, srvURL+"/levitate/v1"+path, token, body)
	resp.Body.Close()
	return resp.StatusCode
}

const zeroID = "00000000-0000-0000-0000-000000000000"

// formerlyGated are the routes that once asked for Plus or Coach (ADR 064).
// No feature is gated now (ADR 069). The coach's routes, which also asked
// for Coach, left the free app with ADR 069.
var formerlyGated = []struct{ method, path, body string }{
	{http.MethodPost, "/workouts/" + zeroID + "/share", `{"to_user_id":"` + zeroID + `"}`},
	{http.MethodPost, "/together", `{}`},
	{http.MethodPost, "/my-workouts", `{"name":"Published WRKT","workout_type":"professional"}`},
	{http.MethodPost, "/my-progressions", `{"name":"Published PROG","source":"professional"}`},
}

func truncateLevels(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	testutil.Truncate(t, pool, "together_set_bumps", "together_set_events", "together_participants", "together_sessions",
		"notification_outbox", "device_tokens", "coach_client_relationships",
		"invite_redemptions", "invites", "workout_shares",
		"activity_post_comments", "activity_post_reactions", "activity_posts",
		"exercise_log_notes", "set_logs", "workout_logs", "progressions", "workouts",
		"user_follows", "user_avatars", "user_blocks", "user_entitlements", "user_profiles", "users")
}

func entitlementRows(t *testing.T, pool *pgxpool.Pool, userID string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(),
		`SELECT count(*) FROM user_entitlements WHERE user_id = $1`, userID,
	).Scan(&n); err != nil {
		t.Fatalf("count entitlements: %v", err)
	}
	return n
}

func TestOpenAccess_FreeUserReachesFreeRoutes(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateLevels(t, pool)
	freeID := levelUser(t, pool, "", "")
	token := testutil.SignedToken(t, freeID, testSecret)
	authorID, authorToken := socialUser(t, pool)
	post := logAndPost(t, srv.URL, authorToken)

	otherID, _ := socialUser(t, pool)
	follow(t, srv.URL, token, otherID, http.StatusCreated)
	activeFollow(t, pool, freeID, authorID, "active")
	addComment(t, srv.URL, token, post.ID, "Strong", http.StatusCreated)
	react(t, srv.URL, token, post.ID, http.StatusCreated)
	for _, c := range []struct{ method, path, body string }{
		{http.MethodGet, "/feed", ""},
		{http.MethodGet, "/users/" + authorID + "/followers", ""},
		{http.MethodGet, "/board/weekly", ""},
		{http.MethodGet, "/invites", ""},
		{http.MethodGet, "/fitness-goals", ""},
		{http.MethodGet, "/shares/inbox", ""},
	} {
		if got := statusOf(t, srv.URL, c.method, c.path, token, c.body); got != http.StatusOK {
			t.Errorf("free %s %s: got %d, want 200", c.method, c.path, got)
		}
	}
	createInvite(t, srv.URL, token, "", http.StatusCreated)
}

func TestOpenAccess_NoEntitlementPassesEveryFormerGate(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateLevels(t, pool)
	userID := levelUser(t, pool, "", "")
	token := testutil.SignedToken(t, userID, testSecret)

	for _, c := range formerlyGated {
		if got := statusOf(t, srv.URL, c.method, c.path, token, c.body); got == http.StatusForbidden || got == http.StatusServiceUnavailable {
			t.Errorf("%s %s: got %d, want past the gate", c.method, c.path, got)
		}
	}
	if n := entitlementRows(t, pool, userID); n != 0 {
		t.Fatalf("entitlement rows: got %d, want 0", n)
	}
}

func TestOpenAccess_NoEntitlementUsesPlusFeatures(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateLevels(t, pool)
	userID := levelUser(t, pool, "", "")
	token := testutil.SignedToken(t, userID, testSecret)
	friendID, _ := socialUser(t, pool)
	mutualFollow(t, pool, userID, friendID)

	workoutID := createNamedWorkout(t, srv.URL, token, "Push Day")
	shareWorkout(t, srv.URL, token, workoutID, toUser(friendID), http.StatusCreated)
	createTogether(t, srv.URL, token, togetherBody(workoutID), http.StatusCreated)
	if n := entitlementRows(t, pool, userID); n != 0 {
		t.Fatalf("entitlement rows: got %d, want 0", n)
	}
}

func TestOpenAccess_NoEntitlementPublishesProfessionalContent(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateLevels(t, pool)
	userID := levelUser(t, pool, "", "")
	token := testutil.SignedToken(t, userID, testSecret)

	for _, c := range formerlyGated[len(formerlyGated)-2:] {
		if got := statusOf(t, srv.URL, c.method, c.path, token, c.body); got != http.StatusCreated {
			t.Errorf("%s %s: got %d, want 201", c.method, c.path, got)
		}
	}
	if n := entitlementRows(t, pool, userID); n != 0 {
		t.Fatalf("entitlement rows: got %d, want 0", n)
	}
}

func TestOpenAccess_FormerGatesStillNeedAToken(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	for _, c := range formerlyGated {
		if got := statusOf(t, srv.URL, c.method, c.path, "", c.body); got != http.StatusUnauthorized {
			t.Errorf("%s %s without a token: got %d, want 401", c.method, c.path, got)
		}
	}
}

func TestOpenAccess_PersonalWorkoutStaysFree(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateLevels(t, pool)
	freeToken := testutil.SignedToken(t, levelUser(t, pool, "", ""), testSecret)

	if got := statusOf(t, srv.URL, http.MethodPost, "/my-workouts", freeToken, `{"name":"Mine WRKT"}`); got != http.StatusCreated {
		t.Errorf("free personal workout: got %d, want 201", got)
	}
	if got := statusOf(t, srv.URL, http.MethodPost, "/my-progressions", freeToken, `{"name":"Mine PROG"}`); got != http.StatusCreated {
		t.Errorf("free custom progression: got %d, want 201", got)
	}
}

// GET /user-entitlements stays for the 1.2 and 1.3 apps, which hide what the
// level doesn't cover: every user is coach, the top level (ADR 069).
func TestUserEntitlementsShim_EveryoneIsCoach(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_entitlements", "user_profiles", "users")
	userID := levelUser(t, pool, "", "")
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, http.MethodGet, srv.URL+"/levitate/v1/user-entitlements?include=level", token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("include=level: got %d, want 200", resp.StatusCode)
	}
	var body struct {
		Level        string           `json:"level"`
		Entitlements []map[string]any `json:"entitlements"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Level != "coach" {
		t.Errorf("level: got %q, want coach", body.Level)
	}
	if body.Entitlements == nil || len(body.Entitlements) != 0 {
		t.Errorf("entitlements: got %v, want an empty array", body.Entitlements)
	}
	if n := entitlementRows(t, pool, userID); n != 0 {
		t.Fatalf("entitlement rows: got %d, want 0", n)
	}
}

// Without include=level the 1.2 app's bare array is unchanged.
func TestUserEntitlementsShim_BareArray(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_entitlements", "user_profiles", "users")
	token := testutil.SignedToken(t, levelUser(t, pool, "features", "plus"), testSecret)

	resp := doRequest(t, http.MethodGet, srv.URL+"/levitate/v1/user-entitlements", token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("bare: got %d, want 200", resp.StatusCode)
	}
	var rows []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&rows); err != nil {
		t.Fatalf("decode a bare array: %v", err)
	}
	if len(rows) != 1 || rows[0]["axis"] != "features" {
		t.Errorf("rows: got %v, want the one features row", rows)
	}
}

func TestUserEntitlementsShim_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	for _, path := range []string{"/user-entitlements", "/user-entitlements?include=level"} {
		if got := statusOf(t, srv.URL, http.MethodGet, path, "", ""); got != http.StatusUnauthorized {
			t.Errorf("GET %s without a token: got %d, want 401", path, got)
		}
	}
}
