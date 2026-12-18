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

	"github.com/Spinner-Industries/levitate/auth-kit/apple"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/integrations"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/integrations/strava"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

const (
	stravaSite        = "https://levitate.test"
	stravaVerifyToken = "verify-me"
)

// stravaStub stands in for Strava: it grants "strava-access" and
// "strava-refresh" for any code, unless exchangeStatus says otherwise, and
// records what it was sent.
type stravaStub struct {
	mu             sync.Mutex
	exchangeStatus int
	exchanges      []url.Values
	deauthorized   []string
	// activities are the athlete's, by id, as GET /activities/{id} and the
	// backfill's list answer them.
	activities map[string]map[string]any
	// hold, when set, keeps GET /activities/{id} waiting until it is closed.
	hold chan struct{}
	// fetchTokens are the Authorization headers activity fetches carried.
	fetchTokens []string
	// listStatus, when set, is what the backfill's list answers.
	listStatus int
	// revoked refuses the athlete's access token on GET /athlete (401), as
	// Strava does once the athlete revokes the application.
	revoked bool
}

// calls is what the stub has been sent so far.
func (s *stravaStub) calls() (exchanges []url.Values, deauthorized []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.exchanges, s.deauthorized
}

func (s *stravaStub) failExchanges(status int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.exchangeStatus = status
}

func (s *stravaStub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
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
		json.NewEncoder(w).Encode(map[string]any{
			"access_token": "strava-access", "refresh_token": "strava-refresh", "expires_at": 1893456000,
			"athlete": map[string]any{"id": 4242, "firstname": "Weekend", "lastname": "Rider"},
		})
	case "/oauth/deauthorize":
		s.deauthorized = append(s.deauthorized, r.PostForm.Get("access_token"))
		w.Write([]byte(`{}`))
	case "/api/v3/athlete":
		if s.revoked {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"id": 4242})
	case "/api/v3/athlete/activities":
		if s.listStatus != 0 {
			w.WriteHeader(s.listStatus)
			return
		}
		out := []map[string]any{}
		if r.Form.Get("page") == "1" {
			for _, a := range s.activities {
				out = append(out, a)
			}
		}
		json.NewEncoder(w).Encode(out)
	default:
		id, ok := strings.CutPrefix(r.URL.Path, "/api/v3/activities/")
		if !ok {
			http.NotFound(w, r)
			return
		}
		s.fetchTokens = append(s.fetchTokens, r.Header.Get("Authorization"))
		if hold := s.hold; hold != nil {
			s.mu.Unlock()
			<-hold
			s.mu.Lock()
		}
		a, found := s.activities[id]
		if !found {
			http.NotFound(w, r)
			return
		}
		json.NewEncoder(w).Encode(a)
	}
}

// lockedBuffer collects log lines written from the server's goroutines.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

type stravaEnv struct {
	url      string
	stub     *stravaStub
	store    *db.IntegrationConnectionStore
	importer *strava.Importer
	logs     *lockedBuffer
}

// stravaServer is a server with Strava available and pointed at a stub, and
// the log captured so a test can check no token reaches it.
func stravaServer(t *testing.T, available bool) stravaEnv {
	t.Helper()
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "integration_connections", "users")
	cipher, err := apple.NewTokenCipher(bytes.Repeat([]byte{4}, 32))
	if err != nil {
		t.Fatal(err)
	}
	stub := &stravaStub{activities: map[string]map[string]any{}}
	stubServer := httptest.NewServer(stub)
	t.Cleanup(stubServer.Close)
	client := strava.NewClient(stubServer.URL, "client-1", "client-secret-1")
	registry := integrations.NewRegistry(
		integrations.Provider{Name: "strava", Label: "Strava", Available: available, ClientID: "client-1", Revoke: client.Revoke},
		integrations.Provider{Name: "google_calendar", Label: "Google Calendar"},
	)
	store := db.NewIntegrationConnectionStore(pool, cipher)
	importer := strava.NewImporter(client, store, db.NewActivityStore(pool))
	server := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{
		Integrations: registry, IntegrationCipher: cipher, Strava: client, SiteURL: stravaSite,
		StravaImporter: importer, StravaWebhookVerifyToken: stravaVerifyToken,
	})
	logs := &lockedBuffer{}
	log.SetOutput(logs)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	// Registered after the server, so it runs first: the background work
	// ends before the server and the stub close.
	t.Cleanup(importer.Wait)
	return stravaEnv{url: server.URL, stub: stub, store: store, importer: importer, logs: logs}
}

