// Package apple verifies Sign in with Apple identity tokens.
// It fetches Apple's JWKS, validates the JWT signature, issuer, and expiry,
// and returns the stable Apple user ID (the "sub" claim).
package apple

import (
	"context"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const appleKeysURL = "https://appleid.apple.com/auth/keys"

// LocalSDKStubToken is an opaque development-only identity token. The auth
// handler accepts it only when its explicit local SDK stub option is enabled.
const LocalSDKStubToken = "local-apple-sdk-fixture-token"

// LocalSDKClientID is the client recorded against credentials minted by the
// local SDK stub. It is not a real Apple client and is never sent to Apple.
const LocalSDKClientID = "local-apple-sdk-client"

type appleJWKS struct {
	Keys []appleJWK `json:"keys"`
}

type appleJWK struct {
	Kid string `json:"kid"`
	N   string `json:"n"`
	E   string `json:"e"`
}

// TokenResult holds the verified claims extracted from an Apple identity token.
type TokenResult struct {
	UserID string // stable Apple user ID (sub claim)
	Email  string // may be empty on repeat sign-ins — Apple only sends it the first time
	// Audience is the signature-verified aud claim: the Apple client the token
	// was issued to (the iOS bundle ID or the web Services ID). Callers select
	// the Apple client for code exchange from this value, never from anything
	// the caller supplied.
	Audience string
}

// VerifyToken validates an Apple identity token and returns the verified claims.
func VerifyToken(ctx context.Context, identityToken string, allowedAudiences []string) (TokenResult, error) {
	token, _, err := new(jwt.Parser).ParseUnverified(identityToken, jwt.MapClaims{})
	if err != nil {
		return TokenResult{}, fmt.Errorf("parse token: %w", err)
	}
	kid, ok := token.Header["kid"].(string)
	if !ok {
		return TokenResult{}, fmt.Errorf("missing kid header")
	}

	key, err := appleKeys.key(ctx, kid)
	if err != nil {
		return TokenResult{}, fmt.Errorf("fetch apple key: %w", err)
	}

	verified, err := jwt.ParseWithClaims(identityToken, jwt.MapClaims{}, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodRSA); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}
		return key, nil
	})
	if err != nil {
		return TokenResult{}, fmt.Errorf("verify token: %w", err)
	}

	claims, ok := verified.Claims.(jwt.MapClaims)
	if !ok || !verified.Valid {
		return TokenResult{}, fmt.Errorf("invalid token claims")
	}

	if iss, _ := claims["iss"].(string); iss != "https://appleid.apple.com" {
		return TokenResult{}, fmt.Errorf("unexpected issuer: %s", iss)
	}
	if exp, _ := claims["exp"].(float64); time.Now().Unix() > int64(exp) {
		return TokenResult{}, fmt.Errorf("token expired")
	}
	audience := audienceClaim(claims)
	if err := validateAudience(audience, allowedAudiences); err != nil {
		return TokenResult{}, err
	}

	sub, ok := claims["sub"].(string)
	if !ok || sub == "" {
		return TokenResult{}, fmt.Errorf("missing sub claim")
	}

	email, _ := claims["email"].(string)
	return TokenResult{UserID: sub, Email: email, Audience: audience}, nil
}

// audienceClaim reads aud, which Apple sends as a string. RFC 7519 also permits
// an array, so a single-element array is accepted; a multi-valued aud is
// ambiguous for client selection and yields "" (rejected by validateAudience).
func audienceClaim(claims jwt.MapClaims) string {
	switch aud := claims["aud"].(type) {
	case string:
		return aud
	case []any:
		if len(aud) == 1 {
			single, _ := aud[0].(string)
			return single
		}
	}
	return ""
}

// validateAudience fails closed: with no allowed audiences configured, no
// token is accepted, so a deployment that omits the list cannot sign anyone in
// with a token issued to someone else's app.
func validateAudience(audience string, allowedAudiences []string) error {
	if len(allowedAudiences) == 0 {
		return fmt.Errorf("no allowed audiences configured")
	}

	for _, allowed := range allowedAudiences {
		if audience == allowed {
			return nil
		}
	}
	return fmt.Errorf("unexpected audience: %s", audience)
}

// Apple's signing keys change rarely, so they are cached for jwksTTL rather
// than fetched on every sign-in. A kid missing from the cache may be a key
// Apple has just rotated in, so it refetches early, but no more than once per
// jwksMinRefresh, so made-up kids cannot turn each request into a fetch.
const (
	jwksTTL        = 10 * time.Minute
	jwksMinRefresh = time.Minute
)

var appleKeys = &jwksCache{
	url:    appleKeysURL,
	client: &http.Client{Timeout: 10 * time.Second},
	now:    time.Now,
}

type jwksCache struct {
	url    string
	client *http.Client
	now    func() time.Time

	// mu is held across a fetch, so concurrent sign-ins share one request.
	mu        sync.Mutex
	keys      map[string]*rsa.PublicKey
	fetchedAt time.Time
	// attemptedAt is the last fetch, failed or not. Fetches are spaced by
	// jwksMinRefresh from it, so while Apple is down sign-ins fail fast rather
	// than queue behind a fetch each.
	attemptedAt time.Time
}

func (c *jwksCache) key(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	age := c.now().Sub(c.fetchedAt)
	cached, found := c.keys[kid]
	if found && age < jwksTTL {
		return cached, nil
	}
	if c.attemptedAt.IsZero() || c.now().Sub(c.attemptedAt) >= jwksMinRefresh {
		c.attemptedAt = c.now()
		keys, err := c.fetch(ctx)
		if err != nil {
			// Apple unreachable: a key it published recently still verifies.
			if found {
				return cached, nil
			}
			return nil, err
		}
		c.keys, c.fetchedAt = keys, c.now()
	}
	if key, ok := c.keys[kid]; ok {
		return key, nil
	}
	return nil, fmt.Errorf("key not found for kid %s", kid)
}

func (c *jwksCache) fetch(ctx context.Context) (map[string]*rsa.PublicKey, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("apple keys: status %d", resp.StatusCode)
	}

	var jwks appleJWKS
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&jwks); err != nil {
		return nil, err
	}

	keys := make(map[string]*rsa.PublicKey, len(jwks.Keys))
	for _, k := range jwks.Keys {
		nBytes, err := base64.RawURLEncoding.DecodeString(k.N)
		if err != nil {
			return nil, err
		}
		eBytes, err := base64.RawURLEncoding.DecodeString(k.E)
		if err != nil {
			return nil, err
		}
		e := new(big.Int).SetBytes(eBytes)
		keys[k.Kid] = &rsa.PublicKey{
			N: new(big.Int).SetBytes(nBytes),
			E: int(e.Int64()),
		}
	}
	return keys, nil
}
