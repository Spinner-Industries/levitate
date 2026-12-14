package google

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const testClientID = "123-web.apps.googleusercontent.com"

type jwksServer struct {
	mu      sync.Mutex
	keys    map[string]*rsa.PublicKey
	status  int
	fetches atomic.Int32
}

func (s *jwksServer) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	s.fetches.Add(1)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.status != 0 {
		w.WriteHeader(s.status)
		return
	}
	var jwks googleJWKS
	for kid, key := range s.keys {
		jwks.Keys = append(jwks.Keys, googleJWK{
			Kid: kid,
			N:   base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
			E:   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes()),
		})
	}
	w.Header().Set("Cache-Control", "public, max-age=3600, must-revalidate, no-transform")
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(jwks)
}

type fixture struct {
	key    *rsa.PrivateKey
	server *jwksServer
	keys   *keyCache
	now    time.Time
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{key: key, server: &jwksServer{keys: map[string]*rsa.PublicKey{"kid-1": &key.PublicKey}}, now: time.Now()}
	srv := httptest.NewServer(f.server)
	t.Cleanup(srv.Close)
	f.keys = newKeyCache(srv.URL, srv.Client())
	f.keys.now = func() time.Time { return f.now }
	return f
}

func (f *fixture) claims() jwt.MapClaims {
	return jwt.MapClaims{
		"iss":            "https://accounts.google.com",
		"aud":            testClientID,
		"sub":            "google-sub-1",
		"email":          "person@example.com",
		"email_verified": true,
		"iat":            f.now.Unix(),
		"exp":            f.now.Add(time.Hour).Unix(),
	}
}

func (f *fixture) sign(t *testing.T, claims jwt.MapClaims, kid string, key *rsa.PrivateKey) string {
	t.Helper()
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	token.Header["kid"] = kid
	signed, err := token.SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	return signed
}

func (f *fixture) verify(t *testing.T, idToken string, audiences ...string) (TokenResult, error) {
	t.Helper()
	if audiences == nil {
		audiences = []string{"123-ios.apps.googleusercontent.com", testClientID}
	}
	return verifyToken(context.Background(), f.keys, idToken, audiences)
}

func TestVerifyTokenAcceptsBothIssuers(t *testing.T) {
	for _, iss := range []string{"accounts.google.com", "https://accounts.google.com"} {
		t.Run(iss, func(t *testing.T) {
			f := newFixture(t)
			claims := f.claims()
			claims["iss"] = iss

			result, err := f.verify(t, f.sign(t, claims, "kid-1", f.key))
			if err != nil {
				t.Fatalf("VerifyToken: %v", err)
			}
			want := TokenResult{UserID: "google-sub-1", Email: "person@example.com", Audience: testClientID}
			if result != want {
				t.Fatalf("VerifyToken = %+v, want %+v", result, want)
			}
		})
	}
}

func TestVerifyTokenRejects(t *testing.T) {
	other, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name      string
		mutate    func(jwt.MapClaims)
		kid       string
		key       *rsa.PrivateKey
		audiences []string
	}{
		{name: "foreign issuer", mutate: func(c jwt.MapClaims) { c["iss"] = "https://appleid.apple.com" }},
		{name: "issuer lookalike", mutate: func(c jwt.MapClaims) { c["iss"] = "http://accounts.google.com" }},
		{name: "unconfigured audience", mutate: func(c jwt.MapClaims) { c["aud"] = "456-other.apps.googleusercontent.com" }},
		{name: "multi-valued audience", mutate: func(c jwt.MapClaims) { c["aud"] = []any{testClientID, "other"} }},
		{name: "no configured client IDs", audiences: []string{}},
		{name: "expired", mutate: func(c jwt.MapClaims) { c["exp"] = time.Now().Add(-time.Minute).Unix() }},
		{name: "no exp", mutate: func(c jwt.MapClaims) { delete(c, "exp") }},
		{name: "email not verified", mutate: func(c jwt.MapClaims) { c["email_verified"] = false }},
		{name: "email_verified missing", mutate: func(c jwt.MapClaims) { delete(c, "email_verified") }},
		{name: "email_verified a non-boolean", mutate: func(c jwt.MapClaims) { c["email_verified"] = "yes" }},
		{name: "missing sub", mutate: func(c jwt.MapClaims) { delete(c, "sub") }},
		{name: "unknown kid", kid: "kid-unknown"},
		{name: "signed by another key", key: other},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			claims := f.claims()
			if tc.mutate != nil {
				tc.mutate(claims)
			}
			kid, key := "kid-1", f.key
			if tc.kid != "" {
				kid = tc.kid
			}
			if tc.key != nil {
				key = tc.key
			}
			audiences := tc.audiences
			if audiences == nil {
				audiences = []string{testClientID}
			}
			if result, err := verifyToken(context.Background(), f.keys, f.sign(t, claims, kid, key), audiences); err == nil {
				t.Fatalf("VerifyToken accepted the token: %+v", result)
			}
		})
	}
}

