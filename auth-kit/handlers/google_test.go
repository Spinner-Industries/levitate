package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/Spinner-Industries/levitate/auth-kit/apple"
	"github.com/Spinner-Industries/levitate/auth-kit/db"
	"github.com/Spinner-Industries/levitate/auth-kit/google"
	"github.com/Spinner-Industries/levitate/auth-kit/handlers"
	"github.com/Spinner-Industries/levitate/auth-kit/internal/testdb"
	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const googleClientID = "123-web.apps.googleusercontent.com"

var jwtSecret = []byte("test-secret")

// fakeGoogle is Google's token endpoint. Each exchange answers with the next
// response; the id_token it hands back is what the fake verifier accepts.
type fakeGoogle struct {
	mu        sync.Mutex
	status    int
	responses []string
}

func (f *fakeGoogle) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	_ = r.ParseForm()
	if r.URL.Path != "/token" || r.Form.Get("code") == "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if f.status != 0 {
		w.WriteHeader(f.status)
		_, _ = io.WriteString(w, `{"error":"invalid_grant"}`)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = io.WriteString(w, f.responses[0])
	f.responses = f.responses[1:]
}

func googleClient(t *testing.T, fake *fakeGoogle) *google.Client {
	t.Helper()
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	client, err := google.NewClient(google.ClientConfig{
		ClientID: googleClientID, ClientSecret: "client-secret",
		BaseURL: server.URL, HTTPClient: server.Client(),
	})
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func testCipher(t *testing.T) *apple.TokenCipher {
	t.Helper()
	cipher, err := apple.NewTokenCipher(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	return cipher
}

// verifyAs accepts only the id_token the fake exchange returned, and only for
// the configured client, as google.VerifyToken would.
func verifyAs(sub, email string) handlers.GoogleTokenVerifier {
	return func(_ context.Context, idToken string, allowedAudiences []string) (google.TokenResult, error) {
		if idToken != "id-token-"+sub || len(allowedAudiences) != 1 || allowedAudiences[0] != googleClientID {
			return google.TokenResult{}, errors.New("rejected")
		}
		return google.TokenResult{UserID: sub, Email: email, Audience: googleClientID}, nil
	}
}

func googleHandler(pool *pgxpool.Pool, client *google.Client, cipher *apple.TokenCipher, verifier handlers.GoogleTokenVerifier) *handlers.AuthHandler {
	return handlers.NewAuthHandlerWithConfig(pool, jwtSecret, handlers.AuthHandlerConfig{
		GoogleClient:   client,
		GoogleCipher:   cipher,
		GoogleVerifier: verifier,
	})
}

func signInWithGoogle(t *testing.T, handler *handlers.AuthHandler, body string) *httptest.ResponseRecorder {
	t.Helper()
	recorder := httptest.NewRecorder()
	handler.SignInWithGoogle(recorder, httptest.NewRequest(http.MethodPost, "/auth/google", strings.NewReader(body)))
	return recorder
}

// tokenSubject returns the user ID in a { "token": ... } response.
func tokenSubject(t *testing.T, recorder *httptest.ResponseRecorder) string {
	t.Helper()
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body %q", recorder.Code, recorder.Body.String())
	}
	if got := recorder.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("Content-Type = %q", got)
	}
	var body map[string]string
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil || len(body) != 1 || body["token"] == "" {
		t.Fatalf("body = %q, want { token }", recorder.Body.String())
	}
	token, err := jwt.Parse(body["token"], func(*jwt.Token) (any, error) { return jwtSecret, nil })
	if err != nil {
		t.Fatalf("issued token: %v", err)
	}
	sub, _ := token.Claims.GetSubject()
	return sub
}

func storedRefreshToken(t *testing.T, pool *pgxpool.Pool, cipher *apple.TokenCipher, userID string) string {
	t.Helper()
	credentials, err := db.GoogleCredentialsForUser(context.Background(), pool, userID)
	if err != nil {
		t.Fatal(err)
	}
	if len(credentials) != 1 || credentials[0].ClientID != googleClientID {
		t.Fatalf("credentials = %+v, want one for %s", credentials, googleClientID)
	}
	refresh, err := cipher.Decrypt(credentials[0].EncryptedRefreshToken)
	if err != nil {
		t.Fatal(err)
	}
	return refresh
}

func TestSignInWithGoogle_NewUser(t *testing.T) {
	pool, _ := testdb.Connect(t)
	cipher := testCipher(t)
	fake := &fakeGoogle{responses: []string{`{"id_token":"id-token-google-sub","refresh_token":"refresh-1"}`}}
	handler := googleHandler(pool, googleClient(t, fake), cipher, verifyAs("google-sub", "person@example.com"))

	userID := tokenSubject(t, signInWithGoogle(t, handler, `{"code":"one-time-code"}`))

	var googleID, email string
	if err := pool.QueryRow(context.Background(),
		`SELECT google_id, email FROM users WHERE id = $1`, userID,
	).Scan(&googleID, &email); err != nil {
		t.Fatalf("load user: %v", err)
	}
	if googleID != "google-sub" || email != "person@example.com" {
		t.Fatalf("user = %s %s", googleID, email)
	}
	if refresh := storedRefreshToken(t, pool, cipher, userID); refresh != "refresh-1" {
		t.Fatalf("stored refresh token = %q, want refresh-1", refresh)
	}
}

