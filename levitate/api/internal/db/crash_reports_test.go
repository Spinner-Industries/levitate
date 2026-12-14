package db_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// metricKitFixture reads a MetricKit jsonRepresentation() captured from a
// device: crash.json and hang.json are single diagnostics, exit_metrics.json
// is the applicationExitMetrics section the app sends from a metric payload.
func metricKitFixture(t *testing.T, name string) json.RawMessage {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "metrickit", name))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestExtractCrashFields(t *testing.T) {
	cases := []struct {
		name    string
		payload json.RawMessage
		want    db.CrashFields
	}{
		{"crash", metricKitFixture(t, "crash.json"), db.CrashFields{
			ExceptionType: intPtr(1), ExceptionCode: intPtr(0), Signal: intPtr(11),
			TerminationReason: strPtr("Namespace SIGNAL, Code 11 Segmentation fault: 11"),
			TopFrame:          strPtr("Levitate@70B89F27-1634-3580-A695-57CDB41D7743+0x285b8"),
		}},
		{"hang", metricKitFixture(t, "hang.json"), db.CrashFields{
			HangDurationMS: intPtr(3250),
			TopFrame:       strPtr("libsystem_kernel.dylib@2B9A4B0B-6E1E-3C4A-9F0D-6A1D9F2E7C11+0xcb0"),
		}},
		{"exit metrics", metricKitFixture(t, "exit_metrics.json"), db.CrashFields{}},
		{"empty object", json.RawMessage(`{}`), db.CrashFields{}},
		{"wrong types", json.RawMessage(`{"diagnosticMetaData":{"exceptionType":"one","signal":1.5,"exceptionCode":99999999999,
			"terminationReason":7,"hangDuration":"forever"},"callStackTree":{"callStacks":"none"}}`), db.CrashFields{}},
		{"metadata not an object", json.RawMessage(`{"diagnosticMetaData":[1,2],"callStackTree":[]}`), db.CrashFields{}},
		{"no attributed thread", json.RawMessage(`{"callStackTree":{"callStacks":[{"threadAttributed":false,
			"callStackRootFrames":[{"binaryName":"Levitate","binaryUUID":"AA","offsetIntoBinaryTextSegment":16}]}]}}`), db.CrashFields{}},
		{"frame missing its offset", json.RawMessage(`{"callStackTree":{"callStacks":[{"threadAttributed":true,
			"callStackRootFrames":[{"binaryName":"Levitate","binaryUUID":"AA"}]}]}}`), db.CrashFields{}},
		{"hang in milliseconds", json.RawMessage(`{"diagnosticMetaData":{"hangDuration":"750 ms"}}`), db.CrashFields{HangDurationMS: intPtr(750)}},
		{"not JSON", json.RawMessage(`{"diagnosticMetaData":`), db.CrashFields{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := db.ExtractCrashFields(tc.payload)
			gotJSON, _ := json.Marshal(got)
			wantJSON, _ := json.Marshal(tc.want)
			if string(gotJSON) != string(wantJSON) {
				t.Fatalf("ExtractCrashFields = %s, want %s", gotJSON, wantJSON)
			}
		})
	}
}

func TestCrashExitCounts(t *testing.T) {
	counts := db.CrashExitCounts(metricKitFixture(t, "exit_metrics.json"))
	got := map[string][2]int64{}
	for _, c := range counts {
		got[c.Reason] = [2]int64{c.Foreground, c.Background}
	}
	want := map[string][2]int64{
		"normal": {7, 3}, "abnormal": {0, 0}, "memory_limit": {2, 0}, "memory_pressure": {0, 4},
		"watchdog": {1, 0}, "bad_access": {1, 0}, "illegal_instruction": {0, 0}, "cpu_limit": {0, 0},
		"locked_file": {0, 0}, "background_task_timeout": {0, 1},
	}
	if len(counts) != len(want) {
		t.Fatalf("CrashExitCounts returned %d reasons, want %d: %+v", len(counts), len(want), counts)
	}
	for reason, w := range want {
		if got[reason] != w {
			t.Errorf("%s = %v, want %v", reason, got[reason], w)
		}
	}
	// A payload without exit data still reports every reason, as zero.
	for _, c := range db.CrashExitCounts(json.RawMessage(`{"applicationExitMetrics":"nope"}`)) {
		if c.Foreground != 0 || c.Background != 0 {
			t.Errorf("malformed exit data: %+v, want zeros", c)
		}
	}
}

