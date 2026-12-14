package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	appmiddleware "github.com/Spinner-Industries/levitate/levitate/api/internal/middleware"
)

// ADR 065: only X-Pose-Version: 2 asks for v2 poses, and every response
// varies by the header.
func TestPoseVersion(t *testing.T) {
	for header, want := range map[string]int{"": 1, "1": 1, "3": 1, "two": 1, "2": 2} {
		var got int
		handler := appmiddleware.PoseVersion(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			got = db.RequestedPoseVersion(r.Context())
		}))
		req := httptest.NewRequest("GET", "/", nil)
		if header != "" {
			req.Header.Set(appmiddleware.PoseVersionHeader, header)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if got != want {
			t.Errorf("X-Pose-Version %q: requested version %d, want %d", header, got, want)
		}
		if vary := rec.Header().Get("Vary"); vary != "X-Pose-Version" {
			t.Errorf("X-Pose-Version %q: Vary = %q, want X-Pose-Version", header, vary)
		}
	}
}
