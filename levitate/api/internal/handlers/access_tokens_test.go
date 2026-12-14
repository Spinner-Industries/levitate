package handlers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// A personal access token (ADR 070) authenticates the same routes a JWT does,
// as its user, and never an admin route.

func accessToken(t *testing.T, userID string) string {
	t.Helper()
	pool := testutil.Connect(t)
	token, _, err := db.NewAccessTokenStore(pool).Create(context.Background(), userID, "test")
	if err != nil {
		t.Fatalf("create access token: %v", err)
	}
	return token
}

func TestAccessToken_ReadsAndWritesAsItsUser(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "workout_exercises", "workouts", "users")
	userID := testutil.UserWithProfile(t, pool, "user")
	token := accessToken(t, userID)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/user-profile", token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /user-profile = %d, want 200", resp.StatusCode)
	}
	var profile struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&profile); err != nil {
		t.Fatal(err)
	}
	if profile.ID != userID {
		t.Errorf("profile id = %q, want %q", profile.ID, userID)
	}

	created := doRequest(t, "POST", srv.URL+"/levitate/v1/my-workouts", token, `{"name":"Token workout"}`)
	created.Body.Close()
	if created.StatusCode != http.StatusCreated {
		t.Fatalf("POST /my-workouts = %d, want 201", created.StatusCode)
	}
	var owner string
	if err := pool.QueryRow(context.Background(),
		`SELECT created_by FROM workouts WHERE name = 'Token workout'`).Scan(&owner); err != nil {
		t.Fatal(err)
	}
	if owner != userID {
		t.Errorf("workout created_by = %q, want %q", owner, userID)
	}
}

func TestAccessToken_RevokedUnknownAndMalformedAre401(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "users")
	userID := testutil.UserWithProfile(t, pool, "user")
	revoked := accessToken(t, userID)
	if _, err := pool.Exec(context.Background(),
		`UPDATE personal_access_tokens SET revoked_at = now() WHERE user_id = $1`, userID); err != nil {
		t.Fatal(err)
	}
	srv := testutil.NewServer(t, pool, testSecret)

	for name, token := range map[string]string{
		"revoked":   revoked,
		"unknown":   db.AccessTokenPrefix + "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
		"malformed": db.AccessTokenPrefix + "%%%",
	} {
		resp := doRequest(t, "GET", srv.URL+"/levitate/v1/user-profile", token, "")
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s token: GET /user-profile = %d, want 401", name, resp.StatusCode)
		}
	}
}

func TestAccessToken_RefusedOnAdminRoutes(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "users")
	adminID := testutil.UserWithProfile(t, pool, "admin")
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/movements", accessToken(t, adminID), "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("admin's token: GET /admin/movements = %d, want 403", resp.StatusCode)
	}
	resp = doRequest(t, "GET", srv.URL+"/levitate/v1/admin/movements", testutil.SignedToken(t, adminID, testSecret), "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("admin's JWT: GET /admin/movements = %d, want 200", resp.StatusCode)
	}
}

func TestAccessToken_SuspendedUserRejected(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "users")
	userID := testutil.UserWithProfile(t, pool, "user")
	if _, err := pool.Exec(context.Background(),
		`UPDATE user_profiles SET suspended_at = now() WHERE id = $1`, userID); err != nil {
		t.Fatal(err)
	}
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/my-workouts", accessToken(t, userID), "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("suspended user's token: GET /my-workouts = %d, want 403", resp.StatusCode)
	}
}
