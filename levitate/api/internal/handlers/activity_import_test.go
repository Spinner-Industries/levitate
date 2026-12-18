package handlers_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/handlers"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

const mountainProjectImportPath = "/levitate/v1/activities/import/mountain-project"

func tickFixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile("../mountainproject/testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// postTicks sends csv as the multipart form file "file".
func postTicks(t *testing.T, url, token, query string, csv []byte) *http.Response {
	t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreateFormFile("file", "ticks.csv")
	if err != nil {
		t.Fatal(err)
	}
	part.Write(csv)
	form.Close()
	req, _ := http.NewRequest("POST", url+mountainProjectImportPath+query, &body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	return resp
}

type importClimb struct {
	Row          int      `json:"row"`
	RouteName    string   `json:"route_name"`
	Position     int      `json:"position"`
	Grade        *string  `json:"grade"`
	RouteType    string   `json:"route_type"`
	Style        *string  `json:"style"`
	LeadStyle    *string  `json:"lead_style"`
	Pitches      int      `json:"pitches"`
	LengthMeters *float64 `json:"length_meters"`
	Stars        *int     `json:"stars"`
	ExternalURL  *string  `json:"external_url"`
}

type importResult struct {
	DryRun        bool    `json:"dry_run"`
	From          *string `json:"from"`
	To            *string `json:"to"`
	DaysCreated   int     `json:"days_created"`
	DaysUpdated   int     `json:"days_updated"`
	DaysUnchanged int     `json:"days_unchanged"`
	ClimbsAdded   int     `json:"climbs_added"`
	Days          []struct {
		ActivityID *string       `json:"activity_id"`
		Name       string        `json:"name"`
		LocalDate  string        `json:"local_date"`
		Created    bool          `json:"created"`
		Climbs     []importClimb `json:"climbs"`
	} `json:"days"`
	Skipped []struct {
		Row    int    `json:"row"`
		Reason string `json:"reason"`
	} `json:"skipped"`
}

func importTicks(t *testing.T, url, token, query string, csv []byte) importResult {
	t.Helper()
	resp := postTicks(t, url, token, query, csv)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(resp.Body)
		t.Fatalf("POST import%s: got %d (%s), want 200", query, resp.StatusCode, msg)
	}
	var res importResult
	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return res
}

type climbingActivity struct {
	ID              string        `json:"id"`
	Name            string        `json:"name"`
	Sport           string        `json:"sport"`
	LocalDate       string        `json:"local_date"`
	DurationSeconds *int          `json:"duration_seconds"`
	Notes           *string       `json:"notes"`
	Source          string        `json:"source"`
	ExternalID      *string       `json:"external_id"`
	UpdatedAt       string        `json:"updated_at"`
	Climbs          []importClimb `json:"climbs"`
}

// climbingDays lists the caller's climbing activities, oldest first.
func climbingDays(t *testing.T, url, token string) []climbingActivity {
	t.Helper()
	resp := doRequest(t, "GET", url+"/levitate/v1/activities?sport=climbing", token, "")
	defer resp.Body.Close()
	var days []climbingActivity
	if err := json.NewDecoder(resp.Body).Decode(&days); err != nil {
		t.Fatalf("decode: %v", err)
	}
	for i, j := 0, len(days)-1; i < j; i, j = i+1, j-1 {
		days[i], days[j] = days[j], days[i]
	}
	return days
}

func climbRoutes(climbs []importClimb) string {
	routes := []string{}
	for _, c := range climbs {
		routes = append(routes, c.RouteName)
	}
	return strings.Join(routes, ",")
}

func TestImportMountainProject_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := postTicks(t, srv.URL, "", "", tickFixture(t, "ticks.csv"))
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("import without token: got %d, want 401", resp.StatusCode)
	}
}

