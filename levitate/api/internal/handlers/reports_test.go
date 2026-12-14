package handlers_test

import (
	"context"
	"encoding/csv"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// ADR 047: GET /reports/history.

func TestReports_History_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/reports/history", "", "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("GET /reports/history without token: got %d, want 401", resp.StatusCode)
	}
}

func TestReports_History_CountsOnlyTheCallersLogs(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "set_logs", "workout_logs", "users")
	ctx := context.Background()
	userID, otherID := testutil.User(t, pool), testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	for owner, sets := range map[string]int{userID: 2, otherID: 5} {
		var logID string
		if err := pool.QueryRow(ctx,
			`INSERT INTO workout_logs (created_by, date, duration_seconds) VALUES ($1, '2026-10-07T12:00:00Z', 600) RETURNING id`,
			owner).Scan(&logID); err != nil {
			t.Fatalf("log: %v", err)
		}
		for i := range sets {
			if _, err := pool.Exec(ctx,
				`INSERT INTO set_logs (workout_log_id, movement_name, set_number, weight, weight_unit, reps) VALUES ($1, 'Bench', $2, 100, 'lb', 5)`,
				logID, i+1); err != nil {
				t.Fatalf("set: %v", err)
			}
		}
	}

	var report struct {
		From, To, Bucket, Dimension, TZ string
		Buckets                         []map[string]string `json:"buckets"`
		Series                          []struct {
			Key    string           `json:"key"`
			Values []map[string]any `json:"values"`
		} `json:"series"`
		Summary map[string]any `json:"summary"`
	}
	getJSON(t, srv.URL+"/levitate/v1/reports/history?from=2026-10-05&to=2026-10-18&dimension=exercise&tz=America/New_York&unit=kg", token, &report)
	if report.From != "2026-10-05" || report.To != "2026-10-18" || report.Dimension != "exercise" || report.TZ != "America/New_York" {
		t.Errorf("echoed params = %+v", report)
	}
	if len(report.Buckets) != 2 || len(report.Series) != 1 || report.Series[0].Key != "name:bench" {
		t.Fatalf("buckets = %v, series = %+v; want 2 weeks and one bench series", report.Buckets, report.Series)
	}
	if got := report.Series[0].Values[0]["sets"]; got != float64(2) {
		t.Errorf("bench sets = %v, want 2 (another user's 5 never counted)", got)
	}
	if report.Summary["sessions"] != float64(1) || report.Summary["sets"] != float64(2) || report.Summary["volume"] != 453.6 {
		t.Errorf("summary = %v, want 1 session, 2 sets, 453.6 kg", report.Summary)
	}
}

func TestReports_History_InvalidParams(t *testing.T) {
	srvURL, token, _ := setupRIRLogs(t)

	for _, query := range []string{
		"tz=Not/A_Zone",
		"bucket=year",
		"dimension=muscle",
		"week_start=friday",
		"unit=stone",
		"from=10/05/2026",
		"to=tomorrow",
		"from=2024-01-01&to=2026-10-01",
		"from=2025-01-01&to=2026-10-01&bucket=day",
	} {
		resp := doRequest(t, "GET", srvURL+"/levitate/v1/reports/history?"+query, token, "")
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("GET /reports/history?%s: got %d, want 400", query, resp.StatusCode)
		}
	}
}

// ─── CSV exports ──────────────────────────────────────────────────────────────

func TestReports_CSV_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	for _, path := range []string{"/reports/history.csv", "/reports/sets.csv"} {
		resp := doRequest(t, "GET", srv.URL+"/levitate/v1"+path, "", "")
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("GET %s without token: got %d, want 401", path, resp.StatusCode)
		}
	}
}

func TestReports_CSV_InvalidParams(t *testing.T) {
	srvURL, token, _ := setupRIRLogs(t)

	for _, query := range []string{
		"history.csv?tz=Not/A_Zone",
		"history.csv?dimension=muscle",
		"history.csv?from=10/05/2026",
		"sets.csv?tz=Not/A_Zone",
		"sets.csv?unit=stone",
		"sets.csv?from=2024-01-01&to=2026-10-01",
	} {
		resp := doRequest(t, "GET", srvURL+"/levitate/v1/reports/"+query, token, "")
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("GET /reports/%s: got %d, want 400", query, resp.StatusCode)
		}
	}
}

