package middleware

import (
	"net/http"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
)

// LocalDateHeader carries the client's local date (YYYY-MM-DD). Slot
// suggestions are seeded by it (ADR 041) so they change at the trainee's
// midnight, not UTC's; without it, or with a malformed one, UTC's date is used.
const LocalDateHeader = "X-Local-Date"

// LocalDate records the request's local date for the stores.
func LocalDate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if date, err := time.Parse(time.DateOnly, r.Header.Get(LocalDateHeader)); err == nil {
			r = r.WithContext(db.WithLocalDate(r.Context(), date))
		}
		next.ServeHTTP(w, r)
	})
}
