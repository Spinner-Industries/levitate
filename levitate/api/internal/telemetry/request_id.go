package telemetry

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"regexp"
	"time"

	chiMiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
)

// RequestIDHeader carries the id that ties a client-side failure to its API
// log lines. The iOS app sends a fresh UUID per request; anything else gets one
// generated here.
const RequestIDHeader = "X-Request-Id"

type requestIDKey struct{}

// The id is written into logfmt-style log lines, so an incoming value is only
// trusted if it cannot break the line apart: no spaces, quotes or newlines.
var requestIDPattern = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,128}$`)

// RequestID accepts the client's X-Request-Id (or generates a UUID), echoes it
// on the response, and stores it in the request context for Middleware's access
// log and Logf. It also installs a chi LogEntry so Recoverer's panic log carries
// the id. Register it first, outside Recoverer, so a panic's 500 still has the
// header.
func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get(RequestIDHeader)
		if !requestIDPattern.MatchString(id) {
			id = uuid.NewString()
		}
		w.Header().Set(RequestIDHeader, id)
		r = r.WithContext(context.WithValue(r.Context(), requestIDKey{}, id))
		r = chiMiddleware.WithLogEntry(r, panicLogEntry{requestID: id})
		next.ServeHTTP(w, r)
	})
}

// RequestIDFrom returns the request's id, or "" outside a request.
func RequestIDFrom(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

// Logf is log.Printf with the request's id appended as request_id=…, so an
// error logged by a handler is found by the same Loki query as its access log.
func Logf(ctx context.Context, format string, args ...any) {
	id := RequestIDFrom(ctx)
	if id == "" {
		log.Printf(format, args...)
		return
	}
	log.Printf("%s request_id=%s", fmt.Sprintf(format, args...), id)
}

// panicLogEntry exists only for Recoverer, which logs through the request's
// LogEntry when there is one. Middleware writes the access log, so Write is a
// no-op. The stack is quoted onto the one line so it stays with its request_id.
type panicLogEntry struct {
	requestID string
}

func (panicLogEntry) Write(int, int, http.Header, time.Duration, any) {}

func (e panicLogEntry) Panic(v any, stack []byte) {
	log.Printf("panic=%v request_id=%s stack=%q", v, e.requestID, stack)
}
