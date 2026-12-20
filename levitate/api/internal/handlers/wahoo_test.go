package handlers_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/auth-kit/apple"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/integrations"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/integrations/wahoo"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

const (
	wahooSite      = "https://levitate.test"
	wahooHookToken = "wahoo-hook-secret"
)

// wahooStub stands in for Wahoo: it grants "wahoo-access-N" and
// "wahoo-refresh-N" for the Nth code, with scope as the granted scopes, and
// records what it was sent.
type wahooStub struct {
	mu             sync.Mutex
	exchangeStatus int
	scope          string
	exchanges      []url.Values
	revoked        []string
	deauthorized   []string
}

func (s *wahooStub) calls() (exchanges []url.Values, revoked, deauthorized []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.exchanges, s.revoked, s.deauthorized
}

func (s *wahooStub) set(change func(*wahooStub)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	change(s)
}

func (s *wahooStub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	r.ParseForm()
	s.mu.Lock()
	defer s.mu.Unlock()
	switch r.URL.Path {
	case "/oauth/token":
		s.exchanges = append(s.exchanges, r.PostForm)
		if s.exchangeStatus != 0 {
			w.WriteHeader(s.exchangeStatus)
			return
		}
		n := len(s.exchanges)
		json.NewEncoder(w).Encode(map[string]any{
			"access_token": "wahoo-access-" + string(rune('0'+n)), "refresh_token": "wahoo-refresh-" + string(rune('0'+n)),
			"expires_in": 7200, "token_type": "bearer", "scope": s.scope, "created_at": time.Now().Unix(),
		})
	case "/oauth/revoke":
		s.revoked = append(s.revoked, r.PostForm.Get("token"))
		w.Write([]byte(`{}`))
	case "/v1/user":
		json.NewEncoder(w).Encode(map[string]any{"id": 6060, "first": "Indoor", "last": "Rider"})
	case "/v1/workouts":
		json.NewEncoder(w).Encode(map[string]any{"workouts": []any{}, "total": 0, "page": 1, "per_page": 30})
	case "/v1/permissions":
		s.deauthorized = append(s.deauthorized, r.Header.Get("Authorization"))
		w.Write([]byte(`{"success":"Permissions revoked"}`))
	default:
		http.NotFound(w, r)
	}
}

type wahooEnv struct {
	url      string
	client   *wahoo.Client
	stub     *wahooStub
	store    *db.IntegrationConnectionStore
	importer *wahoo.Importer
	logs     *lockedBuffer
}

// wahooServer is a server with Wahoo available (or not) and pointed at a
// stub, its webhook expecting wahooHookToken, and the log captured so a test
// can check no token reaches it.
func wahooServer(t *testing.T, available bool) wahooEnv {
	t.Helper()
	return wahooServerWithHookToken(t, available, wahooHookToken)
}

// wahooServerWithHookToken is wahooServer with WAHOO_WEBHOOK_TOKEN set to
// hookToken; empty is unset.
func wahooServerWithHookToken(t *testing.T, available bool, hookToken string) wahooEnv {
	t.Helper()
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "integration_connections", "users")
	cipher, err := apple.NewTokenCipher(bytes.Repeat([]byte{7}, 32))
	if err != nil {
		t.Fatal(err)
	}
	stub := &wahooStub{scope: "user_read workouts_read offline_data"}
	stubServer := httptest.NewServer(stub)
	t.Cleanup(stubServer.Close)
	client := wahoo.NewClient(stubServer.URL, "wahoo-client", "wahoo-secret")
	registry := integrations.NewRegistry(
		integrations.Provider{Name: "strava", Label: "Strava"},
		integrations.Provider{Name: "google_calendar", Label: "Google Calendar"},
		integrations.Provider{Name: "wahoo", Label: "Wahoo", Available: available, ClientID: "wahoo-client", Revoke: client.Revoke},
	)
	store := db.NewIntegrationConnectionStore(pool, cipher)
	importer := wahoo.NewImporter(client, store, db.NewActivityStore(pool))
	server := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{
		Integrations: registry, IntegrationCipher: cipher, Wahoo: client, SiteURL: wahooSite,
		WahooImporter: importer, WahooWebhookToken: hookToken,
	})
	logs := &lockedBuffer{}
	log.SetOutput(logs)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	// Registered after the server, so it runs first: the background work
	// ends before the server and the stub close.
	t.Cleanup(importer.Wait)
	return wahooEnv{url: server.URL, client: client, stub: stub, store: store, importer: importer, logs: logs}
}

