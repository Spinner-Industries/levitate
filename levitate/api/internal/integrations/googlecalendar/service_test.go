package googlecalendar_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/auth-kit/apple"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/integrations/googlecalendar"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/integrations/googlecalendar/googlecalendartest"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// service is a Service against a stub, with a user to connect.
func service(t *testing.T) (*googlecalendar.Service, *googlecalendartest.Stub, *db.IntegrationConnectionStore, string) {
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
	stub := googlecalendartest.New(t)
	return googlecalendar.NewService(stubClient(stub), store, db.NewGoogleCalendarSyncStore(pool)), stub, store, userID
}

func settingsOf(t *testing.T, conn db.IntegrationConnection) (s googlecalendar.Settings) {
	t.Helper()
	if err := json.Unmarshal(conn.Settings, &s); err != nil {
		t.Fatalf("settings %s: %v", conn.Settings, err)
	}
	return s
}

func TestService_ConnectCreatesTheCalendarOnce(t *testing.T) {
	svc, stub, store, userID := service(t)
	ctx := context.Background()

	conn, err := svc.Connect(ctx, userID, googlecalendartest.GoodCode)
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	if len(stub.Created()) != 1 {
		t.Fatalf("calendars created = %v, want 1", stub.Created())
	}
	calendarID := stub.Created()[0]
	if conn.Provider != googlecalendar.Provider || conn.Status != "connected" || conn.ExternalAccountID != calendarID ||
		settingsOf(t, conn).CalendarID != calendarID {
		t.Errorf("connection = %+v", conn)
	}
	if tokens, err := store.Tokens(ctx, userID, googlecalendar.Provider); err != nil || tokens.RefreshToken == "" {
		t.Errorf("stored refresh token present = %v (err %v)", tokens.RefreshToken != "", err)
	}

	// Reconnecting, even after a token stopped working, keeps the calendar.
	if err := store.MarkNeedsReconnect(ctx, userID, googlecalendar.Provider, googlecalendar.RefusedMessage); err != nil {
		t.Fatal(err)
	}
	conn, err = svc.Connect(ctx, userID, googlecalendartest.GoodCode)
	if err != nil {
		t.Fatalf("reconnect: %v", err)
	}
	if len(stub.Created()) != 1 || conn.ExternalAccountID != calendarID || conn.Status != "connected" || conn.LastError != nil {
		t.Errorf("reconnect: created %v, connection %+v; want the same calendar, connected", stub.Created(), conn)
	}

	// Once the user deletes it, reconnecting makes a new one.
	stub.UserDeletes(calendarID)
	conn, err = svc.Connect(ctx, userID, googlecalendartest.GoodCode)
	if err != nil {
		t.Fatalf("reconnect after delete: %v", err)
	}
	if len(stub.Created()) != 2 || conn.ExternalAccountID != stub.Created()[1] {
		t.Errorf("reconnect after delete: created %v, connection on %s; want a new calendar", stub.Created(), conn.ExternalAccountID)
	}
}

func TestService_ConnectRefused(t *testing.T) {
	svc, stub, store, userID := service(t)
	ctx := context.Background()

	if _, err := svc.Connect(ctx, userID, googlecalendartest.NarrowCode); !errors.Is(err, googlecalendar.ErrDenied) {
		t.Errorf("consent without the calendar scope: got %v, want ErrDenied", err)
	}
	if _, err := svc.Connect(ctx, userID, "stale-code"); !errors.Is(err, googlecalendar.ErrInvalidGrant) {
		t.Errorf("bad code: got %v, want ErrInvalidGrant", err)
	}
	if len(stub.Created()) != 0 {
		t.Errorf("calendars created = %v, want none", stub.Created())
	}
	if list, _ := store.List(ctx, userID); len(list) != 0 {
		t.Errorf("connections = %+v, want none", list)
	}
}

