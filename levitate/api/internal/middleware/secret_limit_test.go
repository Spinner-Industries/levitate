package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	appmiddleware "github.com/Spinner-Industries/levitate/levitate/api/internal/middleware"
)

// secretRoute answers 200 to the secret "right" and 401 to anything else.
func secretRoute(l *appmiddleware.SecretLimiter) http.Handler {
	return l.Limit(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "right" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
}

func trySecret(h http.Handler, ip, forwardedFor, secret string) int {
	req := httptest.NewRequest(http.MethodPost, "/debug/impersonate", nil)
	req.RemoteAddr = ip + ":1234"
	if forwardedFor != "" {
		req.Header.Set("X-Forwarded-For", forwardedFor)
	}
	req.Header.Set("Authorization", secret)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code
}

func TestSecretLimiter_EleventhWrongAttemptIs429(t *testing.T) {
	h := secretRoute(appmiddleware.NewSecretLimiter(appmiddleware.SecretAttemptsPerMinute, time.Minute))
	for i := 1; i <= 10; i++ {
		if code := trySecret(h, "10.0.0.1", "", "wrong"); code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: status = %d, want 401", i, code)
		}
	}
	if code := trySecret(h, "10.0.0.1", "", "wrong"); code != http.StatusTooManyRequests {
		t.Fatalf("attempt 11: status = %d, want 429", code)
	}
	if code := trySecret(h, "10.0.0.1", "", "right"); code != http.StatusTooManyRequests {
		t.Fatalf("right secret from a blocked address: status = %d, want 429", code)
	}
	if code := trySecret(h, "10.0.0.2", "", "right"); code != http.StatusOK {
		t.Fatalf("right secret from another address: status = %d, want 200", code)
	}
}

func TestSecretLimiter_RightSecretIsNotCounted(t *testing.T) {
	h := secretRoute(appmiddleware.NewSecretLimiter(appmiddleware.SecretAttemptsPerMinute, time.Minute))
	for i := 1; i <= 20; i++ {
		if code := trySecret(h, "10.0.0.1", "", "right"); code != http.StatusOK {
			t.Fatalf("attempt %d: status = %d, want 200", i, code)
		}
	}
}

func TestSecretLimiter_WindowExpires(t *testing.T) {
	h := secretRoute(appmiddleware.NewSecretLimiter(2, 50*time.Millisecond))
	trySecret(h, "10.0.0.1", "", "wrong")
	trySecret(h, "10.0.0.1", "", "wrong")
	if code := trySecret(h, "10.0.0.1", "", "right"); code != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want 429 inside the window", code)
	}
	time.Sleep(60 * time.Millisecond)
	if code := trySecret(h, "10.0.0.1", "", "right"); code != http.StatusOK {
		t.Fatalf("status = %d, want 200 once the window has passed", code)
	}
}

// The reverse proxy appends the address it saw, so only the last entry counts: a
// client that sends a fresh X-Forwarded-For per request still hits the limit.
func TestSecretLimiter_KeysOnLastForwardedAddress(t *testing.T) {
	h := secretRoute(appmiddleware.NewSecretLimiter(2, time.Minute))
	trySecret(h, "10.1.1.1", "1.1.1.1, 203.0.113.9", "wrong")
	trySecret(h, "10.1.1.1", "2.2.2.2, 203.0.113.9", "wrong")
	if code := trySecret(h, "10.1.1.1", "3.3.3.3, 203.0.113.9", "right"); code != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want 429 for the same ingress-seen address", code)
	}
	if code := trySecret(h, "10.1.1.1", "203.0.113.10", "right"); code != http.StatusOK {
		t.Fatalf("status = %d, want 200 for another address behind the same ingress", code)
	}
}
