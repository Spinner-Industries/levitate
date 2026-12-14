package handlers_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// ── GET /user-documents ───────────────────────────────────────────────────────

func TestUserDocuments_List_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/user-documents", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /user-documents (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestUserDocuments_List_Empty(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_documents", "user_profiles", "users")

	userID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/user-documents", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /user-documents: got %d, want 200", resp.StatusCode)
	}
	var docs []any
	if err := json.NewDecoder(resp.Body).Decode(&docs); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(docs) != 0 {
		t.Errorf("expected empty list, got %d", len(docs))
	}
}

// ── POST /user-documents ──────────────────────────────────────────────────────

func TestUserDocuments_Create_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	body := fmt.Sprintf(`{"name":"DEXA","file_name":"dexa.pdf","content_type":"application/pdf","data":%q}`,
		base64.StdEncoding.EncodeToString([]byte("fake pdf")))
	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/user-documents", "", body)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("POST /user-documents (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestUserDocuments_Create_MissingName(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_documents", "user_profiles", "users")

	userID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, userID, testSecret)

	body := fmt.Sprintf(`{"name":"","file_name":"dexa.pdf","content_type":"application/pdf","data":%q}`,
		base64.StdEncoding.EncodeToString([]byte("fake pdf")))
	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/user-documents", token, body)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("POST /user-documents (missing name): got %d, want 400", resp.StatusCode)
	}
}

func TestUserDocuments_Create_InvalidBase64(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_documents", "user_profiles", "users")

	userID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, userID, testSecret)

	body := `{"name":"DEXA","file_name":"dexa.pdf","content_type":"application/pdf","data":"not-valid-base64!!!"}`
	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/user-documents", token, body)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("POST /user-documents (bad base64): got %d, want 400", resp.StatusCode)
	}
}

func TestUserDocuments_Create_HappyPath(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_documents", "user_profiles", "users")

	userID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, userID, testSecret)

	pdfBytes := []byte("%PDF-1.4 fake content")
	body := fmt.Sprintf(`{"name":"DEXA Scan","file_name":"dexa.pdf","content_type":"application/pdf","data":%q}`,
		base64.StdEncoding.EncodeToString(pdfBytes))
	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/user-documents", token, body)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /user-documents: got %d, want 201", resp.StatusCode)
	}
	var doc map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&doc); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if doc["id"] == nil || doc["id"] == "" {
		t.Error("expected non-empty id")
	}
	if doc["name"] != "DEXA Scan" {
		t.Errorf("name: got %v, want DEXA Scan", doc["name"])
	}
	if doc["file_name"] != "dexa.pdf" {
		t.Errorf("file_name: got %v, want dexa.pdf", doc["file_name"])
	}
	if doc["content_type"] != "application/pdf" {
		t.Errorf("content_type: got %v, want application/pdf", doc["content_type"])
	}
	size, _ := doc["size"].(float64)
	if int(size) != len(pdfBytes) {
		t.Errorf("size: got %v, want %d", size, len(pdfBytes))
	}

	// Verify it appears in list
	listResp := doRequest(t, "GET", srv.URL+"/levitate/v1/user-documents", token, "")
	defer listResp.Body.Close()
	var docs []map[string]any
	if err := json.NewDecoder(listResp.Body).Decode(&docs); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(docs) != 1 {
		t.Errorf("list after create: got %d, want 1", len(docs))
	}
}

func TestUserDocuments_Create_TooLarge(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_documents", "user_profiles", "users")

	userID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, userID, testSecret)

	body := fmt.Sprintf(`{"name":"Big","file_name":"big.pdf","content_type":"application/pdf","data":%q}`,
		base64.StdEncoding.EncodeToString(make([]byte, db.MaxUserDocumentBytes+1)))
	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/user-documents", token, body)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("POST /user-documents (oversized): got %d, want 413", resp.StatusCode)
	}
}

