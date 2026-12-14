package google

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func testClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	client, err := NewClient(ClientConfig{
		ClientID: testClientID, ClientSecret: "client-secret",
		BaseURL: server.URL, HTTPClient: server.Client(),
	})
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func TestNewClientRequiresCredentials(t *testing.T) {
	if _, err := NewClient(ClientConfig{ClientSecret: "secret"}); err == nil {
		t.Fatal("client without a client ID accepted")
	}
	if _, err := NewClient(ClientConfig{ClientID: testClientID}); err == nil {
		t.Fatal("client without a client secret accepted")
	}
}

func TestClientExchange(t *testing.T) {
	for _, tc := range []struct {
		name        string
		body        string
		wantRefresh string
	}{
		{"with a refresh token", `{"id_token":"id-token","refresh_token":"refresh-secret","access_token":"access-secret","expires_in":3599}`, "refresh-secret"},
		// Google only issues a refresh token on the first consent.
		{"without a refresh token", `{"id_token":"id-token","access_token":"access-secret","expires_in":3599}`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/token" || r.Method != http.MethodPost {
					t.Fatalf("request = %s %s", r.Method, r.URL.Path)
				}
				_ = r.ParseForm()
				for key, want := range map[string]string{
					"client_id": testClientID, "client_secret": "client-secret", "code": "one-time-code",
					"grant_type": "authorization_code", "redirect_uri": "postmessage",
				} {
					if got := r.Form.Get(key); got != want {
						t.Errorf("%s = %q, want %q", key, got, want)
					}
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, tc.body)
			})

			result, err := client.Exchange(context.Background(), "one-time-code")
			if err != nil {
				t.Fatalf("Exchange: %v", err)
			}
			if result.IDToken != "id-token" || result.RefreshToken != tc.wantRefresh {
				t.Fatalf("Exchange = %+v", result)
			}
		})
	}
}

func TestClientExchangeFailures(t *testing.T) {
	for _, tc := range []struct {
		name      string
		status    int
		body      string
		category  string
		retryable bool
	}{
		{"spent code", http.StatusBadRequest, `{"error":"invalid_grant","error_description":"Bad Request"}`, "invalid_grant", false},
		{"bad client secret", http.StatusUnauthorized, `{"error":"invalid_client"}`, "invalid_client", false},
		{"server error", http.StatusInternalServerError, `{"error":"internal_failure","id_token":"must-not-leak"}`, categoryUnrecognized, true},
		{"no id_token", http.StatusOK, `{"access_token":"access-secret"}`, categoryMalformedResponse, true},
		{"non-JSON success", http.StatusOK, `<html>proxy</html>`, categoryMalformedResponse, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := testClient(t, func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.body)
			})
			_, err := client.Exchange(context.Background(), "code-must-not-leak")
			if err == nil {
				t.Fatal("Exchange succeeded")
			}
			if ErrorCategory(err) != tc.category || IsRetryable(err) != tc.retryable {
				t.Fatalf("Exchange error category=%q retryable=%v, want %q %v", ErrorCategory(err), IsRetryable(err), tc.category, tc.retryable)
			}
			if strings.Contains(err.Error(), "must-not-leak") || strings.Contains(err.Error(), "client-secret") {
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
		{"success", http.StatusOK, "{}", false, false},
		{"already revoked", http.StatusBadRequest, `{"error":"invalid_token","error_description":"Token expired or revoked"}`, false, false},
		{"other 4xx", http.StatusBadRequest, `{"error":"invalid_request"}`, true, false},
		{"server error", http.StatusBadGateway, "failure", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
				_ = r.ParseForm()
				if r.URL.Path != "/revoke" || r.Method != http.MethodPost || r.Form.Get("token") != "refresh-secret" {
					t.Fatalf("unexpected revoke request: %s %s %v", r.Method, r.URL.Path, r.Form)
				}
				if got := r.Header.Get("Content-Type"); got != "application/x-www-form-urlencoded" {
					t.Fatalf("Content-Type = %q", got)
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
	if err == nil || !IsRetryable(err) || ErrorCategory(err) != categoryNetwork {
		t.Fatalf("Revoke error = %v (category %s)", err, ErrorCategory(err))
	}
}

func TestErrorCategoryIsSanitized(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
		want string
	}{
		{"documented Google error", `{"error":"invalid_client"}`, "invalid_client"},
		{"undocumented Google error", `{"error":"teapot-with-a-secret"}`, categoryUnrecognized},
		{"non-JSON body", `<html>gateway error</html>`, categoryUnrecognized},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := testClient(t, func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = io.WriteString(w, tc.body)
			})
			_, err := client.Exchange(context.Background(), "code")
			if got := ErrorCategory(err); got != tc.want {
				t.Fatalf("ErrorCategory = %q, want %q", got, tc.want)
			}
		})
	}
	if got := ErrorCategory(io.EOF); got != categoryUnknown {
		t.Fatalf("ErrorCategory(foreign error) = %q, want %q", got, categoryUnknown)
	}
}