func TestSignInWithGoogle_ReturningUserWithoutRefreshTokenKeepsCredential(t *testing.T) {
	pool, _ := testdb.Connect(t)
	cipher := testCipher(t)
	fake := &fakeGoogle{responses: []string{
		`{"id_token":"id-token-google-sub","refresh_token":"refresh-1"}`,
		// Google issues a refresh token only on first consent.
		`{"id_token":"id-token-google-sub"}`,
	}}
	handler := googleHandler(pool, googleClient(t, fake), cipher, verifyAs("google-sub", "person@example.com"))

	first := tokenSubject(t, signInWithGoogle(t, handler, `{"code":"first-code"}`))
	second := tokenSubject(t, signInWithGoogle(t, handler, `{"code":"second-code"}`))

	if second != first {
		t.Fatalf("returning user signed in as %s, want %s", second, first)
	}
	if refresh := storedRefreshToken(t, pool, cipher, first); refresh != "refresh-1" {
		t.Fatalf("stored refresh token = %q, want the first sign-in's refresh-1", refresh)
	}
}

func TestSignInWithGoogle_NeverLinksAnAccountByEmail(t *testing.T) {
	pool, _ := testdb.Connect(t)
	passwordUserID, err := db.CreateEmailUser(context.Background(), pool, "person@example.com", "hash")
	if err != nil {
		t.Fatal(err)
	}
	fake := &fakeGoogle{responses: []string{`{"id_token":"id-token-google-sub","refresh_token":"refresh-1"}`}}
	handler := googleHandler(pool, googleClient(t, fake), testCipher(t), verifyAs("google-sub", "person@example.com"))

	if userID := tokenSubject(t, signInWithGoogle(t, handler, `{"code":"one-time-code"}`)); userID == passwordUserID {
		t.Fatal("Google sign-in signed into the password account that shares its email")
	}
}

func TestSignInWithGoogle_VerifyFailure(t *testing.T) {
	pool, _ := testdb.Connect(t)
	// The exchange hands back a token the verifier does not accept.
	fake := &fakeGoogle{responses: []string{`{"id_token":"id-token-someone-else","refresh_token":"refresh-1"}`}}
	handler := googleHandler(pool, googleClient(t, fake), testCipher(t), verifyAs("google-sub", "person@example.com"))

	recorder := signInWithGoogle(t, handler, `{"code":"one-time-code"}`)

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", recorder.Code)
	}
	var users int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM users`).Scan(&users); err != nil {
		t.Fatal(err)
	}
	if users != 0 {
		t.Fatalf("%d users created from an unverified token", users)
	}
}

// The cases below fail before the database is touched, so they need none.

func TestSignInWithGoogle_Unconfigured(t *testing.T) {
	fake := &fakeGoogle{responses: []string{`{"id_token":"id-token-google-sub"}`}}
	for _, tc := range []struct {
		name    string
		handler *handlers.AuthHandler
	}{
		{"no Google client", handlers.NewAuthHandler(nil, jwtSecret)},
		{"no cipher", googleHandler(nil, googleClient(t, fake), nil, verifyAs("google-sub", "person@example.com"))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if recorder := signInWithGoogle(t, tc.handler, `{"code":"one-time-code"}`); recorder.Code != http.StatusServiceUnavailable {
				t.Fatalf("status = %d, want 503", recorder.Code)
			}
		})
	}
}

func TestSignInWithGoogle_InvalidBody(t *testing.T) {
	handler := googleHandler(nil, googleClient(t, &fakeGoogle{}), testCipher(t), verifyAs("google-sub", "person@example.com"))
	for _, body := range []string{``, `not json`, `{}`, `{"code":""}`} {
		if recorder := signInWithGoogle(t, handler, body); recorder.Code != http.StatusBadRequest {
			t.Fatalf("body %q: status = %d, want 400", body, recorder.Code)
		}
	}
}

func TestSignInWithGoogle_ExchangeFailure(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		want   int
	}{
		{"spent code", http.StatusBadRequest, http.StatusUnauthorized},
		{"Google down", http.StatusInternalServerError, http.StatusServiceUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			handler := googleHandler(nil, googleClient(t, &fakeGoogle{status: tc.status}), testCipher(t), verifyAs("google-sub", "person@example.com"))
			if recorder := signInWithGoogle(t, handler, `{"code":"one-time-code"}`); recorder.Code != tc.want {
				t.Fatalf("status = %d, want %d", recorder.Code, tc.want)
			}
		})
	}
}

// With sends off, a configured Google client is never called.
func TestSignInWithGoogle_SendsOff(t *testing.T) {
	var requests int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
	}))
	t.Cleanup(server.Close)
	client, err := google.NewClient(google.ClientConfig{
		ClientID: googleClientID, ClientSecret: "client-secret",
		BaseURL: server.URL, HTTPClient: server.Client(),
	})
	if err != nil {
		t.Fatal(err)
	}
	var verifications int
	handler := handlers.NewAuthHandlerWithConfig(nil, jwtSecret, handlers.AuthHandlerConfig{
		GoogleClient: client,
		GoogleCipher: testCipher(t),
		GoogleVerifier: func(context.Context, string, []string) (google.TokenResult, error) {
			verifications++
			return google.TokenResult{}, errors.New("unreachable")
		},
		SendsOff: true,
	})
	if recorder := signInWithGoogle(t, handler, `{"code":"one-time-code"}`); recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", recorder.Code)
	}
	if requests != 0 || verifications != 0 {
		t.Fatalf("Google reached with sends off: %d requests, %d verifications", requests, verifications)
	}
}
