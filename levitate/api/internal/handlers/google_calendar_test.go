package handlers_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"testing"

	"github.com/Spinner-Industries/levitate/auth-kit/apple"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/integrations"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/integrations/googlecalendar"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/integrations/googlecalendar/googlecalendartest"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// googleCalendarServer is a server with Google Calendar configured against a
// stub Google.
func googleCalendarServer(t *testing.T) (srv string, stub *googlecalendartest.Stub, store *db.IntegrationConnectionStore) {
	t.Helper()
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "integration_connections", "users")
	cipher, err := apple.NewTokenCipher(bytes.Repeat([]byte{4}, 32))
	if err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"GOOGLE_CALENDAR_CLIENT_ID": "client-id", "GOOGLE_CALENDAR_CLIENT_SECRET": "client-secret"}
	registry := integrations.FromEnv(func(key string) string { return env[key] }, true, false)
	stub = googlecalendartest.New(t)
	server := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{
		Integrations: registry, IntegrationCipher: cipher, GoogleAPIBaseURL: stub.URL,
	})
	return server.URL, stub, db.NewIntegrationConnectionStore(pool, cipher)
}

// consentURL starts a connect and returns Google's consent page.
func consentURL(t *testing.T, srv, token string) *url.URL {
	t.Helper()
	resp := doRequest(t, "GET", srv+"/levitate/v1/integrations/google-calendar/connect", token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /integrations/google-calendar/connect: got %d, want 200", resp.StatusCode)
	}
	var body struct {
		URL string `json:"url"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(body.URL)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// callback sends Google's answer back to the API.
func callback(t *testing.T, srv, token string, answer url.Values) *http.Response {
	t.Helper()
	return doRequest(t, "GET", srv+"/levitate/v1/integrations/google-calendar/callback?"+answer.Encode(), token, "")
}

// connectGoogleCalendar runs the whole connect flow with a good consent.
func connectGoogleCalendar(t *testing.T, srv, token string) integrationRow {
	t.Helper()
	state := consentURL(t, srv, token).Query().Get("state")
	resp := callback(t, srv, token, url.Values{"code": {googlecalendartest.GoodCode}, "state": {state}})
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("callback: got %d, want 200", resp.StatusCode)
	}
	var row integrationRow
	if err := json.NewDecoder(resp.Body).Decode(&row); err != nil {
		t.Fatal(err)
	}
	return row
}

func TestGoogleCalendar_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	for _, path := range []string{"/integrations/google-calendar/connect", "/integrations/google-calendar/callback?code=x&state=y"} {
		resp := doRequest(t, "GET", srv.URL+"/levitate/v1"+path, "", "")
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("GET %s without token: got %d, want 401", path, resp.StatusCode)
		}
	}
}

func TestGoogleCalendar_NotAvailable(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "integration_connections", "users")
	token := testutil.SignedToken(t, testutil.User(t, pool), testSecret)
	for _, path := range []string{"/integrations/google-calendar/connect", "/integrations/google-calendar/callback?code=x&state=y"} {
		resp := doRequest(t, "GET", srv.URL+"/levitate/v1"+path, token, "")
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("GET %s with Google Calendar unconfigured: got %d, want 404", path, resp.StatusCode)
		}
	}
}

func TestGoogleCalendar_ConnectMakesTheCalendarOnce(t *testing.T) {
	srv, stub, store := googleCalendarServer(t)
	pool := testutil.Connect(t)
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	consent := consentURL(t, srv, token)
	q := consent.Query()
	if consent.Path != "/o/oauth2/v2/auth" || q.Get("scope") != "openid email "+googlecalendar.Scope || q.Get("access_type") != "offline" ||
		q.Get("prompt") != "consent" || q.Get("client_id") != "client-id" || q.Get("state") == "" {
		t.Errorf("consent page = %s", consent)
	}

	row := connectGoogleCalendar(t, srv, token)
	if row.Provider != "google_calendar" || !row.Available || !row.Connected || row.Status == nil || *row.Status != "connected" ||
		row.AccountName == nil || *row.AccountName != googlecalendartest.Email {
		t.Errorf("callback = %+v, want google_calendar connected", row)
	}
	created := stub.Created()
	if len(created) != 1 {
		t.Fatalf("calendars created = %v, want 1", created)
	}
	if summary, _ := stub.Calendar(created[0]); summary != "Levitate" {
		t.Errorf("calendar named %q, want Levitate", summary)
	}
	conn, err := store.Get(context.Background(), userID, "google_calendar")
	if err != nil {
		t.Fatal(err)
	}
	var settings googlecalendar.Settings
	if err := json.Unmarshal(conn.Settings, &settings); err != nil || settings.CalendarID != created[0] {
		t.Errorf("settings = %s, want the calendar's id", conn.Settings)
	}
	if rows, _ := getIntegrations(t, srv, token); !rows[1].Connected {
		t.Errorf("GET /integrations: google_calendar = %+v, want connected", rows[1])
	}

	connectGoogleCalendar(t, srv, token)
	if got := stub.Created(); len(got) != 1 {
		t.Errorf("reconnect made calendars %v, want the first kept", got)
	}
}

func TestGoogleCalendar_DeniedConsent(t *testing.T) {
	srv, stub, store := googleCalendarServer(t)
	pool := testutil.Connect(t)
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	for name, answer := range map[string]url.Values{
		"declined":        {"error": {"access_denied"}},
		"calendar untick": {"code": {googlecalendartest.NarrowCode}},
	} {
		answer.Set("state", consentURL(t, srv, token).Query().Get("state"))
		resp := callback(t, srv, token, answer)
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%s: got %d, want 400", name, resp.StatusCode)
		}
	}
	if len(stub.Created()) != 0 {
		t.Errorf("calendars created = %v, want none", stub.Created())
	}
	if list, _ := store.List(context.Background(), userID); len(list) != 0 {
		t.Errorf("connections = %+v, want none", list)
	}
}

func TestGoogleCalendar_CallbackRefusesABadAnswer(t *testing.T) {
	srv, stub, _ := googleCalendarServer(t)
	pool := testutil.Connect(t)
	token := testutil.SignedToken(t, testutil.User(t, pool), testSecret)
	otherToken := testutil.SignedToken(t, testutil.User(t, pool), testSecret)

	used := consentURL(t, srv, token).Query().Get("state")
	resp := callback(t, srv, token, url.Values{"code": {googlecalendartest.GoodCode}, "state": {used}})
	resp.Body.Close()
	for name, tc := range map[string]struct {
		token  string
		answer url.Values
	}{
		"no state":            {token, url.Values{"code": {googlecalendartest.GoodCode}}},
		"forged state":        {token, url.Values{"code": {googlecalendartest.GoodCode}, "state": {"forged.state"}}},
		"used state":          {token, url.Values{"code": {googlecalendartest.GoodCode}, "state": {used}}},
		"another's state":     {otherToken, url.Values{"code": {googlecalendartest.GoodCode}, "state": {consentURL(t, srv, token).Query().Get("state")}}},
		"no code":             {token, url.Values{"state": {consentURL(t, srv, token).Query().Get("state")}}},
		"code Google bounces": {token, url.Values{"code": {"stale-code"}, "state": {consentURL(t, srv, token).Query().Get("state")}}},
	} {
		resp := callback(t, srv, tc.token, tc.answer)
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%s: got %d, want 400", name, resp.StatusCode)
		}
	}
	if got := stub.Created(); len(got) != 1 {
		t.Errorf("calendars created = %v, want only the first connect's", got)
	}
}

func TestGoogleCalendar_Disconnect(t *testing.T) {
	srv, stub, store := googleCalendarServer(t)
	pool := testutil.Connect(t)
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	disconnect := func(query string) int {
		t.Helper()
		resp := doRequest(t, "DELETE", srv+"/levitate/v1/integrations/google_calendar"+query, token, "")
		resp.Body.Close()
		return resp.StatusCode
	}

	// Keeping the calendar.
	connectGoogleCalendar(t, srv, token)
	first := stub.Created()[0]
	tokens, _ := store.Tokens(context.Background(), userID, "google_calendar")
	if got := disconnect(""); got != http.StatusNoContent {
		t.Fatalf("DELETE: got %d, want 204", got)
	}
	if revoked := stub.Revoked(); len(revoked) != 1 || revoked[0] != tokens.RefreshToken {
		t.Errorf("revoked %d tokens, want the refresh token", len(revoked))
	}
	if _, ok := stub.Calendar(first); !ok || len(stub.Deleted()) != 0 {
		t.Errorf("the calendar was deleted on a disconnect that kept it")
	}
	if _, err := store.Get(context.Background(), userID, "google_calendar"); err == nil {
		t.Errorf("still connected after disconnect")
	}

	// Deleting it, after a delete Google refuses.
	connectGoogleCalendar(t, srv, token)
	second := stub.Created()[1]
	if got := disconnect("?delete_calendar=maybe"); got != http.StatusBadRequest {
		t.Errorf("delete_calendar=maybe: got %d, want 400", got)
	}
	stub.FailDelete(true)
	if got := disconnect("?delete_calendar=true"); got != http.StatusBadGateway {
		t.Errorf("DELETE when Google fails the delete: got %d, want 502", got)
	}
	if _, err := store.Get(context.Background(), userID, "google_calendar"); err != nil || len(stub.Revoked()) != 1 {
		t.Errorf("a failed calendar delete disconnected anyway (err %v, revoked %d)", err, len(stub.Revoked()))
	}
	stub.FailDelete(false)
	if got := disconnect("?delete_calendar=true"); got != http.StatusNoContent {
		t.Fatalf("DELETE ?delete_calendar=true: got %d, want 204", got)
	}
	if deleted := stub.Deleted(); len(deleted) != 1 || deleted[0] != second {
		t.Errorf("deleted calendars %v, want [%s]", deleted, second)
	}
	if len(stub.Revoked()) != 2 {
		t.Errorf("revoked %d tokens, want 2", len(stub.Revoked()))
	}
	if got := disconnect("?delete_calendar=true"); got != http.StatusNotFound {
		t.Errorf("DELETE with no connection: got %d, want 404", got)
	}
	resp := doRequest(t, "DELETE", srv+"/levitate/v1/integrations/strava?delete_calendar=true", token, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("DELETE strava ?delete_calendar=true: got %d, want 400", resp.StatusCode)
	}
}
