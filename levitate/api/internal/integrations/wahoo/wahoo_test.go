package wahoo_test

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
	"github.com/Spinner-Industries/levitate/levitate/api/internal/integrations/wahoo"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// stub stands in for Wahoo's OAuth and API endpoints and records what it was
// sent.
type stub struct {
	mu sync.Mutex
	// refreshStatus, when set, is the status every refresh answers.
	refreshStatus int
	// refreshDelay holds each refresh open, so two can overlap.
	refreshDelay time.Duration
	// limited is how many requests answer 429 before the stub serves again.
	limited int
	// scope is what the token answer says was granted.
	scope        string
	refreshes    []url.Values
	exchanges    []url.Values
	revoked      []url.Values
	deauthorized []string
	userTokens   []string
	requests     int
}

func (s *stub) calls() (refreshes, exchanges, revoked []url.Values, deauthorized []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.refreshes, s.exchanges, s.revoked, s.deauthorized
}

func (s *stub) server(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		s.mu.Lock()
		defer s.mu.Unlock()
		s.requests++
		if s.limited > 0 {
			s.limited--
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		switch {
		case r.URL.Path == "/oauth/token" && r.PostForm.Get("grant_type") == "authorization_code":
			s.exchanges = append(s.exchanges, r.PostForm)
			scope := s.scope
			if scope == "" {
				scope = "user_read workouts_read offline_data"
			}
			json.NewEncoder(w).Encode(map[string]any{
				"access_token": "access-1", "refresh_token": "refresh-1", "expires_in": 7200, "token_type": "bearer",
				"scope": scope, "created_at": time.Now().Unix(),
			})
		case r.URL.Path == "/oauth/token" && r.PostForm.Get("grant_type") == "refresh_token":
			s.refreshes = append(s.refreshes, r.PostForm)
			s.mu.Unlock()
			time.Sleep(s.refreshDelay)
			s.mu.Lock()
			if s.refreshStatus != 0 {
				w.WriteHeader(s.refreshStatus)
				w.Write([]byte(`{"error":"invalid_grant"}`))
				return
			}
			json.NewEncoder(w).Encode(map[string]any{
				"access_token": "access-refreshed", "refresh_token": "refresh-refreshed", "expires_in": 7200, "token_type": "bearer",
			})
		case r.URL.Path == "/oauth/revoke":
			s.revoked = append(s.revoked, r.PostForm)
			w.Write([]byte(`{}`))
		case r.URL.Path == "/v1/permissions" && r.Method == http.MethodDelete:
			s.deauthorized = append(s.deauthorized, r.Header.Get("Authorization"))
			w.Write([]byte(`{"success":"Permissions revoked"}`))
		case r.URL.Path == "/v1/user":
			s.userTokens = append(s.userTokens, r.Header.Get("Authorization"))
			json.NewEncoder(w).Encode(map[string]any{"id": 6060, "first": "Indoor", "last": "Rider", "email": "rider@example.com"})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestAuthorizeURL(t *testing.T) {
	c := wahoo.NewClient("https://wahoo.test/", "client-1", "secret-1")
	u, err := url.Parse(c.AuthorizeURL("https://levitate.test/api/integrations/wahoo/callback", "the-state"))
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if u.Host != "wahoo.test" || u.Path != "/oauth/authorize" || q.Get("client_id") != "client-1" ||
		q.Get("redirect_uri") != "https://levitate.test/api/integrations/wahoo/callback" ||
		q.Get("response_type") != "code" || q.Get("state") != "the-state" || q.Get("scope") != "user_read workouts_read offline_data" {
		t.Errorf("authorize URL = %s", u)
	}
	if strings.Contains(u.String(), "secret-1") {
		t.Errorf("authorize URL carries the client secret")
	}
}

func TestDefaultBaseURL(t *testing.T) {
	if c := wahoo.FromEnv(func(string) string { return "" }); c.BaseURL != "https://api.wahooligan.com" {
		t.Errorf("BaseURL = %s, want Wahoo's", c.BaseURL)
	}
	if c := wahoo.FromEnv(func(k string) string { return map[string]string{"WAHOO_BASE_URL": "http://stub:9000/"}[k] }); c.BaseURL != "http://stub:9000" {
		t.Errorf("BaseURL = %s, want WAHOO_BASE_URL", c.BaseURL)
	}
}

func TestHasRequiredScopes(t *testing.T) {
	for scope, want := range map[string]bool{
		"user_read workouts_read offline_data": true,
		"workouts_read offline_data":           true,
		"user_read workouts_read":              false,
		"user_read offline_data":               false,
		"":                                     false,
	} {
		if got := wahoo.HasRequiredScopes(strings.Fields(scope)); got != want {
			t.Errorf("HasRequiredScopes(%q) = %v, want %v", scope, got, want)
		}
	}
}

func TestExchange(t *testing.T) {
	s := &stub{}
	c := wahoo.NewClient(s.server(t).URL, "client-1", "secret-1")
	tokens, scopes, err := c.Exchange(context.Background(), "the-code", "https://levitate.test/cb")
	if err != nil {
		t.Fatalf("Exchange: %v", err)
	}
	if tokens.AccessToken != "access-1" || tokens.RefreshToken != "refresh-1" || tokens.ExpiresAt == nil ||
		time.Until(*tokens.ExpiresAt) < 110*time.Minute {
		t.Errorf("tokens = %+v (access %q)", tokens, tokens.AccessToken)
	}
	if strings.Join(scopes, ",") != "user_read,workouts_read,offline_data" {
		t.Errorf("scopes = %v", scopes)
	}
	_, exchanges, _, _ := s.calls()
	form := exchanges[0]
	if form.Get("client_id") != "client-1" || form.Get("client_secret") != "secret-1" || form.Get("code") != "the-code" ||
		form.Get("redirect_uri") != "https://levitate.test/cb" {
		t.Errorf("exchange form = %v", form)
	}
}

func TestUser(t *testing.T) {
	s := &stub{}
	c := wahoo.NewClient(s.server(t).URL, "client-1", "secret-1")
	u, err := c.User(context.Background(), "access-1")
	if err != nil || u.ID != 6060 || u.Name() != "Indoor Rider" {
		t.Fatalf("User = %+v, %v", u, err)
	}
	if s.userTokens[0] != "Bearer access-1" {
		t.Errorf("Authorization = %q", s.userTokens[0])
	}
}

func TestRefreshRejected(t *testing.T) {
	s := &stub{refreshStatus: http.StatusBadRequest}
	c := wahoo.NewClient(s.server(t).URL, "client-1", "secret-1")
	_, err := c.Refresh(context.Background(), "refresh-old")
	if !errors.Is(err, wahoo.ErrRejected) {
		t.Fatalf("Refresh: got %v, want ErrRejected", err)
	}
	if strings.Contains(err.Error(), "refresh-old") {
		t.Errorf("error carries the token: %v", err)
	}
}

func TestRevokeToken(t *testing.T) {
	s := &stub{}
	c := wahoo.NewClient(s.server(t).URL, "client-1", "secret-1")
	if err := c.RevokeToken(context.Background(), "refresh-old"); err != nil {
		t.Fatalf("RevokeToken: %v", err)
	}
	if _, _, revoked, _ := s.calls(); len(revoked) != 1 || revoked[0].Get("token") != "refresh-old" ||
		revoked[0].Get("client_id") != "client-1" || revoked[0].Get("client_secret") != "secret-1" {
		t.Errorf("revoked = %v", revoked)
	}
}

func TestRevoke(t *testing.T) {
	s := &stub{}
	c := wahoo.NewClient(s.server(t).URL, "client-1", "secret-1")
	future := time.Now().Add(time.Hour)
	if err := c.Revoke(context.Background(), db.IntegrationTokens{AccessToken: "access-live", RefreshToken: "refresh-live", ExpiresAt: &future}); err != nil {
		t.Fatalf("Revoke: %v", err)
	}
	past := time.Now().Add(-time.Hour)
	if err := c.Revoke(context.Background(), db.IntegrationTokens{AccessToken: "access-stale", RefreshToken: "refresh-stale", ExpiresAt: &past}); err != nil {
		t.Fatalf("Revoke expired: %v", err)
	}
	_, _, _, deauthorized := s.calls()
	if len(deauthorized) != 2 || deauthorized[0] != "Bearer access-live" || deauthorized[1] != "Bearer access-refreshed" {
		t.Errorf("deauthorized = %v, want the live token, then the expired one's refreshed token", deauthorized)
	}
}

// fakeClock is a clock that a rate-limit pause moves forward instead of
// sleeping.
type fakeClock struct {
	mu     sync.Mutex
	now    time.Time
	sleeps []time.Duration
}

func (f *fakeClock) Now() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.now
}

func (f *fakeClock) Sleep(_ context.Context, d time.Duration) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sleeps = append(f.sleeps, d)
	f.now = f.now.Add(d)
	return nil
}

func TestRateLimit_PausesInsteadOfFailing(t *testing.T) {
	s := &stub{}
	c := wahoo.NewClient(s.server(t).URL, "client-1", "secret-1")
	clock := &fakeClock{now: time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)}
	c.Now, c.Sleep = clock.Now, clock.Sleep

	for i := range 26 {
		if _, err := c.User(context.Background(), "access-1"); err != nil {
			t.Fatalf("request %d: %v", i+1, err)
		}
	}
	if len(clock.sleeps) != 1 || clock.sleeps[0] != 5*time.Minute {
		t.Errorf("sleeps = %v, want one pause of 5m before the 26th request", clock.sleeps)
	}
	if s.requests != 26 {
		t.Errorf("requests = %d, want 26", s.requests)
	}
}

