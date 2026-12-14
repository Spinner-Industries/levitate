package handlers_test

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/handlers"
	appmiddleware "github.com/Spinner-Industries/levitate/levitate/api/internal/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// oversizedJSON is a valid JSON object just over the default body cap. The
// handlers behind it would answer 400 or 401 to it, so a 413 shows the cap
// refused it before they read it.
func oversizedJSON() string {
	return `{"identity_token":"` + strings.Repeat("x", appmiddleware.DefaultMaxBody) + `","authorization_code":"code"}`
}

// #3380: the public sign-in route refuses a body over the cap.
func TestBodyLimit_AppleSignIn(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, http.MethodPost, srv.URL+"/levitate/v1/auth/apple", "", oversizedJSON())
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("POST /auth/apple with %d bytes: got %d, want 413", len(oversizedJSON()), resp.StatusCode)
	}
}

// #3380: an authenticated JSON route behind the UGC filter refuses it too.
func TestBodyLimit_AuthenticatedJSONRoute(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")
	token := testutil.SignedToken(t, testutil.UserWithProfile(t, pool, "pro"), testSecret)

	resp := doRequest(t, http.MethodPut, srv.URL+"/levitate/v1/user-profile", token, oversizedJSON())
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("PUT /user-profile over the cap: got %d, want 413", resp.StatusCode)
	}
}

// Every route given a larger limit is matched under the pattern written: a
// misspelt one would fall back to the default and refuse this body with 413.
func TestBodyLimit_UploadRoutesTakeLargerBodies(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")
	token := testutil.SignedToken(t, testutil.UserWithProfile(t, pool, "pro"), testSecret)

	body := `{"filler":"` + strings.Repeat("x", 2*appmiddleware.DefaultMaxBody) + `"}`
	for route := range handlers.BodyLimits {
		method, pattern, _ := strings.Cut(route, " ")
		path := strings.NewReplacer("{id}", "00000000-0000-0000-0000-000000000000",
			"{exerciseId}", "00000000-0000-0000-0000-000000000000").Replace(pattern)
		t.Run(route, func(t *testing.T) {
			resp := doRequest(t, method, srv.URL+path, token, body)
			defer resp.Body.Close()
			if resp.StatusCode == http.StatusRequestEntityTooLarge {
				t.Fatalf("%s %s with %d bytes: got 413, want the handler's answer", method, path, len(body))
			}
		})
	}
}

// A document at the per-document cap still uploads.
func TestBodyLimit_DocumentUploadAtRealSize(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_documents", "user_profiles", "users")
	token := testutil.SignedToken(t, testutil.UserWithProfile(t, pool, "pro"), testSecret)

	data := base64.StdEncoding.EncodeToString(make([]byte, db.MaxUserDocumentBytes))
	body := fmt.Sprintf(`{"name":"Plan","file_name":"plan.pdf","content_type":"application/pdf","data":%q}`, data)
	resp := doRequest(t, http.MethodPost, srv.URL+"/levitate/v1/user-documents", token, body)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /user-documents with %d bytes: got %d, want 201", len(body), resp.StatusCode)
	}

	over := fmt.Sprintf(`{"name":"Plan","file_name":"plan.pdf","content_type":"application/pdf","data":%q}`,
		base64.StdEncoding.EncodeToString(make([]byte, handlers.UploadMaxBody)))
	resp2 := doRequest(t, http.MethodPost, srv.URL+"/levitate/v1/user-documents", token, over)
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("POST /user-documents over the upload cap: got %d, want 413", resp2.StatusCode)
	}
}

// The body cap must admit the largest document the documents handler accepts.
func TestBodyLimit_FitsMaxUserDocument(t *testing.T) {
	encoded := base64.StdEncoding.EncodedLen(db.MaxUserDocumentBytes)
	if limit := handlers.BodyLimits["POST /levitate/v1/user-documents"]; int64(encoded)+1024 > limit {
		t.Fatalf("a base64 %d-byte document is %d bytes, over the %d-byte body cap", db.MaxUserDocumentBytes, encoded, limit)
	}
}
