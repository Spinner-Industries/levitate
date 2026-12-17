package strava_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/auth-kit/apple"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/integrations/strava"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// stub stands in for Strava's OAuth endpoints and records the forms it was
// sent.
type stub struct {
	mu sync.Mutex
	// refreshStatus, when set, is the status every refresh answers.
	refreshStatus int
	// refreshDelay holds each refresh open, so two can overlap.
	refreshDelay time.Duration
	refreshes    []url.Values
	deauthorized []url.Values
	exchanges    []url.Values
}

// calls is what the stub has been sent so far.
func (s *stub) calls() (refreshes, deauthorized, exchanges []url.Values) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.refreshes, s.deauthorized, s.exchanges
}

func (s *stub) server(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		s.mu.Lock()
		defer s.mu.Unlock()
		switch {
		case r.URL.Path == "/oauth/token" && r.PostForm.Get("grant_type") == "authorization_code":
			s.exchanges = append(s.exchanges, r.PostForm)
			json.NewEncoder(w).Encode(map[string]any{
				"access_token": "access-1", "refresh_token": "refresh-1", "expires_at": 1893456000,
				"athlete": map[string]any{"id": 4242, "firstname": "Weekend", "lastname": "Rider"},
			})
		case r.URL.Path == "/oauth/token" && r.PostForm.Get("grant_type") == "refresh_token":
			s.refreshes = append(s.refreshes, r.PostForm)
			s.mu.Unlock()
			time.Sleep(s.refreshDelay)
			s.mu.Lock()
			if s.refreshStatus != 0 {
				w.WriteHeader(s.refreshStatus)
				w.Write([]byte(`{"message":"Bad Request","errors":[{"resource":"RefreshToken","field":"refresh_token","code":"invalid"}]}`))
				return
			}
			json.NewEncoder(w).Encode(map[string]any{
				"access_token": "access-refreshed", "refresh_token": "refresh-refreshed", "expires_at": time.Now().Add(6 * time.Hour).Unix(),
			})
		case r.URL.Path == "/oauth/deauthorize":
			s.deauthorized = append(s.deauthorized, r.PostForm)
			w.Write([]byte(`{"access_token":"` + r.PostForm.Get("access_token") + `"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestAuthorizeURL(t *testing.T) {
	c := strava.NewClient("https://strava.test/", "client-1", "secret-1")
	for _, tc := range []struct {
		includePrivate bool
		scope          string
	}{{false, "read,activity:read"}, {true, "read,activity:read_all"}} {
		u, err := url.Parse(c.AuthorizeURL("https://levitate.test/api/integrations/strava/callback", "the-state", tc.includePrivate))
		if err != nil {
			t.Fatal(err)
		}
		q := u.Query()
		if u.Host != "strava.test" || u.Path != "/oauth/authorize" || q.Get("client_id") != "client-1" ||
			q.Get("redirect_uri") != "https://levitate.test/api/integrations/strava/callback" ||
			q.Get("response_type") != "code" || q.Get("state") != "the-state" || q.Get("scope") != tc.scope {
			t.Errorf("includePrivate=%v: authorize URL = %s", tc.includePrivate, u)
		}
		if strings.Contains(u.String(), "secret-1") {
			t.Errorf("authorize URL carries the client secret")
		}
	}
}

func TestHasActivityScope(t *testing.T) {
	for scope, want := range map[string]bool{
		"read,activity:read":     true,
		"read,activity:read_all": true,
		"read":                   false,
		"":                       false,
		"read,profile:read_all":  false,
	} {
		if got := strava.HasActivityScope(strings.Split(scope, ",")); got != want {
			t.Errorf("HasActivityScope(%q) = %v, want %v", scope, got, want)
		}
	}
}

func TestExchange(t *testing.T) {
	s := &stub{}
	c := strava.NewClient(s.server(t).URL, "client-1", "secret-1")
	tokens, athlete, err := c.Exchange(context.Background(), "the-code")
	if err != nil {
		t.Fatalf("Exchange: %v", err)
	}
	if tokens.AccessToken != "access-1" || tokens.RefreshToken != "refresh-1" || tokens.ExpiresAt == nil || tokens.ExpiresAt.Unix() != 1893456000 {
		t.Errorf("tokens = %+v (access %q)", tokens, tokens.AccessToken)
	}
	if athlete.ID != 4242 || athlete.Name() != "Weekend Rider" {
		t.Errorf("athlete = %+v", athlete)
	}
	_, _, exchanges := s.calls()
	form := exchanges[0]
	if form.Get("client_id") != "client-1" || form.Get("client_secret") != "secret-1" || form.Get("code") != "the-code" {
		t.Errorf("exchange form = %v", form)
	}
}

func TestRefreshRejected(t *testing.T) {
	s := &stub{refreshStatus: http.StatusBadRequest}
	c := strava.NewClient(s.server(t).URL, "client-1", "secret-1")
	_, err := c.Refresh(context.Background(), "refresh-old")
	if !errors.Is(err, strava.ErrRejected) {
		t.Fatalf("Refresh: got %v, want ErrRejected", err)
	}
	if strings.Contains(err.Error(), "refresh-old") {
		t.Errorf("error carries the token: %v", err)
	}
}

func TestRevoke(t *testing.T) {
	s := &stub{}
	c := strava.NewClient(s.server(t).URL, "client-1", "secret-1")
	future := time.Now().Add(time.Hour)
	if err := c.Revoke(context.Background(), db.IntegrationTokens{AccessToken: "access-live", RefreshToken: "refresh-live", ExpiresAt: &future}); err != nil {
		t.Fatalf("Revoke: %v", err)
	}
	past := time.Now().Add(-time.Hour)
	if err := c.Revoke(context.Background(), db.IntegrationTokens{AccessToken: "access-stale", RefreshToken: "refresh-stale", ExpiresAt: &past}); err != nil {
		t.Fatalf("Revoke expired: %v", err)
	}
	_, deauthorized, _ := s.calls()
	if len(deauthorized) != 2 || deauthorized[0].Get("access_token") != "access-live" || deauthorized[1].Get("access_token") != "access-refreshed" {
		t.Errorf("deauthorized = %v, want the live token, then the expired one's refreshed token", deauthorized)
	}
}

func connected(t *testing.T, expiresIn time.Duration) (*db.IntegrationConnectionStore, string) {
	t.Helper()
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })
	cipher, err := apple.NewTokenCipher(bytes.Repeat([]byte{5}, 32))
	if err != nil {
		t.Fatal(err)
	}
	store := db.NewIntegrationConnectionStore(pool, cipher)
	expires := time.Now().Add(expiresIn)
	if _, err := store.Save(ctx, userID, db.IntegrationConnectionInput{
		Provider: strava.Provider, ExternalAccountID: "4242", Scopes: []string{"read", "activity:read"},
		Tokens: db.IntegrationTokens{AccessToken: "access-old", RefreshToken: "refresh-old", ExpiresAt: &expires},
	}); err != nil {
		t.Fatal(err)
	}
	return store, userID
}

func TestAccessToken_FreshTokenIsNotRefreshed(t *testing.T) {
	store, userID := connected(t, time.Hour)
	s := &stub{}
	c := strava.NewClient(s.server(t).URL, "client-1", "secret-1")
	token, err := c.AccessToken(context.Background(), store, userID)
	if err != nil || token != "access-old" {
		t.Fatalf("AccessToken = %q, %v; want the stored token", token, err)
	}
	if refreshes, _, _ := s.calls(); len(refreshes) != 0 {
		t.Errorf("refreshes = %d, want 0", len(refreshes))
	}
}

func TestAccessToken_RefreshesBeforeExpiry(t *testing.T) {
	store, userID := connected(t, time.Minute)
	s := &stub{}
	c := strava.NewClient(s.server(t).URL, "client-1", "secret-1")
	token, err := c.AccessToken(context.Background(), store, userID)
	if err != nil || token != "access-refreshed" {
		t.Fatalf("AccessToken = %q, %v; want the refreshed token", token, err)
	}
	if refreshes, _, _ := s.calls(); len(refreshes) != 1 || refreshes[0].Get("refresh_token") != "refresh-old" || refreshes[0].Get("client_secret") != "secret-1" {
		t.Errorf("refreshes = %v", refreshes)
	}
	stored, err := store.Tokens(context.Background(), userID, strava.Provider)
	if err != nil || stored.AccessToken != "access-refreshed" || stored.RefreshToken != "refresh-refreshed" ||
		stored.ExpiresAt == nil || time.Until(*stored.ExpiresAt) < 5*time.Hour {
		t.Errorf("stored tokens not replaced (err %v)", err)
	}
}

func TestAccessToken_OneRefreshAtATime(t *testing.T) {
	store, userID := connected(t, time.Minute)
	s := &stub{refreshDelay: 200 * time.Millisecond}
	c := strava.NewClient(s.server(t).URL, "client-1", "secret-1")

	var wg sync.WaitGroup
	tokens := make([]string, 4)
	errs := make([]error, 4)
	for i := range tokens {
		wg.Add(1)
		go func() {
			defer wg.Done()
			tokens[i], errs[i] = c.AccessToken(context.Background(), store, userID)
		}()
	}
	wg.Wait()
	for i := range tokens {
		if errs[i] != nil || tokens[i] != "access-refreshed" {
			t.Errorf("caller %d: %q, %v; want the refreshed token", i, tokens[i], errs[i])
		}
	}
	if refreshes, _, _ := s.calls(); len(refreshes) != 1 {
		t.Errorf("refreshes = %d, want 1: the others wait and read the stored token", len(refreshes))
	}
}

func TestAccessToken_RejectedRefreshNeedsReconnect(t *testing.T) {
	store, userID := connected(t, -time.Minute)
	s := &stub{refreshStatus: http.StatusBadRequest}
	c := strava.NewClient(s.server(t).URL, "client-1", "secret-1")
	if _, err := c.AccessToken(context.Background(), store, userID); !errors.Is(err, strava.ErrNeedsReconnect) {
		t.Fatalf("AccessToken: got %v, want ErrNeedsReconnect", err)
	}
	connections, err := store.List(context.Background(), userID)
	if err != nil || len(connections) != 1 || connections[0].Status != "needs_reconnect" || connections[0].LastError == nil {
		t.Fatalf("connection = %+v (err %v), want needs_reconnect with a reason", connections, err)
	}
	if stored, _ := store.Tokens(context.Background(), userID, strava.Provider); stored.AccessToken != "access-old" {
		t.Errorf("a rejected refresh replaced the stored tokens")
	}
}

func TestAccessToken_TransientFailureKeepsConnection(t *testing.T) {
	store, userID := connected(t, -time.Minute)
	s := &stub{refreshStatus: http.StatusBadGateway}
	c := strava.NewClient(s.server(t).URL, "client-1", "secret-1")
	if _, err := c.AccessToken(context.Background(), store, userID); err == nil || errors.Is(err, strava.ErrNeedsReconnect) {
		t.Fatalf("AccessToken: got %v, want a transient error", err)
	}
	if connections, _ := store.List(context.Background(), userID); connections[0].Status != "connected" {
		t.Errorf("status = %s after a 502, want connected", connections[0].Status)
	}
}