func TestUserDocuments_Create_DisallowedType(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_documents", "user_profiles", "users")

	userID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, userID, testSecret)

	for _, ct := range []string{"text/html", "TEXT/HTML; charset=utf-8", "image/svg+xml", "application/javascript", "application/xhtml+xml"} {
		body := fmt.Sprintf(`{"name":"Page","file_name":"page.html","content_type":%q,"data":%q}`,
			ct, base64.StdEncoding.EncodeToString([]byte("<script>alert(1)</script>")))
		resp := doRequest(t, "POST", srv.URL+"/levitate/v1/user-documents", token, body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnsupportedMediaType {
			t.Errorf("POST /user-documents (%s): got %d, want 415", ct, resp.StatusCode)
		}
	}
}

func TestUserDocuments_Create_CountQuota(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_documents", "user_profiles", "users")

	userID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, userID, testSecret)

	body := fmt.Sprintf(`{"name":"Doc","file_name":"doc.pdf","content_type":"application/pdf","data":%q}`,
		base64.StdEncoding.EncodeToString([]byte("%PDF small")))
	for i := 0; i < db.MaxUserDocuments; i++ {
		resp := doRequest(t, "POST", srv.URL+"/levitate/v1/user-documents", token, body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("POST /user-documents #%d: got %d, want 201", i+1, resp.StatusCode)
		}
	}
	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/user-documents", token, body)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("POST /user-documents past the count quota: got %d, want 409", resp.StatusCode)
	}
}

func TestUserDocuments_Create_BytesQuota(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_documents", "user_profiles", "users")

	userID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, userID, testSecret)

	// One stored document that already uses all but a byte of the quota.
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO user_documents (user_id, name, file_name, content_type, data, size)
		 VALUES ($1, 'Full', 'full.pdf', 'application/pdf', '\x00', $2)`,
		userID, int64(db.MaxUserDocumentTotalBytes-1)); err != nil {
		t.Fatalf("seed: %v", err)
	}

	body := fmt.Sprintf(`{"name":"Doc","file_name":"doc.pdf","content_type":"application/pdf","data":%q}`,
		base64.StdEncoding.EncodeToString([]byte("%PDF")))
	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/user-documents", token, body)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("POST /user-documents past the bytes quota: got %d, want 409", resp.StatusCode)
	}
}

// ── GET /user-documents/{id}/content ─────────────────────────────────────────

func TestUserDocuments_GetContent_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/user-documents/00000000-0000-0000-0000-000000000000/content", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /user-documents/{id}/content (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestUserDocuments_GetContent_NotFound(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_documents", "user_profiles", "users")

	userID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/user-documents/00000000-0000-0000-0000-000000000000/content", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("GET /user-documents/{id}/content (not found): got %d, want 404", resp.StatusCode)
	}
}

func TestUserDocuments_GetContent_HappyPath(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_documents", "user_profiles", "users")

	userID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, userID, testSecret)

	pdfBytes := []byte("%PDF-1.4 real content")
	createBody := fmt.Sprintf(`{"name":"Test","file_name":"test.pdf","content_type":"application/pdf","data":%q}`,
		base64.StdEncoding.EncodeToString(pdfBytes))
	createResp := doRequest(t, "POST", srv.URL+"/levitate/v1/user-documents", token, createBody)
	defer createResp.Body.Close()
	var created map[string]any
	json.NewDecoder(createResp.Body).Decode(&created)
	docID, _ := created["id"].(string)

	resp := doRequest(t, "GET", fmt.Sprintf("%s/levitate/v1/user-documents/%s/content", srv.URL, docID), token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /user-documents/{id}/content: got %d, want 200", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "application/pdf" {
		t.Errorf("Content-Type: got %q, want application/pdf", ct)
	}
	if cd := resp.Header.Get("Content-Disposition"); cd != "inline" {
		t.Errorf("Content-Disposition: got %q, want inline", cd)
	}
	if nosniff := resp.Header.Get("X-Content-Type-Options"); nosniff != "nosniff" {
		t.Errorf("X-Content-Type-Options: got %q, want nosniff", nosniff)
	}
}

func TestUserDocuments_GetContent_NeverHTML(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_documents", "user_profiles", "users")

	userID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, userID, testSecret)

	// A row stored before the allowlist existed.
	var docID string
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO user_documents (user_id, name, file_name, content_type, data, size)
		 VALUES ($1, 'Page', 'page.html', 'text/html', '<script>alert(1)</script>', 25) RETURNING id`,
		userID).Scan(&docID); err != nil {
		t.Fatalf("seed: %v", err)
	}

	resp := doRequest(t, "GET", fmt.Sprintf("%s/levitate/v1/user-documents/%s/content", srv.URL, docID), token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /user-documents/{id}/content: got %d, want 200", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); strings.Contains(strings.ToLower(ct), "html") || ct != "application/octet-stream" {
		t.Errorf("Content-Type: got %q, want application/octet-stream", ct)
	}
	if cd := resp.Header.Get("Content-Disposition"); !strings.HasPrefix(cd, "attachment") {
		t.Errorf("Content-Disposition: got %q, want attachment", cd)
	}
	if nosniff := resp.Header.Get("X-Content-Type-Options"); nosniff != "nosniff" {
		t.Errorf("X-Content-Type-Options: got %q, want nosniff", nosniff)
	}
}

