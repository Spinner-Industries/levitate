package apple

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestValidateAudience(t *testing.T) {
	tests := []struct {
		name    string
		aud     any
		allowed []string
		wantErr bool
	}{
		{name: "empty allowlist accepts nothing", aud: "other.app", allowed: nil, wantErr: true},
		{name: "matching audience", aud: "com.example.levitate.web", allowed: []string{"ScotSpinner.Levitate", "com.example.levitate.web"}},
		{name: "mismatched audience", aud: "other.app", allowed: []string{"com.example.levitate.web"}, wantErr: true},
		{name: "missing audience", allowed: []string{"com.example.levitate.web"}, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			claims := jwt.MapClaims{}
			if tt.aud != nil {
				claims["aud"] = tt.aud
			}
			if err := validateAudience(audienceClaim(claims), tt.allowed); (err != nil) != tt.wantErr {
				t.Fatalf("validateAudience() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestAudienceClaim(t *testing.T) {
	tests := []struct {
		name string
		aud  any
		want string
	}{
		{name: "string", aud: "com.example.levitate.web", want: "com.example.levitate.web"},
		{name: "single-element array", aud: []any{"ScotSpinner.Levitate"}, want: "ScotSpinner.Levitate"},
		// Client selection needs exactly one audience; anything else is unusable.
		{name: "multi-valued array", aud: []any{"a", "b"}},
		{name: "missing"},
		{name: "wrong type", aud: 42},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			claims := jwt.MapClaims{}
			if tt.aud != nil {
				claims["aud"] = tt.aud
			}
			if got := audienceClaim(claims); got != tt.want {
				t.Fatalf("audienceClaim() = %q, want %q", got, tt.want)
			}
		})
	}
}

// fakeApple serves a JWKS holding one key under kid, counting fetches, and
// signs identity tokens with that key.
type fakeApple struct {
	key     *rsa.PrivateKey
	kid     atomic.Value // string
	fetches atomic.Int32
	server  *httptest.Server
}

func newFakeApple(t *testing.T, kid string) *fakeApple {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeApple{key: key}
	f.kid.Store(kid)
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		f.fetches.Add(1)
		_ = json.NewEncoder(w).Encode(appleJWKS{Keys: []appleJWK{{
			Kid: f.kid.Load().(string),
			N:   base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
			E:   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes()),
		}}})
	}))
	t.Cleanup(f.server.Close)
	return f
}

func (f *fakeApple) sign(t *testing.T, claims jwt.MapClaims) string {
	t.Helper()
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	token.Header["kid"] = f.kid.Load()
	signed, err := token.SignedString(f.key)
	if err != nil {
		t.Fatal(err)
	}
	return signed
}

// useCache points VerifyToken at cache for the length of the test.
func useCache(t *testing.T, cache *jwksCache) {
	t.Helper()
	previous := appleKeys
	appleKeys = cache
	t.Cleanup(func() { appleKeys = previous })
}

func TestVerifyToken(t *testing.T) {
	apple := newFakeApple(t, "key-1")
	useCache(t, &jwksCache{url: apple.server.URL, client: apple.server.Client(), now: time.Now})
	token := apple.sign(t, jwt.MapClaims{
		"iss": "https://appleid.apple.com", "aud": "ScotSpinner.Levitate", "sub": "apple-user",
		"email": "a@example.com", "exp": time.Now().Add(time.Hour).Unix(),
	})

	result, err := VerifyToken(context.Background(), token, []string{"ScotSpinner.Levitate"})
	if err != nil || result.UserID != "apple-user" || result.Audience != "ScotSpinner.Levitate" {
		t.Fatalf("VerifyToken = %+v, %v", result, err)
	}
	if _, err := VerifyToken(context.Background(), token, nil); err == nil {
		t.Fatal("VerifyToken accepted a token with no allowed audiences configured")
	}
	if _, err := VerifyToken(context.Background(), token, []string{"ScotSpinner.Levitate.staging"}); err == nil {
		t.Fatal("VerifyToken accepted a token issued to another client")
	}
}