func TestImportMountainProject_FirstImport(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "activities", "activity_tombstones", "users")
	token := testutil.SignedToken(t, testutil.User(t, pool), testSecret)

	res := importTicks(t, srv.URL, token, "", tickFixture(t, "ticks.csv"))
	if res.DryRun || res.DaysCreated != 3 || res.DaysUpdated != 0 || res.ClimbsAdded != 6 ||
		res.From == nil || *res.From != "2026-10-04" || res.To == nil || *res.To != "2026-10-11" {
		t.Errorf("first import = %+v", res)
	}
	if len(res.Skipped) != 1 || res.Skipped[0].Row != 7 || !strings.Contains(res.Skipped[0].Reason, "10/32/2026") {
		t.Errorf("skipped = %+v, want row 7's bad date", res.Skipped)
	}

	days := climbingDays(t, srv.URL, token)
	if len(days) != 3 {
		t.Fatalf("climbing activities = %+v, want 3", days)
	}
	want := []struct{ date, name, routes string }{
		{"2026-10-04", "Climbing: Flatirons", "The Maiden"},
		{"2026-10-10", "Climbing: Red Rock", "Potato Chip,Potato Chip,Sunny and Steep,Yaak Crack"},
		{"2026-10-11", "Climbing: Red Rock", "Crimson Chrysalis"},
	}
	for i, w := range want {
		d := days[i]
		if d.LocalDate != w.date || d.Name != w.name || d.Sport != "climbing" || d.Source != "mountain_project" ||
			d.DurationSeconds != nil || d.ExternalID == nil || climbRoutes(d.Climbs) != w.routes {
			t.Errorf("day %d = %+v, want %+v", i, d, w)
		}
		for j, c := range d.Climbs {
			if c.Position != j {
				t.Errorf("day %d climb %d position = %d", i, j, c.Position)
			}
		}
	}

	// A multi-pitch route: pitches and its length, from feet.
	multi := days[2].Climbs[0]
	if multi.Pitches != 9 || multi.LengthMeters == nil || *multi.LengthMeters != 304.8 || multi.RouteType != "trad" ||
		multi.Grade == nil || *multi.Grade != "5.8" || multi.LeadStyle == nil || *multi.LeadStyle != "onsight" ||
		multi.Stars == nil || *multi.Stars != 4 {
		t.Errorf("multi-pitch = %+v", multi)
	}
	// A boulder: one pitch, no length, flashed.
	boulder := days[1].Climbs[0]
	if boulder.RouteType != "boulder" || boulder.Pitches != 1 || boulder.LengthMeters != nil ||
		boulder.Style == nil || *boulder.Style != "send" || boulder.LeadStyle == nil || *boulder.LeadStyle != "flash" ||
		boulder.Grade == nil || *boulder.Grade != "V4" || boulder.Stars != nil {
		t.Errorf("boulder = %+v", boulder)
	}

	// GET /activities/{id} returns the climbs too.
	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/activities/"+days[1].ID, token, "")
	defer resp.Body.Close()
	var one climbingActivity
	if err := json.NewDecoder(resp.Body).Decode(&one); err != nil || len(one.Climbs) != 4 {
		t.Errorf("GET /activities/{id} climbs = %+v, %v", one.Climbs, err)
	}
}

func TestImportMountainProject_SameFileTwiceChangesNothing(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "activities", "activity_tombstones", "users")
	token := testutil.SignedToken(t, testutil.User(t, pool), testSecret)

	importTicks(t, srv.URL, token, "", tickFixture(t, "ticks.csv"))
	before := climbingDays(t, srv.URL, token)

	res := importTicks(t, srv.URL, token, "", tickFixture(t, "ticks.csv"))
	if res.DaysCreated != 0 || res.DaysUpdated != 0 || res.DaysUnchanged != 3 || res.ClimbsAdded != 0 || len(res.Days) != 0 {
		t.Errorf("second import = %+v, want nothing changed", res)
	}
	after := climbingDays(t, srv.URL, token)
	if len(after) != len(before) {
		t.Fatalf("activities %d → %d", len(before), len(after))
	}
	for i := range before {
		if after[i].ID != before[i].ID || after[i].UpdatedAt != before[i].UpdatedAt || len(after[i].Climbs) != len(before[i].Climbs) {
			t.Errorf("day %d changed: %+v → %+v", i, before[i], after[i])
		}
	}
}

