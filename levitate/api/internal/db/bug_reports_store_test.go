package db_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

var testJPEG = append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, []byte("jpeg body")...)

func bugReportInput() db.BugReportInput {
	return db.BugReportInput{
		Description: "The rest timer froze after the third set.",
		AppVersion:  "1.1.0", Build: "700", OSVersion: "26.1", DeviceModel: "iPhone17,1",
		Environment: "staging", Screen: "WorkoutSession",
		Log:        json.RawMessage(`[{"kind":"request","method":"GET","path":"/workouts/:id","status":500,"request_id":"abc"}]`),
		Screenshot: testJPEG,
	}
}

func setupBugReports(t *testing.T) (*pgxpool.Pool, *db.BugReportStore, string) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "bug_reports")
	return pool, db.NewBugReportStore(pool), testutil.User(t, pool)
}

func submitBugReport(t *testing.T, store *db.BugReportStore, userID string, in db.BugReportInput) *db.BugReport {
	t.Helper()
	report, created, err := store.Submit(context.Background(), uuid.NewString(), userID, in)
	if err != nil || !created {
		t.Fatalf("Submit: created=%v err=%v", created, err)
	}
	return report
}

func TestBugReportStore_SubmitIsIdempotent(t *testing.T) {
	_, store, userID := setupBugReports(t)
	ctx := context.Background()
	id := uuid.NewString()

	first, created, err := store.Submit(ctx, id, userID, bugReportInput())
	if err != nil || !created {
		t.Fatalf("first Submit: created=%v err=%v", created, err)
	}
	if first.ID != id || first.UserID != userID || first.Status != db.BugReportStatusNew || !first.HasScreenshot {
		t.Fatalf("first Submit = %+v", first)
	}
	if first.Description != "The rest timer froze after the third set." || first.Screen != "WorkoutSession" {
		t.Fatalf("first Submit fields = %+v", first)
	}

	again := bugReportInput()
	again.Description = "A retry that should not replace the stored report."
	second, created, err := store.Submit(ctx, id, userID, again)
	if err != nil || created {
		t.Fatalf("replayed Submit: created=%v err=%v, want the stored report", created, err)
	}
	if second.ID != id || second.Description != first.Description || !second.CreatedAt.Equal(first.CreatedAt) {
		t.Fatalf("replayed Submit = %+v, want %+v", second, first)
	}
	_, total, err := store.List(ctx, db.BugReportQuery{Limit: 10})
	if err != nil || total != 1 {
		t.Fatalf("List total = %d, err = %v; want 1", total, err)
	}
}

func TestBugReportStore_SubmitRejectsAnotherUsersID(t *testing.T) {
	pool, store, userID := setupBugReports(t)
	ctx := context.Background()
	id := uuid.NewString()
	if _, _, err := store.Submit(ctx, id, userID, bugReportInput()); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.Submit(ctx, id, testutil.User(t, pool), bugReportInput()); !errors.Is(err, db.ErrBugReportIDTaken) {
		t.Fatalf("Submit with another user's id: err = %v, want ErrBugReportIDTaken", err)
	}
}

func TestBugReportStore_SubmitValidates(t *testing.T) {
	_, store, userID := setupBugReports(t)
	entries := make([]string, 201)
	for i := range entries {
		entries[i] = `{}`
	}
	cases := map[string]func(*db.BugReportInput){
		"short description":    func(in *db.BugReportInput) { in.Description = "   too short " },
		"long description":     func(in *db.BugReportInput) { in.Description = strings.Repeat("é", 4001) },
		"long field":           func(in *db.BugReportInput) { in.Screen = strings.Repeat("s", 201) },
		"log not an array":     func(in *db.BugReportInput) { in.Log = json.RawMessage(`{"kind":"request"}`) },
		"too many log entries": func(in *db.BugReportInput) { in.Log = json.RawMessage("[" + strings.Join(entries, ",") + "]") },
		"log too large":        func(in *db.BugReportInput) { in.Log = json.RawMessage(`["` + strings.Repeat("x", 64*1024) + `"]`) },
		"not a JPEG":           func(in *db.BugReportInput) { in.Screenshot = []byte("\x89PNG\r\n\x1a\n") },
		"screenshot too large": func(in *db.BugReportInput) { in.Screenshot = append(bytes.Clone(testJPEG), make([]byte, 400*1024)...) },
		"unknown kind":         func(in *db.BugReportInput) { in.Kind = "question" },
		"long expected":        func(in *db.BugReportInput) { in.Expected = strings.Repeat("é", 1001) },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			in := bugReportInput()
			mutate(&in)
			if _, _, err := store.Submit(context.Background(), uuid.NewString(), userID, in); !errors.Is(err, db.ErrInvalidBugReport) {
				t.Fatalf("Submit: err = %v, want ErrInvalidBugReport", err)
			}
		})
	}
}

