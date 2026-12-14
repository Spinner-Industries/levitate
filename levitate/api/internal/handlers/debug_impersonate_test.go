package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/golang-jwt/jwt/v5"
)

const debugSecret = "staging-debug-test-secret"

func doImpersonateRequest(t *testing.T, srvURL, secret, body string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, srvURL+"/levitate/v1/debug/impersonate", strings.NewReader(body))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if secret != "" {
		req.Header.Set("Authorization", secret)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	return resp
}

func parseImpersonateToken(t *testing.T, resp *http.Response) string {
	t.Helper()
	var result struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	tok, err := jwt.Parse(result.Token, func(token *jwt.Token) (interface{}, error) {
		return testSecret, nil
	})
	if err != nil {
		t.Fatalf("parse JWT: %v", err)
	}
	claims, ok := tok.Claims.(jwt.MapClaims)
	if !ok {
		t.Fatalf("unexpected claims type")
	}
	sub, ok := claims["sub"].(string)
	if !ok {
		t.Fatalf("sub claim not a string")
	}
	return sub
}

func insertPersonaUser(t *testing.T, pool testutil.DBTX, name string) string {
	t.Helper()
	email := fmt.Sprintf("persona.%s@staging.internal", name)
	var id string
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO users (email, password_hash) VALUES ($1, $2) RETURNING id`,
		email, "$2a$10$fakehashfortestingonly",
	).Scan(&id); err != nil {
		t.Fatalf("insertPersonaUser(%s): %v", name, err)
	}
	return id
}

// ─── Production guard ─────────────────────────────────────────────────────────

func TestDebugImpersonate_NotRegisteredInProduction(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	pool := testutil.Connect(t)
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{
		StagingDebugSecret: debugSecret,
	})

	resp := doImpersonateRequest(t, srv.URL, debugSecret, `{"user_id":"any"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("production: got %d, want 404", resp.StatusCode)
	}
}

// ─── Auth ─────────────────────────────────────────────────────────────────────

func TestDebugImpersonate_EmptySecret_RejectsAll(t *testing.T) {
	t.Setenv("APP_ENV", "staging")
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "user_profiles", "users")
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{
		StagingDebugSecret: "",
	})

	userID := testutil.User(t, pool)
	body := `{"user_id":"` + userID + `"}`

	for _, authHeader := range []string{"", debugSecret} {
		resp := doImpersonateRequest(t, srv.URL, authHeader, body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("empty secret (auth=%q): got %d, want 401", authHeader, resp.StatusCode)
		}
	}
}

func TestDebugImpersonate_MissingAuth_Unauthorized(t *testing.T) {
	t.Setenv("APP_ENV", "staging")
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "user_profiles", "users")
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{
		StagingDebugSecret: debugSecret,
	})

	userID := testutil.User(t, pool)
	resp := doImpersonateRequest(t, srv.URL, "", `{"user_id":"`+userID+`"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("missing auth: got %d, want 401", resp.StatusCode)
	}
}

func TestDebugImpersonate_WrongAuth_Unauthorized(t *testing.T) {
	t.Setenv("APP_ENV", "staging")
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "user_profiles", "users")
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{
		StagingDebugSecret: debugSecret,
	})

	userID := testutil.User(t, pool)
	resp := doImpersonateRequest(t, srv.URL, "wrong-secret", `{"user_id":"`+userID+`"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("wrong auth: got %d, want 401", resp.StatusCode)
	}
}

// ─── Happy path ───────────────────────────────────────────────────────────────