func TestVerifyTokenRejectsNonRSASignatures(t *testing.T) {
	f := newFixture(t)
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, f.claims())
	token.Header["kid"] = "kid-1"
	// An HMAC "signed" with the public modulus must not pass as RS256.
	signed, err := token.SignedString(f.key.PublicKey.N.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.verify(t, signed); err == nil {
		t.Fatal("VerifyToken accepted an HS256 token")
	}
}

func TestVerifyTokenAcceptsTheStringFormOfEmailVerified(t *testing.T) {
	f := newFixture(t)
	claims := f.claims()
	claims["email_verified"] = "true"
	if _, err := f.verify(t, f.sign(t, claims, "kid-1", f.key)); err != nil {
		t.Fatalf("VerifyToken: %v", err)
	}
}

func TestKeysAreCachedForTheirMaxAge(t *testing.T) {
	f := newFixture(t)
	for i := 0; i < 3; i++ {
		if _, err := f.verify(t, f.sign(t, f.claims(), "kid-1", f.key)); err != nil {
			t.Fatalf("verify %d: %v", i+1, err)
		}
	}
	if got := f.server.fetches.Load(); got != 1 {
		t.Fatalf("JWKS fetched %d times within max-age, want 1", got)
	}

	f.now = f.now.Add(61 * time.Minute)
	if _, err := f.verify(t, f.sign(t, f.claims(), "kid-1", f.key)); err != nil {
		t.Fatalf("verify after max-age: %v", err)
	}
	if got := f.server.fetches.Load(); got != 2 {
		t.Fatalf("JWKS fetched %d times after max-age, want 2", got)
	}
}

func TestRotatedKeyIsFetchedOnce(t *testing.T) {
	f := newFixture(t)
	if _, err := f.verify(t, f.sign(t, f.claims(), "kid-1", f.key)); err != nil {
		t.Fatal(err)
	}
	rotated, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	f.server.mu.Lock()
	f.server.keys["kid-2"] = &rotated.PublicKey
	f.server.mu.Unlock()
	f.now = f.now.Add(2 * time.Minute)

	if _, err := f.verify(t, f.sign(t, f.claims(), "kid-2", rotated)); err != nil {
		t.Fatalf("verify with rotated key: %v", err)
	}
	// A burst of tokens under a kid Google never published costs one fetch,
	// not one per token.
	f.now = f.now.Add(2 * time.Minute)
	for i := 0; i < 3; i++ {
		_, _ = f.verify(t, f.sign(t, f.claims(), "kid-bogus", rotated))
	}
	if got := f.server.fetches.Load(); got != 3 {
		t.Fatalf("JWKS fetched %d times, want 3 (initial, rotation, one unknown-kid refresh)", got)
	}
}

func TestJWKSOutageIsRetryable(t *testing.T) {
	f := newFixture(t)
	f.server.mu.Lock()
	f.server.status = http.StatusServiceUnavailable
	f.server.mu.Unlock()

	_, err := f.verify(t, f.sign(t, f.claims(), "kid-1", f.key))
	if err == nil || !IsRetryable(err) {
		t.Fatalf("VerifyToken error = %v, retryable=%v; want a retryable error", err, IsRetryable(err))
	}
	if ErrorCategory(err) != categoryKeys {
		t.Fatalf("ErrorCategory = %q, want %q", ErrorCategory(err), categoryKeys)
	}
}

func TestInvalidTokenIsNotRetryable(t *testing.T) {
	f := newFixture(t)
	if _, err := f.verify(t, "not-a-jwt"); err == nil || IsRetryable(err) {
		t.Fatalf("VerifyToken error = %v, retryable=%v; want a non-retryable error", err, IsRetryable(err))
	}
}