func TestRateLimit_DailyCap(t *testing.T) {
	s := &stub{}
	c := wahoo.NewClient(s.server(t).URL, "client-1", "secret-1")
	clock := &fakeClock{now: time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)}
	c.Now, c.Sleep = clock.Now, clock.Sleep
	c.Limits = []wahoo.Limit{{Window: 5 * time.Minute, Max: 25}, {Window: 24 * time.Hour, Max: 3}}

	for i := range 4 {
		if _, err := c.User(context.Background(), "access-1"); err != nil {
			t.Fatalf("request %d: %v", i+1, err)
		}
	}
	if len(clock.sleeps) != 1 || clock.sleeps[0] != 24*time.Hour {
		t.Errorf("sleeps = %v, want one pause of a day before the 4th request", clock.sleeps)
	}
}

func TestRateLimit_TooManyRequestsIsRetried(t *testing.T) {
	s := &stub{limited: 1}
	c := wahoo.NewClient(s.server(t).URL, "client-1", "secret-1")
	clock := &fakeClock{now: time.Date(2026, 12, 20, 10, 2, 0, 0, time.UTC)}
	c.Now, c.Sleep = clock.Now, clock.Sleep

	u, err := c.User(context.Background(), "access-1")
	if err != nil || u.ID != 6060 {
		t.Fatalf("User after a 429: %+v, %v", u, err)
	}
	if len(clock.sleeps) != 1 || clock.sleeps[0] != 3*time.Minute {
		t.Errorf("sleeps = %v, want a pause until the 5-minute window resets", clock.sleeps)
	}
}