// getCSV fetches url, checks the CSV headers and filename, and returns the
// raw body and its parsed records.
func getCSV(t *testing.T, url, token, filename string) (string, [][]string) {
	t.Helper()
	resp := doRequest(t, "GET", url, token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET %s: got %d, want 200", url, resp.StatusCode)
	}
	if got := resp.Header.Get("Content-Type"); got != "text/csv; charset=utf-8" {
		t.Errorf("Content-Type = %q", got)
	}
	if got, want := resp.Header.Get("Content-Disposition"), `attachment; filename="`+filename+`"`; got != want {
		t.Errorf("Content-Disposition = %q, want %q", got, want)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	records, err := csv.NewReader(strings.NewReader(string(body))).ReadAll()
	if err != nil {
		t.Fatalf("parse csv: %v\n%s", err, body)
	}
	return string(body), records
}

// csvRows keys each data row by the header's column names.
func csvRows(records [][]string) []map[string]string {
	var out []map[string]string
	for _, rec := range records[1:] {
		row := map[string]string{}
		for i, col := range records[0] {
			row[col] = rec[i]
		}
		out = append(out, row)
	}
	return out
}

type csvFixture struct {
	srvURL, token, userID string
	pool                  *pgxpool.Pool
}

func newCSVFixture(t *testing.T) csvFixture {
	t.Helper()
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "set_logs", "workout_logs", "workout_exercises", "workouts", "users")
	userID := testutil.User(t, pool)
	return csvFixture{srv.URL, testutil.SignedToken(t, userID, testSecret), userID, pool}
}

func (f csvFixture) id(t *testing.T, sql string, args ...any) string {
	t.Helper()
	var id string
	if err := f.pool.QueryRow(context.Background(), sql, args...).Scan(&id); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return id
}

func TestReports_HistoryCSV_FlattensSeriesAndTotals(t *testing.T) {
	f := newCSVFixture(t)
	for _, set := range []struct{ at, name, unit string }{
		{"2026-10-06T12:00:00Z", "Squat", "kg"},
		{"2026-10-13T12:00:00Z", "Squat", "lb"},
		{"2026-10-13T12:00:00Z", "Row", "lb"},
	} {
		logID := f.id(t, `INSERT INTO workout_logs (created_by, date) VALUES ($1, $2) RETURNING id`, f.userID, set.at)
		f.id(t, `INSERT INTO set_logs (workout_log_id, movement_name, set_number, weight, weight_unit, reps)
		         VALUES ($1, $2, 1, 100, $3, 5) RETURNING id`, logID, set.name, set.unit)
	}

	_, records := getCSV(t, f.srvURL+"/levitate/v1/reports/history.csv?from=2026-10-05&to=2026-10-18&dimension=exercise&unit=kg",
		f.token, "levitate-report-2026-10-05-2026-10-18.csv")
	want := []string{"bucket_start", "bucket_end", "series_key", "series_name", "sessions", "sets", "reps",
		"volume_kg", "duration_seconds", "distance_m", "distinct"}
	if strings.Join(records[0], ",") != strings.Join(want, ",") {
		t.Fatalf("header = %v, want %v", records[0], want)
	}
	got := map[string]map[string]string{}
	for _, row := range csvRows(records) {
		got[row["series_key"]+"@"+row["bucket_start"]] = row
	}
	if len(got) != 6 {
		t.Fatalf("rows = %v, want 2 buckets × (2 series + __total__)", got)
	}
	if r := got["name:squat@2026-10-05"]; r["volume_kg"] != "500" || r["bucket_end"] != "2026-10-11" || r["distinct"] != "" {
		t.Errorf("squat week 1 = %v, want 500 kg", r)
	}
	if r := got["name:squat@2026-10-12"]; r["volume_kg"] != "226.8" {
		t.Errorf("squat week 2 = %v, want 500 lb as 226.8 kg", r)
	}
	if r := got["name:row@2026-10-05"]; r["sets"] != "0" {
		t.Errorf("row week 1 = %v, want an empty bucket", r)
	}
	if r := got["__total__@2026-10-12"]; r["series_name"] != "Total" || r["sessions"] != "2" || r["sets"] != "2" || r["distinct"] != "2" {
		t.Errorf("total week 2 = %v", r)
	}
}

