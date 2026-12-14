// Package google verifies Google ID tokens and exchanges and revokes Google
// OAuth tokens, using only the standard library and golang-jwt (as
// auth-kit/apple does) — no Google SDK.
package google

import (
	"context"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const googleKeysURL = "https://www.googleapis.com/oauth2/v3/certs"

const (
	// defaultKeysMaxAge applies when Google's response carries no usable
	// Cache-Control max-age.
	defaultKeysMaxAge = time.Hour
	// minRefreshInterval bounds how often a token with an unknown kid can make
	// us refetch the keys, so junk tokens cannot turn into a fetch per request.
	minRefreshInterval = time.Minute
)

// googleIssuers are the two iss values Google documents for ID tokens.
var googleIssuers = map[string]bool{
	"accounts.google.com":         true,
	"https://accounts.google.com": true,
}

type googleJWKS struct {
	Keys []googleJWK `json:"keys"`
}

type googleJWK struct {
	Kid string `json:"kid"`
	N   string `json:"n"`
	E   string `json:"e"`
}

// TokenResult holds the verified claims extracted from a Google ID token.
type TokenResult struct {
	UserID string // stable Google user ID (sub claim)
	Email  string // verified: VerifyToken rejects tokens whose email_verified is not true
	// Audience is the signature-verified aud claim: the Google client the
	// token was issued to. Callers select the client for code exchange from
	// this value, never from anything the caller supplied.
	Audience string
}

var defaultKeys = newKeyCache(googleKeysURL, &http.Client{Timeout: 10 * time.Second})

// VerifyToken validates a Google ID token against Google's published keys and
// returns the verified claims. allowedAudiences are the configured client IDs;
// the token's aud must equal one of them, so an empty list rejects every token.
func VerifyToken(ctx context.Context, idToken string, allowedAudiences []string) (TokenResult, error) {
	return verifyToken(ctx, defaultKeys, idToken, allowedAudiences)
}

func verifyToken(ctx context.Context, keys *keyCache, idToken string, allowedAudiences []string) (TokenResult, error) {
	token, _, err := new(jwt.Parser).ParseUnverified(idToken, jwt.MapClaims{})
	if err != nil {
		return TokenResult{}, invalidToken("parse token")
	}
	kid, ok := token.Header["kid"].(string)
	if !ok {
		return TokenResult{}, invalidToken("missing kid header")
	}

	key, err := keys.key(ctx, kid)
	if err != nil {
		return TokenResult{}, err
	}

	verified, err := jwt.ParseWithClaims(idToken, jwt.MapClaims{}, func(t *jwt.Token) (any, error) {
		return key, nil
	},
		jwt.WithValidMethods([]string{"RS256"}),
		jwt.WithExpirationRequired(),
		jwt.WithTimeFunc(keys.now),
	)
	if err != nil {
		return TokenResult{}, invalidToken("verify token")
	}
	claims, ok := verified.Claims.(jwt.MapClaims)
	if !ok || !verified.Valid {
		return TokenResult{}, invalidToken("invalid token claims")
	}

	if iss, _ := claims["iss"].(string); !googleIssuers[iss] {
		return TokenResult{}, invalidToken("unexpected issuer")
	}
	audience, _ := claims["aud"].(string)
	if !containsAudience(allowedAudiences, audience) {
		return TokenResult{}, invalidToken("unexpected audience")
	}
	if !emailVerified(claims["email_verified"]) {
		return TokenResult{}, invalidToken("email not verified")
	}
	sub, ok := claims["sub"].(string)
	if !ok || sub == "" {
		return TokenResult{}, invalidToken("missing sub claim")
	}

	email, _ := claims["email"].(string)
	return TokenResult{UserID: sub, Email: email, Audience: audience}, nil
}

func invalidToken(reason string) error {
	return &clientError{category: categoryInvalidToken, message: "invalid Google ID token: " + reason}
}

// containsAudience requires a single string aud — Google never sends an array
// — equal to a configured client ID.
func containsAudience(allowed []string, audience string) bool {
	if audience == "" {
		return false
	}
	for _, id := range allowed {
		if audience == id {
			return true
		}
	}
	return false
}

// emailVerified accepts Google's boolean, and the string form some older
// tokens carry.
func emailVerified(claim any) bool {
	switch v := claim.(type) {
	case bool:
		return v
	case string:
		return v == "true"
	}
	return false
}

// keyCache holds Google's signing keys for as long as Google's Cache-Control
// says, and refetches early only for a kid it has not seen (key rotation).
type keyCache struct {
	url        string
	httpClient *http.Client
	now        func() time.Time

	mu        sync.Mutex
	keys      map[string]*rsa.PublicKey
	expires   time.Time
	fetchedAt time.Time
}

func newKeyCache(url string, httpClient *http.Client) *keyCache {
	return &keyCache{url: url, httpClient: httpClient, now: time.Now}
}

func (c *keyCache) key(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	now := c.now()
	if key, ok := c.keys[kid]; ok && now.Before(c.expires) {
		return key, nil
	}
	stale := !now.Before(c.expires)
	if stale || now.Sub(c.fetchedAt) >= minRefreshInterval {
		if err := c.refresh(ctx, now); err != nil {
			return nil, err
		}
	}
	if key, ok := c.keys[kid]; ok {
		return key, nil
	}
	return nil, invalidToken("unknown signing key")
}

func (c *keyCache) refresh(ctx context.Context, now time.Time) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url, nil)
	if err != nil {
		return &clientError{retryable: true, category: categoryRequest, message: "Google keys request creation failed"}
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return &clientError{retryable: true, category: categoryKeys, message: "Google keys request failed"}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return &clientError{retryable: true, category: categoryKeys, message: fmt.Sprintf("Google keys request failed with status %d", resp.StatusCode)}
	}

	var jwks googleJWKS
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&jwks); err != nil {
		return &clientError{retryable: true, category: categoryKeys, message: "Google keys response was malformed"}
	}
	keys := make(map[string]*rsa.PublicKey, len(jwks.Keys))
	for _, k := range jwks.Keys {
		nBytes, err := base64.RawURLEncoding.DecodeString(k.N)
		if err != nil {
			continue
		}
		eBytes, err := base64.RawURLEncoding.DecodeString(k.E)
		if err != nil {
			continue
		}
		e := new(big.Int).SetBytes(eBytes)
		keys[k.Kid] = &rsa.PublicKey{N: new(big.Int).SetBytes(nBytes), E: int(e.Int64())}
	}
	if len(keys) == 0 {
		return &clientError{retryable: true, category: categoryKeys, message: "Google keys response held no usable keys"}
	}

	c.keys = keys
	c.fetchedAt = now
	c.expires = now.Add(maxAge(resp.Header.Get("Cache-Control")))
	return nil
}

// maxAge reads max-age from a Cache-Control header, falling back to
// defaultKeysMaxAge when it is missing or unusable.
func maxAge(cacheControl string) time.Duration {
	for _, directive := range strings.Split(cacheControl, ",") {
		name, value, found := strings.Cut(strings.TrimSpace(directive), "=")
		if !found || !strings.EqualFold(name, "max-age") {
			continue
		}
		if seconds, err := strconv.Atoi(value); err == nil && seconds > 0 {
			return time.Duration(seconds) * time.Second
		}
	}
	return defaultKeysMaxAge
}
