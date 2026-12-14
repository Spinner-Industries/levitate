package handlers_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/handlers"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

func TestAppConfig_GetConfiguredValuesWithoutAuthentication(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{
		AppConfig: handlers.AppConfig{
			MinSupportedVersion: "1.0.0",
			LatestVersion:       "1.2.0",
			AppStoreURL:         "https://apps.apple.com/app/id1234567890",
		},
	})

	resp := doRequest(t, http.MethodGet, srv.URL+"/levitate/v1/app-config", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /app-config without token: got %d, want 200", resp.StatusCode)
	}
	if got := resp.Header.Get("Cache-Control"); got != "max-age=60" {
		t.Errorf("Cache-Control: got %q, want max-age=60", got)
	}

	var got handlers.AppConfig
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if got.MinSupportedVersion != "1.0.0" || got.LatestVersion != "1.2.0" || got.AppStoreURL != "https://apps.apple.com/app/id1234567890" {
		t.Errorf("unexpected config: %+v", got)
	}
	if got.Flags == nil || len(got.Flags) != 0 {
		t.Errorf("flags: got %#v, want empty object", got.Flags)
	}
}

func TestAppConfig_NotBlockedByTermsGate(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{
		AppConfig: handlers.AppConfig{MinSupportedVersion: "1.0.0"},
	})
	userID := testutil.UserWithProfile(t, pool, "user")
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, http.MethodGet, srv.URL+"/levitate/v1/app-config", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /app-config with unaccepted terms: got %d, want 200", resp.StatusCode)
	}
}

func TestAppConfig_RejectsUnsupportedMethod(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, http.MethodPost, srv.URL+"/levitate/v1/app-config", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("POST /app-config: got %d, want 405", resp.StatusCode)
	}
}
