package apple

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func testClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	client, err := NewClient(ClientConfig{
		TeamID: "TEAM", KeyID: "KEY", ClientID: "com.example.app",
		PrivateKey: pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}),
		BaseURL:    server.URL, HTTPClient: server.Client(),
	})
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func TestClientExchangeAuthorizationCode(t *testing.T) {
	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/auth/token" || r.Method != http.MethodPost {
			t.Fatalf("request = %s %s", r.Method, r.URL.Path)
		}
		_ = r.ParseForm()
		if r.Form.Get("client_id") != "com.example.app" || r.Form.Get("code") != "one-time-code" || r.Form.Get("grant_type") != "authorization_code" {
			t.Fatalf("unexpected form: %v", r.Form)
		}
		if secret := r.Form.Get("client_secret"); secret == "" || strings.Contains(secret, "one-time-code") {
			t.Fatal("client_secret missing or leaked authorization code")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"refresh_token":"refresh-secret","access_token":"access-secret","token_type":"Bearer","expires_in":3600,"id_token":"`+idTokenFor(t, "apple-user")+`"}`)
	})

	exchange, err := client.ExchangeAuthorizationCode(context.Background(), "one-time-code")
	if err != nil || exchange.RefreshToken != "refresh-secret" || exchange.Subject != "apple-user" {
		t.Fatalf("ExchangeAuthorizationCode = %+v, %v", exchange, err)
	}
}

// idTokenFor is an id_token as Apple's token endpoint returns it. Its
// signature is not checked, so any key will do.
func idTokenFor(t *testing.T, subject string) string {
	t.Helper()
	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"iss": "https://appleid.apple.com", "sub": subject, "aud": "com.example.app",
	}).SignedString([]byte("unchecked"))
	if err != nil {
		t.Fatal(err)
	}
	return signed
}

// Without the id_token's subject the code cannot be bound to the identity
// token, so a response missing it is refused rather than trusted.
func TestClientExchangeRequiresIDTokenSubject(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
	}{
		{"no id_token", `{"refresh_token":"refresh-secret"}`},
		{"unparseable id_token", `{"refresh_token":"refresh-secret","id_token":"not-a-jwt"}`},
		{"id_token without sub", `{"refresh_token":"refresh-secret","id_token":"` + idTokenFor(t, "") + `"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := testClient(t, func(w http.ResponseWriter, _ *http.Request) {
				_, _ = io.WriteString(w, tc.body)
			})
			_, err := client.ExchangeAuthorizationCode(context.Background(), "code")
			if err == nil || ErrorCategory(err) != categoryMalformedResponse {
				t.Fatalf("ExchangeAuthorizationCode error = %v (category %s), want malformed_response", err, ErrorCategory(err))
			}
		})
	}
}

func TestClientExchangeErrorsAreRedacted(t *testing.T) {
	for _, status := range []int{http.StatusBadRequest, http.StatusInternalServerError} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			client := testClient(t, func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(status)
				_, _ = io.WriteString(w, `{"error":"invalid_grant","refresh_token":"must-not-leak"}`)
			})
			_, err := client.ExchangeAuthorizationCode(context.Background(), "code-must-not-leak")
			if err == nil || strings.Contains(err.Error(), "must-not-leak") || strings.Contains(err.Error(), "code-must-not-leak") {
				t.Fatalf("unredacted error: %v", err)
			}
		})
	}
}

func TestClientRevoke(t *testing.T) {
	for _, tc := range []struct {
		name      string
		status    int
		body      string
		wantErr   bool
		retryable bool
	}{
		{"success", http.StatusOK, "", false, false},
		{"already revoked", http.StatusBadRequest, `{"error":"invalid_token"}`, false, false},
		{"already invalid", http.StatusBadRequest, `{"error":"invalid_grant"}`, false, false},
		{"other 4xx", http.StatusUnauthorized, `{"error":"invalid_client"}`, true, true},
		{"server error", http.StatusBadGateway, "failure", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(r.Body)
				form, _ := url.ParseQuery(string(body))
				if r.URL.Path != "/auth/revoke" || form.Get("token") != "refresh-secret" || form.Get("token_type_hint") != "refresh_token" || form.Get("client_secret") == "" {
					t.Fatalf("unexpected revoke request: %s %v", r.URL.Path, form)
				}
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.body)
			})
			err := client.Revoke(context.Background(), "refresh-secret")
			if (err != nil) != tc.wantErr || IsRetryable(err) != tc.retryable {
				t.Fatalf("Revoke error = %v, retryable=%v", err, IsRetryable(err))
			}
			if err != nil && strings.Contains(err.Error(), "refresh-secret") {
				t.Fatalf("token leaked in error: %v", err)
			}
		})
	}
}

