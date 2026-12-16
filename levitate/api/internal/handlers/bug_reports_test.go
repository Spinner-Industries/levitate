package handlers_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

var bugReportJPEG = append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, []byte("jpeg body")...)

type bugReportFixture struct {
	t          *testing.T
	pool       *pgxpool.Pool
	base       string
	userID     string
	userToken  string
	adminToken string
}

func setupBugReportsAPI(t *testing.T) *bugReportFixture {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "bug_reports")
	userID := testutil.UserWithProfile(t, pool, "user")
	// Submitting sits behind RequiresTermsAccepted, as in production.
	if _, err := pool.Exec(t.Context(), `UPDATE user_profiles SET terms_accepted_at = now() WHERE id = $1`, userID); err != nil {
		t.Fatal(err)
	}
	return &bugReportFixture{
		t: t, pool: pool, base: srv.URL + "/levitate/v1", userID: userID,
		userToken:  testutil.SignedToken(t, userID, testSecret),
		adminToken: testutil.SignedToken(t, testutil.UserWithProfile(t, pool, "admin"), testSecret),
	}
}

func bugReportBody(description string, screenshot []byte) string {
	return bugReportBodyWith(description, screenshot, nil)
}

// bugReportBodyWith is bugReportBody with extra fields set on top.
func bugReportBodyWith(description string, screenshot []byte, extra map[string]any) string {
	body := map[string]any{
		"description": description, "app_version": "1.1.0", "build": "700", "os_version": "26.1",
		"device_model": "iPhone17,1", "environment": "staging", "screen": "WorkoutSession",
		"log": []map[string]any{{"kind": "request", "method": "GET", "path": "/workouts/:id", "status": 500, "request_id": "req-1"}},
	}
	if screenshot != nil {
		body["screenshot"] = base64.StdEncoding.EncodeToString(screenshot)
	}
	for key, value := range extra {
		body[key] = value
	}
	raw, _ := json.Marshal(body)
	return string(raw)
}

func (f *bugReportFixture) do(method, path, token, body string) (int, string) {
	f.t.Helper()
	resp := doRequest(f.t, method, f.base+path, token, body)
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(raw)
}

func (f *bugReportFixture) submit(body string) string {
	f.t.Helper()
	id := uuid.NewString()
	if status, resp := f.do(http.MethodPut, "/bug-reports/"+id, f.userToken, body); status != http.StatusCreated {
		f.t.Fatalf("PUT /bug-reports: got %d %s, want 201", status, resp)
	}
	return id
}

func TestBugReports_SubmitRequiresAuth(t *testing.T) {
	f := setupBugReportsAPI(t)
	status, _ := f.do(http.MethodPut, "/bug-reports/"+uuid.NewString(), "", bugReportBody("The timer froze mid-set.", nil))
	if status != http.StatusUnauthorized {
		t.Fatalf("PUT without token = %d, want 401", status)
	}
}

func TestBugReports_SubmitRequiresAcceptedTerms(t *testing.T) {
	f := setupBugReportsAPI(t)
	token := testutil.SignedToken(t, testutil.UserWithProfile(t, f.pool, "user"), testSecret)
	status, _ := f.do(http.MethodPut, "/bug-reports/"+uuid.NewString(), token, bugReportBody("The timer froze mid-set.", nil))
	if status != http.StatusForbidden {
		t.Fatalf("PUT before accepting terms = %d, want 403", status)
	}
}

func TestBugReports_SubmitIsIdempotent(t *testing.T) {
	f := setupBugReportsAPI(t)
	id := uuid.NewString()
	body := bugReportBody("The timer froze mid-set.", bugReportJPEG)

	status, resp := f.do(http.MethodPut, "/bug-reports/"+id, f.userToken, body)
	if status != http.StatusCreated {
		t.Fatalf("first PUT = %d %s, want 201", status, resp)
	}
	var ack map[string]any
	if err := json.Unmarshal([]byte(resp), &ack); err != nil || ack["id"] != id || ack["created_at"] == nil {
		t.Fatalf("first PUT body = %s", resp)
	}
	if _, leaked := ack["triage_note"]; leaked {
		t.Errorf("author response carries triage fields: %s", resp)
	}

	status, resp = f.do(http.MethodPut, "/bug-reports/"+id, f.userToken, body)
	if status != http.StatusOK {
		t.Fatalf("replayed PUT = %d %s, want 200", status, resp)
	}
	var n int
	if err := f.pool.QueryRow(t.Context(), `SELECT count(*) FROM bug_reports WHERE user_id = $1`, f.userID).Scan(&n); err != nil || n != 1 {
		t.Fatalf("stored reports = %d (%v), want 1", n, err)
	}
}

