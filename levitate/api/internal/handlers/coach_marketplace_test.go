package handlers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

func setupCoachMarketplaceTest(t *testing.T) (*http.Client, string, string, string) {
	t.Helper()
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "coach_profiles", "user_profiles", "users")
	srv := testutil.NewServer(t, pool, testSecret)
	coachID := testutil.UserWithProfile(t, pool, "user")
	adminID := testutil.UserWithProfile(t, pool, "admin")
	return srv.Client(), srv.URL, coachID, testutil.SignedToken(t, adminID, testSecret)
}

func TestCoachMarketplace_AdminCreateAndApprovalGating(t *testing.T) {
	client, baseURL, coachID, adminToken := setupCoachMarketplaceTest(t)

	resp := doRequestWithClient(t, client, "POST", baseURL+"/levitate/v1/admin/coach-profiles", adminToken,
		`{"coach_id":"`+coachID+`","bio":"Strength coach","specialties":["Strength","Mobility"],"photo_url":"https://example.com/coach.jpg","is_listed":true,"approved":false}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /admin/coach-profiles: got %d, want 201", resp.StatusCode)
	}

	resp = doRequestWithClient(t, client, "GET", baseURL+"/levitate/v1/marketplace/coaches", adminToken, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /marketplace/coaches: got %d, want 200", resp.StatusCode)
	}
	var hidden []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&hidden); err != nil {
		t.Fatalf("decode hidden list: %v", err)
	}
	if len(hidden) != 0 {
		t.Fatalf("unapproved coach visible in marketplace: %+v", hidden)
	}

	resp = doRequestWithClient(t, client, "GET", baseURL+"/levitate/v1/marketplace/coaches/"+coachID, adminToken, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("GET unapproved coach: got %d, want 404", resp.StatusCode)
	}

	resp = doRequestWithClient(t, client, "PUT", baseURL+"/levitate/v1/admin/coach-profiles/"+coachID, adminToken,
		`{"bio":"Strength coach","specialties":["Strength","Mobility"],"photo_url":"https://example.com/coach.jpg","is_listed":true,"approved":true}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT approve coach: got %d, want 200", resp.StatusCode)
	}

	resp = doRequestWithClient(t, client, "GET", baseURL+"/levitate/v1/marketplace/coaches", adminToken, "")
	defer resp.Body.Close()
	var coaches []map[string]any
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET approved coaches: got %d, want 200", resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(&coaches); err != nil {
		t.Fatalf("decode approved list: %v", err)
	}
	if len(coaches) != 1 || coaches[0]["id"] != coachID || coaches[0]["bio"] != "Strength coach" {
		t.Fatalf("approved coaches: got %+v", coaches)
	}

	resp = doRequestWithClient(t, client, "GET", baseURL+"/levitate/v1/marketplace/coaches/"+coachID, adminToken, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET approved coach detail: got %d, want 200", resp.StatusCode)
	}

	resp = doRequestWithClient(t, client, "PUT", baseURL+"/levitate/v1/admin/coach-profiles/"+coachID, adminToken,
		`{"bio":"Strength coach","specialties":["Strength"],"is_listed":true,"approved":false}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT unapprove coach: got %d, want 200", resp.StatusCode)
	}

	resp = doRequestWithClient(t, client, "GET", baseURL+"/levitate/v1/marketplace/coaches", adminToken, "")
	defer resp.Body.Close()
	if err := json.NewDecoder(resp.Body).Decode(&coaches); err != nil {
		t.Fatalf("decode list after unapproval: %v", err)
	}
	if len(coaches) != 0 {
		t.Fatalf("unapproved coach remains visible: %+v", coaches)
	}
}

func TestCoachMarketplace_AdminListIncludesUnapproved(t *testing.T) {
	client, baseURL, coachID, adminToken := setupCoachMarketplaceTest(t)

	resp := doRequestWithClient(t, client, "POST", baseURL+"/levitate/v1/admin/coach-profiles", adminToken,
		`{"coach_id":"`+coachID+`","bio":"Pending coach","specialties":["Mobility"],"is_listed":true,"approved":false}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /admin/coach-profiles: got %d, want 201", resp.StatusCode)
	}

	resp = doRequestWithClient(t, client, "GET", baseURL+"/levitate/v1/admin/coach-profiles", adminToken, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /admin/coach-profiles: got %d, want 200", resp.StatusCode)
	}
	var profiles []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&profiles); err != nil {
		t.Fatalf("decode admin profiles: %v", err)
	}
	if len(profiles) != 1 || profiles[0]["id"] != coachID || profiles[0]["approved_at"] != nil {
		t.Fatalf("admin profiles: got %+v", profiles)
	}
}

func TestCoachMarketplace_Authentication(t *testing.T) {
	client, baseURL, coachID, _ := setupCoachMarketplaceTest(t)
	for _, tc := range []struct {
		method string
		path   string
		body   string
	}{
		{"GET", "/marketplace/coaches", ""},
		{"GET", "/marketplace/coaches/" + coachID, ""},
		{"GET", "/admin/coach-profiles", ""},
		{"POST", "/admin/coach-profiles", `{}`},
		{"PUT", "/admin/coach-profiles/" + coachID, `{}`},
	} {
		resp := doRequestWithClient(t, client, tc.method, baseURL+"/levitate/v1"+tc.path, "", tc.body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s %s without token: got %d, want 401", tc.method, tc.path, resp.StatusCode)
		}
	}

	resp := doRequestWithClient(t, client, "GET", baseURL+"/levitate/v1/admin/coach-profiles",
		testutil.SignedToken(t, coachID, testSecret), "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("GET /admin/coach-profiles as non-admin: got %d, want 403", resp.StatusCode)
	}
}

func TestCoachMarketplace_InvalidAndNotFound(t *testing.T) {
	client, baseURL, _, adminToken := setupCoachMarketplaceTest(t)

	resp := doRequestWithClient(t, client, "POST", baseURL+"/levitate/v1/admin/coach-profiles", adminToken, `{}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("POST missing coach_id: got %d, want 400", resp.StatusCode)
	}

	missingID := "00000000-0000-0000-0000-000000000000"
	resp = doRequestWithClient(t, client, "PUT", baseURL+"/levitate/v1/admin/coach-profiles/"+missingID, adminToken,
		`{"bio":"Missing","is_listed":true,"approved":true}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("PUT missing coach profile: got %d, want 404", resp.StatusCode)
	}

	resp = doRequestWithClient(t, client, "GET", baseURL+"/levitate/v1/marketplace/coaches/"+missingID, adminToken, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("GET missing coach detail: got %d, want 404", resp.StatusCode)
	}
}

func doRequestWithClient(t *testing.T, client *http.Client, method, url, token, body string) *http.Response {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), method, url, strings.NewReader(body))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	return resp
}
