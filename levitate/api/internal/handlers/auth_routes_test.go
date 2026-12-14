package handlers_test

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/Spinner-Industries/levitate/auth-kit/apple"
	authhandlers "github.com/Spinner-Industries/levitate/auth-kit/handlers"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/golang-jwt/jwt/v5"
)

func TestEmailPasswordRoutesNotFound(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	for _, path := range []string{"/auth/email/register", "/auth/email/login"} {
		t.Run(path, func(t *testing.T) {
			resp := doRequest(t, http.MethodPost, srv.URL+"/levitate/v1"+path, "", `{}`)
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusNotFound {
				t.Fatalf("POST %s: got %d, want 404", path, resp.StatusCode)
			}
		})
	}
}

func TestLocalAppleSDKStubSignsIn(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "users")
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{
		AppleSDKStub: true,
	})

	body := `{"identity_token":"` + apple.LocalSDKStubToken + `","authorization_code":"local-code"}`
	resp := doRequest(t, http.MethodPost, srv.URL+"/levitate/v1/auth/apple", "", body)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		message, _ := io.ReadAll(resp.Body)
		t.Fatalf("POST /auth/apple with local stub: got %d, want 200: %s", resp.StatusCode, message)
	}
	if contentType := resp.Header.Get("Content-Type"); !strings.Contains(contentType, "application/json") {
		t.Errorf("Content-Type = %q, want application/json", contentType)
	}
}

func TestAppleSignInRequiresAuthorizationCode(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{AppleSDKStub: true})
	body := `{"identity_token":"` + apple.LocalSDKStubToken + `"}`
	resp := doRequest(t, http.MethodPost, srv.URL+"/levitate/v1/auth/apple", "", body)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("POST /auth/apple without authorization code = %d, want 400", resp.StatusCode)
	}
}

// The fixture token is a hardcoded credential in the repository, so the only
// thing standing between it and a real sign-in is the stub being off. Guard it.
func TestLocalAppleSDKStubRejectedWhenDisabled(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "users")
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{
		AppleSDKStub: false,
	})

	body := `{"identity_token":"` + apple.LocalSDKStubToken + `","authorization_code":"local-code"}`
	resp := doRequest(t, http.MethodPost, srv.URL+"/levitate/v1/auth/apple", "", body)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		message, _ := io.ReadAll(resp.Body)
		t.Fatalf("POST /auth/apple with stub disabled: got %d, want 401: %s", resp.StatusCode, message)
	}
}

const (
	iosClientID = "ScotSpinner.Levitate"
	webClientID = "com.example.levitate.web"
	webRedirect = "https://levitate.example"
)

// appleStub is a stand-in for appleid.apple.com that records the exchange it was
// asked to perform, so a test can assert which client the API authenticated as.
type appleStub struct {
	clientID    string
	redirectURI string
	// subject is the "sub" of the id_token the exchange returns: the Apple
	// account the authorization code belongs to.
	subject string
	status  int
	body        string
}

