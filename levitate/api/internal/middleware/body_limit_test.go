package middleware_test

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	appmiddleware "github.com/Spinner-Industries/levitate/levitate/api/internal/middleware"
	"github.com/go-chi/chi/v5"
)

// bodyLimitRouter caps bodies at 10 bytes, except PUT /big/{id} at 100, behind
// a group middleware that reads the whole body first, as the UGC filter does.
func bodyLimitRouter(read *bool) http.Handler {
	r := chi.NewRouter()
	r.Use(appmiddleware.BodyLimit(10, map[string]int64{"PUT /v1/big/{id}": 100}))
	handler := func(w http.ResponseWriter, r *http.Request) {
		*read = true
		if _, err := io.ReadAll(r.Body); err != nil {
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				w.WriteHeader(http.StatusRequestEntityTooLarge)
				return
			}
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
	r.Route("/v1", func(r chi.Router) {
		r.Group(func(r chi.Router) {
			r.Use(func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					body, err := io.ReadAll(r.Body)
					if err != nil {
						w.WriteHeader(http.StatusRequestEntityTooLarge)
						return
					}
					r.Body = io.NopCloser(strings.NewReader(string(body)))
					next.ServeHTTP(w, r)
				})
			})
			r.Post("/small", handler)
			r.Put("/big/{id}", handler)
		})
	})
	return r
}

func TestBodyLimit(t *testing.T) {
	for _, tc := range []struct {
		name, method, path string
		size               int
		chunked            bool
		want               int
		handlerRuns        bool
	}{
		{"default limit, under", "POST", "/v1/small", 10, false, http.StatusNoContent, true},
		{"default limit, over", "POST", "/v1/small", 11, false, http.StatusRequestEntityTooLarge, false},
		{"default limit, over and chunked", "POST", "/v1/small", 11, true, http.StatusRequestEntityTooLarge, false},
		{"route limit, under", "PUT", "/v1/big/7", 100, false, http.StatusNoContent, true},
		{"route limit, over", "PUT", "/v1/big/7", 101, false, http.StatusRequestEntityTooLarge, false},
		{"route limit, over and chunked", "PUT", "/v1/big/7", 101, true, http.StatusRequestEntityTooLarge, false},
		{"route limit is per method", "POST", "/v1/big/7", 11, false, http.StatusRequestEntityTooLarge, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var read bool
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(strings.Repeat("x", tc.size)))
			if tc.chunked {
				req.ContentLength = -1
			}
			rec := httptest.NewRecorder()
			bodyLimitRouter(&read).ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Errorf("status = %d, want %d", rec.Code, tc.want)
			}
			if read != tc.handlerRuns {
				t.Errorf("handler ran = %v, want %v", read, tc.handlerRuns)
			}
		})
	}
}