func crashReportInput(t *testing.T, kind, fixture string) db.CrashReportInput {
	occurred := time.Date(2026, 10, 21, 14, 3, 0, 0, time.UTC)
	return db.CrashReportInput{
		Kind: kind, AppVersion: "1.1.0", AppBuild: "701", OSVersion: "iPhone OS 26.1 (23B85)",
		DeviceModel: "iPhone17,1", Environment: "staging", OccurredAt: &occurred,
		Payload: metricKitFixture(t, fixture),
	}
}

func setupCrashReports(t *testing.T) (*pgxpool.Pool, *db.CrashReportStore, string) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "crash_reports")
	return pool, db.NewCrashReportStore(pool), testutil.User(t, pool)
}

func submitCrashReport(t *testing.T, store *db.CrashReportStore, userID string, in db.CrashReportInput) *db.CrashReport {
	t.Helper()
	report, created, err := store.Submit(context.Background(), uuid.NewString(), userID, in)
	if err != nil || !created {
		t.Fatalf("Submit: created=%v err=%v", created, err)
	}
	return report
}

func TestCrashReportStore_SubmitExtractsFields(t *testing.T) {
	_, store, userID := setupCrashReports(t)
	ctx := context.Background()
	crash := submitCrashReport(t, store, userID, crashReportInput(t, db.CrashReportKindCrash, "crash.json"))
	if crash.UserID != userID || crash.Kind != "crash" || crash.AppBuild != "701" || crash.OccurredAt == nil {
		t.Fatalf("crash = %+v", crash)
	}
	if crash.Signal == nil || *crash.Signal != 11 || crash.TopFrame == nil ||
		*crash.TopFrame != "Levitate@70B89F27-1634-3580-A695-57CDB41D7743+0x285b8" || crash.HangDurationMS != nil {
		t.Fatalf("crash extracted fields = %+v", crash)
	}

	hang := submitCrashReport(t, store, userID, crashReportInput(t, db.CrashReportKindHang, "hang.json"))
	if hang.HangDurationMS == nil || *hang.HangDurationMS != 3250 || hang.Signal != nil {
		t.Fatalf("hang extracted fields = %+v", hang)
	}

	got, err := store.Get(ctx, crash.ID)
	if err != nil {
		t.Fatal(err)
	}
	var payload map[string]any
	if err := json.Unmarshal(got.Payload, &payload); err != nil || payload["diagnosticMetaData"] == nil {
		t.Fatalf("Get payload = %s (%v)", got.Payload, err)
	}
}

func TestCrashReportStore_SubmitStoresMalformedPayload(t *testing.T) {
	_, store, userID := setupCrashReports(t)
	in := crashReportInput(t, db.CrashReportKindCrash, "crash.json")
	in.Payload = json.RawMessage(`{"diagnosticMetaData":{"signal":"SIGSEGV"},"callStackTree":42}`)
	report := submitCrashReport(t, store, userID, in)
	if report.Signal != nil || report.ExceptionType != nil || report.TopFrame != nil || report.TerminationReason != nil {
		t.Fatalf("malformed payload extracted %+v, want NULLs", report)
	}
}

