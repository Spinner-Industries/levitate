package strava_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/integrations/strava"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

func TestSport(t *testing.T) {
	for sportType, want := range map[string]string{
		"Ride": "cycling", "GravelRide": "cycling", "MountainBikeRide": "cycling", "VirtualRide": "cycling",
		"EBikeRide": "cycling", "EMountainBikeRide": "cycling", "Velomobile": "cycling", "Handcycle": "cycling",
		"Run": "running", "TrailRun": "running", "VirtualRun": "running",
		"Swim":   "swimming",
		"Rowing": "rowing", "VirtualRow": "rowing", "Kayaking": "rowing",
		"RockClimbing": "climbing",
		"Yoga":         "yoga", "Pilates": "pilates",
		"WeightTraining": "weightlifting", "Crossfit": "crossfit",
		"AlpineSki": "skiing", "NordicSki": "skiing", "Snowboard": "snowboarding",
		"Surfing": "surfing", "Golf": "golf", "Tennis": "tennis", "Soccer": "soccer",
		"Walk": "other", "Hike": "other", "Elliptical": "other", "SomethingNew": "other", "": "other",
	} {
		if got := strava.Sport(sportType); got != want {
			t.Errorf("Sport(%q) = %q, want %q", sportType, got, want)
		}
	}
}

func TestActivityImported(t *testing.T) {
	a := strava.Activity{
		ID: 12345, Name: "Lunch Ride", SportType: "GravelRide", Type: "Ride",
		StartDate: time.Date(2026, 12, 1, 23, 30, 0, 0, time.UTC), StartDateLocal: "2026-12-01T15:30:00Z",
		ElapsedTime: 4000, MovingTime: 3600, Distance: 25000.5, TotalElevationGain: 310,
	}
	in := a.Imported()
	if in.Source != "strava" || in.ExternalID != "12345" || in.ExternalURL == nil || *in.ExternalURL != "https://www.strava.com/activities/12345" ||
		in.Sport != "cycling" || in.Name != "Lunch Ride" || !in.StartedAt.Equal(a.StartDate) || in.LocalDate != "2026-12-01" ||
		*in.DurationSeconds != 4000 || *in.MovingSeconds != 3600 || *in.DistanceMeters != 25000.5 || *in.ElevationGainMeters != 310 {
		t.Errorf("Imported() = %+v", in)
	}

	// An activity without a sport_type (an old upload) falls back to its
	// type; one with no distance stores none, and one with no name gets one.
	yoga := strava.Activity{ID: 7, Type: "Yoga", StartDate: a.StartDate, StartDateLocal: "2026-12-02T08:00:00Z", ElapsedTime: 1800}.Imported()
	if yoga.Sport != "yoga" || yoga.DistanceMeters != nil || yoga.ElevationGainMeters != nil || yoga.Name == "" || yoga.LocalDate != "2026-12-02" {
		t.Errorf("Imported() of a bare yoga session = %+v", yoga)
	}
}

// apiStub stands in for Strava's REST API: the athlete's activities, newest
// first, paged; one activity by id; and the webhook subscription.
type apiStub struct {
	mu         sync.Mutex
	activities []map[string]any
	// nearLimitOnPage answers that page with a usage near the 15-minute
	// read limit.
	nearLimitOnPage int
	// tooManyOnce answers the first request for that page 429.
	tooManyOnce int
	pages       []string
	tokens      []string
	subs        []map[string]any
	subForms    []url.Values
}

