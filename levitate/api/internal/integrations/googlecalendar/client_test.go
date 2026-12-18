package googlecalendar_test

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/integrations/googlecalendar"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/integrations/googlecalendar/googlecalendartest"
)

func stubClient(stub *googlecalendartest.Stub) *googlecalendar.Client {
	return googlecalendar.NewClient(googlecalendar.Config{
		ClientID: "client-id", ClientSecret: "client-secret", RedirectURI: "https://example.test/callback", BaseURL: stub.URL,
	})
}

func TestClient_AuthURL(t *testing.T) {
	for _, tc := range []struct{ base, want string }{
		{"", "https://accounts.google.com/o/oauth2/v2/auth"},
		{"http://stub.test/", "http://stub.test/o/oauth2/v2/auth"},
	} {
		raw := googlecalendar.NewClient(googlecalendar.Config{ClientID: "client-id", RedirectURI: "https://example.test/callback", BaseURL: tc.base}).AuthURL("the-state")
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		if got := u.Scheme + "://" + u.Host + u.Path; got != tc.want {
			t.Errorf("base %q: consent page = %s, want %s", tc.base, got, tc.want)
		}
		q := u.Query()
		for key, want := range map[string]string{
			"client_id": "client-id", "redirect_uri": "https://example.test/callback", "response_type": "code",
			"scope": "openid email " + googlecalendar.Scope, "access_type": "offline", "prompt": "consent", "state": "the-state",
		} {
			if q.Get(key) != want {
				t.Errorf("%s = %q, want %q", key, q.Get(key), want)
			}
		}
	}
	if googlecalendar.Scope != "https://www.googleapis.com/auth/calendar.app.created" {
		t.Errorf("scope = %s, want calendar.app.created", googlecalendar.Scope)
	}
}

func TestClient_AgainstStub(t *testing.T) {
	ctx := context.Background()
	stub := googlecalendartest.New(t)
	client := stubClient(stub)

	tokens, scopes, email, err := client.Exchange(ctx, googlecalendartest.GoodCode)
	if err != nil {
		t.Fatalf("Exchange: %v", err)
	}
	if tokens.AccessToken == "" || tokens.RefreshToken == "" || tokens.ExpiresAt == nil || !slices.Contains(scopes, googlecalendar.Scope) {
		t.Errorf("Exchange: tokens set %v/%v/%v, scopes %v", tokens.AccessToken != "", tokens.RefreshToken != "", tokens.ExpiresAt != nil, scopes)
	}
	if email != googlecalendartest.Email {
		t.Errorf("Exchange: email %q, want the ID token's %q", email, googlecalendartest.Email)
	}
	form := stub.Forms()[0]
	if form["client_id"] != "client-id" || form["client_secret"] != "client-secret" || form["redirect_uri"] != "https://example.test/callback" {
		t.Errorf("token request = %v", form)
	}
	if _, _, _, err := client.Exchange(ctx, "stale-code"); !errors.Is(err, googlecalendar.ErrInvalidGrant) {
		t.Errorf("Exchange of a bad code: got %v, want ErrInvalidGrant", err)
	}

	id, err := client.CreateCalendar(ctx, tokens.AccessToken)
	if err != nil {
		t.Fatalf("CreateCalendar: %v", err)
	}
	if summary, _ := stub.Calendar(id); summary != googlecalendar.CalendarName {
		t.Errorf("calendar summary = %q, want %q", summary, googlecalendar.CalendarName)
	}
	if calendar, err := client.GetCalendar(ctx, tokens.AccessToken, id); err != nil || calendar.ID != id || calendar.TimeZone != "UTC" {
		t.Errorf("GetCalendar: %+v, %v", calendar, err)
	}
	if _, err := client.GetCalendar(ctx, "not-a-token", id); err == nil || errors.Is(err, googlecalendar.ErrNotFound) {
		t.Errorf("GetCalendar with a bad token: got %v, want an error other than ErrNotFound", err)
	}
	if err := client.DeleteCalendar(ctx, tokens.AccessToken, id); err != nil {
		t.Errorf("DeleteCalendar: %v", err)
	}
	if _, err := client.GetCalendar(ctx, tokens.AccessToken, id); !errors.Is(err, googlecalendar.ErrNotFound) {
		t.Errorf("GetCalendar after delete: got %v, want ErrNotFound", err)
	}

	refreshed, err := client.Refresh(ctx, tokens.RefreshToken)
	if err != nil || refreshed.AccessToken == "" || refreshed.AccessToken == tokens.AccessToken {
		t.Errorf("Refresh: err %v, new token %v", err, refreshed.AccessToken != tokens.AccessToken)
	}
	stub.RefuseRefresh(true)
	if _, err := client.Refresh(ctx, tokens.RefreshToken); !errors.Is(err, googlecalendar.ErrInvalidGrant) {
		t.Errorf("refused Refresh: got %v, want ErrInvalidGrant", err)
	}

	if err := client.Revoke(ctx, db.IntegrationTokens{AccessToken: "a", RefreshToken: "r"}); err != nil || len(stub.Revoked()) != 1 || stub.Revoked()[0] != "r" {
		t.Errorf("Revoke: err %v, revoked %v; want the refresh token revoked", err, stub.Revoked())
	}
}