func TestService_CalendarRefreshesAnExpiredToken(t *testing.T) {
	svc, stub, store, userID := service(t)
	ctx := context.Background()
	if _, err := svc.Connect(ctx, userID, googlecalendartest.GoodCode); err != nil {
		t.Fatal(err)
	}
	before, _ := store.Tokens(ctx, userID, googlecalendar.Provider)

	target, err := svc.Calendar(ctx, userID)
	if err != nil || target.AccessToken != before.AccessToken || target.CalendarID != stub.Created()[0] || target.TimeZone != "UTC" || stub.Refreshes() != 0 {
		t.Fatalf("Calendar with a fresh token: err %v, refreshes %d", err, stub.Refreshes())
	}

	svc.Now = func() time.Time { return time.Now().Add(2 * time.Hour) }
	target, err = svc.Calendar(ctx, userID)
	access := target.AccessToken
	if err != nil {
		t.Fatalf("Calendar with an expired token: %v", err)
	}
	after, _ := store.Tokens(ctx, userID, googlecalendar.Provider)
	if stub.Refreshes() != 1 || access == before.AccessToken || after.AccessToken != access || after.RefreshToken != before.RefreshToken {
		t.Errorf("refresh: %d refreshes, new token returned %v and stored %v, refresh token kept %v",
			stub.Refreshes(), access != before.AccessToken, after.AccessToken == access, after.RefreshToken == before.RefreshToken)
	}
	if form := stub.Forms()[len(stub.Forms())-1]; form["grant_type"] != "refresh_token" || form["refresh_token"] != before.RefreshToken {
		t.Errorf("refresh request = grant %s", form["grant_type"])
	}
}

func TestService_CalendarRefusedRefreshNeedsReconnect(t *testing.T) {
	svc, stub, store, userID := service(t)
	ctx := context.Background()
	if _, err := svc.Connect(ctx, userID, googlecalendartest.GoodCode); err != nil {
		t.Fatal(err)
	}
	stub.RefuseRefresh(true)
	svc.Now = func() time.Time { return time.Now().Add(2 * time.Hour) }
	if _, err := svc.Calendar(ctx, userID); !errors.Is(err, googlecalendar.ErrNeedsReconnect) {
		t.Fatalf("refused refresh: got %v, want ErrNeedsReconnect", err)
	}
	conn, _ := store.Get(ctx, userID, googlecalendar.Provider)
	if conn.Status != "needs_reconnect" || conn.LastError == nil || *conn.LastError != googlecalendar.RefusedMessage {
		t.Errorf("connection = %+v", conn)
	}
	stub.RefuseRefresh(false)
	if _, err := svc.Calendar(ctx, userID); !errors.Is(err, googlecalendar.ErrNeedsReconnect) || stub.Refreshes() != 1 {
		t.Errorf("Calendar of a connection needing reconnect: got %v after %d refreshes, want ErrNeedsReconnect without trying", err, stub.Refreshes())
	}
}

func TestService_CalendarDeletedNeedsReconnect(t *testing.T) {
	svc, stub, store, userID := service(t)
	ctx := context.Background()
	if _, err := svc.Connect(ctx, userID, googlecalendartest.GoodCode); err != nil {
		t.Fatal(err)
	}
	stub.UserDeletes(stub.Created()[0])

	if _, err := svc.Calendar(ctx, userID); !errors.Is(err, googlecalendar.ErrNeedsReconnect) {
		t.Fatalf("deleted calendar: got %v, want ErrNeedsReconnect", err)
	}
	conn, _ := store.Get(ctx, userID, googlecalendar.Provider)
	if conn.Status != "needs_reconnect" || conn.LastError == nil || *conn.LastError != googlecalendar.CalendarDeletedMessage {
		t.Errorf("connection = %+v", conn)
	}
	if !strings.Contains(googlecalendar.CalendarDeletedMessage, "deleted") {
		t.Errorf("message %q does not say the calendar was deleted", googlecalendar.CalendarDeletedMessage)
	}
}

func TestService_DeleteCalendar(t *testing.T) {
	svc, stub, _, userID := service(t)
	ctx := context.Background()
	if _, err := svc.Connect(ctx, userID, googlecalendartest.GoodCode); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteCalendar(ctx, userID); err != nil {
		t.Fatalf("DeleteCalendar: %v", err)
	}
	if _, left := stub.Calendar(stub.Created()[0]); len(stub.Deleted()) != 1 || stub.Deleted()[0] != stub.Created()[0] || left {
		t.Errorf("deleted %v, calendar left %v", stub.Deleted(), left)
	}
	if err := svc.DeleteCalendar(ctx, userID); err != nil {
		t.Errorf("DeleteCalendar of a calendar already gone: %v", err)
	}
}