func TestCrashReportStore_SubmitIsIdempotent(t *testing.T) {
	_, store, userID := setupCrashReports(t)
	ctx := context.Background()
	id := uuid.NewString()
	first, created, err := store.Submit(ctx, id, userID, crashReportInput(t, db.CrashReportKindCrash, "crash.json"))
	if err != nil || !created || first.ID != id {
		t.Fatalf("first Submit = %+v created=%v err=%v", first, created, err)
	}
	second, created, err := store.Submit(ctx, id, userID, crashReportInput(t, db.CrashReportKindHang, "hang.json"))
	if err != nil || created {
		t.Fatalf("replayed Submit: created=%v err=%v, want the stored report", created, err)
	}
	if second.Kind != "crash" || !second.ReceivedAt.Equal(first.ReceivedAt) {
		t.Fatalf("replayed Submit = %+v, want %+v", second, first)
	}
	if _, total, err := store.List(ctx, db.CrashReportQuery{Limit: 10}); err != nil || total != 1 {
		t.Fatalf("List total = %d, err = %v; want 1", total, err)
	}
}

func TestCrashReportStore_SubmitRejectsAnotherUsersID(t *testing.T) {
	pool, store, userID := setupCrashReports(t)
	ctx := context.Background()
	id := uuid.NewString()
	if _, _, err := store.Submit(ctx, id, userID, crashReportInput(t, db.CrashReportKindCrash, "crash.json")); err != nil {
		t.Fatal(err)
	}
	_, _, err := store.Submit(ctx, id, testutil.User(t, pool), crashReportInput(t, db.CrashReportKindCrash, "crash.json"))
	if !errors.Is(err, db.ErrCrashReportIDTaken) {
		t.Fatalf("Submit with another user's id: err = %v, want ErrCrashReportIDTaken", err)
	}
}

func TestCrashReportStore_SubmitValidates(t *testing.T) {
	_, store, userID := setupCrashReports(t)
	cases := map[string]func(*db.CrashReportInput){
		"unknown kind":     func(in *db.CrashReportInput) { in.Kind = "cpu_exception" },
		"payload missing":  func(in *db.CrashReportInput) { in.Payload = nil },
		"payload null":     func(in *db.CrashReportInput) { in.Payload = json.RawMessage(`null`) },
		"payload an array": func(in *db.CrashReportInput) { in.Payload = json.RawMessage(`[{}]`) },
		"payload a string": func(in *db.CrashReportInput) { in.Payload = json.RawMessage(`"crash"`) },
		"long field":       func(in *db.CrashReportInput) { in.DeviceModel = strings.Repeat("d", 201) },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			in := crashReportInput(t, db.CrashReportKindCrash, "crash.json")
			mutate(&in)
			if _, _, err := store.Submit(context.Background(), uuid.NewString(), userID, in); !errors.Is(err, db.ErrInvalidCrashReport) {
				t.Fatalf("Submit: err = %v, want ErrInvalidCrashReport", err)
			}
		})
	}
}

func TestCrashReportStore_SubmitDailyLimitIsPerUTCDay(t *testing.T) {
	pool, store, userID := setupCrashReports(t)
	ctx := context.Background()
	for i := 0; i < db.CrashReportDailyLimit; i++ {
		submitCrashReport(t, store, userID, crashReportInput(t, db.CrashReportKindExitMetrics, "exit_metrics.json"))
	}
	if _, _, err := store.Submit(ctx, uuid.NewString(), userID, crashReportInput(t, db.CrashReportKindCrash, "crash.json")); !errors.Is(err, db.ErrCrashReportLimit) {
		t.Fatalf("report past the limit: err = %v, want ErrCrashReportLimit", err)
	}
	// Another user has their own allowance.
	submitCrashReport(t, store, testutil.User(t, pool), crashReportInput(t, db.CrashReportKindCrash, "crash.json"))
	// Yesterday's reports (UTC) do not count against today.
	if _, err := pool.Exec(ctx, `UPDATE crash_reports SET received_at = date_trunc('day', now() AT TIME ZONE 'UTC') AT TIME ZONE 'UTC' - interval '1 second'
		WHERE user_id = $1`, userID); err != nil {
		t.Fatal(err)
	}
	submitCrashReport(t, store, userID, crashReportInput(t, db.CrashReportKindCrash, "crash.json"))
}

