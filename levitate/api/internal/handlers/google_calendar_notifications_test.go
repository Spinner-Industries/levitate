package handlers_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/integrations/googlecalendar"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

const notificationsPath = "/levitate/v1/integrations/google-calendar/notifications"

func notify(t *testing.T, url, channelID, token string) int {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, url+notificationsPath, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Goog-Channel-ID", channelID)
	req.Header.Set("X-Goog-Channel-Token", token)
	req.Header.Set("X-Goog-Resource-State", "exists")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

func TestGoogleCalendarNotifications(t *testing.T) {
	srv, stub, store := googleCalendarServer(t)
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	connectGoogleCalendar(t, srv, testutil.SignedToken(t, userID, testSecret))

	queue := db.NewGoogleCalendarSyncStore(pool)
	svc := googlecalendar.NewService(googlecalendar.NewClient(googlecalendar.Config{
		ClientID: "client-id", ClientSecret: "client-secret", BaseURL: stub.URL,
	}), store, queue)
	syncer := googlecalendar.NewSyncer(svc, queue, db.NewWorkoutStore(pool), db.NewScheduledWorkoutStore(pool), "")
	syncer.NotificationURL = srv + notificationsPath
	if err := syncer.Sync(ctx, userID); err != nil {
		t.Fatal(err)
	}
	channels := stub.Channels(stub.Created()[0])
	if len(channels) != 1 {
		t.Fatalf("channels = %v, want one", channels)
	}
	channel := channels[0]
	queued := func() bool {
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM google_calendar_sync_queue WHERE user_id=$1`, userID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n > 0
	}
	if _, err := pool.Exec(ctx, `DELETE FROM google_calendar_sync_queue WHERE user_id=$1`, userID); err != nil {
		t.Fatal(err)
	}

	// Google's own notification, with no session: accepted, and queued.
	if got := stub.Notify(t, channel); got != http.StatusOK {
		t.Errorf("Google's notification: got %d, want 200", got)
	}
	if !queued() {
		t.Errorf("a notification did not queue the user's sync")
	}

	if _, err := pool.Exec(ctx, `DELETE FROM google_calendar_sync_queue WHERE user_id=$1`, userID); err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		channel, token string
		want           int
	}{
		"unknown channel": {"lev-unknown", stub.ChannelToken(channel), http.StatusNotFound},
		"no headers":      {"", "", http.StatusNotFound},
		"forged token":    {channel, "guessed", http.StatusForbidden},
		"no token":        {channel, "", http.StatusForbidden},
	} {
		if got := notify(t, srv, tc.channel, tc.token); got != tc.want {
			t.Errorf("%s: got %d, want %d", name, got, tc.want)
		}
	}
	if queued() {
		t.Errorf("a refused notification queued a sync")
	}
}

func TestGoogleCalendarNotifications_NotAvailable(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	if got := notify(t, srv.URL, "lev-any", "x"); got != http.StatusNotFound {
		t.Errorf("notification with Google Calendar unconfigured: got %d, want 404", got)
	}
}
