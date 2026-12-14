package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

func doUsersRequest(t *testing.T, srvURL, secret, queryString string) *http.Response {
	t.Helper()
	url := srvURL + "/levitate/v1/debug/users"
	if queryString != "" {
		url += "?" + queryString
	}
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if secret != "" {
		req.Header.Set("Authorization", secret)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	return resp
}

type debugUsersResponse struct {
	Users  []debugUserItem `json:"users"`
	Total  int             `json:"total"`
	Limit  int             `json:"limit"`
	Offset int             `json:"offset"`
}

type debugUserItem struct {
	ID           string              `json:"id"`
	Email        string              `json:"email"`
	Name         string              `json:"name"`
	Role         string              `json:"role"`
	Entitlements []debugEntitlements `json:"entitlements"`
}

type debugEntitlements struct {
	Axis string `json:"axis"`
	Tier string `json:"tier"`
}

func insertUserWithProfile(t *testing.T, pool testutil.DBTX, email, name, role string) string {
	t.Helper()
	var id string
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO users (email, password_hash) VALUES ($1, $2) RETURNING id`,
		email, "$2a$10$fakehashfortestingonly",
	).Scan(&id); err != nil {
		t.Fatalf("insertUserWithProfile users: %v", err)
	}
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO user_profiles (id, name, email, role) VALUES ($1, $2, $3, $4)`,
		id, name, email, role,
	); err != nil {
		t.Fatalf("insertUserWithProfile user_profiles: %v", err)
	}
	return id
}