// noRedirect is a client that hands back each redirect instead of following
// it.
var noRedirect = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func redirectTo(t *testing.T, path, token string) (int, *url.URL) {
	t.Helper()
	resp := doRequestWithClient(t, noRedirect, http.MethodGet, path, token, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusFound {
		return resp.StatusCode, nil
	}
	location, err := url.Parse(resp.Header.Get("Location"))
	if err != nil {
		t.Fatalf("Location: %v", err)
	}
	return resp.StatusCode, location
}

// startConnect runs GET /integrations/strava/connect and returns Strava's
// authorization page it redirects to.
func startConnect(t *testing.T, env stravaEnv, token, query string) *url.URL {
	t.Helper()
	status, authorize := redirectTo(t, env.url+"/levitate/v1/integrations/strava/connect"+query, token)
	if status != http.StatusFound {
		t.Fatalf("GET /integrations/strava/connect: got %d, want 302", status)
	}
	return authorize
}

// finishConnect is Strava sending the browser back to the callback.
func finishConnect(t *testing.T, env stravaEnv, authorize *url.URL, params url.Values) *url.URL {
	t.Helper()
	callback, err := url.Parse(authorize.Query().Get("redirect_uri"))
	if err != nil {
		t.Fatal(err)
	}
	if callback.Scheme+"://"+callback.Host != stravaSite || callback.Path != "/api/integrations/strava/callback" {
		t.Fatalf("redirect_uri = %s, want the site's /api/integrations/strava/callback", callback)
	}
	q := callback.Query()
	q.Set("state", authorize.Query().Get("state"))
	for k, v := range params {
		q[k] = v
	}
	status, result := redirectTo(t, env.url+"/levitate/v1/integrations/strava/callback?"+q.Encode(), "")
	if status != http.StatusFound {
		t.Fatalf("GET /integrations/strava/callback: got %d, want 302", status)
	}
	return result
}

func assertResult(t *testing.T, got *url.URL, wantBase, wantResult string) {
	t.Helper()
	base := got.Scheme + "://" + got.Host + got.Path
	if base != wantBase || got.Query().Get("provider") != "strava" || got.Query().Get("result") != wantResult {
		t.Errorf("redirected to %s, want %s with result=%s", got, wantBase, wantResult)
	}
}

func assertNoTokens(t *testing.T, env stravaEnv, texts ...string) {
	t.Helper()
	for _, text := range append(texts, env.logs.String()) {
		for _, secret := range []string{"strava-access", "strava-refresh", "client-secret-1"} {
			if strings.Contains(text, secret) {
				t.Errorf("%q appears in a response or log line: %s", secret, text)
			}
		}
	}
}

func TestStrava_Unauthorized(t *testing.T) {
	env := stravaServer(t, true)
	resp := doRequestWithClient(t, noRedirect, http.MethodGet, env.url+"/levitate/v1/integrations/strava/connect", "", "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("GET /integrations/strava/connect without token: got %d, want 401", resp.StatusCode)
	}
}

func TestStrava_ConnectUnavailable(t *testing.T) {
	env := stravaServer(t, false)
	pool := testutil.Connect(t)
	token := testutil.SignedToken(t, testutil.User(t, pool), testSecret)
	if status, _ := redirectTo(t, env.url+"/levitate/v1/integrations/strava/connect", token); status != http.StatusServiceUnavailable {
		t.Errorf("connect with Strava unavailable: got %d, want 503", status)
	}
}

func TestStrava_ConnectFlow(t *testing.T) {
	env := stravaServer(t, true)
	pool := testutil.Connect(t)
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	authorize := startConnect(t, env, token, "")
	q := authorize.Query()
	if !strings.HasSuffix(authorize.Path, "/oauth/authorize") || q.Get("client_id") != "client-1" ||
		q.Get("scope") != "read,activity:read" || q.Get("state") == "" || q.Get("response_type") != "code" {
		t.Fatalf("authorize URL = %s", authorize)
	}

	result := finishConnect(t, env, authorize, url.Values{"code": {"the-code"}, "scope": {"read,activity:read"}})
	assertResult(t, result, stravaSite+"/settings/integrations", "connected")
	if exchanges, _ := env.stub.calls(); len(exchanges) != 1 || exchanges[0].Get("code") != "the-code" || exchanges[0].Get("client_secret") != "client-secret-1" {
		t.Errorf("exchanges = %v", exchanges)
	}

	tokens, err := env.store.Tokens(context.Background(), userID, "strava")
	if err != nil || tokens.AccessToken != "strava-access" || tokens.RefreshToken != "strava-refresh" || tokens.ExpiresAt == nil {
		t.Fatalf("stored tokens wrong (err %v)", err)
	}
	connections, _ := env.store.List(context.Background(), userID)
	if len(connections) != 1 || connections[0].ExternalAccountID != "4242" || connections[0].ExternalAccountName == nil ||
		*connections[0].ExternalAccountName != "Weekend Rider" || strings.Join(connections[0].Scopes, ",") != "read,activity:read" {
		t.Errorf("connection = %+v", connections)
	}
	rows, raw := getIntegrations(t, env.url, token)
	if !rows[0].Connected || rows[0].AccountName == nil || *rows[0].AccountName != "Weekend Rider" {
		t.Errorf("strava = %+v", rows[0])
	}

	// The state is spent: Strava's redirect replayed connects nothing.
	replay := finishConnect(t, env, authorize, url.Values{"code": {"the-code"}, "scope": {"read,activity:read"}})
	assertResult(t, replay, stravaSite+"/settings/integrations", "invalid_state")
	if exchanges, _ := env.stub.calls(); len(exchanges) != 1 {
		t.Errorf("a replayed callback exchanged the code again")
	}
	assertNoTokens(t, env, raw, result.String(), authorize.String())
}

func TestStrava_ConnectFromAppWithPrivateActivities(t *testing.T) {
	env := stravaServer(t, true)
	pool := testutil.Connect(t)
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	// The app cannot follow a redirect into its web authentication session,
	// so it is answered the authorization page's URL instead.
	resp := doRequest(t, http.MethodGet, env.url+"/levitate/v1/integrations/strava/connect?client=app&include_private=true", token, "")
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
	if scope := authorize.Query().Get("scope"); scope != "read,activity:read_all" {
		t.Errorf("scope = %q, want read,activity:read_all", scope)
	}
	result := finishConnect(t, env, authorize, url.Values{"code": {"c"}, "scope": {"read,activity:read_all"}})
	assertResult(t, result, "levitate://integrations", "connected")
	if _, err := env.store.Tokens(context.Background(), userID, "strava"); err != nil {
		t.Errorf("not connected: %v", err)
	}
}

func TestStrava_DeniedConsentStoresNothing(t *testing.T) {
	env := stravaServer(t, true)
	pool := testutil.Connect(t)
	userID := testutil.User(t, pool)
	authorize := startConnect(t, env, testutil.SignedToken(t, userID, testSecret), "")

	result := finishConnect(t, env, authorize, url.Values{"error": {"access_denied"}})
	assertResult(t, result, stravaSite+"/settings/integrations", "denied")
	if exchanges, _ := env.stub.calls(); len(exchanges) != 0 {
		t.Errorf("a denied consent exchanged a code")
	}
	if connections, _ := env.store.List(context.Background(), userID); len(connections) != 0 {
		t.Errorf("a denied consent stored %+v", connections)
	}
}

func TestStrava_MissingScopeStoresNothing(t *testing.T) {
	env := stravaServer(t, true)
	pool := testutil.Connect(t)
	userID := testutil.User(t, pool)
	authorize := startConnect(t, env, testutil.SignedToken(t, userID, testSecret), "")

	result := finishConnect(t, env, authorize, url.Values{"code": {"c"}, "scope": {"read"}})
	assertResult(t, result, stravaSite+"/settings/integrations", "missing_scope")
	if exchanges, _ := env.stub.calls(); len(exchanges) != 0 {
		t.Errorf("a consent without the activity scope exchanged a code")
	}
	if connections, _ := env.store.List(context.Background(), userID); len(connections) != 0 {
		t.Errorf("a consent without the activity scope stored %+v", connections)
	}
}

func TestStrava_CallbackRefusals(t *testing.T) {
	env := stravaServer(t, true)
	pool := testutil.Connect(t)
	userID := testutil.User(t, pool)

	for name, state := range map[string]string{"no state": "", "forged state": "bm90.LXNpZ25lZA"} {
		status, result := redirectTo(t, env.url+"/levitate/v1/integrations/strava/callback?code=c&scope=read,activity:read&state="+state, "")
		if status != http.StatusFound {
			t.Fatalf("%s: got %d, want 302", name, status)
		}
		assertResult(t, result, stravaSite+"/settings/integrations", "invalid_state")
	}

	env.stub.failExchanges(http.StatusBadRequest)
	authorize := startConnect(t, env, testutil.SignedToken(t, userID, testSecret), "")
	result := finishConnect(t, env, authorize, url.Values{"code": {"bad"}, "scope": {"read,activity:read"}})
	assertResult(t, result, stravaSite+"/settings/integrations", "failed")
	if connections, _ := env.store.List(context.Background(), userID); len(connections) != 0 {
		t.Errorf("a failed exchange stored %+v", connections)
	}
	if exchanges, _ := env.stub.calls(); len(exchanges) != 1 {
		t.Errorf("exchanges = %d, want 1", len(exchanges))
	}
	assertNoTokens(t, env, result.String())
}

func TestStrava_DisconnectDeauthorizes(t *testing.T) {
	env := stravaServer(t, true)
	pool := testutil.Connect(t)
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	authorize := startConnect(t, env, token, "")
	finishConnect(t, env, authorize, url.Values{"code": {"c"}, "scope": {"read,activity:read"}})

	resp := doRequest(t, http.MethodDelete, env.url+"/levitate/v1/integrations/strava", token, "")
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE /integrations/strava: got %d, want 204", resp.StatusCode)
	}
	if _, deauthorized := env.stub.calls(); len(deauthorized) != 1 || deauthorized[0] != "strava-access" {
		t.Errorf("deauthorize calls = %d, want 1 with the stored access token", len(deauthorized))
	}
	if connections, _ := env.store.List(context.Background(), userID); len(connections) != 0 {
		t.Errorf("connection left after disconnect: %+v", connections)
	}
	assertNoTokens(t, env, string(body))
}