func TestClientRevokeTimeoutIsRetryable(t *testing.T) {
	client := testClient(t, func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(20 * time.Millisecond)
	})
	ctx, cancel := context.WithTimeout(context.Background(), time.Millisecond)
	defer cancel()
	err := client.Revoke(ctx, "refresh-secret")
	if err == nil || !IsRetryable(err) {
		t.Fatalf("Revoke error = %v", err)
	}
}

func testPrivateKeyPEM(t *testing.T) []byte {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
}

// testClientSet builds the production shape: a native client with no redirect
// URI and a web Services ID that must send one.
func testClientSet(t *testing.T, handler http.HandlerFunc) *ClientSet {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	key := testPrivateKeyPEM(t)
	set, err := NewClientSet(
		ClientConfig{
			TeamID: "TEAM", KeyID: "KEY", ClientID: "ScotSpinner.Levitate",
			PrivateKey: key, BaseURL: server.URL, HTTPClient: server.Client(),
		},
		ClientConfig{
			TeamID: "TEAM", KeyID: "KEY", ClientID: "com.example.levitate.web",
			PrivateKey: key, RedirectURI: "https://levitate.example",
			BaseURL: server.URL, HTTPClient: server.Client(),
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	return set
}

func TestClientSetExchangesWithSelectedClient(t *testing.T) {
	for _, tc := range []struct {
		name            string
		clientID        string
		wantRedirectURI string
	}{
		{"native iOS client sends no redirect URI", "ScotSpinner.Levitate", ""},
		{"web Services ID sends its registered redirect URI", "com.example.levitate.web", "https://levitate.example"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			set := testClientSet(t, func(w http.ResponseWriter, r *http.Request) {
				_ = r.ParseForm()
				if got := r.Form.Get("client_id"); got != tc.clientID {
					t.Errorf("client_id = %q, want %q", got, tc.clientID)
				}
				if got := r.Form.Get("redirect_uri"); got != tc.wantRedirectURI {
					t.Errorf("redirect_uri = %q, want %q", got, tc.wantRedirectURI)
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"refresh_token":"refresh-secret","id_token":"`+idTokenFor(t, "apple-user")+`"}`)
			})

			exchange, err := set.ExchangeAuthorizationCode(context.Background(), tc.clientID, "one-time-code")
			if err != nil || exchange.RefreshToken != "refresh-secret" {
				t.Fatalf("ExchangeAuthorizationCode = %+v, %v", exchange, err)
			}
		})
	}
}

func TestClientSetRejectsUnconfiguredClient(t *testing.T) {
	set := testClientSet(t, func(http.ResponseWriter, *http.Request) {
		t.Fatal("unconfigured client reached Apple")
	})

	_, err := set.ExchangeAuthorizationCode(context.Background(), "com.attacker.app", "code")
	if err == nil || ErrorCategory(err) != categoryUnknownClient || IsRetryable(err) {
		t.Fatalf("exchange with unconfigured client = %v (category %s)", err, ErrorCategory(err))
	}
	if err := set.Revoke(context.Background(), "com.attacker.app", "refresh-secret"); err == nil || ErrorCategory(err) != categoryUnknownClient {
		t.Fatalf("revoke with unconfigured client = %v", err)
	}
}

func TestClientSetRevokesWithMatchingClient(t *testing.T) {
	var seen string
	set := testClientSet(t, func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		seen = r.Form.Get("client_id")
		w.WriteHeader(http.StatusOK)
	})

	if err := set.Revoke(context.Background(), "com.example.levitate.web", "refresh-secret"); err != nil {
		t.Fatalf("Revoke: %v", err)
	}
	if seen != "com.example.levitate.web" {
		t.Fatalf("revoked as client_id %q, want the web Services ID", seen)
	}
}

func TestNewClientSetRejectsDuplicateAndEmptyConfiguration(t *testing.T) {
	key := testPrivateKeyPEM(t)
	duplicate := ClientConfig{TeamID: "TEAM", KeyID: "KEY", ClientID: "com.example.app", PrivateKey: key}
	if _, err := NewClientSet(duplicate, duplicate); err == nil {
		t.Fatal("duplicate client IDs accepted")
	}
	if _, err := NewClientSet(); err == nil {
		t.Fatal("empty client set accepted")
	}
}

func TestErrorCategoryIsSanitized(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
		want string
	}{
		{"documented Apple error", `{"error":"invalid_client"}`, "invalid_client"},
		{"undocumented Apple error", `{"error":"teapot-with-a-secret"}`, categoryUnrecognized},
		{"non-JSON body", `<html>gateway error</html>`, categoryUnrecognized},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := testClient(t, func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = io.WriteString(w, tc.body)
			})
			_, err := client.ExchangeAuthorizationCode(context.Background(), "code")
			if got := ErrorCategory(err); got != tc.want {
				t.Fatalf("ErrorCategory = %q, want %q", got, tc.want)
			}
			if strings.Contains(ErrorCategory(err), "secret") {
				t.Fatal("Apple response text leaked into the log category")
			}
		})
	}
}