func startWahooConnect(t *testing.T, env wahooEnv, token string) *url.URL {
	t.Helper()
	status, authorize := redirectTo(t, env.url+"/levitate/v1/integrations/wahoo/connect", token)
	if status != http.StatusFound {
		t.Fatalf("GET /integrations/wahoo/connect: got %d, want 302", status)
	}
	return authorize
}

// finishWahooConnect is Wahoo sending the browser back to the callback.
func finishWahooConnect(t *testing.T, env wahooEnv, authorize *url.URL, params url.Values) *url.URL {
	t.Helper()
	callback, err := url.Parse(authorize.Query().Get("redirect_uri"))
	if err != nil {
		t.Fatal(err)
	}
	if callback.Scheme+"://"+callback.Host != wahooSite || callback.Path != "/api/integrations/wahoo/callback" {
		t.Fatalf("redirect_uri = %s, want the site's /api/integrations/wahoo/callback", callback)
	}
	q := callback.Query()
	q.Set("state", authorize.Query().Get("state"))
	for k, v := range params {
		q[k] = v
	}
	status, result := redirectTo(t, env.url+"/levitate/v1/integrations/wahoo/callback?"+q.Encode(), "")
	if status != http.StatusFound {
		t.Fatalf("GET /integrations/wahoo/callback: got %d, want 302", status)
	}
	return result
}

func assertWahooResult(t *testing.T, got *url.URL, wantBase, wantResult string) {
	t.Helper()
	base := got.Scheme + "://" + got.Host + got.Path
	if base != wantBase || got.Query().Get("provider") != "wahoo" || got.Query().Get("result") != wantResult {
		t.Errorf("redirected to %s, want %s with result=%s", got, wantBase, wantResult)
	}
}

func assertNoWahooTokens(t *testing.T, env wahooEnv, texts ...string) {
	t.Helper()
	for _, text := range append(texts, env.logs.String()) {
		for _, secret := range []string{"wahoo-access", "wahoo-refresh", "wahoo-secret", wahooHookToken} {
			if strings.Contains(text, secret) {
				t.Errorf("%q appears in a response or log line: %s", secret, text)
			}
		}
	}
}

func TestWahoo_Unauthorized(t *testing.T) {
	env := wahooServer(t, true)
	resp := doRequestWithClient(t, noRedirect, http.MethodGet, env.url+"/levitate/v1/integrations/wahoo/connect", "", "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("GET /integrations/wahoo/connect without token: got %d, want 401", resp.StatusCode)
	}
}

func TestWahoo_ConnectUnavailable(t *testing.T) {
	env := wahooServer(t, false)
	pool := testutil.Connect(t)
	token := testutil.SignedToken(t, testutil.User(t, pool), testSecret)
	if status, _ := redirectTo(t, env.url+"/levitate/v1/integrations/wahoo/connect", token); status != http.StatusServiceUnavailable {
		t.Errorf("connect with Wahoo unavailable: got %d, want 503", status)
	}
	rows, _ := getIntegrations(t, env.url, token)
	if len(rows) != 3 || rows[2].Provider != "wahoo" || rows[2].Available {
		t.Errorf("integrations = %+v, want wahoo listed as unavailable", rows)
	}
}