func TestBugReports_SubmitRejectsBadInput(t *testing.T) {
	f := setupBugReportsAPI(t)
	cases := []struct {
		name, id, body string
		want           int
	}{
		{"id not a UUID", "not-a-uuid", bugReportBody("The timer froze mid-set.", nil), http.StatusBadRequest},
		{"malformed JSON", uuid.NewString(), `{"description":`, http.StatusBadRequest},
		{"short description", uuid.NewString(), bugReportBody("broken", nil), http.StatusBadRequest},
		{"not a JPEG", uuid.NewString(), bugReportBody("The timer froze mid-set.", []byte("\x89PNG\r\n\x1a\n")), http.StatusBadRequest},
		{"screenshot over 400 KB", uuid.NewString(), bugReportBody("The timer froze mid-set.", append(bytes.Clone(bugReportJPEG), make([]byte, 401*1024)...)), http.StatusBadRequest},
		{"unknown kind", uuid.NewString(), bugReportBodyWith("The timer froze mid-set.", nil, map[string]any{"kind": "question"}), http.StatusBadRequest},
		{"expected over 1,000 characters", uuid.NewString(), bugReportBodyWith("The timer froze mid-set.", nil, map[string]any{"expected": strings.Repeat("x", 1001)}), http.StatusBadRequest},
		{"body over 768 KB", uuid.NewString(), bugReportBody(strings.Repeat("x", 769*1024), nil), http.StatusRequestEntityTooLarge},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if status, resp := f.do(http.MethodPut, "/bug-reports/"+tc.id, f.userToken, tc.body); status != tc.want {
				t.Fatalf("PUT = %d %s, want %d", status, resp, tc.want)
			}
		})
	}
}

// A report at every field's limit at once must fit under the body cap: the app
// drops a report the API answers with 413.
func TestBugReports_SubmitAcceptsReportAtEveryLimit(t *testing.T) {
	f := setupBugReportsAPI(t)
	screenshot := append(bytes.Clone(bugReportJPEG), make([]byte, 400*1024-len(bugReportJPEG))...)
	// 4,000 four-byte code points: the longest description in UTF-8.
	description := strings.Repeat("🏋", 4000)
	const logPrefix, logSuffix = `[{"kind":"request","path":"`, `"}]`
	log := logPrefix + strings.Repeat("x", 64*1024-len(logPrefix)-len(logSuffix)) + logSuffix

	var body map[string]any
	if err := json.Unmarshal([]byte(bugReportBodyWith(description, screenshot,
		map[string]any{"expected": strings.Repeat("🏋", 1000)})), &body); err != nil {
		t.Fatal(err)
	}
	body["log"] = json.RawMessage(log)
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	f.submit(string(raw))
}

func TestBugReports_SubmitSkipsUGCFilter(t *testing.T) {
	f := setupBugReportsAPI(t)
	// "objectionable" is the test server's prohibited term; a private report
	// may quote whatever the user saw.
	f.submit(bugReportBody("A coach message said something objectionable.", nil))
}

func TestBugReports_SubmitDailyLimit(t *testing.T) {
	f := setupBugReportsAPI(t)
	for i := 0; i < 10; i++ {
		f.submit(bugReportBody(fmt.Sprintf("Report %d: the timer froze.", i), nil))
	}
	status, resp := f.do(http.MethodPut, "/bug-reports/"+uuid.NewString(), f.userToken, bugReportBody("One report too many today.", nil))
	if status != http.StatusTooManyRequests {
		t.Fatalf("11th PUT = %d %s, want 429", status, resp)
	}
}

