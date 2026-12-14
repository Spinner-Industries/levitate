package middleware

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

// DefaultMaxBody caps a request body on every route without a larger limit
// (#3380). The pod has 256Mi, so a body is never trusted to be small.
const DefaultMaxBody = 1 << 20

// BodyLimit caps every request body at max, or at limits["METHOD pattern"]
// for the route the request resolves to (e.g. "POST /levitate/v1/user-documents").
// The route is looked up here, before any group middleware runs, so a larger
// limit holds even where the UGC filter reads the body first.
//
// A declared Content-Length over the limit is refused with 413 before any
// handler runs. A body that grows past it unannounced (chunked) fails the
// handler's read with *http.MaxBytesError.
func BodyLimit(max int64, limits map[string]int64) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			limit := max
			if rctx := chi.RouteContext(r.Context()); rctx != nil && rctx.Routes != nil && len(limits) > 0 {
				pattern := rctx.Routes.Find(chi.NewRouteContext(), r.Method, r.URL.Path)
				if n, ok := limits[r.Method+" "+pattern]; ok {
					limit = n
				}
			}
			if r.ContentLength > limit {
				http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, limit)
			next.ServeHTTP(w, r)
		})
	}
}
