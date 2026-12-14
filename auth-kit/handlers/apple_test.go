package handlers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Spinner-Industries/levitate/auth-kit/apple"
	"github.com/Spinner-Industries/levitate/auth-kit/db"
	"github.com/Spinner-Industries/levitate/auth-kit/handlers"
	"github.com/Spinner-Industries/levitate/auth-kit/internal/testdb"
	"github.com/Spinner-Industries/levitate/auth-kit/middleware"
)

// fakeAppleExchange answers every code with a refresh token whose id_token
// names subject.
type fakeAppleExchange struct{ subject string }

func (f fakeAppleExchange) ExchangeAuthorizationCode(context.Context, string, string) (apple.CodeExchange, error) {
	return apple.CodeExchange{RefreshToken: "refresh", Subject: f.subject}, nil
}

func verifyAppleAs(sub string) handlers.AppleTokenVerifier {
	return func(context.Context, string, []string) (apple.TokenResult, error) {
		return apple.TokenResult{UserID: sub, Audience: "ScotSpinner.Levitate"}, nil
	}
}

// A victim's identity token paired with a code from the attacker's own Apple
// account is refused before any user is looked up or created.
func TestSignInWithApple_RejectsCodeFromAnotherAccount(t *testing.T) {
	h := handlers.NewAuthHandlerWithConfig(nil, jwtSecret, handlers.AuthHandlerConfig{
		AllowedAudiences: []string{"ScotSpinner.Levitate"},
		AppleClients:     fakeAppleExchange{subject: "attacker"},
		AppleVerifier:    verifyAppleAs("victim"),
		TokenCipher:      testCipher(t),
	})
	req := httptest.NewRequest(http.MethodPost, "/auth/apple",
		strings.NewReader(`{"identity_token":"victim-token","authorization_code":"attacker-code"}`))
	rec := httptest.NewRecorder()
	h.SignInWithApple(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401; body %s", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), `"token"`) {
		t.Fatalf("a token was issued: %s", rec.Body)
	}
}

func TestLogoutEverywhere_RequiresAUser(t *testing.T) {
	h := handlers.NewAuthHandler(nil, jwtSecret)
	rec := httptest.NewRecorder()
	h.LogoutEverywhere(rec, httptest.NewRequest(http.MethodPost, "/auth/logout-all", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
}

// Signing out everywhere revokes every session the user had, the one that
// asked included, and a fresh sign-in works again.
func TestLogoutEverywhere_RevokesEarlierTokens(t *testing.T) {
	pool, _ := testdb.Connect(t)
	tokens := middleware.TokenConfig{Issuer: "test-api", Audience: "test", Generation: db.TokenGenerationLookup(pool)}
	h := handlers.NewAuthHandlerWithConfig(pool, jwtSecret, handlers.AuthHandlerConfig{Tokens: tokens})
	authenticated := middleware.JWTAuthWithConfig(jwtSecret, tokens)

	signIn := func(path string) string {
		t.Helper()
		rec := httptest.NewRecorder()
		body := strings.NewReader(`{"email":"out@example.com","password":"long-enough"}`)
		if path == "register" {
			h.RegisterWithEmail(rec, httptest.NewRequest(http.MethodPost, "/auth/email/register", body))
		} else {
			h.LoginWithEmail(rec, httptest.NewRequest(http.MethodPost, "/auth/email/login", body))
		}
		var out struct{ Token string }
		if err := json.NewDecoder(rec.Body).Decode(&out); err != nil || out.Token == "" {
			t.Fatalf("%s: status %d, %v", path, rec.Code, err)
		}
		return out.Token
	}
	call := func(handler http.Handler, token string) int {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec.Code
	}
	ok := authenticated(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	logout := authenticated(http.HandlerFunc(h.LogoutEverywhere))

	phone := signIn("register")
	laptop := signIn("login")
	if code := call(ok, phone); code != http.StatusOK {
		t.Fatalf("before logout: status = %d, want 200", code)
	}
	if code := call(logout, laptop); code != http.StatusNoContent {
		t.Fatalf("logout-all: status = %d, want 204", code)
	}
	for name, token := range map[string]string{"phone": phone, "laptop": laptop} {
		if code := call(ok, token); code != http.StatusUnauthorized {
			t.Fatalf("%s after logout: status = %d, want 401", name, code)
		}
	}
	if code := call(ok, signIn("login")); code != http.StatusOK {
		t.Fatalf("fresh sign-in after logout: status = %d, want 200", code)
	}
}

// recordingAppleClient counts every call that would have reached Apple.
type recordingAppleClient struct{ exchanges, verifications int }

func (c *recordingAppleClient) ExchangeAuthorizationCode(context.Context, string, string) (apple.CodeExchange, error) {
	c.exchanges++
	return apple.CodeExchange{RefreshToken: "refresh", Subject: "apple-sub"}, nil
}

func (c *recordingAppleClient) verify(context.Context, string, []string) (apple.TokenResult, error) {
	c.verifications++
	return apple.TokenResult{UserID: "apple-sub", Audience: "ScotSpinner.Levitate"}, nil
}

// With sends off, a configured Apple client is never called: not to verify
// the identity token (Apple's keys) and not to exchange the code.
func TestSignInWithApple_SendsOff(t *testing.T) {
	client := &recordingAppleClient{}
	h := handlers.NewAuthHandlerWithConfig(nil, jwtSecret, handlers.AuthHandlerConfig{
		AllowedAudiences: []string{"ScotSpinner.Levitate"},
		AppleClients:     client,
		AppleVerifier:    client.verify,
		TokenCipher:      testCipher(t),
		SendsOff:         true,
	})
	req := httptest.NewRequest(http.MethodPost, "/auth/apple",
		strings.NewReader(`{"identity_token":"token","authorization_code":"code"}`))
	rec := httptest.NewRecorder()
	h.SignInWithApple(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503; body %s", rec.Code, rec.Body)
	}
	if client.exchanges != 0 || client.verifications != 0 {
		t.Fatalf("Apple reached with sends off: %d exchanges, %d verifications", client.exchanges, client.verifications)
	}
}