func insertEntitlement(t *testing.T, pool testutil.DBTX, userID, axis, tier string) {
	t.Helper()
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO user_entitlements (user_id, axis, tier, source)
		 VALUES ($1, $2, $3, 'test')
		 ON CONFLICT (user_id, axis, source) DO UPDATE SET tier = $3`,
		userID, axis, tier,
	); err != nil {
		t.Fatalf("insertEntitlement: %v", err)
	}
}

// ─── Production guard ─────────────────────────────────────────────────────────

func TestDebugUsers_NotRegisteredInProduction(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	pool := testutil.Connect(t)
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{
		StagingDebugSecret: debugSecret,
	})

	resp := doUsersRequest(t, srv.URL, debugSecret, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("production: got %d, want 404", resp.StatusCode)
	}
}

// ─── Auth ─────────────────────────────────────────────────────────────────────

func TestDebugUsers_MissingAuth_Unauthorized(t *testing.T) {
	t.Setenv("APP_ENV", "staging")
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "user_entitlements", "user_profiles", "users")
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{
		StagingDebugSecret: debugSecret,
	})

	resp := doUsersRequest(t, srv.URL, "", "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("missing auth: got %d, want 401", resp.StatusCode)
	}
}

func TestDebugUsers_WrongAuth_Unauthorized(t *testing.T) {
	t.Setenv("APP_ENV", "staging")
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "user_entitlements", "user_profiles", "users")
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{
		StagingDebugSecret: debugSecret,
	})

	resp := doUsersRequest(t, srv.URL, "wrong-secret", "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("wrong auth: got %d, want 401", resp.StatusCode)
	}
}

func TestDebugUsers_EmptySecret_RejectsAll(t *testing.T) {
	t.Setenv("APP_ENV", "staging")
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "user_entitlements", "user_profiles", "users")
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{
		StagingDebugSecret: "",
	})

	resp := doUsersRequest(t, srv.URL, debugSecret, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("empty secret: got %d, want 401", resp.StatusCode)
	}
}

// ─── Happy path ───────────────────────────────────────────────────────────────

func TestDebugUsers_ReturnsUsersWithEntitlements(t *testing.T) {
	t.Setenv("APP_ENV", "staging")
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "user_entitlements", "user_profiles", "users")
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{
		StagingDebugSecret: debugSecret,
	})

	// Insert persona users (as the impersonate endpoint seeds them).
	personaIDs := make(map[string]string)
	for _, name := range []string{"free", "basic", "pro", "admin", "coach"} {
		personaIDs[name] = insertPersonaUser(t, pool, name)
	}

	// Insert a regular user with a profile and entitlements.
	uid := insertUserWithProfile(t, pool, "alice@example.com", "Alice", "user")
	insertEntitlement(t, pool, uid, "features", "pro")
	insertEntitlement(t, pool, uid, "ai", "full")

	resp := doUsersRequest(t, srv.URL, debugSecret, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("happy path: got %d, want 200", resp.StatusCode)
	}

	var body debugUsersResponse
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if body.Total < 6 {
		t.Errorf("total: got %d, want at least 6", body.Total)
	}
	if body.Limit != 50 {
		t.Errorf("default limit: got %d, want 50", body.Limit)
	}
	if body.Offset != 0 {
		t.Errorf("default offset: got %d, want 0", body.Offset)
	}

	// Find alice in the list and verify her entitlements.
	var alice *debugUserItem
	for i := range body.Users {
		if body.Users[i].ID == uid {
			alice = &body.Users[i]
			break
		}
	}
	if alice == nil {
		t.Fatal("alice not found in response")
	}
	if alice.Email != "alice@example.com" {
		t.Errorf("alice email: got %q", alice.Email)
	}
	if alice.Name != "Alice" {
		t.Errorf("alice name: got %q", alice.Name)
	}
	if alice.Role != "user" {
		t.Errorf("alice role: got %q", alice.Role)
	}
	if len(alice.Entitlements) != 2 {
		t.Errorf("alice entitlements count: got %d, want 2", len(alice.Entitlements))
	}
}

func TestDebugUsers_QueryFilter_Email(t *testing.T) {
	t.Setenv("APP_ENV", "staging")
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "user_entitlements", "user_profiles", "users")
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{
		StagingDebugSecret: debugSecret,
	})

	unique := fmt.Sprintf("%d", time.Now().UnixNano())
	email := fmt.Sprintf("filterme-%s@example.com", unique)
	insertUserWithProfile(t, pool, email, "Filter Me", "user")
	testutil.User(t, pool) // noise user

	resp := doUsersRequest(t, srv.URL, debugSecret, "query=filterme-"+unique)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("query filter: got %d, want 200", resp.StatusCode)
	}

	var body debugUsersResponse
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Total != 1 {
		t.Errorf("query filter total: got %d, want 1", body.Total)
	}
	if len(body.Users) != 1 || body.Users[0].Email != email {
		t.Errorf("query filter users: got %v", body.Users)
	}
}

func TestDebugUsers_QueryFilter_Name(t *testing.T) {
	t.Setenv("APP_ENV", "staging")
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "user_entitlements", "user_profiles", "users")
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{
		StagingDebugSecret: debugSecret,
	})

	unique := fmt.Sprintf("%d", time.Now().UnixNano())
	name := fmt.Sprintf("UniqueNameFilter%s", unique)
	insertUserWithProfile(t, pool, fmt.Sprintf("nametest-%s@example.com", unique), name, "user")
	testutil.User(t, pool) // noise user

	resp := doUsersRequest(t, srv.URL, debugSecret, "query="+name)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("name filter: got %d, want 200", resp.StatusCode)
	}

	var body debugUsersResponse
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Total != 1 {
		t.Errorf("name filter total: got %d, want 1", body.Total)
	}
}

func TestDebugUsers_Pagination(t *testing.T) {
	t.Setenv("APP_ENV", "staging")
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "user_entitlements", "user_profiles", "users")
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{
		StagingDebugSecret: debugSecret,
	})

	unique := fmt.Sprintf("%d", time.Now().UnixNano())
	for i := 0; i < 5; i++ {
		email := fmt.Sprintf("page-%s-%02d@example.com", unique, i)
		insertUserWithProfile(t, pool, email, fmt.Sprintf("Page User %d", i), "user")
	}

	// Page 1: limit=3, offset=0
	resp := doUsersRequest(t, srv.URL, debugSecret, fmt.Sprintf("query=page-%s&limit=3&offset=0", unique))
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("page 1: got %d, want 200", resp.StatusCode)
	}
	var page1 debugUsersResponse
	if err := json.NewDecoder(resp.Body).Decode(&page1); err != nil {
		t.Fatalf("decode page 1: %v", err)
	}
	if page1.Total != 5 {
		t.Errorf("total: got %d, want 5", page1.Total)
	}
	if len(page1.Users) != 3 {
		t.Errorf("page 1 count: got %d, want 3", len(page1.Users))
	}
	if page1.Limit != 3 {
		t.Errorf("limit: got %d, want 3", page1.Limit)
	}

	// Page 2: limit=3, offset=3
	resp2 := doUsersRequest(t, srv.URL, debugSecret, fmt.Sprintf("query=page-%s&limit=3&offset=3", unique))
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("page 2: got %d, want 200", resp2.StatusCode)
	}
	var page2 debugUsersResponse
	if err := json.NewDecoder(resp2.Body).Decode(&page2); err != nil {
		t.Fatalf("decode page 2: %v", err)
	}
	if len(page2.Users) != 2 {
		t.Errorf("page 2 count: got %d, want 2", len(page2.Users))
	}
	if page2.Offset != 3 {
		t.Errorf("page 2 offset: got %d, want 3", page2.Offset)
	}

	// Verify no overlap between pages.
	page1IDs := map[string]bool{}
	for _, u := range page1.Users {
		page1IDs[u.ID] = true
	}
	for _, u := range page2.Users {
		if page1IDs[u.ID] {
			t.Errorf("user %s appears in both pages", u.ID)
		}
	}
}
