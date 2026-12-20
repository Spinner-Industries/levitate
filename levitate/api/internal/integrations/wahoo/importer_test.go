package wahoo_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/integrations/wahoo"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

func TestSport(t *testing.T) {
	for typeID, want := range map[int]string{
		0: "cycling", 11: "cycling", 12: "cycling", 13: "cycling", 15: "cycling", 21: "cycling", 49: "cycling",
		61: "cycling", 64: "cycling", 68: "cycling",
		1: "running", 3: "running", 4: "running", 5: "running", 67: "running", 71: "running",
		6: "walking", 7: "walking", 8: "walking", 56: "walking",
		9:  "hiking",
		25: "swimming", 26: "swimming",
		22: "rowing", 39: "rowing",
		17: "other", 42: "other", 47: "other", 66: "other", 255: "other", 9999: "other",
	} {
		if got := wahoo.Sport(typeID); got != want {
			t.Errorf("Sport(%d) = %q, want %q", typeID, got, want)
		}
	}
}

func TestImported(t *testing.T) {
	var ev wahoo.Event
	if err := json.Unmarshal([]byte(`{
		"event_type": "workout_summary", "webhook_token": "hook-secret", "user": {"id": 6060},
		"workout_summary": {
			"id": 900, "ascent_accum": "310.4", "distance_accum": "25000.5", "duration_active_accum": "3600.0",
			"duration_total_accum": "4000.7", "duration_paused_accum": "400.0", "heart_rate_avg": "140.0",
			"power_avg": "200.0", "calories_accum": "800.0", "time_zone": "America/Los_Angeles",
			"file": {"url": "https://cdn.wahooligan.com/x.fit"},
			"workout": {"id": 12345, "name": "Evening Ride", "workout_type_id": 15, "starts": "2026-12-02T03:30:00.000Z", "minutes": 67}
		}
	}`), &ev); err != nil {
		t.Fatal(err)
	}
	in, ok := ev.WorkoutSummary.Imported(nil)
	if !ok {
		t.Fatalf("Imported: not ok")
	}
	// 03:30 UTC on the 2nd is the evening of the 1st in Los Angeles.
	if in.Source != "wahoo" || in.ExternalID != "12345" || in.ExternalURL != nil || in.Sport != "cycling" || in.Name != "Evening Ride" ||
		!in.StartedAt.Equal(time.Date(2026, 12, 2, 3, 30, 0, 0, time.UTC)) || in.LocalDate != "2026-12-01" ||
		*in.DurationSeconds != 4001 || *in.MovingSeconds != 3600 || *in.DistanceMeters != 25000.5 || *in.ElevationGainMeters != 310.4 {
		t.Errorf("Imported() = %+v", in)
	}

	// Numbers as numbers, no name, no time zone, nothing measured.
	bare := wahoo.Summary{TimeZone: ""}
	if err := json.Unmarshal([]byte(`{"duration_total_accum": 1800, "distance_accum": null}`), &bare); err != nil {
		t.Fatal(err)
	}
	w := wahoo.Workout{ID: 7, WorkoutTypeID: 66, Starts: time.Date(2026, 12, 2, 23, 0, 0, 0, time.UTC)}
	got, ok := bare.Imported(&w)
	if !ok || got.Name != "Wahoo ride" || got.Sport != "other" || got.LocalDate != "2026-12-02" || *got.DurationSeconds != 1800 ||
		got.MovingSeconds != nil || got.DistanceMeters != nil || got.ElevationGainMeters != nil {
		t.Errorf("Imported() of a bare summary = %+v", got)
	}

	// A summary without its workout cannot be placed.
	if _, ok := (wahoo.Summary{}).Imported(nil); ok {
		t.Errorf("Imported() of a summary without a workout is ok")
	}
}

// workoutsStub stands in for Wahoo's workouts API: the user's workouts,
// newest first, paged, and each one's summary.
type workoutsStub struct {
	mu       sync.Mutex
	workouts []map[string]any
	// noSummary are workouts Wahoo has no summary for yet (404).
	noSummary map[int]bool
	pages     []string
	summaries []string
	tokens    []string
}