func TestBugReportStore_SubmitAcceptsMinimalReport(t *testing.T) {
	_, store, userID := setupBugReports(t)
	report := submitBugReport(t, store, userID, db.BugReportInput{Description: "  Exactly10!  "})
	if report.HasScreenshot || report.Description != "Exactly10!" {
		t.Fatalf("minimal Submit = %+v", report)
	}
	got, err := store.Get(context.Background(), report.ID)
	if err != nil || string(got.Log) != "[]" {
		t.Fatalf("Get log = %s, err = %v; want []", got.Log, err)
	}
}

func TestBugReportStore_SubmitKindAndExpected(t *testing.T) {
	_, store, userID := setupBugReports(t)
	ctx := context.Background()

	// An app that sends neither field files a bug with no expectation.
	plain := submitBugReport(t, store, userID, bugReportInput())
	if plain.Kind != db.BugReportKindBug || plain.Expected != nil {
		t.Fatalf("Submit without kind = kind %q expected %v, want bug and nil", plain.Kind, plain.Expected)
	}

	in := bugReportInput()
	in.Expected = "  The timer to keep counting down.  "
	bug := submitBugReport(t, store, userID, in)
	if bug.Kind != db.BugReportKindBug || bug.Expected == nil || *bug.Expected != "The timer to keep counting down." {
		t.Fatalf("Submit with expected = %+v", bug)
	}
	got, err := store.Get(ctx, bug.ID)
	if err != nil || got.Expected == nil || *got.Expected != "The timer to keep counting down." {
		t.Fatalf("Get expected = %v err %v", got.Expected, err)
	}

	in = bugReportInput()
	in.Kind = db.BugReportKindIdea
	in.Expected = "   "
	idea := submitBugReport(t, store, userID, in)
	if idea.Kind != db.BugReportKindIdea || idea.Expected != nil {
		t.Fatalf("Submit idea with blank expected = kind %q expected %v, want idea and nil", idea.Kind, idea.Expected)
	}

	in = bugReportInput()
	in.Expected = strings.Repeat("é", 1000)
	if atLimit := submitBugReport(t, store, userID, in); atLimit.Expected == nil {
		t.Fatalf("Submit with 1,000-character expected lost it")
	}
}

func TestBugReportStore_DailyLimit(t *testing.T) {
	pool, store, userID := setupBugReports(t)
	ctx := context.Background()
	for i := 0; i < db.BugReportDailyLimit; i++ {
		submitBugReport(t, store, userID, bugReportInput())
	}
	if _, _, err := store.Submit(ctx, uuid.NewString(), userID, bugReportInput()); !errors.Is(err, db.ErrBugReportLimit) {
		t.Fatalf("Submit past the limit: err = %v, want ErrBugReportLimit", err)
	}
	// Another user has their own allowance.
	submitBugReport(t, store, testutil.User(t, pool), bugReportInput())

	// Reports older than a day stop counting.
	if _, err := pool.Exec(ctx, `UPDATE bug_reports SET created_at = now() - interval '25 hours' WHERE user_id = $1`, userID); err != nil {
		t.Fatal(err)
	}
	submitBugReport(t, store, userID, bugReportInput())
}

