package handlers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/seed"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/golang-jwt/jwt/v5"
)

const qaSecret = "qa-login-test-secret"

func postQALogin(t *testing.T, srvURL, body string) *http.Response {
	t.Helper()
	resp, err := http.Post(srvURL+"/levitate/v1/auth/qa", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("post /auth/qa: %v", err)
	}
	return resp
}

func TestQALogin_NotRegisteredByDefault(t *testing.T) {
	t.Setenv("APP_ENV", "staging")
	pool := testutil.Connect(t)
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{})
	resp := postQALogin(t, srv.URL, `{"secret":"`+qaSecret+`"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 when QA login is not configured", resp.StatusCode)
	}
}

func TestQALogin_NotRegisteredInProduction(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	pool := testutil.Connect(t)
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{QALoginSecret: qaSecret})
	resp := postQALogin(t, srv.URL, `{"secret":"`+qaSecret+`"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 in production", resp.StatusCode)
	}
}

func TestQALogin_WrongSecretIs401(t *testing.T) {
	t.Setenv("APP_ENV", "staging")
	pool := testutil.Connect(t)
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{QALoginSecret: qaSecret})
	for _, body := range []string{`{"secret":"nope"}`, `{"secret":""}`, `{}`} {
		resp := postQALogin(t, srv.URL, body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("body %s: status = %d, want 401", body, resp.StatusCode)
		}
	}
}

func TestQALogin_BadBodyIs400(t *testing.T) {
	t.Setenv("APP_ENV", "staging")
	pool := testutil.Connect(t)
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{QALoginSecret: qaSecret})
	resp := postQALogin(t, srv.URL, `not json`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", resp.StatusCode)
	}
}

func TestQALogin_ReturnsWorkingTokenForFixedUser(t *testing.T) {
	t.Setenv("APP_ENV", "staging")
	pool := testutil.Connect(t)
	t.Cleanup(func() {
		pool.Exec(context.Background(), `DELETE FROM users WHERE email = 'qa-agent@levitate.internal'`) //nolint:errcheck
	})
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{QALoginSecret: qaSecret})

	var ids []string
	for i := 0; i < 2; i++ { // second call proves the upsert is idempotent
		resp := postQALogin(t, srv.URL, `{"secret":"`+qaSecret+`"}`)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("status = %d, want 200", resp.StatusCode)
		}
		var out struct {
			Token string `json:"token"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			t.Fatalf("decode: %v", err)
		}
		resp.Body.Close()
		tok, err := jwt.Parse(out.Token, func(*jwt.Token) (interface{}, error) { return testSecret, nil })
		if err != nil {
			t.Fatalf("parse token: %v", err)
		}
		sub, _ := tok.Claims.(jwt.MapClaims)["sub"].(string)
		ids = append(ids, sub)

		// The token works on an authenticated route, past the terms gate.
		req, _ := http.NewRequest(http.MethodGet, srv.URL+"/levitate/v1/home", nil)
		req.Header.Set("Authorization", "Bearer "+out.Token)
		got, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("authed request: %v", err)
		}
		got.Body.Close()
		if got.StatusCode != http.StatusOK {
			t.Fatalf("authed GET /home = %d, want 200", got.StatusCode)
		}
	}
	if ids[0] == "" || ids[0] != ids[1] {
		t.Fatalf("user ids = %v, want one stable id", ids)
	}
	var role string
	if err := pool.QueryRow(context.Background(),
		`SELECT role FROM user_profiles WHERE id = $1`, ids[0]).Scan(&role); err != nil || role != "admin" {
		t.Fatalf("role = %q err=%v, want admin", role, err)
	}
}

// The second QA user is the other side of a two-person flow: a separate, plain
// member, never the admin primary.
func TestQALogin_SecondUserIsASeparatePlainMember(t *testing.T) {
	t.Setenv("APP_ENV", "staging")
	pool := testutil.Connect(t)
	t.Cleanup(func() {
		pool.Exec(context.Background(), //nolint:errcheck
			`DELETE FROM users WHERE email IN ('qa-agent@levitate.internal', 'qa-agent-2@levitate.internal')`)
	})
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{QALoginSecret: qaSecret})

	login := func(body string) (string, string) {
		resp := postQALogin(t, srv.URL, body)
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: status = %d", body, resp.StatusCode)
		}
		var out struct {
			Token  string `json:"token"`
			UserID string `json:"user_id"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			t.Fatalf("decode: %v", err)
		}
		return out.Token, out.UserID
	}
	_, primary := login(`{"secret":"` + qaSecret + `"}`)
	token, second := login(`{"secret":"` + qaSecret + `","user":"second"}`)
	if second == "" || second == primary {
		t.Fatalf("second = %q, primary = %q: want two different users", second, primary)
	}
	var role, email string
	if err := pool.QueryRow(context.Background(),
		`SELECT role, email FROM user_profiles WHERE id = $1`, second).Scan(&role, &email); err != nil {
		t.Fatalf("profile: %v", err)
	}
	if role != "user" || email != "qa-agent-2@levitate.internal" {
		t.Fatalf("second = %s %s, want a plain member", role, email)
	}

	// The token works past the terms gate, and is not an admin.
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/levitate/v1/home", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	got, err := http.DefaultClient.Do(req)
	if err != nil || got.StatusCode != http.StatusOK {
		t.Fatalf("second GET /home = %v %v, want 200", got, err)
	}
	got.Body.Close()
	req, _ = http.NewRequest(http.MethodGet, srv.URL+"/levitate/v1/admin/coach-profiles", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	got, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("admin request: %v", err)
	}
	got.Body.Close()
	if got.StatusCode != http.StatusForbidden {
		t.Fatalf("second GET /admin/coach-profiles = %d, want 403", got.StatusCode)
	}
}