// newAppleClientSet wires the production client shape — native iOS plus web
// Services ID with its registered redirect URI — against a stub Apple.
func newAppleClientSet(t *testing.T, stub *appleStub) *apple.ClientSet {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	pemKey := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		stub.clientID = r.Form.Get("client_id")
		stub.redirectURI = r.Form.Get("redirect_uri")
		if stub.status != 0 {
			w.WriteHeader(stub.status)
			_, _ = io.WriteString(w, stub.body)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		idToken, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
			"iss": "https://appleid.apple.com", "aud": stub.clientID, "sub": stub.subject,
		}).SignedString([]byte("apple-signs-this"))
		_, _ = io.WriteString(w, `{"refresh_token":"refresh-`+stub.clientID+`","id_token":"`+idToken+`"}`)
	}))
	t.Cleanup(server.Close)

	set, err := apple.NewClientSet(
		apple.ClientConfig{
			TeamID: "TEAM", KeyID: "KEY", ClientID: iosClientID,
			PrivateKey: pemKey, BaseURL: server.URL, HTTPClient: server.Client(),
		},
		apple.ClientConfig{
			TeamID: "TEAM", KeyID: "KEY", ClientID: webClientID, RedirectURI: webRedirect,
			PrivateKey: pemKey, BaseURL: server.URL, HTTPClient: server.Client(),
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	return set
}

// verifierFor stubs identity-token verification, standing in for Apple's JWKS.
// The audience is what the real verifier would return after checking the
// signature and the APPLE_ALLOWED_AUDIENCES allowlist.
func verifierFor(appleUserID, audience string) authhandlers.AppleTokenVerifier {
	return func(_ context.Context, _ string, allowed []string) (apple.TokenResult, error) {
		for _, candidate := range allowed {
			if candidate == audience {
				return apple.TokenResult{UserID: appleUserID, Email: appleUserID + "@example.com", Audience: audience}, nil
			}
		}
		return apple.TokenResult{}, errors.New("unexpected audience")
	}
}

// The production bug: every code was exchanged using the native iOS client ID,
// so a web token minted for the Services ID failed at Apple with a 401.
func TestAppleSignInExchangesWithTheVerifiedAudienceClient(t *testing.T) {
	for _, tc := range []struct {
		name            string
		audience        string
		wantRedirectURI string
	}{
		{"iOS app", iosClientID, ""},
		{"web popup", webClientID, webRedirect},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pool := testutil.Connect(t)
			testutil.Truncate(t, pool, "apple_credentials", "users")
			cipher, err := apple.NewTokenCipher(bytes.Repeat([]byte{5}, 32))
			if err != nil {
				t.Fatal(err)
			}
			appleUserID := "apple-user-" + tc.audience
			stub := &appleStub{subject: appleUserID}
			srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{
				AppleAllowedAudiences: []string{iosClientID, webClientID},
				AppleClient:           newAppleClientSet(t, stub),
				AppleVerifier:         verifierFor(appleUserID, tc.audience),
				AppleTokenCipher:      cipher,
			})

			body := `{"identity_token":"signed-by-apple","authorization_code":"one-time-code"}`
			resp := doRequest(t, http.MethodPost, srv.URL+"/levitate/v1/auth/apple", "", body)
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				message, _ := io.ReadAll(resp.Body)
				t.Fatalf("POST /auth/apple = %d, want 200: %s", resp.StatusCode, message)
			}
			if stub.clientID != tc.audience {
				t.Errorf("exchanged as client_id %q, want %q", stub.clientID, tc.audience)
			}
			if stub.redirectURI != tc.wantRedirectURI {
				t.Errorf("redirect_uri = %q, want %q", stub.redirectURI, tc.wantRedirectURI)
			}

			var storedClientID string
			var encrypted []byte
			if err := pool.QueryRow(context.Background(),
				`SELECT c.client_id, c.encrypted_refresh_token FROM apple_credentials c
				 JOIN users u ON u.id = c.user_id WHERE u.apple_id = $1`, appleUserID,
			).Scan(&storedClientID, &encrypted); err != nil {
				t.Fatalf("load stored credential: %v", err)
			}
			if storedClientID != tc.audience {
				t.Errorf("stored client_id = %q, want %q", storedClientID, tc.audience)
			}
			plaintext, err := cipher.Decrypt(encrypted)
			if err != nil || plaintext != "refresh-"+tc.audience {
				t.Errorf("stored refresh token = %q, %v", plaintext, err)
			}
		})
	}
}

