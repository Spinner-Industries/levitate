package middleware_test

import (
	"bytes"
	"context"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	authkitdb "github.com/Spinner-Industries/levitate/auth-kit/db"
	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	appmiddleware "github.com/Spinner-Industries/levitate/levitate/api/internal/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

func TestAuthenticates_TokenStatuses(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })
	store := db.NewAccessTokenStore(pool)
	token, _, err := store.Create(ctx, userID, "mcp")
	if err != nil {
		t.Fatal(err)
	}
	revoked, revokedRow, err := store.Create(ctx, userID, "old")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE personal_access_tokens SET revoked_at = now() WHERE id=$1`, revokedRow.ID); err != nil {
		t.Fatal(err)
	}

	var seen string
	h := appmiddleware.Authenticates(pool, testSecret)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = authmiddleware.GetUserID(r)
	}))
	var logs bytes.Buffer
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	srv := httptest.NewServer(telemetry.Middleware(h))
	t.Cleanup(srv.Close)

	for _, tc := range []struct {
		name  string
		token string
		want  int
	}{
		{"valid token", token, http.StatusOK},
		{"revoked token", revoked, http.StatusUnauthorized},
		{"unknown token", db.AccessTokenPrefix + "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", http.StatusUnauthorized},
		{"malformed token", db.AccessTokenPrefix + "not base64 !", http.StatusUnauthorized},
		{"bare prefix", db.AccessTokenPrefix, http.StatusUnauthorized},
		{"JWT", testutil.SignedToken(t, userID, testSecret), http.StatusOK},
		{"bad JWT", "not-a-jwt", http.StatusUnauthorized},
	} {
		t.Run(tc.name, func(t *testing.T) {
			seen = ""
			if got := get(t, srv, tc.token); got != tc.want {
				t.Fatalf("got %d, want %d", got, tc.want)
			}
			if tc.want == http.StatusOK && seen != userID {
				t.Errorf("handler saw user %q, want %q", seen, userID)
			}
		})
	}

	for _, secret := range []string{token, revoked} {
		if strings.Contains(logs.String(), secret) {
			t.Errorf("a log line contains a plaintext token:\n%s", logs.String())
		}
	}
}

func TestRejectsAccessTokens(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })
	token, _, err := db.NewAccessTokenStore(pool).Create(ctx, userID, "mcp")
	if err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(appmiddleware.Authenticates(pool, testSecret)(appmiddleware.RejectsAccessTokens(okHandler)))
	t.Cleanup(srv.Close)
	if got := get(t, srv, token); got != http.StatusForbidden {
		t.Errorf("token: got %d, want 403", got)
	}
	if got := get(t, srv, testutil.SignedToken(t, userID, testSecret)); got != http.StatusOK {
		t.Errorf("JWT: got %d, want 200", got)
	}
}

// A JWT signed before its user's token generation moves is refused through
// Authenticates, while a personal access token is not a session and keeps
// working.
func TestAuthenticates_RejectsJWTAfterGenerationBump(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })
	accessToken, _, err := db.NewAccessTokenStore(pool).Create(ctx, userID, "mcp")
	if err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(appmiddleware.Authenticates(pool, testSecret)(okHandler))
	t.Cleanup(srv.Close)
	before := testutil.SignedToken(t, userID, testSecret)
	if got := get(t, srv, before); got != http.StatusOK {
		t.Fatalf("before the bump: got %d, want 200", got)
	}

	if err := authkitdb.BumpTokenGeneration(ctx, pool, userID); err != nil {
		t.Fatal(err)
	}
	if got := get(t, srv, before); got != http.StatusUnauthorized {
		t.Errorf("JWT issued before the bump: got %d, want 401", got)
	}
	after, err := appmiddleware.Tokens(pool).SignToken(ctx, testSecret, userID, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if got := get(t, srv, after); got != http.StatusOK {
		t.Errorf("JWT issued after the bump: got %d, want 200", got)
	}
	if got := get(t, srv, accessToken); got != http.StatusOK {
		t.Errorf("access token: got %d, want 200", got)
	}
}

// A JWT naming another app is refused; one naming none, as every token minted
// before app scoping does, is not.
func TestAuthenticates_ChecksIssuerAndAudience(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	srv := httptest.NewServer(appmiddleware.Authenticates(pool, testSecret)(okHandler))
	t.Cleanup(srv.Close)
	for _, tc := range []struct {
		name   string
		config authmiddleware.TokenConfig
		want   int
	}{
		{"Levitate's", appmiddleware.Tokens(pool), http.StatusOK},
		{"unscoped", authmiddleware.TokenConfig{}, http.StatusOK},
		{"another app's", authmiddleware.TokenConfig{Issuer: "macro-ratio-api", Audience: "macro-ratio"}, http.StatusUnauthorized},
	} {
		token, err := tc.config.SignToken(ctx, testSecret, userID, time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		if got := get(t, srv, token); got != tc.want {
			t.Errorf("%s JWT: got %d, want %d", tc.name, got, tc.want)
		}
	}
}