func TestQALogin_UnknownUserIs400(t *testing.T) {
	t.Setenv("APP_ENV", "staging")
	pool := testutil.Connect(t)
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{QALoginSecret: qaSecret})
	resp := postQALogin(t, srv.URL, `{"secret":"`+qaSecret+`","user":"admin"}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 — never fall back to the primary", resp.StatusCode)
	}
}

// Signing in as the primary makes it a mutual follow of the staging training
// partner (#2673), when the partner exists, so a together session can invite
// it even if the seed ran before the agent's first sign-in.
func TestQALogin_PrimaryBefriendsTheTrainingPartner(t *testing.T) {
	t.Setenv("APP_ENV", "staging")
	pool := testutil.Connect(t)
	ctx := context.Background()
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM users WHERE email = 'qa-agent@levitate.internal' OR id = $1`, seed.TrainingPartnerID) //nolint:errcheck
	})
	if _, err := pool.Exec(ctx, `INSERT INTO users (id, email) VALUES ($1, 'persona.partner@staging.internal') ON CONFLICT (id) DO NOTHING`, seed.TrainingPartnerID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO user_profiles (id, name, email, role) VALUES ($1, 'Staging Partner', 'persona.partner@staging.internal', 'user')
		 ON CONFLICT (id) DO NOTHING`, seed.TrainingPartnerID); err != nil {
		t.Fatal(err)
	}
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{QALoginSecret: qaSecret})
	resp := postQALogin(t, srv.URL, `{"secret":"`+qaSecret+`"}`)
	var out struct {
		UserID string `json:"user_id"`
	}
	json.NewDecoder(resp.Body).Decode(&out)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	var n int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM user_follows WHERE status = 'active'
		   AND ((follower_id = $1 AND followee_id = $2) OR (follower_id = $2 AND followee_id = $1))`,
		out.UserID, seed.TrainingPartnerID,
	).Scan(&n); err != nil || n != 2 {
		t.Errorf("follows between the QA agent and the partner: %d, %v; want 2", n, err)
	}
}

func TestQALogin_EleventhWrongAttemptInAMinuteIs429(t *testing.T) {
	t.Setenv("APP_ENV", "staging")
	pool := testutil.Connect(t)
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{QALoginSecret: qaSecret})
	for i := 1; i <= 10; i++ {
		resp := postQALogin(t, srv.URL, `{"secret":"nope"}`)
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("attempt %d: status = %d, want 401", i, resp.StatusCode)
		}
	}
	resp := postQALogin(t, srv.URL, `{"secret":"nope"}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("attempt 11: status = %d, want 429", resp.StatusCode)
	}
}

func TestQALogin_CorrectSecretIsNeverCounted(t *testing.T) {
	t.Setenv("APP_ENV", "staging")
	pool := testutil.Connect(t)
	t.Cleanup(func() {
		pool.Exec(context.Background(), `DELETE FROM users WHERE email = 'qa-agent@levitate.internal'`) //nolint:errcheck
	})
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{QALoginSecret: qaSecret})
	for i := 1; i <= 12; i++ {
		resp := postQALogin(t, srv.URL, `{"secret":"`+qaSecret+`"}`)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("login %d: status = %d, want 200", i, resp.StatusCode)
		}
	}
}