func TestBugReportStore_ListFiltersAndPages(t *testing.T) {
	pool, store, userID := setupBugReports(t)
	ctx := context.Background()
	var ids []string
	for i := 0; i < 3; i++ {
		in := bugReportInput()
		in.Description = fmt.Sprintf("Report number %d is broken", i)
		ids = append(ids, submitBugReport(t, store, userID, in).ID)
		if _, err := pool.Exec(ctx, `UPDATE bug_reports SET created_at = now() - make_interval(mins => $2) WHERE id = $1`, ids[i], 10-i); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := store.Triage(ctx, ids[0], db.BugReportTriage{Status: db.BugReportStatusDismissed}); err != nil {
		t.Fatal(err)
	}

	all, total, err := store.List(ctx, db.BugReportQuery{Limit: 2})
	if err != nil || total != 3 || len(all) != 2 || all[0].ID != ids[2] || all[1].ID != ids[1] {
		t.Fatalf("List = %v total %d err %v; want the two newest of 3", all, total, err)
	}
	if all[0].Log != nil {
		t.Errorf("List row carries its log: %s", all[0].Log)
	}
	rest, _, err := store.List(ctx, db.BugReportQuery{Limit: 2, Offset: 2})
	if err != nil || len(rest) != 1 || rest[0].ID != ids[0] {
		t.Fatalf("List offset 2 = %v err %v; want the oldest", rest, err)
	}
	newOnes, total, err := store.List(ctx, db.BugReportQuery{Status: db.BugReportStatusNew, Limit: 10})
	if err != nil || total != 2 || len(newOnes) != 2 {
		t.Fatalf("List status=new = %v total %d err %v; want 2", newOnes, total, err)
	}
	found, total, err := store.List(ctx, db.BugReportQuery{Q: "number 1", Limit: 10})
	if err != nil || total != 1 || found[0].ID != ids[1] {
		t.Fatalf("List q = %v total %d err %v; want report 1", found, total, err)
	}
	byScreen, total, err := store.List(ctx, db.BugReportQuery{Q: "workoutsession", Limit: 10})
	if err != nil || total != 3 || len(byScreen) != 3 {
		t.Fatalf("List q=screen = %v total %d err %v; want 3", byScreen, total, err)
	}

	ideaInput := bugReportInput()
	ideaInput.Kind = db.BugReportKindIdea
	idea := submitBugReport(t, store, userID, ideaInput)
	ideas, total, err := store.List(ctx, db.BugReportQuery{Kind: db.BugReportKindIdea, Limit: 10})
	if err != nil || total != 1 || len(ideas) != 1 || ideas[0].ID != idea.ID || ideas[0].Kind != db.BugReportKindIdea {
		t.Fatalf("List kind=idea = %v total %d err %v; want the idea", ideas, total, err)
	}
	bugs, total, err := store.List(ctx, db.BugReportQuery{Kind: db.BugReportKindBug, Limit: 10})
	if err != nil || total != 3 || len(bugs) != 3 {
		t.Fatalf("List kind=bug = %v total %d err %v; want 3", bugs, total, err)
	}
}

func TestBugReportStore_GetAndScreenshot(t *testing.T) {
	_, store, userID := setupBugReports(t)
	ctx := context.Background()
	withShot := submitBugReport(t, store, userID, bugReportInput())
	noShotInput := bugReportInput()
	noShotInput.Screenshot = nil
	noShot := submitBugReport(t, store, userID, noShotInput)

	got, err := store.Get(ctx, withShot.ID)
	if err != nil {
		t.Fatal(err)
	}
	var entries []map[string]any
	if err := json.Unmarshal(got.Log, &entries); err != nil || len(entries) != 1 || entries[0]["request_id"] != "abc" {
		t.Fatalf("Get log = %s (%v)", got.Log, err)
	}
	jpeg, err := store.Screenshot(ctx, withShot.ID)
	if err != nil || !bytes.Equal(jpeg, testJPEG) {
		t.Fatalf("Screenshot = %x, err = %v", jpeg, err)
	}
	if _, err := store.Screenshot(ctx, noShot.ID); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("Screenshot without one: err = %v, want ErrNoRows", err)
	}
	if _, err := store.Get(ctx, uuid.NewString()); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("Get missing: err = %v, want ErrNoRows", err)
	}
}