func TestDebugImpersonate_ByUserID_OK(t *testing.T) {
	t.Setenv("APP_ENV", "staging")
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "user_profiles", "users")
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{
		StagingDebugSecret: debugSecret,
	})

	userID := testutil.User(t, pool)
	resp := doImpersonateRequest(t, srv.URL, debugSecret, `{"user_id":"`+userID+`"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("by user_id: got %d, want 200", resp.StatusCode)
	}
	if sub := parseImpersonateToken(t, resp); sub != userID {
		t.Errorf("JWT sub: got %q, want %q", sub, userID)
	}
}

func TestDebugImpersonate_ByEmail_OK(t *testing.T) {
	t.Setenv("APP_ENV", "staging")
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "user_profiles", "users")
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{
		StagingDebugSecret: debugSecret,
	})

	userID := testutil.User(t, pool)
	var email string
	if err := pool.QueryRow(context.Background(),
		`SELECT email FROM users WHERE id = $1`, userID,
	).Scan(&email); err != nil {
		t.Fatalf("lookup email: %v", err)
	}

	resp := doImpersonateRequest(t, srv.URL, debugSecret, `{"email":"`+email+`"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("by email: got %d, want 200", resp.StatusCode)
	}
	if sub := parseImpersonateToken(t, resp); sub != userID {
		t.Errorf("JWT sub: got %q, want %q", sub, userID)
	}
}

func TestDebugImpersonate_ByPersona_OK(t *testing.T) {
	t.Setenv("APP_ENV", "staging")
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "user_profiles", "users")
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{
		StagingDebugSecret: debugSecret,
	})

	personas := []string{"free", "basic", "pro", "admin", "coach"}
	personaIDs := make(map[string]string, len(personas))
	for _, name := range personas {
		personaIDs[name] = insertPersonaUser(t, pool, name)
	}

	// plus is the level name for the basic persona (ADR 064).
	personaIDs["plus"] = personaIDs["basic"]

	for _, name := range append(personas, "plus") {
		name := name
		t.Run(name, func(t *testing.T) {
			resp := doImpersonateRequest(t, srv.URL, debugSecret, `{"persona":"`+name+`"}`)
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("persona %s: got %d, want 200", name, resp.StatusCode)
			}
			if sub := parseImpersonateToken(t, resp); sub != personaIDs[name] {
				t.Errorf("persona %s JWT sub: got %q, want %q", name, sub, personaIDs[name])
			}
		})
	}
}

// ─── Error cases ──────────────────────────────────────────────────────────────

func TestDebugImpersonate_UnknownPersona_NotFound(t *testing.T) {
	t.Setenv("APP_ENV", "staging")
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "user_profiles", "users")
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{
		StagingDebugSecret: debugSecret,
	})

	resp := doImpersonateRequest(t, srv.URL, debugSecret, `{"persona":"unknown"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown persona: got %d, want 404", resp.StatusCode)
	}
}

func TestDebugImpersonate_UnknownUserID_NotFound(t *testing.T) {
	t.Setenv("APP_ENV", "staging")
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "user_profiles", "users")
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{
		StagingDebugSecret: debugSecret,
	})

	resp := doImpersonateRequest(t, srv.URL, debugSecret, `{"user_id":"00000000-0000-0000-0000-000000000000"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown user_id: got %d, want 404", resp.StatusCode)
	}
}

func TestDebugImpersonate_InvalidUUID_BadRequest(t *testing.T) {
	t.Setenv("APP_ENV", "staging")
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "user_profiles", "users")
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{
		StagingDebugSecret: debugSecret,
	})

	resp := doImpersonateRequest(t, srv.URL, debugSecret, `{"user_id":"not-a-uuid"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid uuid: got %d, want 400", resp.StatusCode)
	}
}

func TestDebugImpersonate_MalformedBody_BadRequest(t *testing.T) {
	t.Setenv("APP_ENV", "staging")
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "user_profiles", "users")
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{
		StagingDebugSecret: debugSecret,
	})

	for _, body := range []string{"not json", "{}", `{"unknown_field":"value"}`} {
		resp := doImpersonateRequest(t, srv.URL, debugSecret, body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("body %q: got %d, want 400", body, resp.StatusCode)
		}
	}
}

// ─── "new" persona ────────────────────────────────────────────────────────────

func impersonateNewUser(t *testing.T, srvURL string) (userID, token string) {
	t.Helper()
	resp := doImpersonateRequest(t, srvURL, debugSecret, `{"persona":"new"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("persona new: got %d, want 200", resp.StatusCode)
	}
	var result struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	tok, err := jwt.Parse(result.Token, func(token *jwt.Token) (interface{}, error) {
		return testSecret, nil
	})
	if err != nil {
		t.Fatalf("parse JWT: %v", err)
	}
	sub, _ := tok.Claims.(jwt.MapClaims)["sub"].(string)
	return sub, result.Token
}

