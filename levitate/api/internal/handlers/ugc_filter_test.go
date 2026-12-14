package handlers

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/ugc"
)

func TestUGCBodyMiddlewareCoveredHandlers(t *testing.T) {
	f, err := ugc.New([]string{"bad"})
	if err != nil {
		t.Fatal(err)
	}
	requests := []struct{ method, path string }{
		{http.MethodPost, "/my-workouts"}, {http.MethodPut, "/my-workouts/id"},
		{http.MethodPost, "/my-workouts/id/exercises"}, {http.MethodPut, "/my-workouts/id/exercises/exercise"},
		{http.MethodPost, "/my-progressions"}, {http.MethodPut, "/my-progressions/id"},
		{http.MethodPost, "/my-movements"}, {http.MethodPut, "/my-movements/id"},
		{http.MethodPost, "/my-exercises"}, {http.MethodPut, "/my-exercises/id"},
		{http.MethodPost, "/scheduled-workouts"}, {http.MethodPut, "/scheduled-workouts/id"},
		{http.MethodPost, "/workout-logs"},
	}
	for _, request := range requests {
		t.Run(request.method+" "+request.path, func(t *testing.T) {
			called := false
			next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true })
			h := UGCBodyMiddleware(f)(next)
			req := httptest.NewRequest(request.method, request.path, bytes.NewBufferString(`{"name":"b.a.d"}`))
			req.Header.Set("Content-Type", "application/json")
			rr := httptest.NewRecorder()
			h.ServeHTTP(rr, req)
			if rr.Code != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d", rr.Code)
			}
			if called {
				t.Fatal("rejected text reached downstream handler/store")
			}
		})
	}
}

func TestUGCBodyMiddlewareRestoresAllowedBodyAndScansNestedText(t *testing.T) {
	f, _ := ugc.New([]string{"bad"})
	var body []byte
	next := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		body = make([]byte, r.ContentLength)
		_, _ = r.Body.Read(body)
	})
	h := UGCBodyMiddleware(f)(next)

	req := httptest.NewRequest(http.MethodPut, "/my-workouts/id/exercises/exercise", bytes.NewBufferString(`{"sets":[{"notes":"fine"}]}`))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code == http.StatusUnprocessableEntity || string(body) == "" {
		t.Fatalf("allowed body was not passed downstream: %q", body)
	}

	req = httptest.NewRequest(http.MethodPut, "/my-workouts/id/exercises/exercise", bytes.NewBufferString(`{"sets":[{"notes":"b_a_d"}]}`))
	req.Header.Set("Content-Type", "application/json")
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusUnprocessableEntity {
		t.Fatalf("nested status = %d", rr.Code)
	}
}

func TestUGCBodyMiddlewareScansAdditionalTextFields(t *testing.T) {
	f, _ := ugc.New([]string{"bad"})
	for _, field := range []string{"title", "feedback", "flag_note"} {
		t.Run(field, func(t *testing.T) {
			next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
				t.Fatal("rejected text reached downstream handler")
			})
			h := UGCBodyMiddleware(f)(next)
			req := httptest.NewRequest(http.MethodPost, "/", bytes.NewBufferString(`{"`+field+`":"b.a.d"}`))
			req.Header.Set("Content-Type", "application/json")
			rr := httptest.NewRecorder()
			h.ServeHTTP(rr, req)
			if rr.Code != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d, want 422", rr.Code)
			}
		})
	}
}
