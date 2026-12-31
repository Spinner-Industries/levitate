package apns

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"

	"github.com/golang-jwt/jwt/v5"
)

func testKey(t *testing.T) (*ecdsa.PrivateKey, string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return key, string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
}

type seen struct {
	path, auth, topic, pushType string
	proto                       int
	body                        string
}

// testClient points a Client at an HTTP/2 TLS server standing in for both
// APNs hosts, the sandbox one under /sandbox.
func testClient(t *testing.T, handler func(w http.ResponseWriter, r *http.Request)) (*Client, *ecdsa.PrivateKey) {
	t.Helper()
	key, pemText := testKey(t)
	srv := httptest.NewUnstartedServer(http.HandlerFunc(handler))
	srv.EnableHTTP2 = true
	srv.StartTLS()
	t.Cleanup(srv.Close)
	c, err := NewClient(Config{TeamID: "TEAM123", KeyID: "KEY456", PrivateKey: pemText, Topic: "ScotSpinner.Levitate"})
	if err != nil {
		t.Fatal(err)
	}
	c.http = srv.Client()
	c.production = srv.URL
	c.sandbox = srv.URL + "/sandbox"
	return c, key
}

func TestClient_SendsSignedAlertOverHTTP2(t *testing.T) {
	var mu sync.Mutex
	var got []seen
	c, key := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		defer mu.Unlock()
		got = append(got, seen{path: r.URL.Path, auth: r.Header.Get("authorization"), topic: r.Header.Get("apns-topic"),
			pushType: r.Header.Get("apns-push-type"), proto: r.ProtoMajor, body: string(body)})
	})

	if err := c.Send(context.Background(), Notification{Token: "abc123", Payload: []byte(`{"aps":{}}`)}); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if err := c.Send(context.Background(), Notification{Token: "def456", Sandbox: true, Payload: []byte(`{}`)}); err != nil {
		t.Fatalf("Send sandbox: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(got) != 2 {
		t.Fatalf("requests: got %d, want 2", len(got))
	}
	if got[0].path != "/3/device/abc123" || got[1].path != "/sandbox/3/device/def456" {
		t.Errorf("paths: %q, %q", got[0].path, got[1].path)
	}
	if got[0].proto != 2 || got[0].topic != "ScotSpinner.Levitate" || got[0].pushType != "alert" || got[0].body != `{"aps":{}}` {
		t.Errorf("request: %+v", got[0])
	}
	if got[0].auth != got[1].auth {
		t.Errorf("provider token not reused between sends")
	}

	tok, err := jwt.Parse(got[0].auth[len("bearer "):], func(*jwt.Token) (any, error) { return &key.PublicKey, nil },
		jwt.WithValidMethods([]string{"ES256"}))
	if err != nil {
		t.Fatalf("provider token: %v", err)
	}
	if tok.Header["kid"] != "KEY456" {
		t.Errorf("kid: got %v", tok.Header["kid"])
	}
	if iss, _ := tok.Claims.GetIssuer(); iss != "TEAM123" {
		t.Errorf("iss: got %q", iss)
	}
}

func TestClient_TopicPerToken(t *testing.T) {
	const topic, fork = "ScotSpinner.Levitate", "com.example.fork"
	for _, tc := range []struct {
		name     string
		allowed  []string
		bundleID string
		want     string
	}{
		{"on the list", []string{topic, fork}, fork, fork},
		{"the default, left off the list", []string{fork}, topic, topic},
		{"not on the list", []string{topic, fork}, "com.example.other", topic},
		{"differs in case", []string{topic, fork}, "com.example.Fork", topic},
		{"none recorded", []string{topic, fork}, "", topic},
		{"no list", nil, fork, topic},
		{"no list, the default", nil, topic, topic},
		{"no list, none recorded", nil, "", topic},
	} {
		t.Run(tc.name, func(t *testing.T) {
			topics := make(chan string, 1)
			c, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
				topics <- r.Header.Get("apns-topic")
			})
			c.cfg.AllowedTopics = tc.allowed
			if err := c.Send(context.Background(), Notification{Token: "abc123", BundleID: tc.bundleID, Payload: []byte(`{}`)}); err != nil {
				t.Fatalf("Send: %v", err)
			}
			if got := <-topics; got != tc.want {
				t.Errorf("apns-topic: got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestClient_ReturnsAPNsReason(t *testing.T) {
	c, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusGone)
		io.WriteString(w, `{"reason":"Unregistered"}`)
	})
	err := c.Send(context.Background(), Notification{Token: "abc123", Payload: []byte(`{}`)})
	var apnsErr *Error
	if !errors.As(err, &apnsErr) || apnsErr.Status != http.StatusGone || apnsErr.Reason != "Unregistered" {
		t.Fatalf("Send: got %v, want 410 Unregistered", err)
	}
	if !IsUnregistered(err) {
		t.Error("IsUnregistered: got false for 410")
	}
}

