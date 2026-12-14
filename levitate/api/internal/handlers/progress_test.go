package handlers_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// ADR 031 Task 11: per-movement e1RM trends, gated on the user's own typical
// error. A change figure only ever appears inside a fully described trend.

func TestProgress_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/progress", "", "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("GET /progress without token: got %d, want 401", resp.StatusCode)
	}
}

func TestProgress_InvalidUnit(t *testing.T) {
	srvURL, token, _ := setupRIRLogs(t)

	resp := doRequest(t, "GET", srvURL+"/levitate/v1/progress?unit=stone", token, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("GET /progress?unit=stone: got %d, want 400", resp.StatusCode)
	}
}

func TestProgress_EmptyHistoryIsEmptyArray(t *testing.T) {
	srvURL, token, _ := setupRIRLogs(t)

	var trends []map[string]any
	getJSON(t, srvURL+"/levitate/v1/progress", token, &trends)
	if trends == nil || len(trends) != 0 {
		t.Errorf("got %v, want []", trends)
	}
}

func TestProgress_TooFewSessionsIsNotEnoughDataWithoutAChangeFigure(t *testing.T) {
	srvURL, token, _ := setupRIRLogs(t)
	postE1RMLog(t, srvURL, token, `[{"movement_name":"Squat","set_number":1,"weight":100,"weight_unit":"kg","reps":5,"rir":2}]`)

	var trends []map[string]any
	getJSON(t, srvURL+"/levitate/v1/progress?unit=kg", token, &trends)
	if len(trends) != 1 {
		t.Fatalf("got %v, want one trend", trends)
	}
	trend := trends[0]["trend"].(map[string]any)
	if trend["classification"] != "not_enough_data" || trend["observations"] != float64(1) {
		t.Errorf("trend = %v, want not_enough_data from 1 observation", trend)
	}
	for _, key := range []string{"change", "typical_error", "slope_per_day", "band"} {
		if v, ok := trend[key]; !ok || v != nil {
			t.Errorf("%s = %v (present %v), want null", key, v, ok)
		}
	}
}

func TestProgress_WeeklyRiseIsConfirmedImproving(t *testing.T) {
	srvURL, token, pool := setupRIRLogs(t)
	ctx := context.Background()

	// Eight weekly sessions ending today; e1RM = load × (1 + 5/30), rising 6 lb a week.
	now := time.Now()
	for week := 0; week < 8; week++ {
		load := 120 + 6*float64(week)
		postE1RMLog(t, srvURL, token, fmt.Sprintf(
			`[{"movement_name":"Bench","set_number":1,"weight":%v,"weight_unit":"lb","reps":4,"rir":1}]`, load))
		if _, err := pool.Exec(ctx,
			`UPDATE workout_logs SET date = $1 WHERE id = (SELECT id FROM workout_logs ORDER BY created_at DESC LIMIT 1)`,
			now.Add(-time.Duration(7*(7-week))*24*time.Hour)); err != nil {
			t.Fatalf("backdate: %v", err)
		}
	}

	var trends []map[string]any
	getJSON(t, srvURL+"/levitate/v1/progress", token, &trends)
	if len(trends) != 1 || trends[0]["movement_name"] != "Bench" || trends[0]["side"] != "both" || trends[0]["unit"] != "lb" {
		t.Fatalf("got %v, want one Bench trend in lb", trends)
	}
	trend := trends[0]["trend"].(map[string]any)
	if trend["classification"] != "confirmed_improving" || trend["observations"] != float64(8) {
		t.Fatalf("trend = %v, want confirmed_improving from 8 observations", trend)
	}
	change, _ := trend["change"].(float64)
	if want := 42 * (1 + 5.0/30); change < want-1e-6 || change > want+1e-6 {
		t.Errorf("change = %v, want %v", change, want)
	}
	if span := trend["span_days"].(float64); span < 48.99 || span > 49.01 {
		t.Errorf("span_days = %v, want 49", span)
	}
	if band, _ := trend["band"].([]any); len(band) != 8 {
		t.Errorf("band = %v, want 8 points", trend["band"])
	}
	if _, ok := trend["typical_error"].(float64); !ok {
		t.Errorf("typical_error = %v, want a number", trend["typical_error"])
	}
}

func TestProgress_CountsQualifyingSetsInTheWindow(t *testing.T) {
	srvURL, token, pool := setupRIRLogs(t)
	ctx := context.Background()

	// Two qualifying sets and a warm-up today, plus one qualifying set backdated
	// outside the eight-week window.
	postE1RMLog(t, srvURL, token, `[{"movement_name":"Row","set_number":1,"weight":100,"weight_unit":"lb","reps":5,"rir":2}]`)
	if _, err := pool.Exec(ctx, `UPDATE workout_logs SET date = $1 WHERE id = (SELECT id FROM workout_logs ORDER BY created_at DESC LIMIT 1)`,
		time.Now().Add(-60*24*time.Hour)); err != nil {
		t.Fatalf("backdate: %v", err)
	}
	postE1RMLog(t, srvURL, token, `[
		{"movement_name":"Row","set_number":1,"weight":60,"weight_unit":"lb","reps":5,"rir":2,"set_type":"warmup"},
		{"movement_name":"Row","set_number":2,"weight":100,"weight_unit":"lb","reps":5,"rir":2},
		{"movement_name":"Row","set_number":3,"weight":105,"weight_unit":"lb","reps":5,"rir":1}]`)

	var trends []map[string]any
	getJSON(t, srvURL+"/levitate/v1/progress", token, &trends)
	if len(trends) != 1 {
		t.Fatalf("got %v, want one trend", trends)
	}
	if got := trends[0]["qualifying_sets"]; got != float64(2) {
		t.Errorf("qualifying_sets = %v, want 2", got)
	}
	if trend := trends[0]["trend"].(map[string]any); trend["observations"] != float64(1) {
		t.Errorf("observations = %v, want 1", trend["observations"])
	}
}