func TestBugReports_SubmitRejectsAnotherUsersID(t *testing.T) {
	f := setupBugReportsAPI(t)
	id := f.submit(bugReportBody("The timer froze mid-set.", nil))
	otherID := testutil.UserWithProfile(t, f.pool, "user")
	// Accept terms so the 409 comes from the ownership check, not the terms gate.
	if _, err := f.pool.Exec(t.Context(), `UPDATE user_profiles SET terms_accepted_at = now() WHERE id = $1`, otherID); err != nil {
		t.Fatal(err)
	}
	other := testutil.SignedToken(t, otherID, testSecret)
	if status, resp := f.do(http.MethodPut, "/bug-reports/"+id, other, bugReportBody("Someone else's retry.", nil)); status != http.StatusConflict {
		t.Fatalf("PUT another user's id = %d %s, want 409", status, resp)
	}
}

func TestBugReports_AdminRoutesRequireAdmin(t *testing.T) {
	f := setupBugReportsAPI(t)
	id := f.submit(bugReportBody("The timer froze mid-set.", bugReportJPEG))
	for _, route := range []struct{ method, path, body string }{
		{http.MethodGet, "/admin/bug-reports", ""},
		{http.MethodGet, "/admin/bug-reports/" + id, ""},
		{http.MethodGet, "/admin/bug-reports/" + id + "/screenshot", ""},
		{http.MethodPut, "/admin/bug-reports/" + id, `{"status":"dismissed"}`},
	} {
		if status, _ := f.do(route.method, route.path, "", route.body); status != http.StatusUnauthorized {
			t.Errorf("%s %s without token = %d, want 401", route.method, route.path, status)
		}
		if status, _ := f.do(route.method, route.path, f.userToken, route.body); status != http.StatusForbidden {
			t.Errorf("%s %s as a user = %d, want 403", route.method, route.path, status)
		}
	}
}

func TestBugReports_AdminListAndDetail(t *testing.T) {
	f := setupBugReportsAPI(t)
	withShot := f.submit(bugReportBody("The timer froze mid-set.", bugReportJPEG))
	noShot := f.submit(bugReportBody("The history chart is blank.", nil))

	status, body := f.do(http.MethodGet, "/admin/bug-reports?status=new&q=chart", f.adminToken, "")
	if status != http.StatusOK {
		t.Fatalf("GET list = %d %s", status, body)
	}
	var list struct {
		BugReports []map[string]any `json:"bug_reports"`
		Total      int              `json:"total"`
	}
	if err := json.Unmarshal([]byte(body), &list); err != nil || list.Total != 1 || len(list.BugReports) != 1 || list.BugReports[0]["id"] != noShot {
		t.Fatalf("GET list q=chart = %s (%v)", body, err)
	}
	if _, hasLog := list.BugReports[0]["log"]; hasLog {
		t.Errorf("list rows carry the log: %s", body)
	}
	if status, body := f.do(http.MethodGet, "/admin/bug-reports?status=fixed", f.adminToken, ""); status != http.StatusBadRequest {
		t.Errorf("GET list status=fixed = %d %s, want 400", status, body)
	}
	if status, body := f.do(http.MethodGet, "/admin/bug-reports?limit=0", f.adminToken, ""); status != http.StatusBadRequest {
		t.Errorf("GET list limit=0 = %d %s, want 400", status, body)
	}

	status, body = f.do(http.MethodGet, "/admin/bug-reports/"+withShot, f.adminToken, "")
	if status != http.StatusOK {
		t.Fatalf("GET detail = %d %s", status, body)
	}
	var detail struct {
		Description   string           `json:"description"`
		DeviceModel   string           `json:"device_model"`
		HasScreenshot bool             `json:"has_screenshot"`
		Log           []map[string]any `json:"log"`
	}
	if err := json.Unmarshal([]byte(body), &detail); err != nil || detail.Description != "The timer froze mid-set." ||
		detail.DeviceModel != "iPhone17,1" || !detail.HasScreenshot || len(detail.Log) != 1 || detail.Log[0]["request_id"] != "req-1" {
		t.Fatalf("GET detail = %s (%v)", body, err)
	}
	if status, _ := f.do(http.MethodGet, "/admin/bug-reports/"+uuid.NewString(), f.adminToken, ""); status != http.StatusNotFound {
		t.Errorf("GET missing detail = %d, want 404", status)
	}
}