func (s *apiStub) server(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		s.mu.Lock()
		defer s.mu.Unlock()
		s.tokens = append(s.tokens, r.Header.Get("Authorization"))
		switch {
		case r.URL.Path == "/api/v3/athlete/activities":
			page := r.Form.Get("page")
			s.pages = append(s.pages, page)
			n, _ := strconv.Atoi(page)
			if n == s.tooManyOnce {
				s.tooManyOnce = 0
				w.Header().Set("X-ReadRateLimit-Limit", "100,1000")
				w.Header().Set("X-ReadRateLimit-Usage", "100,300")
				w.WriteHeader(http.StatusTooManyRequests)
				return
			}
			w.Header().Set("X-ReadRateLimit-Limit", "100,1000")
			if n == s.nearLimitOnPage {
				w.Header().Set("X-ReadRateLimit-Usage", "95,300")
			} else {
				w.Header().Set("X-ReadRateLimit-Usage", "5,300")
			}
			perPage, _ := strconv.Atoi(r.Form.Get("per_page"))
			start := (n - 1) * perPage
			out := []map[string]any{}
			for i := start; i < start+perPage && i < len(s.activities); i++ {
				out = append(out, s.activities[i])
			}
			json.NewEncoder(w).Encode(out)
		case r.URL.Path == "/api/v3/push_subscriptions" && r.Method == http.MethodPost:
			s.subForms = append(s.subForms, r.PostForm)
			sub := map[string]any{"id": 55, "callback_url": r.PostForm.Get("callback_url")}
			s.subs = append(s.subs, sub)
			json.NewEncoder(w).Encode(map[string]any{"id": 55})
		case r.URL.Path == "/api/v3/push_subscriptions" && r.Method == http.MethodGet:
			s.subForms = append(s.subForms, r.Form)
			json.NewEncoder(w).Encode(s.subs)
		case r.URL.Path == "/api/v3/push_subscriptions/55" && r.Method == http.MethodDelete:
			s.subForms = append(s.subForms, r.Form)
			s.subs = nil
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func stravaActivity(id int, daysAgo int) map[string]any {
	start := time.Now().AddDate(0, 0, -daysAgo).UTC()
	return map[string]any{
		"id": id, "name": "Ride " + strconv.Itoa(id), "sport_type": "Ride", "type": "Ride",
		"start_date": start.Format(time.RFC3339), "start_date_local": start.Format("2006-01-02T15:04:05Z"),
		"elapsed_time": 3600, "moving_time": 3500, "distance": 20000.0, "total_elevation_gain": 100.0,
		"athlete": map[string]any{"id": 4242},
	}
}

func TestBackfill_Last90DaysNewestFirstPausingNearTheLimit(t *testing.T) {
	store, userID := connected(t, time.Hour)
	pool := testutil.Connect(t)
	activities := db.NewActivityStore(pool)

	s := &apiStub{nearLimitOnPage: 1, tooManyOnce: 2}
	for i, days := range []int{1, 5, 20, 40, 89, 91, 120} {
		s.activities = append(s.activities, stravaActivity(100+i, days))
	}
	c := strava.NewClient(s.server(t).URL, "client-1", "secret-1")
	var mu sync.Mutex
	var pauses []time.Duration
	c.Sleep = func(_ context.Context, d time.Duration) error {
		mu.Lock()
		defer mu.Unlock()
		pauses = append(pauses, d)
		return nil
	}
	im := strava.NewImporter(c, store, activities)
	im.PerPage = 2

	if err := im.Backfill(context.Background(), userID); err != nil {
		t.Fatalf("Backfill: %v", err)
	}
	got, _ := activities.List(context.Background(), userID, db.ActivityFilter{Limit: 50})
	if len(got) != 5 {
		t.Fatalf("imported %d activities, want the 5 from the last 90 days", len(got))
	}
	for _, a := range got {
		if a.Source != "strava" || a.ExternalID == nil {
			t.Errorf("imported %+v", a)
		}
	}
	s.mu.Lock()
	pages := s.pages
	sawToken := s.tokens[0] == "Bearer access-old"
	s.mu.Unlock()
	// Page 2 was refused once (429) and asked again; page 3 reached past 90
	// days, so no page 4 was read.
	if want := []string{"1", "2", "2", "3"}; len(pages) != len(want) || pages[0] != "1" || pages[len(pages)-1] != "3" {
		t.Errorf("pages read = %v, want %v", pages, want)
	}
	if !sawToken {
		t.Errorf("requests did not carry the connection's access token")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(pauses) < 2 {
		t.Fatalf("pauses = %v, want one near the limit and one after the 429", pauses)
	}
	for _, p := range pauses {
		if p <= 0 || p > 15*time.Minute {
			t.Errorf("pause %v, want up to the end of the 15-minute window", p)
		}
	}
	connections, _ := store.List(context.Background(), userID)
	if connections[0].LastSyncAt == nil {
		t.Errorf("backfill did not record a sync")
	}
}

func TestSubscriptions(t *testing.T) {
	s := &apiStub{}
	c := strava.NewClient(s.server(t).URL, "client-1", "secret-1")
	ctx := context.Background()

	id, err := c.CreateSubscription(ctx, "https://levitate.test/api/integrations/strava/webhook", "verify-me")
	if err != nil || id != 55 {
		t.Fatalf("CreateSubscription = %d, %v", id, err)
	}
	subs, err := c.Subscriptions(ctx)
	if err != nil || len(subs) != 1 || subs[0].ID != 55 || subs[0].CallbackURL != "https://levitate.test/api/integrations/strava/webhook" {
		t.Fatalf("Subscriptions = %+v, %v", subs, err)
	}
	if err := c.DeleteSubscription(ctx, 55); err != nil {
		t.Fatalf("DeleteSubscription: %v", err)
	}
	if subs, _ := c.Subscriptions(ctx); len(subs) != 0 {
		t.Errorf("subscription left after delete: %+v", subs)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	create := s.subForms[0]
	if create.Get("client_id") != "client-1" || create.Get("client_secret") != "secret-1" || create.Get("verify_token") != "verify-me" {
		t.Errorf("create form = %v", create)
	}
	for _, f := range s.subForms[1:] {
		if f.Get("client_id") != "client-1" || f.Get("client_secret") != "secret-1" {
			t.Errorf("request without the client credentials: %v", f)
		}
	}
}

func TestListActivities_PausesNearTheLimit(t *testing.T) {
	s := &apiStub{nearLimitOnPage: 1}
	for i := range 3 {
		s.activities = append(s.activities, stravaActivity(200+i, i))
	}
	c := strava.NewClient(s.server(t).URL, "client-1", "secret-1")
	var pauses []time.Duration
	c.Sleep = func(_ context.Context, d time.Duration) error {
		pauses = append(pauses, d)
		return nil
	}
	ctx := context.Background()
	first, err := c.ListActivities(ctx, "token", time.Now(), 1, 2)
	if err != nil || len(first) != 2 || first[0].ID != 200 {
		t.Fatalf("page 1 = %+v, %v", first, err)
	}
	if len(pauses) != 0 {
		t.Fatalf("paused before any usage was reported: %v", pauses)
	}
	second, err := c.ListActivities(ctx, "token", time.Now(), 2, 2)
	if err != nil || len(second) != 1 {
		t.Fatalf("page 2 = %+v, %v", second, err)
	}
	if len(pauses) != 1 || pauses[0] <= 0 || pauses[0] > 15*time.Minute {
		t.Errorf("pauses = %v, want one until the 15-minute window resets", pauses)
	}

	// A 429 is waited out and asked again, not failed.
	s.mu.Lock()
	s.tooManyOnce = 1
	s.mu.Unlock()
	if again, err := c.ListActivities(ctx, "token", time.Now(), 1, 2); err != nil || len(again) != 2 {
		t.Errorf("after a 429: %+v, %v; want the page", again, err)
	}
}

func TestGetActivity_NotFound(t *testing.T) {
	s := &apiStub{}
	c := strava.NewClient(s.server(t).URL, "client-1", "secret-1")
	if _, err := c.GetActivity(context.Background(), "token", 404); !errors.Is(err, strava.ErrNotFound) {
		t.Errorf("GetActivity of a missing activity: got %v, want ErrNotFound", err)
	}
}
