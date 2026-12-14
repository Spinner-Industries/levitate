package middleware_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	appmiddleware "github.com/Spinner-Industries/levitate/levitate/api/internal/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5/pgxpool"
)

var testSecret = []byte("test-secret-for-middleware-tests")

var okHandler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
})

func get(t *testing.T, srv *httptest.Server, token string) int {
	t.Helper()
	req, err := http.NewRequest("GET", srv.URL+"/", nil)
	if err != nil {
		t.Fatal(err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

func newRequiresRoleServer(t *testing.T, pool *pgxpool.Pool, role string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(appmiddleware.RequiresRole(pool, role)(okHandler))
	t.Cleanup(srv.Close)
	return srv
}

func newAuthRequiresRoleServer(t *testing.T, pool *pgxpool.Pool, role string) *httptest.Server {
	t.Helper()
	h := authmiddleware.JWTAuth(testSecret)(appmiddleware.RequiresRole(pool, role)(okHandler))
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv
}

func newAuthRejectsSuspendedServer(t *testing.T, pool *pgxpool.Pool) *httptest.Server {
	t.Helper()
	h := authmiddleware.JWTAuth(testSecret)(appmiddleware.RejectsSuspendedUsers(pool)(okHandler))
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv
}

func newAuthRequiresTermsAcceptedServer(t *testing.T, pool *pgxpool.Pool) *httptest.Server {
	t.Helper()
	h := authmiddleware.JWTAuth(testSecret)(appmiddleware.RequiresTermsAccepted(pool)(okHandler))
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv
}

func request(t *testing.T, srv *httptest.Server, method, path, token string) int {
	t.Helper()
	req, err := http.NewRequest(method, srv.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

func TestRequiresTermsAccepted_BlocksUserWhoHasNotAccepted(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "user_profiles", "users")
	userID := testutil.UserWithProfile(t, pool, "user")
	srv := newAuthRequiresTermsAcceptedServer(t, pool)

	if got := request(t, srv, http.MethodGet, "/levitate/v1/home", testutil.SignedToken(t, userID, testSecret)); got != http.StatusForbidden {
		t.Fatalf("got %d, want 403", got)
	}
}

func TestRequiresTermsAccepted_AllowsAcceptedUser(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "user_profiles", "users")
	userID := testutil.UserWithProfile(t, pool, "user")
	if _, err := pool.Exec(context.Background(), `UPDATE user_profiles SET terms_accepted_at=now() WHERE id=$1`, userID); err != nil {
		t.Fatalf("accept terms: %v", err)
	}
	srv := newAuthRequiresTermsAcceptedServer(t, pool)

	if got := request(t, srv, http.MethodGet, "/levitate/v1/home", testutil.SignedToken(t, userID, testSecret)); got != http.StatusOK {
		t.Fatalf("got %d, want 200", got)
	}
}

func TestRequiresTermsAccepted_AllowsExemptRoutes(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "user_profiles", "users")
	userID := testutil.UserWithProfile(t, pool, "user")
	token := testutil.SignedToken(t, userID, testSecret)
	srv := newAuthRequiresTermsAcceptedServer(t, pool)

	for _, tt := range []struct{ method, path string }{
		{http.MethodGet, "/levitate/v1/user-profile"},
		{http.MethodPost, "/levitate/v1/user-profile/accept-terms"},
		{http.MethodDelete, "/levitate/v1/users/me"},
	} {
		if got := request(t, srv, tt.method, tt.path, token); got != http.StatusOK {
			t.Errorf("%s %s: got %d, want 200", tt.method, tt.path, got)
		}
	}
}

func TestRejectsSuspendedUsers_BlocksEveryProtectedHandler(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "user_profiles", "users")
	userID := testutil.UserWithProfile(t, pool, "user")
	if _, err := pool.Exec(context.Background(),
		`UPDATE user_profiles SET suspended_at = now(), suspension_reason = 'abuse' WHERE id = $1`, userID,
	); err != nil {
		t.Fatalf("suspend user: %v", err)
	}

	srv := newAuthRejectsSuspendedServer(t, pool)
	if got := get(t, srv, testutil.SignedToken(t, userID, testSecret)); got != http.StatusForbidden {
		t.Fatalf("got %d, want 403", got)
	}
}

func TestRejectsSuspendedUsers_AllowsActiveUser(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "user_profiles", "users")
	userID := testutil.UserWithProfile(t, pool, "user")

	srv := newAuthRejectsSuspendedServer(t, pool)
	if got := get(t, srv, testutil.SignedToken(t, userID, testSecret)); got != http.StatusOK {
		t.Fatalf("got %d, want 200", got)
	}
}

// RequiresRole tests

func TestRequiresRole_NoJWT_Forbidden(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "user_profiles", "users")
	srv := newRequiresRoleServer(t, pool, "admin")

	if got := get(t, srv, ""); got != http.StatusForbidden {
		t.Fatalf("got %d, want 403", got)
	}
}

func TestRequiresRole_NoProfile_Forbidden(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "user_profiles", "users")
	srv := newAuthRequiresRoleServer(t, pool, "admin")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	if got := get(t, srv, token); got != http.StatusForbidden {
		t.Fatalf("got %d, want 403", got)
	}
}

func TestRequiresRole_WrongRole_Forbidden(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "user_profiles", "users")
	srv := newAuthRequiresRoleServer(t, pool, "admin")

	userID := testutil.UserWithProfile(t, pool, "user")
	token := testutil.SignedToken(t, userID, testSecret)

	if got := get(t, srv, token); got != http.StatusForbidden {
		t.Fatalf("got %d, want 403", got)
	}
}

func TestRequiresRole_CorrectRole_OK(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "user_profiles", "users")
	srv := newAuthRequiresRoleServer(t, pool, "admin")

	userID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, userID, testSecret)

	if got := get(t, srv, token); got != http.StatusOK {
		t.Fatalf("got %d, want 200", got)
	}
}