func TestClient_ListAndWatch(t *testing.T) {
	ctx := context.Background()
	stub := googlecalendartest.New(t)
	client := stubClient(stub)
	tokens, _, _, err := client.Exchange(ctx, googlecalendartest.GoodCode)
	if err != nil {
		t.Fatal(err)
	}
	calendarID, err := client.CreateCalendar(ctx, tokens.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	day := googlecalendar.EventTime{Date: "2026-12-18"}
	for _, id := range []string{"leva", "levb"} {
		if _, err := client.InsertEvent(ctx, tokens.AccessToken, calendarID, googlecalendar.Event{ID: id, Start: day, End: day}); err != nil {
			t.Fatal(err)
		}
	}
	all, token, err := client.ListEvents(ctx, tokens.AccessToken, calendarID, "")
	if err != nil || len(all) != 2 || token == "" {
		t.Fatalf("full list: %d events, token %q, err %v", len(all), token, err)
	}
	if err := client.DeleteEvent(ctx, tokens.AccessToken, calendarID, "levb"); err != nil {
		t.Fatal(err)
	}
	changed, next, err := client.ListEvents(ctx, tokens.AccessToken, calendarID, token)
	if err != nil || len(changed) != 1 || changed[0].ID != "levb" || changed[0].Status != "cancelled" || next == token {
		t.Fatalf("incremental list: %+v, token %q, err %v; want levb cancelled", changed, next, err)
	}
	// As Google lists a deleted event: only its id, etag and status.
	if gone := changed[0]; gone.ETag == "" || gone.Updated != "" || gone.ExtendedProperties.Private != nil || gone.Start != (googlecalendar.EventTime{}) {
		t.Errorf("deleted event = %+v, want only id, etag and status", gone)
	}
	stub.ExpireSyncTokens()
	if _, _, err := client.ListEvents(ctx, tokens.AccessToken, calendarID, next); !errors.Is(err, googlecalendar.ErrGone) || !errors.Is(err, googlecalendar.ErrNotFound) {
		t.Errorf("list with an expired token: got %v, want ErrGone", err)
	}

	channel, err := client.Watch(ctx, tokens.AccessToken, calendarID, "lev-1", "https://levitate.test/hook", "secret", time.Hour)
	if err != nil || channel.ID != "lev-1" || channel.ResourceID == "" || time.Until(channel.Expires) < 50*time.Minute {
		t.Fatalf("Watch: %+v, %v", channel, err)
	}
	if got := stub.Channels(calendarID); len(got) != 1 || stub.ChannelToken("lev-1") != "secret" {
		t.Errorf("channels = %v", got)
	}
	if err := client.StopChannel(ctx, tokens.AccessToken, "lev-1", channel.ResourceID); err != nil || len(stub.Channels(calendarID)) != 0 {
		t.Errorf("StopChannel: %v, left %v", err, stub.Channels(calendarID))
	}
	if err := client.StopChannel(ctx, tokens.AccessToken, "lev-1", channel.ResourceID); !errors.Is(err, googlecalendar.ErrNotFound) {
		t.Errorf("StopChannel twice: got %v, want ErrNotFound", err)
	}
}