func connected(t *testing.T, expiresIn time.Duration) (*db.IntegrationConnectionStore, string) {
	t.Helper()
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })
	cipher, err := apple.NewTokenCipher(bytes.Repeat([]byte{6}, 32))
	if err != nil {
		t.Fatal(err)
	}
	store := db.NewIntegrationConnectionStore(pool, cipher)
	expires := time.Now().Add(expiresIn)
	if _, err := store.Save(ctx, userID, db.IntegrationConnectionInput{
		Provider: wahoo.Provider, ExternalAccountID: "6060", Scopes: []string{"user_read", "workouts_read", "offline_data"},
		Tokens: db.IntegrationTokens{AccessToken: "access-old", RefreshToken: "refresh-old", ExpiresAt: &expires},
	}); err != nil {
		t.Fatal(err)
	}
	return store, userID
}

func TestAccessToken_FreshTokenIsNotRefreshed(t *testing.T) {
	store, userID := connected(t, time.Hour)
	s := &stub{}
	c := wahoo.NewClient(s.server(t).URL, "client-1", "secret-1")
	token, err := c.AccessToken(context.Background(), store, userID)
	if err != nil || token != "access-old" {
		t.Fatalf("AccessToken = %q, %v; want the stored token", token, err)
	}
	if refreshes, _, _, _ := s.calls(); len(refreshes) != 0 {
		t.Errorf("refreshes = %d, want 0", len(refreshes))
	}
}