func TestImportMountainProject_LaterExportAddsOnlyWhatIsNew(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "activities", "activity_tombstones", "users")
	token := testutil.SignedToken(t, testutil.User(t, pool), testSecret)

	importTicks(t, srv.URL, token, "", tickFixture(t, "ticks.csv"))
	days := climbingDays(t, srv.URL, token)
	// The user's edits to an imported day survive the next import.
	resp := doRequest(t, "PATCH", srv.URL+"/levitate/v1/activities/"+days[1].ID, token,
		`{"name":"Calico with Sam","notes":"Windy","duration_seconds":14400}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PATCH: got %d", resp.StatusCode)
	}

	res := importTicks(t, srv.URL, token, "", tickFixture(t, "ticks_later.csv"))
	if res.DaysCreated != 1 || res.DaysUpdated != 1 || res.DaysUnchanged != 2 || res.ClimbsAdded != 3 {
		t.Errorf("later import = %+v, want 1 created, 1 updated, 3 climbs", res)
	}
	if len(res.Days) != 2 || res.Days[0].Name != "Calico with Sam" || res.Days[0].Created ||
		climbRoutes(res.Days[0].Climbs) != "Ignore the Dog" ||
		res.Days[1].Name != "Climbing: Joshua Tree National Park" || !res.Days[1].Created ||
		climbRoutes(res.Days[1].Climbs) != "Illusion Dweller,Gunsmoke" {
		t.Errorf("days = %+v", res.Days)
	}

	after := climbingDays(t, srv.URL, token)
	if len(after) != 4 {
		t.Fatalf("climbing activities = %d, want 4", len(after))
	}
	edited := after[1]
	if edited.ID != days[1].ID || edited.Name != "Calico with Sam" || edited.Notes == nil || *edited.Notes != "Windy" ||
		edited.DurationSeconds == nil || *edited.DurationSeconds != 14400 {
		t.Errorf("edited day = %+v, want the user's edits kept", edited)
	}
	if climbRoutes(edited.Climbs) != "Potato Chip,Potato Chip,Sunny and Steep,Yaak Crack,Ignore the Dog" || edited.Climbs[4].Position != 4 {
		t.Errorf("edited day climbs = %s", climbRoutes(edited.Climbs))
	}
}

func TestImportMountainProject_DryRunWritesNothing(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "activities", "activity_tombstones", "users")
	token := testutil.SignedToken(t, testutil.User(t, pool), testSecret)

	res := importTicks(t, srv.URL, token, "?dry_run=true", tickFixture(t, "ticks.csv"))
	if !res.DryRun || res.DaysCreated != 3 || res.ClimbsAdded != 6 || len(res.Days) != 3 || len(res.Skipped) != 1 ||
		res.From == nil || *res.From != "2026-10-04" || res.To == nil || *res.To != "2026-10-11" {
		t.Errorf("dry run = %+v", res)
	}
	if d := res.Days[1]; d.ActivityID != nil || !d.Created || d.LocalDate != "2026-10-10" || len(d.Climbs) != 4 || d.Climbs[0].Row != 3 {
		t.Errorf("dry run day = %+v", d)
	}
	if days := climbingDays(t, srv.URL, token); len(days) != 0 {
		t.Errorf("dry run wrote %d activities", len(days))
	}
}

func TestImportMountainProject_DeletedDayStaysDeleted(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "activities", "activity_tombstones", "users")
	token := testutil.SignedToken(t, testutil.User(t, pool), testSecret)

	importTicks(t, srv.URL, token, "", tickFixture(t, "ticks.csv"))
	days := climbingDays(t, srv.URL, token)
	resp := doRequest(t, "DELETE", srv.URL+"/levitate/v1/activities/"+days[2].ID, token, "")
	resp.Body.Close()

	res := importTicks(t, srv.URL, token, "", tickFixture(t, "ticks.csv"))
	if res.DaysCreated != 0 || len(res.Skipped) != 2 || res.Skipped[0].Row != 2 || res.Skipped[1].Row != 7 {
		t.Errorf("import after delete = %+v, want rows 2 and 7 skipped", res)
	}
	if got := climbingDays(t, srv.URL, token); len(got) != 2 {
		t.Errorf("climbing activities = %d, want 2", len(got))
	}
}

func TestImportMountainProject_RefusesOtherFiles(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "activities", "users")
	token := testutil.SignedToken(t, testutil.User(t, pool), testSecret)

	resp := postTicks(t, srv.URL, token, "", []byte("Activity ID,Activity Date,Activity Name\n1,2026-10-04,Ride\n"))
	defer resp.Body.Close()
	msg, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(string(msg), "Date, Route and Rating") {
		t.Errorf("other columns: got %d %q, want 400 naming the expected columns", resp.StatusCode, msg)
	}

	for _, query := range []string{"?dry_run=maybe"} {
		resp := postTicks(t, srv.URL, token, query, tickFixture(t, "ticks.csv"))
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%s: got %d, want 400", query, resp.StatusCode)
		}
	}
	resp2 := doRequest(t, "POST", srv.URL+mountainProjectImportPath, token, `{"file":"x"}`)
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusBadRequest {
		t.Errorf("JSON body: got %d, want 400", resp2.StatusCode)
	}
	if days := climbingDays(t, srv.URL, token); len(days) != 0 {
		t.Errorf("refused files wrote %d activities", len(days))
	}
}

func TestImportMountainProject_SizeCap(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "activities", "users")
	token := testutil.SignedToken(t, testutil.User(t, pool), testSecret)

	row := "2026-10-04,The Maiden,5.10a,,https://www.mountainproject.com/route/105748490/the-maiden,4,Colorado > Boulder,,,Follow,,Trad,,450,\n"
	csv := []byte("Date,Route,Rating,Notes,URL,Pitches,Location,Avg Stars,Your Stars,Style,Lead Style,Route Type,Your Rating,Length,Rating Code\n")
	for len(csv) <= handlers.MountainProjectImportMaxFile {
		csv = append(csv, row...)
	}
	resp := postTicks(t, srv.URL, token, "", csv)
	resp.Body.Close()
	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Errorf("%d-byte export: got %d, want 413", len(csv), resp.StatusCode)
	}

	big := append(csv, bytes.Repeat([]byte(row), 2000)...)
	resp = postTicks(t, srv.URL, token, "", big)
	resp.Body.Close()
	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Errorf("%d-byte export: got %d, want 413", len(big), resp.StatusCode)
	}
	if days := climbingDays(t, srv.URL, token); len(days) != 0 {
		t.Errorf("an oversized export wrote %d activities", len(days))
	}
}

// An imported climbing day counts as a climbing session in its week.
func TestImportMountainProject_CountsInTheWeekPlan(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "activities", "weekly_training_targets", "scheduled_workouts", "queued_workouts", "users")
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	if _, err := pool.Exec(context.Background(), `INSERT INTO weekly_training_targets (user_id, kind, body_area, unit, min_per_week)
		VALUES ($1, 'body_area', 'pull', 'sessions', 2)`, userID); err != nil {
		t.Fatal(err)
	}

	importTicks(t, srv.URL, token, "", tickFixture(t, "ticks.csv"))

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/week-plan?week_start=2026-10-05", token, "")
	defer resp.Body.Close()
	var body struct {
		Activities []struct {
			Sport  string        `json:"sport"`
			Source string        `json:"source"`
			Climbs []importClimb `json:"climbs"`
		} `json:"activities"`
		Totals struct {
			DoneOutside struct {
				Sessions int `json:"sessions"`
				BySport  []struct {
					Sport    string `json:"sport"`
					Sessions int    `json:"sessions"`
				} `json:"by_sport"`
			} `json:"done_outside"`
		} `json:"totals"`
		Targets []struct {
			DoneOutside *int `json:"done_outside"`
		} `json:"targets"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if len(body.Activities) != 2 || body.Activities[0].Sport != "climbing" || body.Activities[0].Source != "mountain_project" {
		t.Errorf("week activities = %+v, want Oct 10 and 11", body.Activities)
	}
	if len(body.Activities) == 2 && (climbRoutes(body.Activities[0].Climbs) != "Potato Chip,Potato Chip,Sunny and Steep,Yaak Crack" ||
		len(body.Activities[1].Climbs) != 1) {
		t.Errorf("week activities' climbs = %+v", body.Activities)
	}
	d := body.Totals.DoneOutside
	if d.Sessions != 2 || len(d.BySport) != 1 || d.BySport[0].Sport != "climbing" || d.BySport[0].Sessions != 2 {
		t.Errorf("done_outside = %+v, want 2 climbing sessions", d)
	}
	if len(body.Targets) != 1 || body.Targets[0].DoneOutside == nil || *body.Targets[0].DoneOutside != 2 {
		t.Errorf("pull target = %+v, want 2 done outside", body.Targets)
	}
}
