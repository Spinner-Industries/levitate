package middleware

import (
	"errors"
	"net/http"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func RejectsSuspendedUsers(pool *pgxpool.Pool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if suspensionExempt(r) {
				next.ServeHTTP(w, r)
				return
			}
			userID := authmiddleware.GetUserID(r)
			var suspended bool
			err := pool.QueryRow(r.Context(),
				`SELECT suspended_at IS NOT NULL FROM user_profiles WHERE id=$1`, userID,
			).Scan(&suspended)
			if errors.Is(err, pgx.ErrNoRows) {
				next.ServeHTTP(w, r)
				return
			}
			if err != nil {
				telemetry.Logf(r.Context(), "RejectsSuspendedUsers: db error userID=%s: %v", userID, err)
				http.Error(w, "service unavailable", http.StatusServiceUnavailable)
				return
			}
			if suspended {
				http.Error(w, "account suspended", http.StatusForbidden)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func RequiresTermsAccepted(pool *pgxpool.Pool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if termsAcceptanceExempt(r) {
				next.ServeHTTP(w, r)
				return
			}
			userID := authmiddleware.GetUserID(r)
			var accepted bool
			err := pool.QueryRow(r.Context(),
				`SELECT terms_accepted_at IS NOT NULL FROM user_profiles WHERE id=$1`, userID,
			).Scan(&accepted)
			if errors.Is(err, pgx.ErrNoRows) {
				http.Error(w, "terms acceptance required", http.StatusForbidden)
				return
			}
			if err != nil {
				telemetry.Logf(r.Context(), "RequiresTermsAccepted: db error userID=%s: %v", userID, err)
				http.Error(w, "service unavailable", http.StatusServiceUnavailable)
				return
			}
			if !accepted {
				http.Error(w, "terms acceptance required", http.StatusForbidden)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func suspensionExempt(r *http.Request) bool {
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/levitate/v1/user-profile":
		return true
	case r.Method == http.MethodPost && r.URL.Path == "/levitate/v1/user-profile/accept-terms":
		return true
	case r.Method == http.MethodDelete && r.URL.Path == "/levitate/v1/users/me":
		return true
	default:
		return false
	}
}

func termsAcceptanceExempt(r *http.Request) bool {
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/levitate/v1/user-profile":
		return true
	case r.Method == http.MethodPost && r.URL.Path == "/levitate/v1/user-profile/accept-terms":
		return true
	case r.Method == http.MethodDelete && r.URL.Path == "/levitate/v1/users/me":
		return true
	default:
		return false
	}
}
