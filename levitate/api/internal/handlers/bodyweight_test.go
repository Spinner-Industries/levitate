package handlers_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

func createBodyweight(t *testing.T, url, token, body string) map[string]any {
	t.Helper()
	resp := doRequest(t, "POST", url+"/levitate/v1/bodyweight", token, body)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /bodyweight: got %d, want 201", resp.StatusCode)
	}
	var entry map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&entry); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return entry
}

func listBodyweight(t *testing.T, url, token string) []map[string]any {
	t.Helper()
	resp := doRequest(t, "GET", url+"/levitate/v1/bodyweight", token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /bodyweight: got %d, want 200", resp.StatusCode)
	}
	var entries []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&entries); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return entries
}

// ── GET /bodyweight ──────────────────────────────────────────────────────────

func TestBodyweight_List_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/bodyweight", "", "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("GET /bodyweight without token: got %d, want 401", resp.StatusCode)
	}
}

func TestBodyweight_List_EmptyArray(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "bodyweight_entries", "users")
	token := testutil.SignedToken(t, testutil.User(t, pool), testSecret)

	if entries := listBodyweight(t, srv.URL, token); entries == nil || len(entries) != 0 {
		t.Errorf("expected empty array, got %v", entries)
	}
}

func TestBodyweight_List_OnlyOwnEntries(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "bodyweight_entries", "users")
	token := testutil.SignedToken(t, testutil.User(t, pool), testSecret)
	otherToken := testutil.SignedToken(t, testutil.User(t, pool), testSecret)

	createBodyweight(t, srv.URL, otherToken, `{"weight":70,"unit":"kg"}`)
	created := createBodyweight(t, srv.URL, token, `{"weight":180.5,"unit":"lb","measured_at":"2026-10-01T07:30:00Z"}`)

	entries := listBodyweight(t, srv.URL, token)
	if len(entries) != 1 || entries[0]["id"] != created["id"] {
		t.Fatalf("expected only own entry, got %v", entries)
	}
	if entries[0]["weight"] != 180.5 || entries[0]["unit"] != "lb" || entries[0]["measured_at"] != "2026-10-01T07:30:00Z" {
		t.Errorf("unexpected entry %v", entries[0])
	}
}

// ── POST /bodyweight ─────────────────────────────────────────────────────────

func TestBodyweight_Create_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/bodyweight", "", `{"weight":80,"unit":"kg"}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("POST /bodyweight without token: got %d, want 401", resp.StatusCode)
	}
}

func TestBodyweight_Create_InvalidInput(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "bodyweight_entries", "users")
	token := testutil.SignedToken(t, testutil.User(t, pool), testSecret)

	for _, body := range []string{
		`not json`,
		`{"unit":"kg"}`,
		`{"weight":0,"unit":"kg"}`,
		`{"weight":-5,"unit":"lb"}`,
		`{"weight":80}`,
		`{"weight":80,"unit":"stone"}`,
	} {
		resp := doRequest(t, "POST", srv.URL+"/levitate/v1/bodyweight", token, body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("POST /bodyweight %s: got %d, want 400", body, resp.StatusCode)
		}
	}
}

// ── PUT /bodyweight/{id} ─────────────────────────────────────────────────────

func TestBodyweight_Update(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "bodyweight_entries", "users")
	token := testutil.SignedToken(t, testutil.User(t, pool), testSecret)
	created := createBodyweight(t, srv.URL, token, `{"weight":180,"unit":"lb","measured_at":"2026-10-01T07:30:00Z"}`)
	id := created["id"].(string)

	resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/bodyweight/"+id, token, `{"weight":81.6,"unit":"kg"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /bodyweight/{id}: got %d, want 200", resp.StatusCode)
	}
	var updated map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&updated); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if updated["weight"] != 81.6 || updated["unit"] != "kg" || updated["measured_at"] != "2026-10-01T07:30:00Z" {
		t.Errorf("unexpected updated entry %v", updated)
	}
}

func TestBodyweight_Update_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/bodyweight/00000000-0000-0000-0000-000000000000", "", `{"weight":80,"unit":"kg"}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("PUT /bodyweight/{id} without token: got %d, want 401", resp.StatusCode)
	}
}

func TestBodyweight_Update_NotFound(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "bodyweight_entries", "users")
	token := testutil.SignedToken(t, testutil.User(t, pool), testSecret)
	otherToken := testutil.SignedToken(t, testutil.User(t, pool), testSecret)
	created := createBodyweight(t, srv.URL, otherToken, `{"weight":70,"unit":"kg"}`)

	for _, id := range []string{created["id"].(string), "00000000-0000-0000-0000-000000000000", "not-a-uuid"} {
		resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/bodyweight/"+id, token, `{"weight":80,"unit":"kg"}`)
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("PUT /bodyweight/%s: got %d, want 404", id, resp.StatusCode)
		}
	}
}

func TestBodyweight_Update_InvalidInput(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "bodyweight_entries", "users")
	token := testutil.SignedToken(t, testutil.User(t, pool), testSecret)
	id := createBodyweight(t, srv.URL, token, `{"weight":80,"unit":"kg"}`)["id"].(string)

	resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/bodyweight/"+id, token, `{"weight":0,"unit":"kg"}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("PUT /bodyweight/{id} zero weight: got %d, want 400", resp.StatusCode)
	}
}

// ── DELETE /bodyweight/{id} ──────────────────────────────────────────────────

func TestBodyweight_Delete(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "bodyweight_entries", "users")
	token := testutil.SignedToken(t, testutil.User(t, pool), testSecret)
	id := createBodyweight(t, srv.URL, token, `{"weight":80,"unit":"kg"}`)["id"].(string)

	resp := doRequest(t, "DELETE", srv.URL+"/levitate/v1/bodyweight/"+id, token, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE /bodyweight/{id}: got %d, want 204", resp.StatusCode)
	}
	if entries := listBodyweight(t, srv.URL, token); len(entries) != 0 {
		t.Errorf("expected entry removed, got %v", entries)
	}

	resp = doRequest(t, "DELETE", srv.URL+"/levitate/v1/bodyweight/"+id, token, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("DELETE /bodyweight/{id} twice: got %d, want 404", resp.StatusCode)
	}
}

func TestBodyweight_Delete_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "DELETE", srv.URL+"/levitate/v1/bodyweight/00000000-0000-0000-0000-000000000000", "", "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("DELETE /bodyweight/{id} without token: got %d, want 401", resp.StatusCode)
	}
}