func TestClient_ExpiredProviderTokenIsReissued(t *testing.T) {
	var mu sync.Mutex
	calls := 0
	c, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		calls++
		first := calls == 1
		mu.Unlock()
		if first {
			w.WriteHeader(http.StatusForbidden)
			io.WriteString(w, `{"reason":"ExpiredProviderToken"}`)
		}
	})
	if err := c.Send(context.Background(), Notification{Token: "abc123", Payload: []byte(`{}`)}); err == nil || IsPermanent(err) {
		t.Fatalf("first Send: got %v, want a retryable error", err)
	}
	if c.token != "" {
		t.Fatal("expired provider token kept for the next send")
	}
	if err := c.Send(context.Background(), Notification{Token: "abc123", Payload: []byte(`{}`)}); err != nil {
		t.Fatalf("second Send: %v", err)
	}
}

func TestErrorClassification(t *testing.T) {
	cases := []struct {
		err                     error
		unregistered, permanent bool
	}{
		{&Error{Status: 410, Reason: "Unregistered"}, true, true},
		{&Error{Status: 400, Reason: "BadDeviceToken"}, true, true},
		{&Error{Status: 400, Reason: "DeviceTokenNotForTopic"}, true, true},
		{&Error{Status: 400, Reason: "PayloadTooLarge"}, false, true},
		{&Error{Status: 403, Reason: "InvalidProviderToken"}, false, false},
		{&Error{Status: 429, Reason: "TooManyRequests"}, false, false},
		{&Error{Status: 503, Reason: "ServiceUnavailable"}, false, false},
		{errors.New("connection reset"), false, false},
	}
	for _, c := range cases {
		if got := IsUnregistered(c.err); got != c.unregistered {
			t.Errorf("IsUnregistered(%v) = %v, want %v", c.err, got, c.unregistered)
		}
		if got := IsPermanent(c.err); got != c.permanent {
			t.Errorf("IsPermanent(%v) = %v, want %v", c.err, got, c.permanent)
		}
	}
}

func TestConfigFromEnv(t *testing.T) {
	t.Setenv("APNS_KEY_ID", "")
	t.Setenv("APNS_TEAM_ID", "")
	t.Setenv("APNS_PRIVATE_KEY", "")
	t.Setenv("APNS_TOPIC", "")
	t.Setenv("APNS_ALLOWED_TOPICS", "")
	t.Setenv("APPLE_TEAM_ID", "")
	if _, ok := ConfigFromEnv(); ok {
		t.Fatal("ConfigFromEnv with nothing set: ok, want push disabled")
	}

	t.Setenv("APNS_KEY_ID", "KEY456")
	t.Setenv("APNS_PRIVATE_KEY", `-----BEGIN PRIVATE KEY-----\nabc\n-----END PRIVATE KEY-----`)
	t.Setenv("APNS_TOPIC", "ScotSpinner.Levitate.staging")
	if _, ok := ConfigFromEnv(); ok {
		t.Fatal("ConfigFromEnv without a team: ok, want push disabled")
	}
	t.Setenv("APPLE_TEAM_ID", "TEAM123")
	cfg, ok := ConfigFromEnv()
	if !ok || cfg.TeamID != "TEAM123" || cfg.Topic != "ScotSpinner.Levitate.staging" {
		t.Fatalf("ConfigFromEnv: %+v ok %v", cfg, ok)
	}
	if cfg.PrivateKey != "-----BEGIN PRIVATE KEY-----\nabc\n-----END PRIVATE KEY-----" {
		t.Errorf("escaped newlines not expanded: %q", cfg.PrivateKey)
	}
	if len(cfg.AllowedTopics) != 0 {
		t.Errorf("AllowedTopics unset: got %q, want none", cfg.AllowedTopics)
	}

	t.Setenv("APNS_ALLOWED_TOPICS", " ScotSpinner.Levitate.staging, com.example.fork ,,")
	cfg, _ = ConfigFromEnv()
	if want := []string{"ScotSpinner.Levitate.staging", "com.example.fork"}; !slices.Equal(cfg.AllowedTopics, want) {
		t.Errorf("AllowedTopics: got %q, want %q", cfg.AllowedTopics, want)
	}
}

func TestNewClient_RejectsBadKey(t *testing.T) {
	if _, err := NewClient(Config{TeamID: "T", KeyID: "K", PrivateKey: "not a key", Topic: "x"}); err == nil {
		t.Fatal("NewClient with a bad key: got nil error")
	}
}

func TestFake_RecordsAndFails(t *testing.T) {
	f := &Fake{Errs: map[string]error{"bad": &Error{Status: 410}}}
	if err := f.Send(context.Background(), Notification{Token: "good"}); err != nil {
		t.Fatal(err)
	}
	if err := f.Send(context.Background(), Notification{Token: "bad"}); !IsUnregistered(err) {
		t.Fatalf("Fake error: got %v", err)
	}
	if sent := f.Sent(); len(sent) != 1 || sent[0].Token != "good" {
		t.Fatalf("Sent: %+v", sent)
	}
}
