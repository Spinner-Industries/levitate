package handlers_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/adaptive"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
)

// ADR 031 Task 20: GET /schedule-suggestion, from queued_workouts and
// workout_logs alone.

// scheduleWeeks queues the fixture's workout timesPerWeek times in each of the
// given past weeks (1 = last week) and logs it completed[i] times that week.
func (f *deloadFixture) scheduleWeeks(workoutID string, timesPerWeek int, weeksAgo []int, completed []int) {
	f.t.Helper()
	logs := db.NewWorkoutLogStore(f.pool)
	for i, w := range weeksAgo {
		if _, err := f.pool.Exec(f.ctx,
			`INSERT INTO queued_workouts (user_id, workout_id, workout_name, times_per_week, week_start)
			 VALUES ($1, $2, 'Legs', $3, (CURRENT_DATE - EXTRACT(DOW FROM CURRENT_DATE)::int)::date - 7 * $4)`,
			f.userID, workoutID, timesPerWeek, w); err != nil {
			f.t.Fatal(err)
		}
		for n := 0; n < completed[i]; n++ {
			log, err := logs.Create(f.ctx, &workoutID, f.userID, "youLead", 1800, nil, nil, db.Readiness{}, nil, nil, nil, nil)
			if err != nil {
				f.t.Fatal(err)
			}
			if _, err := f.pool.Exec(f.ctx,
				`UPDATE workout_logs SET date = ((CURRENT_DATE - EXTRACT(DOW FROM CURRENT_DATE)::int)::date - 7 * $1::int + 1 + $2::int)::timestamptz + interval '12 hours'
				 WHERE id = $3`, w, n%6, log.ID); err != nil {
				f.t.Fatal(err)
			}
		}
	}
}

func (f *deloadFixture) scheduleSuggestion(query string) adaptive.ScheduleEvaluation {
	f.t.Helper()
	resp := doRequest(f.t, "GET", f.url+"/schedule-suggestion"+query, f.token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		f.t.Fatalf("GET /schedule-suggestion%s: got %d, want 200", query, resp.StatusCode)
	}
	var ev adaptive.ScheduleEvaluation
	if err := json.NewDecoder(resp.Body).Decode(&ev); err != nil {
		f.t.Fatal(err)
	}
	return ev
}

func TestScheduleSuggestion_SuggestsBelowThreshold(t *testing.T) {
	f := newDeloadFixture(t)
	w := f.adaptiveWorkout(3)
	f.scheduleWeeks(w, 2, []int{1, 2, 3, 4}, []int{1, 2, 1, 1})

	ev := f.scheduleSuggestion("")
	if !ev.Suggest || ev.Scheduled != 8 || ev.Completed != 5 || ev.Message == nil || !ev.EnoughHistory {
		t.Fatalf("evaluation = %+v, want a suggestion from 5 of 8", ev)
	}
	if !strings.Contains(*ev.Message, "consistency") {
		t.Errorf("message %q does not frame this as protecting consistency", *ev.Message)
	}
	if ev.WindowEnd.Sub(ev.WindowStart) != 28*24*time.Hour {
		t.Errorf("window %v – %v, want 28 days", ev.WindowStart, ev.WindowEnd)
	}
}

func TestScheduleSuggestion_CapsExtraSessions(t *testing.T) {
	f := newDeloadFixture(t)
	w := f.adaptiveWorkout(3)
	// Five logs in a week scheduled twice count as two.
	f.scheduleWeeks(w, 2, []int{1, 2, 3, 4}, []int{5, 0, 0, 0})
	if ev := f.scheduleSuggestion(""); ev.Completed != 2 || !ev.Suggest {
		t.Errorf("evaluation = %+v, want 2 of 8 completed", ev)
	}
}

func TestScheduleSuggestion_NeedsTwentyEightDaysOfHistory(t *testing.T) {
	f := newDeloadFixture(t)
	w := f.adaptiveWorkout(3)
	f.scheduleWeeks(w, 2, []int{1, 2, 3}, []int{0, 0, 0})
	if ev := f.scheduleSuggestion(""); ev.Suggest || ev.EnoughHistory {
		t.Errorf("evaluation = %+v, want no suggestion with three weeks of history", ev)
	}
}

func TestScheduleSuggestion_SuppressedAfterThePrevious(t *testing.T) {
	f := newDeloadFixture(t)
	w := f.adaptiveWorkout(3)
	f.scheduleWeeks(w, 2, []int{1, 2, 3, 4}, []int{0, 0, 0, 0})

	recent := time.Now().Add(-29 * 24 * time.Hour).UTC().Format(time.RFC3339)
	if ev := f.scheduleSuggestion("?previous_at=" + url.QueryEscape(recent)); ev.Suggest || !ev.Suppressed || ev.NextEligibleAt == nil {
		t.Errorf("29 days after the previous: %+v, want suppressed", ev)
	}
	old := time.Now().Add(-30*24*time.Hour - time.Second).UTC().Format(time.RFC3339)
	if ev := f.scheduleSuggestion("?previous_at=" + url.QueryEscape(old)); !ev.Suggest {
		t.Errorf("30 days after the previous: %+v, want a suggestion", ev)
	}
}

func TestScheduleSuggestion_Errors(t *testing.T) {
	f := newDeloadFixture(t)
	resp := doRequest(t, "GET", f.url+"/schedule-suggestion?previous_at=yesterday", f.token, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("bad previous_at: got %d, want 400", resp.StatusCode)
	}
	resp = doRequest(t, "GET", f.url+"/schedule-suggestion", "", "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("no token: got %d, want 401", resp.StatusCode)
	}
	if ev := f.scheduleSuggestion(""); ev.Suggest || ev.Scheduled != 0 || ev.CompletionRate != nil {
		t.Errorf("no data: %+v, want nothing scheduled and no suggestion", ev)
	}
}
