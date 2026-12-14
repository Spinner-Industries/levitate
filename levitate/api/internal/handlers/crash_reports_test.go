package handlers_test

import (
	"bytes"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// crashReportFixture reads one of the MetricKit payloads shared with the
// store tests.
func crashReportFixture(t *testing.T, name string) json.RawMessage {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "db", "testdata", "metrickit", name))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func crashReportBody(t *testing.T, kind string, payload json.RawMessage) string {
	t.Helper()
	raw, err := json.Marshal(map[string]any{
		"kind": kind, "app_version": "1.1.0", "app_build": "701", "os_version": "iPhone OS 26.1 (23B85)",
		"device_model": "iPhone17,1", "environment": "staging", "occurred_at": "2026-10-21T14:03:00Z",
		"payload": payload,
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func setupCrashReportsAPI(t *testing.T) *bugReportFixture {
	f := setupBugReportsAPI(t)
	testutil.Truncate(t, f.pool, "crash_reports")
	return f
}

func (f *bugReportFixture) submitCrash(body string) string {
	f.t.Helper()
	id := uuid.NewString()
	if status, resp := f.do(http.MethodPut, "/crash-reports/"+id, f.userToken, body); status != http.StatusCreated {
		f.t.Fatalf("PUT /crash-reports: got %d %s, want 201", status, resp)
	}
	return id
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// captureLog sends the standard logger to a buffer for the rest of the test.
func captureLog(t *testing.T) *syncBuffer {
	buf := &syncBuffer{}
	prev := log.Writer()
	log.SetOutput(buf)
	t.Cleanup(func() { log.SetOutput(prev) })
	return buf
}

func crashSummaryLines(logs string) []string {
	var lines []string
	for _, line := range strings.Split(logs, "\n") {
		if strings.Contains(line, "event=ios_crash_report") {
			lines = append(lines, line)
		}
	}
	return lines
}

func TestCrashReports_SubmitRequiresAuth(t *testing.T) {
	f := setupCrashReportsAPI(t)
	status, _ := f.do(http.MethodPut, "/crash-reports/"+uuid.NewString(), "", crashReportBody(t, "crash", crashReportFixture(t, "crash.json")))
	if status != http.StatusUnauthorized {
		t.Fatalf("PUT without token = %d, want 401", status)
	}
}

func TestCrashReports_SubmitIsIdempotent(t *testing.T) {
	f := setupCrashReportsAPI(t)
	logs := captureLog(t)
	id := uuid.NewString()
	body := crashReportBody(t, "crash", crashReportFixture(t, "crash.json"))

	status, resp := f.do(http.MethodPut, "/crash-reports/"+id, f.userToken, body)
	if status != http.StatusCreated {
		t.Fatalf("first PUT = %d %s, want 201", status, resp)
	}
	var ack map[string]any
	if err := json.Unmarshal([]byte(resp), &ack); err != nil || ack["id"] != id || ack["received_at"] == nil {
		t.Fatalf("first PUT body = %s", resp)
	}
	if _, leaked := ack["payload"]; leaked {
		t.Errorf("author response echoes the payload: %s", resp)
	}

	status, resp = f.do(http.MethodPut, "/crash-reports/"+id, f.userToken, body)
	if status != http.StatusOK {
		t.Fatalf("replayed PUT = %d %s, want 200", status, resp)
	}
	var n int
	if err := f.pool.QueryRow(t.Context(), `SELECT count(*) FROM crash_reports WHERE user_id = $1`, f.userID).Scan(&n); err != nil || n != 1 {
		t.Fatalf("stored reports = %d (%v), want 1", n, err)
	}
	if lines := crashSummaryLines(logs.String()); len(lines) != 1 {
		t.Fatalf("summary lines = %q, want one for the insert and none for the replay", lines)
	}
}

func TestCrashReports_SubmitRejectsAnotherUsersID(t *testing.T) {
	f := setupCrashReportsAPI(t)
	id := f.submitCrash(crashReportBody(t, "crash", crashReportFixture(t, "crash.json")))
	otherID := testutil.UserWithProfile(t, f.pool, "user")
	if _, err := f.pool.Exec(t.Context(), `UPDATE user_profiles SET terms_accepted_at = now() WHERE id = $1`, otherID); err != nil {
		t.Fatal(err)
	}
	other := testutil.SignedToken(t, otherID, testSecret)
	if status, resp := f.do(http.MethodPut, "/crash-reports/"+id, other, crashReportBody(t, "crash", crashReportFixture(t, "crash.json"))); status != http.StatusConflict {
		t.Fatalf("PUT another user's id = %d %s, want 409", status, resp)
	}
}

func TestCrashReports_SubmitRejectsBadInput(t *testing.T) {
	f := setupCrashReportsAPI(t)
	crash := crashReportFixture(t, "crash.json")
	// A payload that pushes the body just past 300 KB.
	huge, _ := json.Marshal(map[string]string{"filler": strings.Repeat("x", 300*1024)})
	cases := []struct {
		name, id, body string
		want           int
	}{
		{"id not a UUID", "not-a-uuid", crashReportBody(t, "crash", crash), http.StatusBadRequest},
		{"malformed JSON", uuid.NewString(), `{"kind":`, http.StatusBadRequest},
		{"unknown kind", uuid.NewString(), crashReportBody(t, "disk_write", crash), http.StatusBadRequest},
		{"payload an array", uuid.NewString(), crashReportBody(t, "crash", json.RawMessage(`[1]`)), http.StatusBadRequest},
		{"payload missing", uuid.NewString(), `{"kind":"crash"}`, http.StatusBadRequest},
		{"bad occurred_at", uuid.NewString(), `{"kind":"crash","occurred_at":"yesterday","payload":{}}`, http.StatusBadRequest},
		{"body over 300 KB", uuid.NewString(), crashReportBody(t, "crash", huge), http.StatusRequestEntityTooLarge},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if status, resp := f.do(http.MethodPut, "/crash-reports/"+tc.id, f.userToken, tc.body); status != tc.want {
				t.Fatalf("PUT = %d %s, want %d", status, resp, tc.want)
			}
		})
	}
}

func TestCrashReports_SubmitAcceptsPayloadAtClientLimit(t *testing.T) {
	f := setupCrashReportsAPI(t)
	// The app sends payloads up to 256 KB; the envelope must still fit.
	payload, _ := json.Marshal(map[string]string{"filler": strings.Repeat("x", 256*1024-14)})
	f.submitCrash(crashReportBody(t, "crash", payload))
}

func TestCrashReports_SubmitDailyLimit(t *testing.T) {
	f := setupCrashReportsAPI(t)
	body := crashReportBody(t, "exit_metrics", crashReportFixture(t, "exit_metrics.json"))
	for i := 0; i < 25; i++ {
		f.submitCrash(body)
	}
	status, resp := f.do(http.MethodPut, "/crash-reports/"+uuid.NewString(), f.userToken, body)
	if status != http.StatusTooManyRequests {
		t.Fatalf("26th PUT = %d %s, want 429", status, resp)
	}
}

func TestCrashReports_SubmitStoresMalformedPayload(t *testing.T) {
	f := setupCrashReportsAPI(t)
	id := f.submitCrash(crashReportBody(t, "crash", json.RawMessage(`{"diagnosticMetaData":"gone","callStackTree":{"callStacks":[{}]}}`)))
	var signal, topFrame *string
	if err := f.pool.QueryRow(t.Context(), `SELECT signal::text, top_frame FROM crash_reports WHERE id = $1`, id).Scan(&signal, &topFrame); err != nil {
		t.Fatal(err)
	}
	if signal != nil || topFrame != nil {
		t.Fatalf("malformed payload stored signal=%v top_frame=%v, want NULLs", signal, topFrame)
	}
}

func TestCrashReports_SummaryLogLine(t *testing.T) {
	f := setupCrashReportsAPI(t)
	logs := captureLog(t)
	f.submitCrash(crashReportBody(t, "crash", crashReportFixture(t, "crash.json")))
	f.submitCrash(crashReportBody(t, "hang", crashReportFixture(t, "hang.json")))
	f.submitCrash(crashReportBody(t, "exit_metrics", crashReportFixture(t, "exit_metrics.json")))

	lines := crashSummaryLines(logs.String())
	if len(lines) != 3 {
		t.Fatalf("summary lines = %q, want 3", lines)
	}
	wants := [][]string{
		{"kind=crash", "user_id=" + f.userID, "app_build=701", `os_version="iPhone OS 26.1 (23B85)"`, "device_model=iPhone17,1",
			"occurred_at=2026-10-21T14:03:00Z", "exception_type=1", "signal=11",
			"top_frame=Levitate@70B89F27-1634-3580-A695-57CDB41D7743+0x285b8"},
		{"kind=hang", "hang_duration_ms=3250"},
		{"kind=exit_metrics", "fg_normal=7", "bg_normal=3", "fg_memory_limit=2", "fg_watchdog=1", "bg_memory_pressure=4",
			"fg_bad_access=1", "bg_background_task_timeout=1", "bg_locked_file=0", "fg_cpu_limit=0"},
	}
	for i, want := range wants {
		for _, field := range want {
			if !strings.Contains(lines[i], field) {
				t.Errorf("line %d = %q, missing %q", i, lines[i], field)
			}
		}
	}
	for _, leak := range []string{"callStackTree", "virtualMemoryRegionInfo", "binaryUUID", "Segmentation fault"} {
		if strings.Contains(logs.String(), leak) {
			t.Errorf("logs carry payload content %q", leak)
		}
	}
}

func TestCrashReports_AdminRoutesRequireAdmin(t *testing.T) {
	f := setupCrashReportsAPI(t)
	id := f.submitCrash(crashReportBody(t, "crash", crashReportFixture(t, "crash.json")))
	for _, path := range []string{"/admin/crash-reports", "/admin/crash-reports/" + id} {
		if status, _ := f.do(http.MethodGet, path, "", ""); status != http.StatusUnauthorized {
			t.Errorf("GET %s without token = %d, want 401", path, status)
		}
		if status, _ := f.do(http.MethodGet, path, f.userToken, ""); status != http.StatusForbidden {
			t.Errorf("GET %s as a user = %d, want 403", path, status)
		}
	}
}

func TestCrashReports_AdminListAndDetail(t *testing.T) {
	f := setupCrashReportsAPI(t)
	crash := f.submitCrash(crashReportBody(t, "crash", crashReportFixture(t, "crash.json")))
	f.submitCrash(crashReportBody(t, "hang", crashReportFixture(t, "hang.json")))

	status, body := f.do(http.MethodGet, "/admin/crash-reports?kind=crash&app_build=701&user_id="+f.userID+
		"&top_frame=Levitate@70B89F27-1634-3580-A695-57CDB41D7743%2B0x285b8&since=2026-01-01T00:00:00Z", f.adminToken, "")
	if status != http.StatusOK {
		t.Fatalf("GET list = %d %s", status, body)
	}
	var list struct {
		CrashReports []map[string]any `json:"crash_reports"`
		Total        int              `json:"total"`
	}
	if err := json.Unmarshal([]byte(body), &list); err != nil || list.Total != 1 || len(list.CrashReports) != 1 || list.CrashReports[0]["id"] != crash {
		t.Fatalf("GET list = %s (%v)", body, err)
	}
	if _, hasPayload := list.CrashReports[0]["payload"]; hasPayload {
		t.Errorf("list rows carry the payload: %s", body)
	}
	if status, body := f.do(http.MethodGet, "/admin/crash-reports?limit=2&offset=0", f.adminToken, ""); status != http.StatusOK || !strings.Contains(body, `"total":2`) {
		t.Errorf("GET unfiltered list = %d %s, want total 2", status, body)
	}
	for _, bad := range []string{"kind=cpu", "user_id=nope", "since=yesterday", "limit=0", "limit=101", "offset=-1"} {
		if status, body := f.do(http.MethodGet, "/admin/crash-reports?"+bad, f.adminToken, ""); status != http.StatusBadRequest {
			t.Errorf("GET list %s = %d %s, want 400", bad, status, body)
		}
	}

	status, body = f.do(http.MethodGet, "/admin/crash-reports/"+crash, f.adminToken, "")
	if status != http.StatusOK {
		t.Fatalf("GET detail = %d %s", status, body)
	}
	var detail struct {
		Kind     string `json:"kind"`
		Signal   *int   `json:"signal"`
		TopFrame string `json:"top_frame"`
		Payload  struct {
			DiagnosticMetaData map[string]any `json:"diagnosticMetaData"`
		} `json:"payload"`
	}
	if err := json.Unmarshal([]byte(body), &detail); err != nil || detail.Kind != "crash" || detail.Signal == nil || *detail.Signal != 11 ||
		detail.Payload.DiagnosticMetaData["appBuildVersion"] != "701" {
		t.Fatalf("GET detail = %s (%v)", body, err)
	}
	if status, _ := f.do(http.MethodGet, "/admin/crash-reports/"+uuid.NewString(), f.adminToken, ""); status != http.StatusNotFound {
		t.Errorf("GET missing detail = %d, want 404", status)
	}
	if status, _ := f.do(http.MethodGet, "/admin/crash-reports/not-a-uuid", f.adminToken, ""); status != http.StatusNotFound {
		t.Errorf("GET non-UUID detail = %d, want 404", status)
	}
}