func TestCrashReportStore_ListFilters(t *testing.T) {
	pool, store, userID := setupCrashReports(t)
	ctx := context.Background()
	crash := submitCrashReport(t, store, userID, crashReportInput(t, db.CrashReportKindCrash, "crash.json"))
	otherBuild := crashReportInput(t, db.CrashReportKindHang, "hang.json")
	otherBuild.AppBuild = "699"
	hang := submitCrashReport(t, store, userID, otherBuild)
	otherUser := testutil.User(t, pool)
	submitCrashReport(t, store, otherUser, crashReportInput(t, db.CrashReportKindExitMetrics, "exit_metrics.json"))
	old := submitCrashReport(t, store, otherUser, crashReportInput(t, db.CrashReportKindCrash, "crash.json"))
	if _, err := pool.Exec(ctx, `UPDATE crash_reports SET received_at = now() - interval '3 days' WHERE id = $1`, old.ID); err != nil {
		t.Fatal(err)
	}
	since := time.Now().Add(-24 * time.Hour)

	cases := []struct {
		name  string
		query db.CrashReportQuery
		want  []string
	}{
		{"kind", db.CrashReportQuery{Kind: "hang"}, []string{hang.ID}},
		{"build", db.CrashReportQuery{AppBuild: "699"}, []string{hang.ID}},
		{"top frame", db.CrashReportQuery{TopFrame: *crash.TopFrame, Since: &since}, []string{crash.ID}},
		{"user", db.CrashReportQuery{UserID: userID}, []string{hang.ID, crash.ID}},
		{"since", db.CrashReportQuery{Kind: "crash", Since: &since}, []string{crash.ID}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.query.Limit = 10
			reports, total, err := store.List(ctx, tc.query)
			if err != nil {
				t.Fatal(err)
			}
			var ids []string
			for _, r := range reports {
				if r.Payload != nil {
					t.Errorf("List row %s carries its payload", r.ID)
				}
				ids = append(ids, r.ID)
			}
			if total != len(tc.want) || strings.Join(ids, ",") != strings.Join(tc.want, ",") {
				t.Fatalf("List = %v (total %d), want %v", ids, total, tc.want)
			}
		})
	}
	page, total, err := store.List(ctx, db.CrashReportQuery{Limit: 1, Offset: 1})
	if err != nil || total != 4 || len(page) != 1 {
		t.Fatalf("List page = %d rows, total %d, err %v; want 1 of 4", len(page), total, err)
	}
}

func TestCrashReportStore_Prune(t *testing.T) {
	pool, store, userID := setupCrashReports(t)
	ctx := context.Background()
	old := submitCrashReport(t, store, userID, crashReportInput(t, db.CrashReportKindCrash, "crash.json"))
	recent := submitCrashReport(t, store, userID, crashReportInput(t, db.CrashReportKindCrash, "crash.json"))
	if _, err := pool.Exec(ctx, `UPDATE crash_reports SET received_at = now() - interval '31 days' WHERE id = $1`, old.ID); err != nil {
		t.Fatal(err)
	}
	n, err := store.Prune(ctx)
	if err != nil || n != 1 {
		t.Fatalf("Prune = %d, err = %v; want 1", n, err)
	}
	if _, err := store.Get(ctx, old.ID); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("old report survived the prune: err = %v", err)
	}
	if _, err := store.Get(ctx, recent.ID); err != nil {
		t.Errorf("recent report was pruned: %v", err)
	}
	if n, err := store.Prune(ctx); err != nil || n != 0 {
		t.Errorf("second Prune = %d, err = %v; want 0", n, err)
	}
}

func TestCrashReportStore_DeletedWithUser(t *testing.T) {
	pool, store, userID := setupCrashReports(t)
	ctx := context.Background()
	report := submitCrashReport(t, store, userID, crashReportInput(t, db.CrashReportKindCrash, "crash.json"))
	if _, err := pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, userID); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Get(ctx, report.ID); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("report survived its user: err = %v", err)
	}
}