func (s *workoutsStub) server(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		s.mu.Lock()
		defer s.mu.Unlock()
		s.tokens = append(s.tokens, r.Header.Get("Authorization"))
		if r.URL.Path == "/v1/workouts" {
			page := r.Form.Get("page")
			s.pages = append(s.pages, page)
			n, _ := strconv.Atoi(page)
			perPage, _ := strconv.Atoi(r.Form.Get("per_page"))
			out := []map[string]any{}
			for i := (n - 1) * perPage; i < n*perPage && i < len(s.workouts); i++ {
				out = append(out, s.workouts[i])
			}
			json.NewEncoder(w).Encode(map[string]any{"workouts": out, "total": len(s.workouts), "page": n, "per_page": perPage})
			return
		}
		rest, ok := strings.CutPrefix(r.URL.Path, "/v1/workouts/")
		id, ok2 := strings.CutSuffix(rest, "/workout_summary")
		n, err := strconv.Atoi(id)
		if !ok || !ok2 || err != nil || s.noSummary[n] {
			http.NotFound(w, r)
			return
		}
		s.summaries = append(s.summaries, id)
		json.NewEncoder(w).Encode(map[string]any{
			"id": n * 10, "distance_accum": "20000.0", "duration_total_accum": "3600.0", "duration_active_accum": "3500.0",
			"ascent_accum": "100.0", "time_zone": "Europe/London",
		})
	}))
	t.Cleanup(srv.Close)
	return srv
}

func wahooWorkout(id, daysAgo int) map[string]any {
	return map[string]any{
		"id": id, "name": "Ride " + strconv.Itoa(id), "workout_type_id": 0,
		"starts": time.Now().AddDate(0, 0, -daysAgo).UTC().Format(time.RFC3339), "minutes": 60,
	}
}

func TestBackfill_Last90DaysPaged(t *testing.T) {
	store, userID := connected(t, time.Hour)
	pool := testutil.Connect(t)
	activities := db.NewActivityStore(pool)

	s := &workoutsStub{noSummary: map[int]bool{103: true}}
	for i, days := range []int{1, 5, 20, 40, 89, 91, 120} {
		s.workouts = append(s.workouts, wahooWorkout(100+i, days))
	}
	c := wahoo.NewClient(s.server(t).URL, "client-1", "secret-1")
	im := wahoo.NewImporter(c, store, activities)
	im.PerPage = 2

	if err := im.Backfill(context.Background(), userID); err != nil {
		t.Fatalf("Backfill: %v", err)
	}
	got, _ := activities.List(context.Background(), userID, db.ActivityFilter{Limit: 50})
	// 100–104 are within 90 days; 103 has no summary yet and is skipped.
	if len(got) != 4 {
		t.Fatalf("imported %d activities, want the 4 summarised ones from the last 90 days", len(got))
	}
	for _, a := range got {
		if a.Source != "wahoo" || a.ExternalID == nil || a.Sport != "cycling" || a.DistanceMeters == nil || *a.DistanceMeters != 20000 {
			t.Errorf("imported %+v", a)
		}
	}
	s.mu.Lock()
	pages, summaries, token := s.pages, s.summaries, s.tokens[0]
	s.mu.Unlock()
	// Page 3 reached past 90 days, so no page 4 was read, and nothing older
	// was fetched.
	if strings.Join(pages, ",") != "1,2,3" {
		t.Errorf("pages read = %v, want 1,2,3", pages)
	}
	if strings.Join(summaries, ",") != "100,101,102,104" {
		t.Errorf("summaries fetched = %v", summaries)
	}
	if token != "Bearer access-old" {
		t.Errorf("requests did not carry the connection's access token")
	}
	connections, _ := store.List(context.Background(), userID)
	if connections[0].LastSyncAt == nil {
		t.Errorf("backfill did not record a sync")
	}
}

