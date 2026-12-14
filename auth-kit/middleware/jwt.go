// Package middleware provides HTTP middleware for JWT authentication.
package middleware

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5"
)

type contextKey string

const userIDKey contextKey = "userID"

// TokenConfig is what an app's JWTs carry beyond "sub" and the times, and what
// JWTAuthWithConfig checks. The zero value signs and accepts bare tokens.
type TokenConfig struct {
	// Issuer and Audience, when set, are written as "iss" and "aud" and
	// required to match, so a token minted for another app or environment
	// with the same secret is refused.
	Issuer   string
	Audience string
	// AcceptUnscoped still accepts a token carrying neither "iss" nor "aud",
	// for tokens minted before an app set Issuer and Audience. A token that
	// carries either must still match both.
	AcceptUnscoped bool
	// Generation returns the user's current token generation (see
	// db.TokenGenerationLookup). When set, a token is signed with it as "gen"
	// and refused once it no longer matches, which is how a session is revoked.
	Generation func(ctx context.Context, userID string) (int64, error)
}

// ErrStaleToken is a token whose generation is behind its user's.
var ErrStaleToken = errors.New("token has been revoked")

// SignToken signs an HS256 JWT for userID that lasts ttl.
func (c TokenConfig) SignToken(ctx context.Context, secret []byte, userID string, ttl time.Duration) (string, error) {
	now := time.Now()
	claims := jwt.MapClaims{
		"sub": userID,
		"iat": now.Unix(),
		"exp": now.Add(ttl).Unix(),
	}
	if c.Issuer != "" {
		claims["iss"] = c.Issuer
	}
	if c.Audience != "" {
		claims["aud"] = c.Audience
	}
	if c.Generation != nil {
		generation, err := c.Generation(ctx, userID)
		if err != nil {
			return "", err
		}
		claims["gen"] = generation
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(secret)
}

// JWTAuth returns middleware that validates a Bearer JWT and stores the user ID in context.
// The JWT must be signed with HS256 and contain a "sub" claim (set by handlers.AuthHandler).
func JWTAuth(secret []byte) func(http.Handler) http.Handler {
	return JWTAuthWithConfig(secret, TokenConfig{})
}

// JWTAuthWithConfig is JWTAuth that also enforces config: the issuer and
// audience, and the user's token generation. A generation lookup that fails
// for any reason but an unknown user is a 503, not a 401, so a database blip
// does not sign everyone out.
func JWTAuthWithConfig(secret []byte, config TokenConfig) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authHeader := r.Header.Get("Authorization")
			if !strings.HasPrefix(authHeader, "Bearer ") {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			tokenStr := strings.TrimPrefix(authHeader, "Bearer ")

			token, err := jwt.Parse(tokenStr, func(t *jwt.Token) (any, error) {
				return secret, nil
			}, jwt.WithValidMethods([]string{"HS256"}))
			if err != nil || !token.Valid {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}

			claims, ok := token.Claims.(jwt.MapClaims)
			if !ok {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}

			userID, ok := claims["sub"].(string)
			if !ok || !config.scoped(claims) {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}

			if config.Generation != nil {
				err := checkGeneration(r.Context(), config.Generation, userID, claims)
				if errors.Is(err, ErrStaleToken) {
					http.Error(w, "unauthorized", http.StatusUnauthorized)
					return
				}
				if err != nil {
					http.Error(w, "service unavailable", http.StatusServiceUnavailable)
					return
				}
			}

			next.ServeHTTP(w, r.WithContext(WithUserID(r.Context(), userID)))
		})
	}
}

// scoped reports whether claims name this app's issuer and audience.
func (c TokenConfig) scoped(claims jwt.MapClaims) bool {
	_, hasIssuer := claims["iss"]
	_, hasAudience := claims["aud"]
	if c.AcceptUnscoped && !hasIssuer && !hasAudience {
		return true
	}
	if c.Issuer != "" {
		if issuer, err := claims.GetIssuer(); err != nil || issuer != c.Issuer {
			return false
		}
	}
	if c.Audience != "" {
		audiences, err := claims.GetAudience()
		if err != nil || !slices.Contains(audiences, c.Audience) {
			return false
		}
	}
	return true
}

// checkGeneration compares the token's "gen" with the user's current one. A
// token without "gen" is generation 0, the column's default, so a bump revokes
// tokens signed before generations existed too.
func checkGeneration(ctx context.Context, lookup func(context.Context, string) (int64, error), userID string, claims jwt.MapClaims) error {
	var tokenGeneration int64
	if raw, present := claims["gen"]; present {
		number, ok := raw.(float64)
		if !ok {
			return ErrStaleToken
		}
		tokenGeneration = int64(number)
	}
	current, err := lookup(ctx, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrStaleToken
		}
		return err
	}
	if tokenGeneration != current {
		return ErrStaleToken
	}
	return nil
}

// WithUserID returns ctx carrying userID where GetUserID reads it, for an app
// middleware that authenticates a request some other way than JWTAuth.
func WithUserID(ctx context.Context, userID string) context.Context {
	return context.WithValue(ctx, userIDKey, userID)
}

// GetUserID retrieves the authenticated user's ID from request context.
// Call this inside any handler protected by JWTAuth.
func GetUserID(r *http.Request) string {
	v, _ := r.Context().Value(userIDKey).(string)
	return v
}
