package handlers_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Spinner-Industries/levitate/auth-kit/handlers"
)

// #3380: the public sign-in handlers stop reading a body past their cap, even
// one sent without a Content-Length, wherever they are mounted.
func TestAuthHandlersCapBody(t *testing.T) {
	h := handlers.NewAuthHandler(nil, jwtSecret)
	body := `{"identity_token":"` + strings.Repeat("x", 1<<20) + `","authorization_code":"code"}`
	for name, handle := range map[string]http.HandlerFunc{
		"apple":          h.SignInWithApple,
		"email register": h.RegisterWithEmail,
		"email login":    h.LoginWithEmail,
	} {
		t.Run(name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/auth", strings.NewReader(body))
			req.ContentLength = -1
			rec := httptest.NewRecorder()
			handle(rec, req)
			if rec.Code != http.StatusRequestEntityTooLarge {
				t.Fatalf("status = %d, want 413", rec.Code)
			}
		})
	}
}