func TestBugReports_KindAndExpected(t *testing.T) {
	f := setupBugReportsAPI(t)
	// An app version that sends neither field files a bug.
	plain := f.submit(bugReportBody("The timer froze mid-set.", nil))
	bug := f.submit(bugReportBodyWith("The history chart is blank.", nil,
		map[string]any{"kind": "bug", "expected": "  My last ten workouts.  "}))
	idea := f.submit(bugReportBodyWith("Let me reorder exercises mid-workout.", nil, map[string]any{"kind": "idea"}))

	type row struct {
		ID       string  `json:"id"`
		Kind     string  `json:"kind"`
		Expected *string `json:"expected"`
	}
	detail := func(id string) row {
		t.Helper()
		status, body := f.do(http.MethodGet, "/admin/bug-reports/"+id, f.adminToken, "")
		var got row
		if status != http.StatusOK || json.Unmarshal([]byte(body), &got) != nil {
			t.Fatalf("GET detail = %d %s", status, body)
		}
		if !strings.Contains(body, `"expected":`) {
			t.Errorf("GET detail leaves out expected: %s", body)
		}
		return got
	}
	if got := detail(plain); got.Kind != "bug" || got.Expected != nil {
		t.Errorf("report without kind = %+v, want a bug with no expectation", got)
	}
	if got := detail(bug); got.Kind != "bug" || got.Expected == nil || *got.Expected != "My last ten workouts." {
		t.Errorf("bug with expected = %+v", got)
	}
	if got := detail(idea); got.Kind != "idea" || got.Expected != nil {
		t.Errorf("idea = %+v", got)
	}

	list := func(query string) []row {
		t.Helper()
		status, body := f.do(http.MethodGet, "/admin/bug-reports"+query, f.adminToken, "")
		var out struct {
			BugReports []row `json:"bug_reports"`
			Total      int   `json:"total"`
		}
		if status != http.StatusOK || json.Unmarshal([]byte(body), &out) != nil || out.Total != len(out.BugReports) {
			t.Fatalf("GET list%s = %d %s", query, status, body)
		}
		return out.BugReports
	}
	if got := list("?kind=idea"); len(got) != 1 || got[0].ID != idea || got[0].Kind != "idea" {
		t.Errorf("GET list kind=idea = %+v, want [%s]", got, idea)
	}
	got := list("?kind=bug")
	if len(got) != 2 || got[0].ID != bug || got[1].ID != plain {
		t.Fatalf("GET list kind=bug = %+v, want [%s %s]", got, bug, plain)
	}
	if got[0].Expected == nil || *got[0].Expected != "My last ten workouts." {
		t.Errorf("GET list row expected = %v", got[0].Expected)
	}
	if got := list(""); len(got) != 3 {
		t.Errorf("GET list = %+v, want all 3", got)
	}
	if status, body := f.do(http.MethodGet, "/admin/bug-reports?kind=question", f.adminToken, ""); status != http.StatusBadRequest {
		t.Errorf("GET list kind=question = %d %s, want 400", status, body)
	}
}

func TestBugReports_AdminScreenshot(t *testing.T) {
	f := setupBugReportsAPI(t)
	withShot := f.submit(bugReportBody("The timer froze mid-set.", bugReportJPEG))
	noShot := f.submit(bugReportBody("The history chart is blank.", nil))

	resp := doRequest(t, http.MethodGet, f.base+"/admin/bug-reports/"+withShot+"/screenshot", f.adminToken, "")
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "image/jpeg" || !bytes.Equal(raw, bugReportJPEG) {
		t.Fatalf("GET screenshot = %d %q %x", resp.StatusCode, resp.Header.Get("Content-Type"), raw)
	}
	if status, _ := f.do(http.MethodGet, "/admin/bug-reports/"+noShot+"/screenshot", f.adminToken, ""); status != http.StatusNotFound {
		t.Errorf("GET screenshot of a report without one = %d, want 404", status)
	}
}

