package handlers

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	appmiddleware "github.com/Spinner-Industries/levitate/levitate/api/internal/middleware"
	"github.com/go-chi/chi/v5"
)

// The import refuses what is not a tick export before it touches the store,
// so these need no database.
func TestImportMountainProject_RefusesBeforeTheStore(t *testing.T) {
	const path = "/levitate/v1/activities/import/mountain-project"
	router := chi.NewRouter()
	router.Use(appmiddleware.BodyLimit(appmiddleware.DefaultMaxBody, BodyLimits))
	router.Post(path, (&ActivityHandler{}).ImportMountainProject)

	form := func(csv []byte) (*bytes.Buffer, string) {
		var body bytes.Buffer
		w := multipart.NewWriter(&body)
		part, _ := w.CreateFormFile("file", "ticks.csv")
		part.Write(csv)
		w.Close()
		return &body, w.FormDataContentType()
	}
	header := "Date,Route,Rating,Notes,URL,Pitches,Location\n"
	oversized := []byte(header + strings.Repeat("2026-10-04,The Maiden,5.10a,,,4,Colorado > Boulder\n", MountainProjectImportMaxFile/40))
	justOver := []byte(header + strings.Repeat("x", MountainProjectImportMaxFile))

	for _, tc := range []struct {
		name    string
		body    func() (io.Reader, string)
		query   string
		want    int
		message string
	}{
		{"other columns", func() (io.Reader, string) {
			return form([]byte("Activity ID,Activity Date,Activity Name\n1,2026-10-04,Ride\n"))
		}, "", http.StatusBadRequest, "Date, Route and Rating"},
		{"not multipart", func() (io.Reader, string) {
			return strings.NewReader(`{"file":"x"}`), "application/json"
		}, "", http.StatusBadRequest, "multipart"},
		{"bad dry_run", func() (io.Reader, string) {
			return form([]byte(header))
		}, "?dry_run=maybe", http.StatusBadRequest, "dry_run"},
		{"file over 2 MB in the body limit", func() (io.Reader, string) {
			return form(justOver)
		}, "", http.StatusRequestEntityTooLarge, "2 MB"},
		{"body over the limit, length declared", func() (io.Reader, string) {
			return form(oversized)
		}, "", http.StatusRequestEntityTooLarge, ""},
		{"body over the limit, chunked", func() (io.Reader, string) {
			body, contentType := form(oversized)
			return io.MultiReader(body), contentType
		}, "", http.StatusRequestEntityTooLarge, "2 MB"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body, contentType := tc.body()
			req := httptest.NewRequest("POST", path+tc.query, body)
			req.Header.Set("Content-Type", contentType)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != tc.want || !strings.Contains(rec.Body.String(), tc.message) {
				t.Errorf("got %d %q, want %d containing %q", rec.Code, rec.Body.String(), tc.want, tc.message)
			}
		})
	}
}
