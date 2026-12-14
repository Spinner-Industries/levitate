package telemetry

import (
	"bytes"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	chiMiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
)

func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var logs bytes.Buffer
	oldOutput := log.Writer()
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(oldOutput) })
	return &logs
}

func TestRequestIDEchoesIncomingHeader(t *testing.T) {
	var seen string
	handler := RequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = RequestIDFrom(r.Context())
	}))

	req := httptest.NewRequest(http.MethodGet, "/levitate/health", nil)
	req.Header.Set("X-Request-Id", "3F2504E0-4F89-11D3-9A0C-0305E82C3301")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, req)

	if got := response.Header().Get("X-Request-Id"); got != "3F2504E0-4F89-11D3-9A0C-0305E82C3301" {
		t.Errorf("response X-Request-Id = %q, want the incoming id", got)
	}
	if seen != "3F2504E0-4F89-11D3-9A0C-0305E82C3301" {
		t.Errorf("RequestIDFrom = %q, want the incoming id", seen)
	}
}

func TestRequestIDGeneratesWhenMissingOrInvalid(t *testing.T) {
	for name, incoming := range map[string]string{
		"missing":   "",
		"spaces":    "abc def",
		"injection": "abc\nrequest method=GET",
		"too long":  strings.Repeat("a", 129),
	} {
		t.Run(name, func(t *testing.T) {
			var seen string
			handler := RequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				seen = RequestIDFrom(r.Context())
			}))

			req := httptest.NewRequest(http.MethodGet, "/levitate/health", nil)
			if incoming != "" {
				req.Header.Set("X-Request-Id", incoming)
			}
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, req)

			got := response.Header().Get("X-Request-Id")
			if _, err := uuid.Parse(got); err != nil {
				t.Fatalf("response X-Request-Id = %q, want a generated UUID: %v", got, err)
			}
			if seen != got {
				t.Errorf("RequestIDFrom = %q, response header = %q; want them equal", seen, got)
			}
		})
	}
}

func TestRequestIDGeneratesDistinctIDs(t *testing.T) {
	handler := RequestID(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	ids := map[string]bool{}
	for i := 0; i < 3; i++ {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/", nil))
		ids[response.Header().Get("X-Request-Id")] = true
	}
	if len(ids) != 3 {
		t.Errorf("generated ids = %v, want 3 distinct", ids)
	}
}

func TestAccessLogIncludesRequestID(t *testing.T) {
	logs := captureLogs(t)

	req := httptest.NewRequest(http.MethodGet, "/levitate/health", nil)
	req.Header.Set("X-Request-Id", "req-123")
	RequestID(Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))).ServeHTTP(httptest.NewRecorder(), req)

	if !strings.Contains(logs.String(), "request_id=req-123") {
		t.Fatalf("access log %q does not contain request_id=req-123", logs.String())
	}
	// The Grafana panel's regexp expects these three fields adjacent and in
	// this order; request_id must not land between them.
	if !strings.Contains(logs.String(), "app_version=unknown app_build=unknown user=unknown") {
		t.Fatalf("access log %q broke the app_version/app_build/user field order", logs.String())
	}
}

func TestLogfAppendsRequestID(t *testing.T) {
	logs := captureLogs(t)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-Request-Id", "req-456")
	RequestID(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		Logf(r.Context(), "Handler.Thing: store err=%v", "boom")
	})).ServeHTTP(httptest.NewRecorder(), req)

	if got := logs.String(); !strings.Contains(got, "Handler.Thing: store err=boom request_id=req-456") {
		t.Fatalf("error log %q does not end with request_id=req-456", got)
	}
}

func TestLogfWithoutRequestID(t *testing.T) {
	logs := captureLogs(t)

	Logf(httptest.NewRequest(http.MethodGet, "/", nil).Context(), "job: err=%v", "boom")

	if got := logs.String(); !strings.Contains(got, "job: err=boom") || strings.Contains(got, "request_id") {
		t.Fatalf("log %q: want the message without a request_id field", got)
	}
}

func TestPanicLogIncludesRequestID(t *testing.T) {
	logs := captureLogs(t)

	r := chi.NewRouter()
	r.Use(RequestID)
	r.Use(chiMiddleware.Recoverer)
	r.Get("/boom", func(http.ResponseWriter, *http.Request) { panic("kaboom") })

	req := httptest.NewRequest(http.MethodGet, "/boom", nil)
	req.Header.Set("X-Request-Id", "req-789")
	response := httptest.NewRecorder()
	r.ServeHTTP(response, req)

	if response.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", response.Code)
	}
	if got := response.Header().Get("X-Request-Id"); got != "req-789" {
		t.Errorf("response X-Request-Id = %q, want req-789", got)
	}
	if got := logs.String(); !strings.Contains(got, "panic=kaboom") || !strings.Contains(got, "request_id=req-789") {
		t.Fatalf("panic log %q does not carry the panic and request_id=req-789", got)
	}
}