func TestUserDocuments_GetContent_TextIsAttachment(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_documents", "user_profiles", "users")

	userID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, userID, testSecret)

	createBody := fmt.Sprintf(`{"name":"Notes","file_name":"notes.txt","content_type":"text/plain","data":%q}`,
		base64.StdEncoding.EncodeToString([]byte("squat 100kg")))
	createResp := doRequest(t, "POST", srv.URL+"/levitate/v1/user-documents", token, createBody)
	defer createResp.Body.Close()
	if createResp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /user-documents: got %d, want 201", createResp.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(createResp.Body).Decode(&created)
	docID, _ := created["id"].(string)

	resp := doRequest(t, "GET", fmt.Sprintf("%s/levitate/v1/user-documents/%s/content", srv.URL, docID), token, "")
	defer resp.Body.Close()

	if ct := resp.Header.Get("Content-Type"); ct != "text/plain" {
		t.Errorf("Content-Type: got %q, want text/plain", ct)
	}
	if cd := resp.Header.Get("Content-Disposition"); !strings.HasPrefix(cd, "attachment") {
		t.Errorf("Content-Disposition: got %q, want attachment", cd)
	}
}

// ── DELETE /user-documents/{id} ───────────────────────────────────────────────

func TestUserDocuments_Delete_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "DELETE", srv.URL+"/levitate/v1/user-documents/00000000-0000-0000-0000-000000000000", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("DELETE /user-documents/{id} (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestUserDocuments_Delete_NotFound(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_documents", "user_profiles", "users")

	userID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "DELETE", srv.URL+"/levitate/v1/user-documents/00000000-0000-0000-0000-000000000000", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("DELETE /user-documents/{id} (not found): got %d, want 404", resp.StatusCode)
	}
}

func TestUserDocuments_Delete_HappyPath(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_documents", "user_profiles", "users")

	userID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, userID, testSecret)

	createBody := fmt.Sprintf(`{"name":"ToDelete","file_name":"del.pdf","content_type":"application/pdf","data":%q}`,
		base64.StdEncoding.EncodeToString([]byte("bye")))
	createResp := doRequest(t, "POST", srv.URL+"/levitate/v1/user-documents", token, createBody)
	defer createResp.Body.Close()
	var created map[string]any
	json.NewDecoder(createResp.Body).Decode(&created)
	docID, _ := created["id"].(string)

	resp := doRequest(t, "DELETE", fmt.Sprintf("%s/levitate/v1/user-documents/%s", srv.URL, docID), token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE /user-documents/{id}: got %d, want 204", resp.StatusCode)
	}

	// Verify it's gone
	listResp := doRequest(t, "GET", srv.URL+"/levitate/v1/user-documents", token, "")
	defer listResp.Body.Close()
	var docs []any
	json.NewDecoder(listResp.Body).Decode(&docs)
	if len(docs) != 0 {
		t.Errorf("list after delete: got %d, want 0", len(docs))
	}
}