// An audience that passed the allowlist but has no configured client must be
// rejected outright — never exchanged against some other client.
func TestAppleSignInRejectsAudienceWithNoConfiguredClient(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "apple_credentials", "users")
	cipher, err := apple.NewTokenCipher(bytes.Repeat([]byte{6}, 32))
	if err != nil {
		t.Fatal(err)
	}
	stub := &appleStub{}
	const strayAudience = "ScotSpinner.Levitate.staging"
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{
		AppleAllowedAudiences: []string{iosClientID, webClientID, strayAudience},
		AppleClient:           newAppleClientSet(t, stub),
		AppleVerifier:         verifierFor("stray-audience-user", strayAudience),
		AppleTokenCipher:      cipher,
	})

	body := `{"identity_token":"signed-by-apple","authorization_code":"one-time-code"}`
	resp := doRequest(t, http.MethodPost, srv.URL+"/levitate/v1/auth/apple", "", body)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		message, _ := io.ReadAll(resp.Body)
		t.Fatalf("POST /auth/apple = %d, want 401: %s", resp.StatusCode, message)
	}
	if stub.clientID != "" {
		t.Errorf("unconfigured audience reached Apple as client_id %q", stub.clientID)
	}
	var users int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM users WHERE apple_id = 'stray-audience-user'`).Scan(&users); err != nil || users != 0 {
		t.Fatalf("rejected sign-in created %d users: %v", users, err)
	}
}

// Diagnostics have to be useful without ever carrying a credential.
func TestAppleSignInFailureLogsAreSafeAndDiagnostic(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "apple_credentials", "users")
	cipher, err := apple.NewTokenCipher(bytes.Repeat([]byte{8}, 32))
	if err != nil {
		t.Fatal(err)
	}
	stub := &appleStub{status: http.StatusBadRequest, body: `{"error":"invalid_client"}`}
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{
		AppleAllowedAudiences: []string{iosClientID, webClientID},
		AppleClient:           newAppleClientSet(t, stub),
		AppleVerifier:         verifierFor("diagnostics-user", webClientID),
		AppleTokenCipher:      cipher,
	})

	var logs bytes.Buffer
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })

	body := `{"identity_token":"secret-identity-token","authorization_code":"secret-authorization-code"}`
	resp := doRequest(t, http.MethodPost, srv.URL+"/levitate/v1/auth/apple", "", body)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("POST /auth/apple = %d, want 401", resp.StatusCode)
	}

	logged := logs.String()
	for _, want := range []string{"stage=code_exchange", "token_audience=" + webClientID, "category=invalid_client"} {
		if !strings.Contains(logged, want) {
			t.Errorf("log %q missing %q", logged, want)
		}
	}
	for _, secret := range []string{"secret-identity-token", "secret-authorization-code", "refresh-"} {
		if strings.Contains(logged, secret) {
			t.Fatalf("log leaked a credential (%q): %s", secret, logged)
		}
	}
}

// A victim's identity token paired with an authorization code from another
// Apple account (#3389) signs no one in and creates no user.
func TestAppleSignInRejectsCodeFromAnotherAccount(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "apple_credentials", "users")
	cipher, err := apple.NewTokenCipher(bytes.Repeat([]byte{9}, 32))
	if err != nil {
		t.Fatal(err)
	}
	stub := &appleStub{subject: "attacker-apple-user"}
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{
		AppleAllowedAudiences: []string{iosClientID, webClientID},
		AppleClient:           newAppleClientSet(t, stub),
		AppleVerifier:         verifierFor("victim-apple-user", iosClientID),
		AppleTokenCipher:      cipher,
	})

	body := `{"identity_token":"victims-identity-token","authorization_code":"attackers-code"}`
	resp := doRequest(t, http.MethodPost, srv.URL+"/levitate/v1/auth/apple", "", body)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		message, _ := io.ReadAll(resp.Body)
		t.Fatalf("POST /auth/apple = %d, want 401: %s", resp.StatusCode, message)
	}
	var users int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM users`).Scan(&users); err != nil || users != 0 {
		t.Fatalf("rejected sign-in left %d users: %v", users, err)
	}
}

// The token POST /auth/apple returns is accepted by the API, and POST
// /auth/logout-all revokes it.
func TestLogoutEverywhereRevokesSessions(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "users")
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{AppleSDKStub: true})

	signIn := func() string {
		t.Helper()
		body := `{"identity_token":"` + apple.LocalSDKStubToken + `","authorization_code":"local-code"}`
		resp := doRequest(t, http.MethodPost, srv.URL+"/levitate/v1/auth/apple", "", body)
		defer resp.Body.Close()
		var out struct{ Token string }
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil || out.Token == "" {
			t.Fatalf("sign in: status %d, %v", resp.StatusCode, err)
		}
		return out.Token
	}
	status := func(method, path, token string) int {
		t.Helper()
		resp := doRequest(t, method, srv.URL+"/levitate/v1"+path, token, "")
		resp.Body.Close()
		return resp.StatusCode
	}

	if got := status(http.MethodPost, "/auth/logout-all", ""); got != http.StatusUnauthorized {
		t.Fatalf("logout-all without a token = %d, want 401", got)
	}
	phone, web := signIn(), signIn()
	if got := status(http.MethodGet, "/user-profile", phone); got != http.StatusOK {
		t.Fatalf("GET /user-profile before logout = %d, want 200", got)
	}
	if got := status(http.MethodPost, "/auth/logout-all", web); got != http.StatusNoContent {
		t.Fatalf("logout-all = %d, want 204", got)
	}
	for name, token := range map[string]string{"phone": phone, "web": web} {
		if got := status(http.MethodGet, "/user-profile", token); got != http.StatusUnauthorized {
			t.Errorf("%s session after logout-all = %d, want 401", name, got)
		}
	}
	if got := status(http.MethodGet, "/user-profile", signIn()); got != http.StatusOK {
		t.Errorf("fresh sign-in after logout-all = %d, want 200", got)
	}
}