func getNewUserProfile(t *testing.T, srvURL, token string) (name string, termsAcceptedAt *string) {
	t.Helper()
	resp := doRequest(t, http.MethodGet, srvURL+"/levitate/v1/user-profile", token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /user-profile: got %d, want 200", resp.StatusCode)
	}
	var profile struct {
		Name            string  `json:"name"`
		TermsAcceptedAt *string `json:"terms_accepted_at"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&profile); err != nil {
		t.Fatalf("decode profile: %v", err)
	}
	return profile.Name, profile.TermsAcceptedAt
}

// Each "new" login must land on first launch again — no name, terms not
// accepted — even after the previous login accepted terms.
func TestDebugImpersonate_NewPersona_StartsFreshEveryLogin(t *testing.T) {
	t.Setenv("APP_ENV", "staging")
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "user_profiles", "users")
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{
		StagingDebugSecret: debugSecret,
	})

	firstID, token := impersonateNewUser(t, srv.URL)
	name, terms := getNewUserProfile(t, srv.URL, token)
	if name != "" || terms != nil {
		t.Fatalf("first login: got name=%q terms=%v, want empty name and no terms", name, terms)
	}

	accepted := doRequest(t, http.MethodPost, srv.URL+"/levitate/v1/user-profile/accept-terms", token, "")
	accepted.Body.Close()
	if accepted.StatusCode != http.StatusOK {
		t.Fatalf("accept-terms: got %d, want 200", accepted.StatusCode)
	}

	secondID, token := impersonateNewUser(t, srv.URL)
	if secondID != firstID {
		t.Errorf("second login id: got %q, want the fixed persona id %q", secondID, firstID)
	}
	if _, terms := getNewUserProfile(t, srv.URL, token); terms != nil {
		t.Fatalf("second login: terms_accepted_at = %v, want nil", *terms)
	}
}

// A leftover row holding the persona email under another id must not block
// the recreate.
func TestDebugImpersonate_NewPersona_ReplacesRowWithSameEmail(t *testing.T) {
	t.Setenv("APP_ENV", "staging")
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "user_profiles", "users")
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{
		StagingDebugSecret: debugSecret,
	})

	stale := insertPersonaUser(t, pool, "new")

	userID, _ := impersonateNewUser(t, srv.URL)
	if userID == stale {
		t.Fatalf("got the stale row's id %q, want the fixed persona id", stale)
	}
	var count int
	if err := pool.QueryRow(context.Background(),
		`SELECT count(*) FROM users WHERE email = 'persona.new@staging.internal'`,
	).Scan(&count); err != nil {
		t.Fatalf("count: %v", err)
	}
	if count != 1 {
		t.Errorf("rows with persona email: got %d, want 1", count)
	}
}

// Wrong guesses at /debug/impersonate and /debug/users share one count per
// address, so the eleventh in a minute is refused on either route.
func TestDebugImpersonate_EleventhWrongAttemptInAMinuteIs429(t *testing.T) {
	t.Setenv("APP_ENV", "staging")
	pool := testutil.Connect(t)
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{StagingDebugSecret: debugSecret})
	for i := 1; i <= 10; i++ {
		resp := doImpersonateRequest(t, srv.URL, "wrong", `{"persona":"free"}`)
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("attempt %d: status = %d, want 401", i, resp.StatusCode)
		}
	}
	resp := doImpersonateRequest(t, srv.URL, "wrong", `{"persona":"free"}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("attempt 11: status = %d, want 429", resp.StatusCode)
	}
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/levitate/v1/debug/users", nil)
	req.Header.Set("Authorization", debugSecret)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("/debug/users after 10 failures: status = %d, want 429", resp.StatusCode)
	}
}
