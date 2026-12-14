package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

const coachNotesPath = "/levitate/v1/coach/notes"

func createCoachNote(t *testing.T, url, token, kind, body string) map[string]any {
	t.Helper()
	resp := doRequest(t, "POST", url+coachNotesPath, token, fmt.Sprintf(`{"kind":%q,"body":%q}`, kind, body))
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /coach/notes: got %d, want 201", resp.StatusCode)
	}
	var note map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&note); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return note
}

func listCoachNotes(t *testing.T, url, token, query string) []map[string]any {
	t.Helper()
	resp := doRequest(t, "GET", url+coachNotesPath+query, token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /coach/notes%s: got %d, want 200", query, resp.StatusCode)
	}
	var notes []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&notes); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return notes
}

func noteIDs(notes []map[string]any) string {
	ids := []string{}
	for _, n := range notes {
		ids = append(ids, n["id"].(string))
	}
	return strings.Join(ids, ",")
}

func seedCoachNotesSQL(t *testing.T, userID, kind string, n int) {
	t.Helper()
	pool := testutil.Connect(t)
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO coach_notes (user_id, kind, body, created_at, updated_at)
		 SELECT $1::uuid, $2::text, 'seeded ' || g, now() - interval '1 day' + g * interval '1 minute',
		        now() - interval '1 day' + g * interval '1 minute'
		 FROM generate_series(1, $3::int) g`,
		userID, kind, n); err != nil {
		t.Fatalf("seed %d %s notes: %v", n, kind, err)
	}
}

func expectStatus(t *testing.T, resp *http.Response, want int, what string) string {
	t.Helper()
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != want {
		t.Errorf("%s: got %d (%s), want %d", what, resp.StatusCode, strings.TrimSpace(string(body)), want)
	}
	return string(body)
}

func TestCoachNotes_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	id := "00000000-0000-0000-0000-000000000001"

	for _, c := range []struct{ method, path, body string }{
		{"GET", coachNotesPath, ""},
		{"POST", coachNotesPath, `{"kind":"memory","body":"x"}`},
		{"PUT", coachNotesPath + "/" + id, `{"body":"x"}`},
		{"DELETE", coachNotesPath + "/" + id, ""},
	} {
		expectStatus(t, doRequest(t, c.method, srv.URL+c.path, "", c.body), http.StatusUnauthorized, c.method+" without token")
	}
}

func TestCoachNotes_CreateAndList(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "coach_notes", "users")
	token := testutil.SignedToken(t, testutil.User(t, pool), testSecret)

	if notes := listCoachNotes(t, srv.URL, token, ""); notes == nil || len(notes) != 0 {
		t.Errorf("empty list: got %v", notes)
	}

	memory := createCoachNote(t, srv.URL, token, "memory", "Trains at home on Sundays.")
	if memory["kind"] != "memory" || memory["status"] != "open" || memory["source"] != "mcp" || memory["outcome"] != nil {
		t.Errorf("created note: %v", memory)
	}
	thread := createCoachNote(t, srv.URL, token, "thread", "What is the deadlift pain?")
	summary := createCoachNote(t, srv.URL, token, "summary", "Reviewed the schedule.")
	resolved := createCoachNote(t, srv.URL, token, "thread", "New goal dates?")
	expectStatus(t, doRequest(t, "PUT", srv.URL+coachNotesPath+"/"+resolved["id"].(string), token,
		`{"status":"resolved","outcome":"Moved to March."}`), http.StatusOK, "resolve")

	for _, c := range []struct {
		query string
		want  []map[string]any
	}{
		{"", []map[string]any{resolved, summary, thread, memory}},
		{"?kind=memory", []map[string]any{memory}},
		{"?kind=thread", []map[string]any{resolved, thread}},
		{"?kind=summary", []map[string]any{summary}},
		{"?status=open", []map[string]any{summary, thread, memory}},
		{"?status=resolved", []map[string]any{resolved}},
		{"?kind=thread&status=open", []map[string]any{thread}},
		{"?limit=2", []map[string]any{resolved, summary}},
	} {
		if got, want := noteIDs(listCoachNotes(t, srv.URL, token, c.query)), noteIDs(c.want); got != want {
			t.Errorf("GET %s: got %s, want %s", c.query, got, want)
		}
	}
}

func TestCoachNotes_List_InvalidParams(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "coach_notes", "users")
	token := testutil.SignedToken(t, testutil.User(t, pool), testSecret)

	for _, q := range []string{"?kind=todo", "?status=closed", "?limit=0", "?limit=abc"} {
		expectStatus(t, doRequest(t, "GET", srv.URL+coachNotesPath+q, token, ""), http.StatusBadRequest, "GET "+q)
	}
}

func TestCoachNotes_List_LimitCappedAt200(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "coach_notes", "users")
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	seedCoachNotesSQL(t, userID, "memory", 200)
	seedCoachNotesSQL(t, userID, "summary", 5)

	if notes := listCoachNotes(t, srv.URL, token, ""); len(notes) != 50 {
		t.Errorf("default limit: got %d, want 50", len(notes))
	}
	if notes := listCoachNotes(t, srv.URL, token, "?limit=500"); len(notes) != 200 {
		t.Errorf("limit=500: got %d, want 200", len(notes))
	}
}

func TestCoachNotes_Create_Invalid(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "coach_notes", "users")
	token := testutil.SignedToken(t, testutil.User(t, pool), testSecret)

	for name, body := range map[string]string{
		"bad json":    `{`,
		"bad kind":    `{"kind":"todo","body":"x"}`,
		"empty body":  `{"kind":"memory","body":""}`,
		"bad source":  `{"kind":"memory","body":"x","source":"web"}`,
		"2001 chars":  fmt.Sprintf(`{"kind":"memory","body":%q}`, strings.Repeat("a", 2001)),
		"missing all": `{}`,
	} {
		expectStatus(t, doRequest(t, "POST", srv.URL+coachNotesPath, token, body), http.StatusBadRequest, "POST "+name)
	}
	if n := createCoachNote(t, srv.URL, token, "memory", strings.Repeat("a", 2000)); len(n["body"].(string)) != 2000 {
		t.Errorf("2000-character body not stored whole")
	}
}

func TestCoachNotes_Update(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "coach_notes", "users")
	token := testutil.SignedToken(t, testutil.User(t, pool), testSecret)
	summary := createCoachNote(t, srv.URL, token, "summary", "Reviewed the plan.")
	url := srv.URL + coachNotesPath + "/" + summary["id"].(string)

	body := expectStatus(t, doRequest(t, "PUT", url, token, `{"body":"Reviewed the plan; moved squats to Friday."}`), http.StatusOK, "PUT body")
	var got map[string]any
	json.Unmarshal([]byte(body), &got)
	if got["body"] != "Reviewed the plan; moved squats to Friday." || got["kind"] != "summary" {
		t.Errorf("updated note: %v", got)
	}

	expectStatus(t, doRequest(t, "PUT", url, token, `{"status":"resolved"}`), http.StatusBadRequest, "resolve a summary")
	expectStatus(t, doRequest(t, "PUT", url, token, `{}`), http.StatusBadRequest, "empty update")
	expectStatus(t, doRequest(t, "PUT", url, token, `{"status":"closed"}`), http.StatusBadRequest, "bad status")
	expectStatus(t, doRequest(t, "PUT", url, token, fmt.Sprintf(`{"body":%q}`, strings.Repeat("a", 2001))), http.StatusBadRequest, "2001-character body")
	expectStatus(t, doRequest(t, "PUT", srv.URL+coachNotesPath+"/not-a-uuid", token, `{"body":"x"}`), http.StatusNotFound, "malformed id")
	expectStatus(t, doRequest(t, "PUT", srv.URL+coachNotesPath+"/00000000-0000-0000-0000-000000000001", token, `{"body":"x"}`), http.StatusNotFound, "unknown id")
}

func TestCoachNotes_ResolveThread(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "coach_notes", "users")
	token := testutil.SignedToken(t, testutil.User(t, pool), testSecret)
	thread := createCoachNote(t, srv.URL, token, "thread", "Which bar does the bench use?")
	url := srv.URL + coachNotesPath + "/" + thread["id"].(string)

	expectStatus(t, doRequest(t, "PUT", url, token, fmt.Sprintf(`{"status":"resolved","outcome":%q}`, strings.Repeat("a", 501))), http.StatusBadRequest, "501-character outcome")

	body := expectStatus(t, doRequest(t, "PUT", url, token, `{"status":"resolved","outcome":"A 20 kg bar."}`), http.StatusOK, "resolve")
	var got map[string]any
	json.Unmarshal([]byte(body), &got)
	if got["status"] != "resolved" || got["outcome"] != "A 20 kg bar." || got["resolved_at"] == nil {
		t.Errorf("resolved thread: %v", got)
	}
}

func TestCoachNotes_Delete(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "coach_notes", "users")
	token := testutil.SignedToken(t, testutil.User(t, pool), testSecret)
	note := createCoachNote(t, srv.URL, token, "memory", "forget me")
	url := srv.URL + coachNotesPath + "/" + note["id"].(string)

	expectStatus(t, doRequest(t, "DELETE", url, token, ""), http.StatusNoContent, "DELETE")
	expectStatus(t, doRequest(t, "DELETE", url, token, ""), http.StatusNotFound, "DELETE again")
	expectStatus(t, doRequest(t, "DELETE", srv.URL+coachNotesPath+"/not-a-uuid", token, ""), http.StatusNotFound, "DELETE malformed id")
	if notes := listCoachNotes(t, srv.URL, token, ""); len(notes) != 0 {
		t.Errorf("after delete: %v", notes)
	}
}

func TestCoachNotes_Caps(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "coach_notes", "users")
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	seedCoachNotesSQL(t, userID, "memory", 200)
	seedCoachNotesSQL(t, userID, "thread", 50)
	seedCoachNotesSQL(t, userID, "summary", 100)

	body := expectStatus(t, doRequest(t, "POST", srv.URL+coachNotesPath, token, `{"kind":"memory","body":"x"}`), http.StatusConflict, "memory past cap")
	if !strings.Contains(body, "memory") {
		t.Errorf("memory cap message does not name the cap: %q", body)
	}
	body = expectStatus(t, doRequest(t, "POST", srv.URL+coachNotesPath, token, `{"kind":"thread","body":"x"}`), http.StatusConflict, "thread past cap")
	if !strings.Contains(body, "open thread") {
		t.Errorf("thread cap message does not name the cap: %q", body)
	}

	created := createCoachNote(t, srv.URL, token, "summary", "newest")
	summaries := listCoachNotes(t, srv.URL, token, "?kind=summary&limit=200")
	if len(summaries) != 100 || summaries[0]["id"] != created["id"] {
		t.Fatalf("summaries after insert past cap: %d, newest %v", len(summaries), summaries[0]["id"])
	}
	for _, s := range summaries {
		if s["body"] == "seeded 1" {
			t.Errorf("oldest summary was not dropped")
		}
	}
}

func TestCoachNotes_OtherUsersNotesAre404(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "coach_notes", "users")
	token := testutil.SignedToken(t, testutil.User(t, pool), testSecret)
	otherToken := testutil.SignedToken(t, testutil.User(t, pool), testSecret)
	mine := createCoachNote(t, srv.URL, token, "thread", "mine")
	url := srv.URL + coachNotesPath + "/" + mine["id"].(string)

	if notes := listCoachNotes(t, srv.URL, otherToken, ""); len(notes) != 0 {
		t.Errorf("other user's list: %v", notes)
	}
	expectStatus(t, doRequest(t, "PUT", url, otherToken, `{"body":"theirs"}`), http.StatusNotFound, "PUT as other user")
	expectStatus(t, doRequest(t, "PUT", url, otherToken, `{"status":"resolved"}`), http.StatusNotFound, "resolve as other user")
	expectStatus(t, doRequest(t, "DELETE", url, otherToken, ""), http.StatusNotFound, "DELETE as other user")

	if notes := listCoachNotes(t, srv.URL, token, ""); len(notes) != 1 || notes[0]["body"] != "mine" {
		t.Errorf("owner's note changed: %v", notes)
	}
}

func TestCoachNotes_AccessToken(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "coach_notes", "personal_access_tokens", "users")
	token := accessToken(t, testutil.User(t, pool))

	note := createCoachNote(t, srv.URL, token, "memory", "written with a personal access token")
	if notes := listCoachNotes(t, srv.URL, token, ""); len(notes) != 1 || notes[0]["id"] != note["id"] {
		t.Errorf("list with access token: %v", notes)
	}
}