func TestWahoo_ConnectFlow(t *testing.T) {
	env := wahooServer(t, true)
	pool := testutil.Connect(t)
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	authorize := startWahooConnect(t, env, token)
	q := authorize.Query()
	if !strings.HasSuffix(authorize.Path, "/oauth/authorize") || q.Get("client_id") != "wahoo-client" ||
		q.Get("scope") != "user_read workouts_read offline_data" || q.Get("state") == "" || q.Get("response_type") != "code" {
		t.Fatalf("authorize URL = %s", authorize)
	}

	result := finishWahooConnect(t, env, authorize, url.Values{"code": {"the-code"}})
	assertWahooResult(t, result, wahooSite+"/settings/integrations", "connected")
	exchanges, revoked, _ := env.stub.calls()
	if len(exchanges) != 1 || exchanges[0].Get("code") != "the-code" || exchanges[0].Get("client_secret") != "wahoo-secret" ||
		exchanges[0].Get("redirect_uri") != q.Get("redirect_uri") {
		t.Errorf("exchanges = %v", exchanges)
	}
	if len(revoked) != 0 {
		t.Errorf("a first connection revoked %v", revoked)
	}

	tokens, err := env.store.Tokens(context.Background(), userID, "wahoo")
	if err != nil || tokens.AccessToken != "wahoo-access-1" || tokens.RefreshToken != "wahoo-refresh-1" || tokens.ExpiresAt == nil {
		t.Fatalf("stored tokens wrong (err %v)", err)
	}
	connections, _ := env.store.List(context.Background(), userID)
	if len(connections) != 1 || connections[0].ExternalAccountID != "6060" || connections[0].ExternalAccountName == nil ||
		*connections[0].ExternalAccountName != "Indoor Rider" || strings.Join(connections[0].Scopes, " ") != "user_read workouts_read offline_data" {
		t.Errorf("connection = %+v", connections)
	}
	rows, raw := getIntegrations(t, env.url, token)
	if !rows[2].Available || !rows[2].Connected || rows[2].AccountName == nil || *rows[2].AccountName != "Indoor Rider" {
		t.Errorf("wahoo = %+v", rows[2])
	}

	// The state is spent: Wahoo's redirect replayed connects nothing.
	replay := finishWahooConnect(t, env, authorize, url.Values{"code": {"the-code"}})
	assertWahooResult(t, replay, wahooSite+"/settings/integrations", "invalid_state")
	if exchanges, _, _ := env.stub.calls(); len(exchanges) != 1 {
		t.Errorf("a replayed callback exchanged the code again")
	}
	assertNoWahooTokens(t, env, raw, result.String(), authorize.String())
}

func TestWahoo_ReconnectRetiresTheReplacedToken(t *testing.T) {
	env := wahooServer(t, true)
	pool := testutil.Connect(t)
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	finishWahooConnect(t, env, startWahooConnect(t, env, token), url.Values{"code": {"first"}})

	result := finishWahooConnect(t, env, startWahooConnect(t, env, token), url.Values{"code": {"second"}})
	assertWahooResult(t, result, wahooSite+"/settings/integrations", "connected")
	if _, revoked, _ := env.stub.calls(); len(revoked) != 1 || revoked[0] != "wahoo-refresh-1" {
		t.Errorf("revoked = %v, want the replaced connection's token", revoked)
	}
	if tokens, _ := env.store.Tokens(context.Background(), userID, "wahoo"); tokens.AccessToken != "wahoo-access-2" {
		t.Errorf("the new connection's tokens were not stored")
	}
	assertNoWahooTokens(t, env, result.String())
}

func TestWahoo_ConnectFromApp(t *testing.T) {
	env := wahooServer(t, true)
	pool := testutil.Connect(t)
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, http.MethodGet, env.url+"/levitate/v1/integrations/wahoo/connect?client=app", token, "")
	var body struct {
		URL string `json:"url"`
	}
	json.NewDecoder(resp.Body).Decode(&body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || body.URL == "" {
		t.Fatalf("connect from the app: got %d %+v, want 200 with the authorization URL", resp.StatusCode, body)
	}
	authorize, err := url.Parse(body.URL)
	if err != nil {
		t.Fatal(err)
	}
	result := finishWahooConnect(t, env, authorize, url.Values{"code": {"c"}})
	assertWahooResult(t, result, "levitate://integrations", "connected")
	if exchanges, _, _ := env.stub.calls(); len(exchanges) != 1 || !strings.HasSuffix(exchanges[0].Get("redirect_uri"), "?client=app") {
		t.Errorf("exchange redirect_uri = %v, want the app's callback", exchanges)
	}
}

