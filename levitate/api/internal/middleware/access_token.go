package middleware

import (
	"context"
	"errors"
	"net/http"
	"strings"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/jackc/pgx/v5/pgxpool"
)

type accessTokenKey struct{}

// Authenticates accepts a personal access token (ADR 070) or a JWT. A bearer
// value starting db.AccessTokenPrefix is looked up by hash and, when live,
// puts its user's id on the context where authmiddleware.GetUserID reads it;
// anything else goes to auth-kit's JWT check, with Tokens' issuer, audience
// and generation.
func Authenticates(pool *pgxpool.Pool, jwtSecret []byte) func(http.Handler) http.Handler {
	store := db.NewAccessTokenStore(pool)
	jwtAuth := authmiddleware.JWTAuthWithConfig(jwtSecret, Tokens(pool))
	return func(next http.Handler) http.Handler {
		viaJWT := jwtAuth(next)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
			if !ok || !strings.HasPrefix(token, db.AccessTokenPrefix) {
				viaJWT.ServeHTTP(w, r)
				return
			}
			userID, err := store.Authenticate(r.Context(), token)
			if errors.Is(err, db.ErrAccessTokenNotFound) {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			if err != nil {
				telemetry.Logf(r.Context(), "Authenticates: access token lookup: %v", err)
				http.Error(w, "service unavailable", http.StatusServiceUnavailable)
				return
			}
			ctx := authmiddleware.WithUserID(r.Context(), userID)
			ctx = context.WithValue(ctx, accessTokenKey{}, true)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// RejectsAccessTokens refuses a request authenticated with a personal access
// token, whatever the user's role, so a token can never reach admin routes.
func RejectsAccessTokens(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if viaToken, _ := r.Context().Value(accessTokenKey{}).(bool); viaToken {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}