func TestReports_SetsCSV_ExportsEverySet(t *testing.T) {
	f := newCSVFixture(t)
	ctx := context.Background()
	suffix := uuid.NewString()[:8]
	movement := f.id(t, `INSERT INTO movements (name) VALUES ($1) RETURNING id`, "Dip "+suffix)
	exercise := f.id(t, `INSERT INTO exercises (name, movement_id) VALUES ($1, $2) RETURNING id`, "Ring Dip "+suffix, movement)
	gym := f.id(t, `INSERT INTO gyms (name, catalog_status) VALUES ($1, 'approved') RETURNING id`, "CSV Gym "+suffix)
	var muscles []string
	for _, group := range []string{"Chest " + suffix, "Arms " + suffix} {
		muscle := f.id(t, `INSERT INTO muscles (name, muscle_group, body_region) VALUES ($1, $2, 'chest') RETURNING id`, "CSV "+group, group)
		muscles = append(muscles, muscle)
		f.id(t, `INSERT INTO movement_muscles (movement_id, muscle_id, is_primary) VALUES ($1, $2, true) RETURNING muscle_id`, movement, muscle)
	}
	t.Cleanup(func() {
		f.pool.Exec(ctx, `DELETE FROM exercises WHERE id = $1`, exercise)
		f.pool.Exec(ctx, `DELETE FROM movements WHERE id = $1`, movement)
		f.pool.Exec(ctx, `DELETE FROM muscles WHERE id = ANY($1)`, muscles)
		f.pool.Exec(ctx, `DELETE FROM gyms WHERE id = $1`, gym)
	})
	workout := f.id(t, `INSERT INTO workouts (name, created_by) VALUES ('Push', $1) RETURNING id`, f.userID)

	// 03:30 UTC on Oct 8 is still Oct 7 in Los Angeles.
	planned := f.id(t, `INSERT INTO workout_logs (created_by, date, workout_id, gym_id, notes)
	                    VALUES ($1, '2026-10-08T03:30:00Z', $2, $3, $4) RETURNING id`,
		f.userID, workout, gym, "Felt strong, mostly\nshoulder tight")
	f.id(t, `INSERT INTO set_logs (workout_log_id, movement_name, set_number, chosen_exercise_id, weight, weight_unit, reps, rir, set_type,
	                               weight_right, reps_right, rir_right)
	         VALUES ($1, '', 1, $2, 20, 'kg', 8, 2, 'working', 20, 7, 1) RETURNING id`, planned, exercise)
	freeForm := f.id(t, `INSERT INTO workout_logs (created_by, date) VALUES ($1, '2026-10-09T18:00:00Z') RETURNING id`, f.userID)
	f.id(t, `INSERT INTO set_logs (workout_log_id, movement_name, set_number, weight, weight_unit, reps, distance, distance_unit, termination_reason)
	         VALUES ($1, 'Farmer Carry', 1, 100, 'lb', 1, 0.5, 'km', 'out_of_time') RETURNING id`, freeForm)
	other := testutil.User(t, f.pool)
	otherLog := f.id(t, `INSERT INTO workout_logs (created_by, date) VALUES ($1, '2026-10-09T18:00:00Z') RETURNING id`, other)
	f.id(t, `INSERT INTO set_logs (workout_log_id, movement_name, set_number) VALUES ($1, 'Not mine', 1) RETURNING id`, otherLog)

	body, records := getCSV(t, f.srvURL+"/levitate/v1/reports/sets.csv?from=2026-10-05&to=2026-10-11&tz=America/Los_Angeles&unit=lb",
		f.token, "levitate-sets-2026-10-05-2026-10-11.csv")
	if !strings.Contains(body, `"Felt strong, mostly`+"\n"+`shoulder tight"`) {
		t.Errorf("note with a comma and a newline is not one quoted field:\n%s", body)
	}
	want := "date,time,workout,exercise,movement,body_areas,set_number,set_type,weight_lb,reps,rir,rpe,duration_seconds," +
		"distance_m,weight_right_lb,reps_right,rir_right,rpe_right,duration_seconds_right,distance_right_m,termination_reason,gym,session_notes"
	if got := strings.Join(records[0], ","); got != want {
		t.Errorf("header = %s, want %s", got, want)
	}
	rows := csvRows(records)
	if len(rows) != 2 {
		t.Fatalf("rows = %v, want the caller's two sets", rows)
	}
	dip := rows[0]
	for col, want := range map[string]string{
		"date": "2026-10-07", "time": "20:30", "workout": "Push", "exercise": "Ring Dip " + suffix, "movement": "Dip " + suffix,
		"body_areas": "Arms " + suffix + ";Chest " + suffix, "set_number": "1", "set_type": "working",
		"weight_lb": "44.09", "reps": "8", "rir": "2", "weight_right_lb": "44.09", "reps_right": "7", "rir_right": "1",
		"rpe": "", "gym": "CSV Gym " + suffix, "session_notes": "Felt strong, mostly\nshoulder tight",
	} {
		if dip[col] != want {
			t.Errorf("dip %s = %q, want %q", col, dip[col], want)
		}
	}
	carry := rows[1]
	for col, want := range map[string]string{
		"date": "2026-10-09", "time": "11:00", "workout": "", "exercise": "Farmer Carry", "movement": "", "body_areas": "",
		"weight_lb": "100", "distance_m": "500", "weight_right_lb": "", "termination_reason": "out_of_time", "gym": "", "session_notes": "",
	} {
		if carry[col] != want {
			t.Errorf("free-form %s = %q, want %q", col, carry[col], want)
		}
	}
}