func TestWahoo_DeniedConsentStoresNothing(t *testing.T) {
	env := wahooServer(t, true)
	pool := testutil.Connect(t)
	userID := testutil.User(t, pool)
	authorize := startWahooConnect(t, env, testutil.SignedToken(t, userID, testSecret))

	result := finishWahooConnect(t, env, authorize, url.Values{"error": {"access_denied"}})
	assertWahooResult(t, result, wahooSite+"/settings/integrations", "denied")
	if exchanges, _, _ := env.stub.calls(); len(exchanges) != 0 {
		t.Errorf("a denied consent exchanged a code")
	}
	if connections, _ := env.store.List(context.Background(), userID); len(connections) != 0 {
		t.Errorf("a denied consent stored %+v", connections)
	}
}

func TestWahoo_MissingScopeStoresNothing(t *testing.T) {
	env := wahooServer(t, true)
	pool := testutil.Connect(t)
	userID := testutil.User(t, pool)
	env.stub.set(func(s *wahooStub) { s.scope = "user_read workouts_read" })
	authorize := startWahooConnect(t, env, testutil.SignedToken(t, userID, testSecret))

	result := finishWahooConnect(t, env, authorize, url.Values{"code": {"c"}})
	assertWahooResult(t, result, wahooSite+"/settings/integrations", "missing_scope")
	if connections, _ := env.store.List(context.Background(), userID); len(connections) != 0 {
		t.Errorf("a consent without offline_data stored %+v", connections)
	}
	// The token the exchange minted is retired, not left counting against
	// Wahoo's cap.
	if _, revoked, _ := env.stub.calls(); len(revoked) != 1 || revoked[0] != "wahoo-refresh-1" {
		t.Errorf("revoked = %v, want the unused token", revoked)
	}

	// Scopes Wahoo names on the redirect are checked before any exchange.
	authorize = startWahooConnect(t, env, testutil.SignedToken(t, userID, testSecret))
	result = finishWahooConnect(t, env, authorize, url.Values{"code": {"c"}, "scope": {"user_read"}})
	assertWahooResult(t, result, wahooSite+"/settings/integrations", "missing_scope")
	if exchanges, _, _ := env.stub.calls(); len(exchanges) != 1 {
		t.Errorf("exchanges = %d, want no second exchange", len(exchanges))
	}
	assertNoWahooTokens(t, env, result.String())
}

func TestWahoo_CallbackRefusals(t *testing.T) {
	env := wahooServer(t, true)
	pool := testutil.Connect(t)
	userID := testutil.User(t, pool)

	for name, state := range map[string]string{"no state": "", "forged state": "bm90.LXNpZ25lZA"} {
		status, result := redirectTo(t, env.url+"/levitate/v1/integrations/wahoo/callback?code=c&state="+state, "")
		if status != http.StatusFound {
			t.Fatalf("%s: got %d, want 302", name, status)
		}
		assertWahooResult(t, result, wahooSite+"/settings/integrations", "invalid_state")
	}

	// A state issued for Strava does not connect Wahoo.
	states := integrations.NewStates(pool, testSecret)
	stravaState, err := states.Issue(userID, "strava")
	if err != nil {
		t.Fatal(err)
	}
	_, result := redirectTo(t, env.url+"/levitate/v1/integrations/wahoo/callback?code=c&state="+url.QueryEscape(stravaState), "")
	assertWahooResult(t, result, wahooSite+"/settings/integrations", "invalid_state")

	env.stub.set(func(s *wahooStub) { s.exchangeStatus = http.StatusBadRequest })
	authorize := startWahooConnect(t, env, testutil.SignedToken(t, userID, testSecret))
	result = finishWahooConnect(t, env, authorize, url.Values{"code": {"bad"}})
	assertWahooResult(t, result, wahooSite+"/settings/integrations", "failed")
	if connections, _ := env.store.List(context.Background(), userID); len(connections) != 0 {
		t.Errorf("a failed exchange stored %+v", connections)
	}
	assertNoWahooTokens(t, env, result.String())
}

func TestWahoo_DisconnectRevokesPermissions(t *testing.T) {
	env := wahooServer(t, true)
	pool := testutil.Connect(t)
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	finishWahooConnect(t, env, startWahooConnect(t, env, token), url.Values{"code": {"c"}})

	resp := doRequest(t, http.MethodDelete, env.url+"/levitate/v1/integrations/wahoo", token, "")
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE /integrations/wahoo: got %d, want 204", resp.StatusCode)
	}
	if _, _, deauthorized := env.stub.calls(); len(deauthorized) != 1 || deauthorized[0] != "Bearer wahoo-access-1" {
		t.Errorf("DELETE /v1/permissions calls = %d, want 1 with the stored access token", len(deauthorized))
	}
	if connections, _ := env.store.List(context.Background(), userID); len(connections) != 0 {
		t.Errorf("connection left after disconnect: %+v", connections)
	}
	assertNoWahooTokens(t, env, string(body))
}