func TestJWKSCacheFetchesOncePerTTL(t *testing.T) {
	apple := newFakeApple(t, "key-1")
	now := time.Now()
	cache := &jwksCache{url: apple.server.URL, client: apple.server.Client(), now: func() time.Time { return now }}
	ctx := context.Background()

	for range 3 {
		if _, err := cache.key(ctx, "key-1"); err != nil {
			t.Fatal(err)
		}
	}
	if got := apple.fetches.Load(); got != 1 {
		t.Fatalf("fetches within the TTL = %d, want 1", got)
	}

	now = now.Add(jwksTTL)
	if _, err := cache.key(ctx, "key-1"); err != nil {
		t.Fatal(err)
	}
	if got := apple.fetches.Load(); got != 2 {
		t.Fatalf("fetches after the TTL = %d, want 2", got)
	}
}

func TestJWKSCacheRefetchesUnknownKidAtMostOncePerInterval(t *testing.T) {
	apple := newFakeApple(t, "key-1")
	now := time.Now()
	cache := &jwksCache{url: apple.server.URL, client: apple.server.Client(), now: func() time.Time { return now }}
	ctx := context.Background()

	if _, err := cache.key(ctx, "key-1"); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		if _, err := cache.key(ctx, "made-up"); err == nil {
			t.Fatal("unknown kid resolved")
		}
	}
	if got := apple.fetches.Load(); got != 1 {
		t.Fatalf("fetches for an unknown kid inside the interval = %d, want 1", got)
	}

	// Apple rotates in a new key; once the interval passes it is fetched.
	apple.kid.Store("key-2")
	now = now.Add(jwksMinRefresh)
	if _, err := cache.key(ctx, "key-2"); err != nil {
		t.Fatalf("rotated key: %v", err)
	}
	if got := apple.fetches.Load(); got != 2 {
		t.Fatalf("fetches = %d, want 2", got)
	}
}

func TestJWKSCacheKeepsAKnownKeyWhenAppleIsDown(t *testing.T) {
	apple := newFakeApple(t, "key-1")
	now := time.Now()
	cache := &jwksCache{url: apple.server.URL, client: apple.server.Client(), now: func() time.Time { return now }}
	ctx := context.Background()

	if _, err := cache.key(ctx, "key-1"); err != nil {
		t.Fatal(err)
	}
	apple.server.Close()
	now = now.Add(jwksTTL)
	if _, err := cache.key(ctx, "key-1"); err != nil {
		t.Fatalf("cached key unusable while Apple is down: %v", err)
	}
}

// With Apple down and nothing cached, a failed fetch is not repeated within
// jwksMinRefresh, so sign-ins fail fast instead of each waiting on a fetch.
func TestJWKSCacheBacksOffAfterAFailedFetch(t *testing.T) {
	apple := newFakeApple(t, "key-1")
	url := apple.server.URL
	apple.server.Close()
	now := time.Now()
	cache := &jwksCache{url: url, client: &http.Client{Timeout: time.Second}, now: func() time.Time { return now }}
	ctx := context.Background()

	if _, err := cache.key(ctx, "key-1"); err == nil {
		t.Fatal("key resolved with Apple down")
	}
	attempted := cache.attemptedAt
	now = now.Add(jwksMinRefresh / 2)
	if _, err := cache.key(ctx, "key-1"); err == nil {
		t.Fatal("key resolved with Apple down")
	}
	if !cache.attemptedAt.Equal(attempted) {
		t.Fatal("fetched again inside jwksMinRefresh after a failure")
	}
	now = now.Add(jwksMinRefresh)
	_, _ = cache.key(ctx, "key-1")
	if cache.attemptedAt.Equal(attempted) {
		t.Fatal("did not retry once jwksMinRefresh had passed")
	}
}
