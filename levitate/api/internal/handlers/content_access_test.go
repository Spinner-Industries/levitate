package handlers_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

func TestContentAccessRestriction(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "content_access_restrictions", "workouts", "user_profiles", "users")
	srv := testutil.NewServer(t, pool, testSecret)
	adminID := testutil.UserWithProfile(t, pool, "admin")
	regularID := testutil.UserWithProfile(t, pool, "pro")
	ownerID := testutil.User(t, pool)
	var rootID string
	if err := pool.QueryRow(context.Background(), `INSERT INTO workouts (name, created_by) VALUES ('restricted', $1) RETURNING root_id`, ownerID).Scan(&rootID); err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf(`{"content_type":"workout","root_id":%q,"owner_user_id":%q,"provenance":"test"}`, rootID, ownerID)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/content-access-restrictions", "", body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated: got %d, want 401", resp.StatusCode)
	}

	resp = doRequest(t, "POST", srv.URL+"/levitate/v1/admin/content-access-restrictions", testutil.SignedToken(t, regularID, testSecret), body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("non-admin: got %d, want 403", resp.StatusCode)
	}

	resp = doRequest(t, "POST", srv.URL+"/levitate/v1/admin/content-access-restrictions", testutil.SignedToken(t, adminID, testSecret), `{}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid: got %d, want 400", resp.StatusCode)
	}

	resp = doRequest(t, "POST", srv.URL+"/levitate/v1/admin/content-access-restrictions", testutil.SignedToken(t, adminID, testSecret),
		`{"content_type":"workout","root_id":"not-a-uuid","owner_user_id":"also-not-a-uuid"}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("malformed UUIDs: got %d, want 400", resp.StatusCode)
	}

	resp = doRequest(t, "POST", srv.URL+"/levitate/v1/admin/content-access-restrictions", testutil.SignedToken(t, adminID, testSecret), body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("valid: got %d, want 204", resp.StatusCode)
	}
}