// wahooSummary is the body Wahoo posts when a workout finishes.
func wahooSummary(token string, wahooUserID, workoutID int) string {
	raw, _ := json.Marshal(map[string]any{
		"event_type": "workout_summary", "webhook_token": token, "user": map[string]any{"id": wahooUserID},
		"workout_summary": map[string]any{
			"id": workoutID * 10, "distance_accum": "42000.0", "duration_total_accum": "5400.0", "duration_active_accum": "5100.0",
			"ascent_accum": "380.0", "heart_rate_avg": "150.0", "power_avg": "210.0", "time_zone": "Europe/London",
			"file": map[string]any{"url": "https://cdn.wahooligan.com/ride.fit"},
			"workout": map[string]any{"id": workoutID, "name": "Saturday Ride", "workout_type_id": 15,
				"starts": time.Now().Add(-3 * time.Hour).UTC().Format(time.RFC3339)},
		},
	})
	return string(raw)
}

func postWahooWebhook(t *testing.T, env wahooEnv, body string) int {
	t.Helper()
	resp := doRequest(t, http.MethodPost, env.url+"/levitate/v1/integrations/wahoo/webhook", "", body)
	resp.Body.Close()
	return resp.StatusCode
}

// connectWahoo connects a new user's Wahoo account through the flow and
// waits for the import on connect to finish.
func connectWahoo(t *testing.T, env wahooEnv) string {
	t.Helper()
	pool := testutil.Connect(t)
	userID := testutil.User(t, pool)
	result := finishWahooConnect(t, env, startWahooConnect(t, env, testutil.SignedToken(t, userID, testSecret)), url.Values{"code": {"c"}})
	assertWahooResult(t, result, wahooSite+"/settings/integrations", "connected")
	env.importer.Wait()
	return userID
}