func TestBackfill_PausesAtTheRateLimit(t *testing.T) {
	store, userID := connected(t, 3*time.Hour)
	pool := testutil.Connect(t)
	activities := db.NewActivityStore(pool)

	s := &workoutsStub{}
	for i := range 6 {
		s.workouts = append(s.workouts, wahooWorkout(200+i, i+1))
	}
	c := wahoo.NewClient(s.server(t).URL, "client-1", "secret-1")
	clock := &fakeClock{now: time.Now()}
	c.Now, c.Sleep = clock.Now, clock.Sleep
	c.Limits = []wahoo.Limit{{Window: 5 * time.Minute, Max: 4}, {Window: 24 * time.Hour, Max: 250}}
	im := wahoo.NewImporter(c, store, activities)
	im.PerPage = 10

	if err := im.Backfill(context.Background(), userID); err != nil {
		t.Fatalf("Backfill: %v", err)
	}
	// One page and six summaries: seven requests, four to a window.
	if got, _ := activities.List(context.Background(), userID, db.ActivityFilter{Limit: 50}); len(got) != 6 {
		t.Errorf("imported %d, want all 6: a rate limit pauses the import, it does not end it", len(got))
	}
	clock.mu.Lock()
	defer clock.mu.Unlock()
	if len(clock.sleeps) != 1 || clock.sleeps[0] != 5*time.Minute {
		t.Errorf("sleeps = %v, want one 5-minute pause", clock.sleeps)
	}
}

func summaryEvent(userID int64, workoutID int, token string) wahoo.Event {
	var ev wahoo.Event
	raw, _ := json.Marshal(map[string]any{
		"event_type": "workout_summary", "webhook_token": token, "user": map[string]any{"id": userID},
		"workout_summary": map[string]any{
			"id": workoutID * 10, "distance_accum": "30000.0", "duration_total_accum": "5400.0", "duration_active_accum": "5000.0",
			"ascent_accum": "250.0", "time_zone": "UTC",
			"workout": map[string]any{"id": workoutID, "name": "Long Ride", "workout_type_id": 15,
				"starts": time.Now().Add(-2 * time.Hour).UTC().Format(time.RFC3339)},
		},
	})
	json.Unmarshal(raw, &ev)
	return ev
}

func TestHandleEvent(t *testing.T) {
	store, userID := connected(t, time.Hour)
	pool := testutil.Connect(t)
	activities := db.NewActivityStore(pool)
	// The webhook carries the summary, so nothing is asked of Wahoo.
	c := wahoo.NewClient("http://127.0.0.1:1", "client-1", "secret-1")
	im := wahoo.NewImporter(c, store, activities)
	ctx := context.Background()

	// The same summary twice (Wahoo retries and duplicates) is one activity.
	for range 2 {
		if err := im.HandleEvent(ctx, summaryEvent(6060, 777, "t")); err != nil {
			t.Fatalf("HandleEvent: %v", err)
		}
	}
	got, _ := activities.List(ctx, userID, db.ActivityFilter{Limit: 50})
	if len(got) != 1 || got[0].Source != "wahoo" || *got[0].ExternalID != "777" || got[0].Name != "Long Ride" || *got[0].DurationSeconds != 5400 {
		t.Fatalf("activities = %+v, want the one ride", got)
	}
	if connections, _ := store.List(ctx, userID); connections[0].LastSyncAt == nil {
		t.Errorf("event did not record a sync")
	}

	// Deleted in Levitate: tombstoned, and not imported again.
	if err := activities.Delete(ctx, got[0].ID, userID); err != nil {
		t.Fatal(err)
	}
	if err := im.HandleEvent(ctx, summaryEvent(6060, 777, "t")); err != nil {
		t.Fatalf("HandleEvent of a tombstoned workout: %v", err)
	}
	if got, _ := activities.List(ctx, userID, db.ActivityFilter{Limit: 50}); len(got) != 0 {
		t.Errorf("a workout deleted in Levitate came back: %+v", got)
	}

	// A Wahoo user no one is connected as is dropped.
	if err := im.HandleEvent(ctx, summaryEvent(9999, 778, "t")); err != nil {
		t.Errorf("HandleEvent for an unknown user: %v", err)
	}
	// Another event type is ignored.
	other := summaryEvent(6060, 779, "t")
	other.EventType = "something_else"
	if err := im.HandleEvent(ctx, other); err != nil {
		t.Errorf("HandleEvent of another event type: %v", err)
	}
	if got, _ := activities.List(ctx, userID, db.ActivityFilter{Limit: 50}); len(got) != 0 {
		t.Errorf("activities = %+v, want none", got)
	}
}
