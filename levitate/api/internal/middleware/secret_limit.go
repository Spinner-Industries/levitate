package middleware

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	chiMiddleware "github.com/go-chi/chi/v5/middleware"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
)

// SecretAttemptsPerMinute is how many wrong secrets one client address may
// send to the staging routes that mint a session from a shared secret
// (/debug/impersonate, /debug/users, /auth/qa) before the rest of its minute
// is refused (#3385).
const SecretAttemptsPerMinute = 10

// SecretLimiter counts the 401s a client address gets from the routes it
// wraps, and answers 429 to that address once it has had max of them within
// window. Only failures count, so a client holding the right secret is never
// slowed down unless its address has already been guessing.
type SecretLimiter struct {
	max    int
	window time.Duration

	mu       sync.Mutex
	failures map[string]*secretFailures
}

type secretFailures struct {
	start time.Time
	count int
}

func NewSecretLimiter(max int, window time.Duration) *SecretLimiter {
	return &SecretLimiter{max: max, window: window, failures: map[string]*secretFailures{}}
}

// Limit wraps the routes one limiter guards; they share its counts, so
// guesses spread over the routes add up.
func (l *SecretLimiter) Limit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip := secretClientIP(r)
		if !l.allowed(ip, time.Now()) {
			telemetry.Logf(r.Context(), "secret route: rate limited ip=%s path=%s", ip, r.URL.Path)
			w.Header().Set("Retry-After", "60")
			http.Error(w, "too many attempts", http.StatusTooManyRequests)
			return
		}
		ww := chiMiddleware.NewWrapResponseWriter(w, r.ProtoMajor)
		next.ServeHTTP(ww, r)
		if ww.Status() == http.StatusUnauthorized {
			n := l.fail(ip, time.Now())
			telemetry.Logf(r.Context(), "secret route: wrong secret ip=%s path=%s failures=%d", ip, r.URL.Path, n)
		}
	})
}

func (l *SecretLimiter) allowed(ip string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	f, ok := l.failures[ip]
	return !ok || now.Sub(f.start) >= l.window || f.count < l.max
}

// fail records a failure and returns the address's count in its window.
// Expired windows are dropped here, so the map holds only the addresses that
// failed in the last window.
func (l *SecretLimiter) fail(ip string, now time.Time) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	for k, f := range l.failures {
		if now.Sub(f.start) >= l.window {
			delete(l.failures, k)
		}
	}
	f, ok := l.failures[ip]
	if !ok {
		f = &secretFailures{start: now}
		l.failures[ip] = f
	}
	f.count++
	return f.count
}

// secretClientIP is the address the ingress saw: the last X-Forwarded-For
// entry, which it adds itself, so a client cannot pick a fresh key per
// request by sending its own header. Without one it is the peer address.
func secretClientIP(r *http.Request) string {
	if fwd := r.Header.Get("X-Forwarded-For"); fwd != "" {
		parts := strings.Split(fwd, ",")
		if last := strings.TrimSpace(parts[len(parts)-1]); last != "" {
			return last
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