func TestBugReports_AdminUpdate(t *testing.T) {
	f := setupBugReportsAPI(t)
	id := f.submit(bugReportBody("The timer froze mid-set.", nil))

	status, body := f.do(http.MethodPut, "/admin/bug-reports/"+id, f.adminToken, `{"status":"triaged","triage_note":"Filed","github_issue":1850}`)
	if status != http.StatusOK {
		t.Fatalf("PUT update = %d %s", status, body)
	}
	var updated map[string]any
	if err := json.Unmarshal([]byte(body), &updated); err != nil || updated["status"] != "triaged" ||
		updated["github_issue"] != float64(1850) || updated["triage_note"] != "Filed" || updated["triaged_at"] == nil {
		t.Fatalf("PUT update = %s (%v)", body, err)
	}
	if status, body := f.do(http.MethodPut, "/admin/bug-reports/"+id, f.adminToken, `{"status":"fixed"}`); status != http.StatusBadRequest {
		t.Errorf("PUT unknown status = %d %s, want 400", status, body)
	}
	if status, _ := f.do(http.MethodPut, "/admin/bug-reports/"+uuid.NewString(), f.adminToken, `{"status":"dismissed"}`); status != http.StatusNotFound {
		t.Errorf("PUT missing report = %d, want 404", status)
	}
}

// Automated QA on staging seeds bug reports to check the admin queue;
// triage lists with exclude_qa=true so it never files them as bugs.
func TestBugReports_AdminListExcludesQAReports(t *testing.T) {
	url, pool := qaResetServer(t)
	testutil.Truncate(t, pool, "bug_reports")
	f := &bugReportFixture{t: t, pool: pool, base: url + "/levitate/v1",
		adminToken: testutil.SignedToken(t, testutil.UserWithProfile(t, pool, "admin"), testSecret)}
	userID := testutil.UserWithProfile(t, pool, "user")
	if _, err := pool.Exec(t.Context(), `UPDATE user_profiles SET terms_accepted_at = now() WHERE id = $1`, userID); err != nil {
		t.Fatal(err)
	}
	f.userToken = testutil.SignedToken(t, userID, testSecret)
	member := f.submit(bugReportBody("The timer froze mid-set.", nil))
	f.userToken, _ = qaSecondToken(t, url)
	seeded := f.submit(bugReportBody("QA 1 A seeded report for the queue.", nil))

	list := func(query string) []string {
		t.Helper()
		status, body := f.do(http.MethodGet, "/admin/bug-reports?status=new"+query, f.adminToken, "")
		if status != http.StatusOK {
			t.Fatalf("GET list%s = %d %s", query, status, body)
		}
		var out struct {
			BugReports []struct {
				ID string `json:"id"`
			} `json:"bug_reports"`
			Total int `json:"total"`
		}
		if err := json.Unmarshal([]byte(body), &out); err != nil {
			t.Fatal(err)
		}
		ids := []string{}
		for _, row := range out.BugReports {
			ids = append(ids, row.ID)
		}
		if out.Total != len(ids) {
			t.Errorf("GET list%s total = %d, want %d", query, out.Total, len(ids))
		}
		return ids
	}
	if got := list(""); len(got) != 2 || got[0] != seeded || got[1] != member {
		t.Errorf("GET list = %v, want [%s %s]", got, seeded, member)
	}
	if got := list("&exclude_qa=true"); len(got) != 1 || got[0] != member {
		t.Errorf("GET list exclude_qa=true = %v, want [%s]", got, member)
	}
	if status, body := f.do(http.MethodGet, "/admin/bug-reports?exclude_qa=yes", f.adminToken, ""); status != http.StatusBadRequest {
		t.Errorf("GET list exclude_qa=yes = %d %s, want 400", status, body)
	}
}