func TestAccessToken_RefreshRotatesTheRefreshToken(t *testing.T) {
	store, userID := connected(t, time.Minute)
	s := &stub{}
	c := wahoo.NewClient(s.server(t).URL, "client-1", "secret-1")
	token, err := c.AccessToken(context.Background(), store, userID)
	if err != nil || token != "access-refreshed" {
		t.Fatalf("AccessToken = %q, %v; want the refreshed token", token, err)
	}
	if refreshes, _, _, _ := s.calls(); len(refreshes) != 1 || refreshes[0].Get("refresh_token") != "refresh-old" ||
		refreshes[0].Get("client_secret") != "secret-1" {
		t.Errorf("refreshes = %v", refreshes)
	}
	stored, err := store.Tokens(context.Background(), userID, wahoo.Provider)
	if err != nil || stored.AccessToken != "access-refreshed" || stored.RefreshToken != "refresh-refreshed" ||
		stored.ExpiresAt == nil || time.Until(*stored.ExpiresAt) < 110*time.Minute {
		t.Errorf("stored tokens not replaced by the rotated ones (err %v)", err)
	}

	// The next call uses the rotated token without refreshing again.
	if token, err := c.AccessToken(context.Background(), store, userID); err != nil || token != "access-refreshed" {
		t.Errorf("second AccessToken = %q, %v", token, err)
	}
	if refreshes, _, _, _ := s.calls(); len(refreshes) != 1 {
		t.Errorf("refreshes = %d, want 1", len(refreshes))
	}
}

func TestAccessToken_OneRefreshAtATime(t *testing.T) {
	store, userID := connected(t, time.Minute)
	s := &stub{refreshDelay: 200 * time.Millisecond}
	c := wahoo.NewClient(s.server(t).URL, "client-1", "secret-1")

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
	if refreshes, _, _, _ := s.calls(); len(refreshes) != 1 {
		t.Errorf("refreshes = %d, want 1: each refresh mints a token, so the others wait and read the stored one", len(refreshes))
	}
}

func TestAccessToken_RejectedRefreshNeedsReconnect(t *testing.T) {
	store, userID := connected(t, -time.Minute)
	s := &stub{refreshStatus: http.StatusBadRequest}
	c := wahoo.NewClient(s.server(t).URL, "client-1", "secret-1")
	if _, err := c.AccessToken(context.Background(), store, userID); !errors.Is(err, wahoo.ErrNeedsReconnect) {
		t.Fatalf("AccessToken: got %v, want ErrNeedsReconnect", err)
	}
	connections, err := store.List(context.Background(), userID)
	if err != nil || len(connections) != 1 || connections[0].Status != "needs_reconnect" || connections[0].LastError == nil {
		t.Fatalf("connection = %+v (err %v), want needs_reconnect with a reason", connections, err)
	}
	if stored, _ := store.Tokens(context.Background(), userID, wahoo.Provider); stored.AccessToken != "access-old" {
		t.Errorf("a rejected refresh replaced the stored tokens")
	}
}

