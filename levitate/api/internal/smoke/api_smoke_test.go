package smoke_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

func TestAPIEndpoints(t *testing.T) {
	pool := testutil.Connect(t)
	jwtSecret := []byte("api-smoke-test-secret")
	srv := testutil.NewServer(t, pool, jwtSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	userID := testutil.UserWithProfile(t, pool, "user")
	token := testutil.SignedToken(t, userID, jwtSecret)

	tests := []struct {
		name   string
		path   string
		token  string
		assert func(*testing.T, *json.Decoder)
	}{
		{
			name: "health",
			path: "/levitate/health",
			assert: func(t *testing.T, body *json.Decoder) {
				var got map[string]any
				if err := body.Decode(&got); err != nil {
					t.Fatalf("decode health response: %v", err)
				}
				if got["status"] != "ok" {
					t.Fatalf("health status = %v, want ok", got["status"])
				}
			},
		},
		{
			name: "movement catalog",
			path: "/levitate/v1/movements/catalog",
			assert: func(t *testing.T, body *json.Decoder) {
				var got struct {
					Movements []json.RawMessage `json:"movements"`
					Total     int               `json:"total"`
					Page      int               `json:"page"`
					Limit     int               `json:"limit"`
				}
				if err := body.Decode(&got); err != nil {
					t.Fatalf("decode movement catalog response: %v", err)
				}
				if got.Movements == nil || got.Page < 1 || got.Limit < 1 || got.Total < 0 {
					t.Fatalf("invalid movement catalog shape: %+v", got)
				}
			},
		},
		{
			name: "injury types",
			path: "/levitate/v1/reference/injury-types",
			assert: func(t *testing.T, body *json.Decoder) {
				var got []json.RawMessage
				if err := body.Decode(&got); err != nil {
					t.Fatalf("decode injury types response: %v", err)
				}
				if got == nil {
					t.Fatal("injury types response is not an array")
				}
			},
		},
		{
			name:  "authenticated user profile",
			path:  "/levitate/v1/user-profile",
			token: token,
			assert: func(t *testing.T, body *json.Decoder) {
				var got struct {
					ID   string `json:"id"`
					Role string `json:"role"`
				}
				if err := body.Decode(&got); err != nil {
					t.Fatalf("decode user profile response: %v", err)
				}
				if got.ID != userID || got.Role != "user" {
					t.Fatalf("invalid user profile shape: %+v", got)
				}
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req, err := http.NewRequest(http.MethodGet, srv.URL+tc.path, nil)
			if err != nil {
				t.Fatal(err)
			}
			if tc.token != "" {
				req.Header.Set("Authorization", "Bearer "+tc.token)
			}
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("GET %s: got %d, want 200", tc.path, resp.StatusCode)
			}
			tc.assert(t, json.NewDecoder(resp.Body))
		})
	}
}
