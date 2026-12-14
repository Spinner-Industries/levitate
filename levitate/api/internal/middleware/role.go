package middleware

import (
	"errors"
	"net/http"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// RequiresRole returns middleware that allows requests only when the
// authenticated user's profile role matches the given role. Must follow JWTAuth.
func RequiresRole(pool *pgxpool.Pool, role string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			userID := authmiddleware.GetUserID(r)
			if userID == "" {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			var userRole string
			err := pool.QueryRow(r.Context(),
				`SELECT role FROM user_profiles WHERE id = $1`,
				userID,
			).Scan(&userRole)
			// No profile row is a genuine authorization failure (the user simply has
			// no role), not a transient outage — return 403, not 503. Only a real DB
			// error (connection lost, pool exhausted) should surface as 503 so callers
			// can retry rather than treating it as a permanent denial.
			if errors.Is(err, pgx.ErrNoRows) {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			if err != nil {
				telemetry.Logf(r.Context(), "RequiresRole: db error userID=%s: %v", userID, err)
				w.Header().Set("Retry-After", "5")
				http.Error(w, "service unavailable", http.StatusServiceUnavailable)
				return
			}
			if userRole != role {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