func TestAccessToken_TransientFailureKeepsConnection(t *testing.T) {
	store, userID := connected(t, -time.Minute)
	s := &stub{refreshStatus: http.StatusBadGateway}
	c := wahoo.NewClient(s.server(t).URL, "client-1", "secret-1")
	if _, err := c.AccessToken(context.Background(), store, userID); err == nil || errors.Is(err, wahoo.ErrNeedsReconnect) {
		t.Fatalf("AccessToken: got %v, want a transient error", err)
	}
	if connections, _ := store.List(context.Background(), userID); connections[0].Status != "connected" {
		t.Errorf("status = %s after a 502, want connected", connections[0].Status)
	}
}

func TestRateLimit_InteractiveCallsDoNotWaitOutTheDay(t *testing.T) {
	s := &stub{}
	c := wahoo.NewClient(s.server(t).URL, "client-1", "secret-1")
	clock := &fakeClock{now: time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)}
	c.Now, c.Sleep = clock.Now, clock.Sleep
	c.Limits = []wahoo.Limit{{Window: 5 * time.Minute, Max: 25}, {Window: 24 * time.Hour, Max: 3}}
	ctx := context.Background()

	// A backfill has used the day's budget.
	for range 3 {
		if _, err := c.User(ctx, "access-1"); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := c.Exchange(ctx, "the-code", "https://levitate.test/cb"); !errors.Is(err, wahoo.ErrRateLimited) {
		t.Errorf("Exchange with the day used up: got %v, want ErrRateLimited", err)
	}
	future := clock.Now().Add(time.Hour)
	if err := c.Revoke(ctx, db.IntegrationTokens{AccessToken: "access-live", ExpiresAt: &future}); !errors.Is(err, wahoo.ErrRateLimited) {
		t.Errorf("Revoke with the day used up: got %v, want ErrRateLimited", err)
	}
	if _, err := c.User(wahoo.Interactive(ctx), "access-1"); !errors.Is(err, wahoo.ErrRateLimited) {
		t.Errorf("an interactive read with the day used up: got %v, want ErrRateLimited", err)
	}
	clock.mu.Lock()
	sleeps := clock.sleeps
	clock.mu.Unlock()
	if len(sleeps) != 0 {
		t.Errorf("sleeps = %v, want none: a user is waiting", sleeps)
	}
	if _, exchanges, _, deauthorized := s.calls(); len(exchanges) != 0 || len(deauthorized) != 0 {
		t.Errorf("rate-limited calls reached Wahoo")
	}
	if strings.Contains(wahoo.ErrRateLimited.Error(), "access") {
		t.Errorf("ErrRateLimited names a token")
	}
}

func TestRateLimit_BackgroundWorkLeavesTheInteractiveReserve(t *testing.T) {
	s := &stub{}
	c := wahoo.NewClient(s.server(t).URL, "client-1", "secret-1")
	clock := &fakeClock{now: time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)}
	c.Now, c.Sleep = clock.Now, clock.Sleep
	c.Limits = []wahoo.Limit{{Window: 5 * time.Minute, Max: 1000}, {Window: 24 * time.Hour, Max: 100}}
	ctx := context.Background()

	// Background work stops 10 short of the day's 100.
	for range 90 {
		if _, err := c.User(ctx, "access-1"); err != nil {
			t.Fatal(err)
		}
	}
	if len(clock.sleeps) != 0 {
		t.Fatalf("sleeps = %v before the reserve", clock.sleeps)
	}
	// A user's connect still goes through at once.
	if _, _, err := c.Exchange(ctx, "the-code", "https://levitate.test/cb"); err != nil {
		t.Fatalf("Exchange inside the reserve: %v", err)
	}
	if len(clock.sleeps) != 0 {
		t.Errorf("an interactive call waited: %v", clock.sleeps)
	}
	// The next background request waits for the day to free up.
	if _, err := c.User(ctx, "access-1"); err != nil {
		t.Fatal(err)
	}
	if len(clock.sleeps) != 1 || clock.sleeps[0] != 24*time.Hour {
		t.Errorf("sleeps = %v, want the background request to wait a day", clock.sleeps)
	}
}