func TestBugReportStore_Triage(t *testing.T) {
	_, store, userID := setupBugReports(t)
	ctx := context.Background()
	report := submitBugReport(t, store, userID, bugReportInput())
	issue := 1850

	triaged, err := store.Triage(ctx, report.ID, db.BugReportTriage{Status: db.BugReportStatusTriaged, TriageNote: " Filed. ", GitHubIssue: &issue})
	if err != nil {
		t.Fatal(err)
	}
	if triaged.Status != "triaged" || triaged.TriageNote != "Filed." || triaged.GitHubIssue == nil || *triaged.GitHubIssue != issue || triaged.TriagedAt == nil {
		t.Fatalf("Triage = %+v", triaged)
	}
	if len(triaged.Log) == 0 {
		t.Errorf("Triage result has no log")
	}
	duplicate, err := store.Triage(ctx, report.ID, db.BugReportTriage{Status: db.BugReportStatusDuplicate, GitHubIssue: &issue})
	if err != nil || duplicate.TriagedAt == nil || !duplicate.TriagedAt.Equal(*triaged.TriagedAt) {
		t.Fatalf("re-Triage = %+v err %v; want the first triaged_at kept", duplicate, err)
	}
	reopened, err := store.Triage(ctx, report.ID, db.BugReportTriage{Status: db.BugReportStatusNew})
	if err != nil || reopened.TriagedAt != nil || reopened.GitHubIssue != nil {
		t.Fatalf("Triage back to new = %+v err %v", reopened, err)
	}

	zero := 0
	for name, triage := range map[string]db.BugReportTriage{
		"unknown status": {Status: "fixed"},
		"bad issue":      {Status: db.BugReportStatusTriaged, GitHubIssue: &zero},
		"long note":      {Status: db.BugReportStatusDismissed, TriageNote: strings.Repeat("n", 4001)},
	} {
		if _, err := store.Triage(ctx, report.ID, triage); !errors.Is(err, db.ErrInvalidBugReport) {
			t.Errorf("Triage %s: err = %v, want ErrInvalidBugReport", name, err)
		}
	}
	if _, err := store.Triage(ctx, uuid.NewString(), db.BugReportTriage{Status: db.BugReportStatusDismissed}); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("Triage missing: err = %v, want ErrNoRows", err)
	}
}

func TestBugReportStore_PurgeScreenshots(t *testing.T) {
	pool, store, userID := setupBugReports(t)
	ctx := context.Background()
	old := submitBugReport(t, store, userID, bugReportInput())
	recent := submitBugReport(t, store, userID, bugReportInput())
	if _, err := pool.Exec(ctx, `UPDATE bug_reports SET created_at = now() - interval '91 days' WHERE id = $1`, old.ID); err != nil {
		t.Fatal(err)
	}

	n, err := store.PurgeScreenshots(ctx)
	if err != nil || n != 1 {
		t.Fatalf("PurgeScreenshots = %d, err = %v; want 1", n, err)
	}
	if _, err := store.Screenshot(ctx, old.ID); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("old screenshot survived the purge: err = %v", err)
	}
	if got, err := store.Get(ctx, old.ID); err != nil || got.HasScreenshot || got.Description != old.Description {
		t.Errorf("purged report = %+v err %v; want it kept without its screenshot", got, err)
	}
	if _, err := store.Screenshot(ctx, recent.ID); err != nil {
		t.Errorf("recent screenshot was purged: %v", err)
	}
	if n, err := store.PurgeScreenshots(ctx); err != nil || n != 0 {
		t.Errorf("second PurgeScreenshots = %d, err = %v; want 0", n, err)
	}
}

func TestBugReportStore_DeletedWithUser(t *testing.T) {
	pool, store, userID := setupBugReports(t)
	ctx := context.Background()
	report := submitBugReport(t, store, userID, bugReportInput())
	if _, err := pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, userID); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Get(ctx, report.ID); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("report survived its user: err = %v", err)
	}
}