func wahooActivities(t *testing.T, userID string) []db.Activity {
	t.Helper()
	got, err := db.NewActivityStore(testutil.Connect(t)).List(context.Background(), userID, db.ActivityFilter{Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestWahoo_ConnectStartsTheBackfill(t *testing.T) {
	env := wahooServer(t, true)
	userID := connectWahoo(t, env)
	connections, _ := env.store.List(context.Background(), userID)
	if len(connections) != 1 || connections[0].LastSyncAt == nil || connections[0].LastError != nil {
		t.Errorf("connection = %+v, want the import on connect recorded as a sync", connections)
	}
}

func TestWahoo_WebhookImportsSummaryOnce(t *testing.T) {
	env := wahooServer(t, true)
	userID := connectWahoo(t, env)

	// Wahoo retries and can send duplicates: the same summary twice is one
	// activity.
	for i := range 2 {
		if status := postWahooWebhook(t, env, wahooSummary(wahooHookToken, 6060, 5150)); status != http.StatusOK {
			t.Fatalf("POST %d: got %d, want 200", i+1, status)
		}
		env.importer.Wait()
	}
	got := wahooActivities(t, userID)
	if len(got) != 1 {
		t.Fatalf("activities = %+v, want one", got)
	}
	a := got[0]
	if a.Source != "wahoo" || a.ExternalID == nil || *a.ExternalID != "5150" || a.Sport != "cycling" || a.Name != "Saturday Ride" ||
		a.DurationSeconds == nil || *a.DurationSeconds != 5400 || a.MovingSeconds == nil || *a.MovingSeconds != 5100 ||
		a.DistanceMeters == nil || *a.DistanceMeters != 42000 || a.ElevationGainMeters == nil || *a.ElevationGainMeters != 380 {
		t.Errorf("activity = %+v", a)
	}
	assertNoWahooTokens(t, env)
}

func TestWahoo_WebhookRefusesWrongOrMissingToken(t *testing.T) {
	env := wahooServer(t, true)
	userID := connectWahoo(t, env)

	for name, body := range map[string]string{
		"wrong token":   wahooSummary("not-the-token", 6060, 1),
		"missing token": wahooSummary("", 6060, 2),
	} {
		if status := postWahooWebhook(t, env, body); status != http.StatusUnauthorized {
			t.Errorf("%s: got %d, want 401", name, status)
		}
	}
	env.importer.Wait()
	if got := wahooActivities(t, userID); len(got) != 0 {
		t.Errorf("a refused webhook imported %+v", got)
	}
	if status := postWahooWebhook(t, env, `{not json`); status != http.StatusBadRequest {
		t.Errorf("invalid body: got %d, want 400", status)
	}
	assertNoWahooTokens(t, env)
}

func TestWahoo_WebhookRefusedWhenTokenUnset(t *testing.T) {
	env := wahooServerWithHookToken(t, true, "")
	userID := connectWahoo(t, env)
	for _, token := range []string{"", "anything"} {
		if status := postWahooWebhook(t, env, wahooSummary(token, 6060, 3)); status != http.StatusUnauthorized {
			t.Errorf("token %q with WAHOO_WEBHOOK_TOKEN unset: got %d, want 401", token, status)
		}
	}
	env.importer.Wait()
	if got := wahooActivities(t, userID); len(got) != 0 {
		t.Errorf("imported %+v with the webhook off", got)
	}
}

func TestWahoo_WebhookUnknownUserIsAcknowledged(t *testing.T) {
	env := wahooServer(t, true)
	userID := connectWahoo(t, env)
	if status := postWahooWebhook(t, env, wahooSummary(wahooHookToken, 9999, 4)); status != http.StatusOK {
		t.Errorf("unknown Wahoo user: got %d, want 200", status)
	}
	env.importer.Wait()
	if got := wahooActivities(t, userID); len(got) != 0 {
		t.Errorf("another Wahoo user's workout was imported: %+v", got)
	}
}

// useUpTheDay leaves the client's daily budget spent, as a long backfill
// does: any request now would wait for hours.
func useUpTheDay(env wahooEnv) {
	env.client.Limits = []wahoo.Limit{{Window: 24 * time.Hour, Max: 0}}
}

func TestWahoo_CallbackFailsAtOnceWhenRateLimited(t *testing.T) {
	env := wahooServer(t, true)
	pool := testutil.Connect(t)
	userID := testutil.User(t, pool)
	authorize := startWahooConnect(t, env, testutil.SignedToken(t, userID, testSecret))
	useUpTheDay(env)

	done := make(chan *url.URL)
	go func() { done <- finishWahooConnect(t, env, authorize, url.Values{"code": {"c"}}) }()
	select {
	case result := <-done:
		assertWahooResult(t, result, wahooSite+"/settings/integrations", "failed")
	case <-time.After(30 * time.Second):
		t.Fatal("the callback waited on the rate limit")
	}
	if exchanges, _, _ := env.stub.calls(); len(exchanges) != 0 {
		t.Errorf("a rate-limited callback reached Wahoo")
	}
	if connections, _ := env.store.List(context.Background(), userID); len(connections) != 0 {
		t.Errorf("a rate-limited callback stored %+v", connections)
	}
	assertNoWahooTokens(t, env)
}

func TestWahoo_DisconnectWhenRateLimitedStillRemovesTheConnection(t *testing.T) {
	env := wahooServer(t, true)
	userID := connectWahoo(t, env)
	useUpTheDay(env)

	done := make(chan int)
	go func() {
		resp := doRequest(t, http.MethodDelete, env.url+"/levitate/v1/integrations/wahoo", testutil.SignedToken(t, userID, testSecret), "")
		resp.Body.Close()
		done <- resp.StatusCode
	}()
	select {
	case status := <-done:
		if status != http.StatusNoContent {
			t.Fatalf("DELETE /integrations/wahoo: got %d, want 204", status)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("the disconnect waited on the rate limit")
	}
	if _, _, deauthorized := env.stub.calls(); len(deauthorized) != 0 {
		t.Errorf("a rate-limited revoke reached Wahoo")
	}
	if connections, _ := env.store.List(context.Background(), userID); len(connections) != 0 {
		t.Errorf("connection left after disconnect: %+v", connections)
	}
	assertNoWahooTokens(t, env)
}
