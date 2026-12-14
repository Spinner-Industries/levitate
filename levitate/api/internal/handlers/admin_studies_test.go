package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/science"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

func draftablePaper() *science.Paper {
	return &science.Paper{
		PMID: "39400002", DOI: "10.1519/jsc.0000000000004900", Title: "Proximity to failure and hypertrophy",
		Authors: []string{"Robinson ZP"}, Journal: "J Strength Cond Res", PublishedOn: "2024-09-01",
		ArticleURL: "https://doi.org/10.1519/jsc.0000000000004900", OpenAccess: true,
		OpenAccessURL: "https://oa.example/paper", Abstract: "SECRET ABSTRACT",
	}
}

type studyAdminFixture struct {
	t          *testing.T
	pool       *pgxpool.Pool
	base       string
	adminID    string
	adminToken string
	userToken  string
	source     *fakeScience
}

func setupAdminStudies(t *testing.T) *studyAdminFixture {
	pool := testutil.Connect(t)
	source := &fakeScience{paper: draftablePaper()}
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{Science: source})
	testutil.Truncate(t, pool, "study_tags", "studies")
	adminID := testutil.UserWithProfile(t, pool, "admin")
	return &studyAdminFixture{
		t: t, pool: pool, base: srv.URL + "/levitate/v1",
		adminID: adminID, adminToken: testutil.SignedToken(t, adminID, testSecret),
		userToken: testutil.SignedToken(t, testutil.UserWithProfile(t, pool, "user"), testSecret),
		source:    source,
	}
}

// do sends a request as the admin and returns the status and body.
func (f *studyAdminFixture) do(method, path, body string) (int, string) {
	f.t.Helper()
	resp := doRequest(f.t, method, f.base+path, f.adminToken, body)
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(raw)
}

func (f *studyAdminFixture) studyCount() int {
	f.t.Helper()
	var n int
	if err := f.pool.QueryRow(context.Background(), `SELECT count(*) FROM studies`).Scan(&n); err != nil {
		f.t.Fatalf("count studies: %v", err)
	}
	return n
}

func decodeStudy(t *testing.T, body string) db.Study {
	t.Helper()
	var s db.Study
	if err := json.Unmarshal([]byte(body), &s); err != nil {
		t.Fatalf("decode study %q: %v", body, err)
	}
	return s
}

// queueDraft queues the draftable paper and returns its placeholder study.
func (f *studyAdminFixture) queueDraft() db.Study {
	f.t.Helper()
	status, body := f.do("POST", "/admin/studies/draft", `{"pmid":"39400002"}`)
	if status != http.StatusAccepted {
		f.t.Fatalf("POST /admin/studies/draft: got %d %s, want 202", status, body)
	}
	return decodeStudy(f.t, body)
}

// setDraftState stands in for the drafting agent, which moves a study through
// the queue; state "" clears it, as a submitted draft does.
func (f *studyAdminFixture) setDraftState(id, state, draftErr string) {
	f.t.Helper()
	if _, err := f.pool.Exec(context.Background(),
		`UPDATE studies SET draft_state = NULLIF($2, ''), draft_error = NULLIF($3, ''),
		    draft_attempts = CASE WHEN $2 = '' THEN 0 ELSE 3 END,
		    draft_claimed_at = CASE WHEN $2 = 'drafting' THEN now() END
		 WHERE id = $1`, id, state, draftErr,
	); err != nil {
		f.t.Fatalf("set draft_state: %v", err)
	}
}

// fillDraft writes a publishable summary onto a study and clears its draft
// state, as the drafting agent's submission does.
func (f *studyAdminFixture) fillDraft(id string) {
	f.t.Helper()
	store := db.NewStudyStore(f.pool)
	s, err := store.Get(context.Background(), id)
	if err != nil {
		f.t.Fatalf("get: %v", err)
	}
	f.setDraftState(id, "", "")
	rct := "rct"
	if _, err := store.Update(context.Background(), id, db.StudyInput{
		DOI: s.DOI, PMID: s.PMID, Title: s.Title, Authors: s.Authors, Journal: s.Journal,
		PublishedOn: s.PublishedOn, ArticleURL: s.ArticleURL, OpenAccessURL: s.OpenAccessURL,
		StudyType: &rct, Population: "24 resistance-trained men", Takeaway: "Train hard.",
		Details: "Two groups…", AIDrafted: true, Tags: []string{"hypertrophy"},
	}); err != nil {
		f.t.Fatalf("fill draft: %v", err)
	}
}

// queueRow reads the queue columns the API does not expose.
func (f *studyAdminFixture) queueRow(id string) (attempts int, claimed bool, requestedBy *string) {
	f.t.Helper()
	if err := f.pool.QueryRow(context.Background(),
		`SELECT draft_attempts, draft_claimed_at IS NOT NULL, draft_requested_by::text FROM studies WHERE id = $1`, id,
	).Scan(&attempts, &claimed, &requestedBy); err != nil {
		f.t.Fatalf("read queue columns: %v", err)
	}
	return attempts, claimed, requestedBy
}

func strOrNil(p *string) string {
	if p == nil {
		return "<nil>"
	}
	return *p
}

func TestAdminStudies_RequireAdmin(t *testing.T) {
	f := setupAdminStudies(t)
	id := "00000000-0000-0000-0000-000000000000"
	for _, ep := range []struct{ method, path, body string }{
		{"POST", "/admin/studies/draft", `{"pmid":"39400002"}`},
		{"GET", "/admin/studies", ""},
		{"GET", "/admin/studies/" + id, ""},
		{"PUT", "/admin/studies/" + id, `{}`},
		{"POST", "/admin/studies/" + id + "/publish", ""},
		{"POST", "/admin/studies/" + id + "/archive", ""},
		{"POST", "/admin/studies/" + id + "/redraft", ""},
	} {
		for token, want := range map[string]int{"": http.StatusUnauthorized, f.userToken: http.StatusForbidden} {
			resp := doRequest(t, ep.method, f.base+ep.path, token, ep.body)
			resp.Body.Close()
			if resp.StatusCode != want {
				t.Errorf("%s %s (token=%t): got %d, want %d", ep.method, ep.path, token != "", resp.StatusCode, want)
			}
		}
	}
	if f.studyCount() != 0 {
		t.Errorf("non-admins queued %d studies", f.studyCount())
	}
}

func TestAdminStudies_DraftQueuesAPlaceholderStudy(t *testing.T) {
	f := setupAdminStudies(t)
	status, body := f.do("POST", "/admin/studies/draft", `{"pmid":"39400002"}`)
	if status != http.StatusAccepted {
		t.Fatalf("POST /admin/studies/draft: got %d %s, want 202", status, body)
	}
	if strings.Contains(body, "SECRET ABSTRACT") || strings.Contains(body, "abstract") {
		t.Errorf("response leaked the abstract: %s", body)
	}
	var raw map[string]any
	json.Unmarshal([]byte(body), &raw)
	if raw["draft_state"] != "queued" || raw["draft_error"] != nil {
		t.Errorf("draft_state %v draft_error %v, want queued and null", raw["draft_state"], raw["draft_error"])
	}
	s := decodeStudy(t, body)
	if s.Status != db.StudyStatusDraft || s.AIDrafted || s.PublishedAt != nil || s.ReviewedBy != nil {
		t.Errorf("draft: status %q ai_drafted %v published_at %v reviewed_by %v", s.Status, s.AIDrafted, s.PublishedAt, s.ReviewedBy)
	}
	if *s.PMID != "39400002" || *s.DOI != "10.1519/jsc.0000000000004900" || s.Title != "Proximity to failure and hypertrophy" ||
		s.PublishedOn != "2024-09-01" || s.OpenAccessURL == nil || *s.OpenAccessURL != "https://oa.example/paper" ||
		s.Journal != "J Strength Cond Res" || fmt.Sprint(s.Authors) != "[Robinson ZP]" {
		t.Errorf("paper metadata not carried over: %+v", s)
	}
	if s.StudyType != nil || s.Takeaway != "" || s.Details != "" || len(s.Tags) != 0 {
		t.Errorf("placeholder already has drafted fields: %+v", s)
	}
	if attempts, claimed, by := f.queueRow(s.ID); attempts != 0 || claimed || strOrNil(by) != f.adminID {
		t.Errorf("queue columns: attempts %d claimed %v requested_by %s, want 0, false, the admin", attempts, claimed, strOrNil(by))
	}
	if f.source.abstractFetches != 0 {
		t.Errorf("queueing fetched the abstract %d times; the agent fetches it at claim time", f.source.abstractFetches)
	}

	resp := doRequest(t, "GET", f.base+"/studies/"+s.ID, f.userToken, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("public GET of a queued draft: got %d, want 404", resp.StatusCode)
	}
}

func TestAdminStudies_DraftOfAPaperWithoutAnAbstractIsStillQueued(t *testing.T) {
	f := setupAdminStudies(t)
	f.source.paper.Abstract = ""
	if s := f.queueDraft(); s.DraftState == nil || *s.DraftState != db.DraftStateQueued {
		t.Errorf("draft_state = %s, want queued", strOrNil(s.DraftState))
	}
}

func TestAdminStudies_DraftOfAnExistingPaperIsConflict(t *testing.T) {
	f := setupAdminStudies(t)
	existing := f.queueDraft()

	for _, body := range []string{`{"pmid":"39400002"}`, `{"doi":"https://doi.org/10.1519/JSC.0000000000004900"}`} {
		status, resp := f.do("POST", "/admin/studies/draft", body)
		if status != http.StatusConflict || !strings.Contains(resp, existing.ID) || !strings.Contains(resp, "study_exists") {
			t.Errorf("draft %s again: got %d %s, want 409 with the existing ID", body, status, resp)
		}
	}

	// Asked for by a DOI the study does not have, the paper's PMID still matches.
	f.source.paper.DOI = "10.9999/other-doi"
	status, resp := f.do("POST", "/admin/studies/draft", `{"doi":"10.9999/other-doi"}`)
	if status != http.StatusConflict || !strings.Contains(resp, existing.ID) {
		t.Errorf("match on the fetched PMID: got %d %s, want 409", status, resp)
	}
	if f.studyCount() != 1 {
		t.Errorf("studies %d, want 1", f.studyCount())
	}
}

func TestAdminStudies_DraftFailuresLeaveNoRow(t *testing.T) {
	f := setupAdminStudies(t)
	cases := []struct {
		name   string
		setup  func()
		body   string
		status int
	}{
		{"no publication date", func() { f.source.paper.PublishedOn = "" }, `{"pmid":"39400002"}`, http.StatusUnprocessableEntity},
		{"PubMed down", func() {
			f.source.err = &science.UpstreamError{Service: "PubMed", Err: errors.New("HTTP 500")}
		}, `{"pmid":"39400002"}`, http.StatusBadGateway},
		{"unknown paper", func() { f.source.err = nil; f.source.paper = nil }, `{"pmid":"39400002"}`, http.StatusNotFound},
		{"both identifiers", func() {}, `{"pmid":"1","doi":"10.1234/x"}`, http.StatusBadRequest},
		{"no identifier", func() {}, `{}`, http.StatusBadRequest},
		{"not an identifier", func() {}, `{"doi":"hello"}`, http.StatusBadRequest},
		{"bad JSON", func() {}, `{`, http.StatusBadRequest},
	}
	for _, c := range cases {
		c.setup()
		status, body := f.do("POST", "/admin/studies/draft", c.body)
		if status != c.status {
			t.Errorf("%s: got %d %s, want %d", c.name, status, body, c.status)
		}
		if n := f.studyCount(); n != 0 {
			t.Fatalf("%s: %d studies after a failed draft, want none", c.name, n)
		}
	}
}

func TestAdminStudies_ListGetAndUpdate(t *testing.T) {
	f := setupAdminStudies(t)
	s := f.queueDraft()
	f.fillDraft(s.ID)

	status, body := f.do("GET", "/admin/studies?status=draft", "")
	if status != http.StatusOK || !strings.Contains(body, s.ID) {
		t.Errorf("GET /admin/studies?status=draft: %d %s", status, body)
	}
	if _, body := f.do("GET", "/admin/studies?status=published", ""); strings.Contains(body, s.ID) {
		t.Errorf("draft listed under published: %s", body)
	}
	if status, _ := f.do("GET", "/admin/studies?status=deleted", ""); status != http.StatusBadRequest {
		t.Errorf("bad status filter: got %d, want 400", status)
	}

	if status, body := f.do("GET", "/admin/studies/"+s.ID, ""); status != http.StatusOK || decodeStudy(t, body).ID != s.ID {
		t.Errorf("GET draft: %d %s", status, body)
	}
	for _, id := range []string{"00000000-0000-0000-0000-000000000000", "nope"} {
		if status, _ := f.do("GET", "/admin/studies/"+id, ""); status != http.StatusNotFound {
			t.Errorf("GET /admin/studies/%s: got %d, want 404", id, status)
		}
	}

	edit := map[string]any{
		"pmid": "39400002", "doi": "10.1519/jsc.0000000000004900", "title": s.Title, "authors": s.Authors,
		"journal": s.Journal, "published_on": s.PublishedOn, "article_url": s.ArticleURL, "study_type": "rct",
		"population": s.Population, "takeaway": "Edited takeaway.", "details": s.Details,
		"limitations": s.Limitations, "tags": []string{"hypertrophy"},
	}
	raw, _ := json.Marshal(edit)
	status, body = f.do("PUT", "/admin/studies/"+s.ID, string(raw))
	if status != http.StatusOK {
		t.Fatalf("PUT: got %d %s", status, body)
	}
	if u := decodeStudy(t, body); u.Takeaway != "Edited takeaway." || fmt.Sprint(u.Tags) != "[hypertrophy]" ||
		!u.AIDrafted || u.Status != db.StudyStatusDraft {
		t.Errorf("updated = %+v", u)
	}

	edit["tags"] = []string{"hypertrophy", "bro_science"}
	raw, _ = json.Marshal(edit)
	if status, body := f.do("PUT", "/admin/studies/"+s.ID, string(raw)); status != http.StatusBadRequest {
		t.Errorf("PUT with a tag outside the taxonomy: got %d %s, want 400", status, body)
	}
	if status, _ := f.do("PUT", "/admin/studies/00000000-0000-0000-0000-000000000000", string(raw)); status != http.StatusNotFound {
		t.Errorf("PUT unknown: got %d, want 404", status)
	}
}

func TestAdminStudies_OnlyPublishMakesAStudyPublic(t *testing.T) {
	f := setupAdminStudies(t)
	s := f.queueDraft()
	f.fillDraft(s.ID)
	public := func() int {
		resp := doRequest(t, "GET", f.base+"/studies/"+s.ID, f.userToken, "")
		resp.Body.Close()
		return resp.StatusCode
	}

	status, body := f.do("POST", "/admin/studies/"+s.ID+"/publish", "")
	if status != http.StatusOK {
		t.Fatalf("publish: got %d %s", status, body)
	}
	p := decodeStudy(t, body)
	if p.Status != db.StudyStatusPublished || p.ReviewedBy == nil || *p.ReviewedBy != f.adminID || p.PublishedAt == nil {
		t.Errorf("published = %+v", p)
	}
	if public() != http.StatusOK {
		t.Error("published study not public")
	}
	if status, _ := f.do("POST", "/admin/studies/"+s.ID+"/redraft", ""); status != http.StatusConflict {
		t.Errorf("redraft of a published study: got %d, want 409", status)
	}

	if status, body := f.do("POST", "/admin/studies/"+s.ID+"/archive", ""); status != http.StatusOK ||
		decodeStudy(t, body).Status != db.StudyStatusArchived {
		t.Errorf("archive: got %d %s", status, body)
	}
	if public() != http.StatusNotFound {
		t.Error("archived study still public")
	}
	if status, _ := f.do("POST", "/admin/studies/"+s.ID+"/redraft", ""); status != http.StatusConflict {
		t.Errorf("redraft of an archived study: got %d, want 409", status)
	}
	for _, action := range []string{"publish", "archive", "redraft"} {
		if status, _ := f.do("POST", "/admin/studies/00000000-0000-0000-0000-000000000000/"+action, ""); status != http.StatusNotFound {
			t.Errorf("%s unknown: got %d, want 404", action, status)
		}
		if status, _ := f.do("POST", "/admin/studies/nope/"+action, ""); status != http.StatusNotFound {
			t.Errorf("%s bad id: got %d, want 404", action, status)
		}
	}
}

func TestAdminStudies_PublishRequiresAReviewableDraft(t *testing.T) {
	f := setupAdminStudies(t)
	// Seed an incomplete draft through the store, as an admin edit could
	// leave one.
	doi := "10.1234/untagged"
	untagged, err := db.NewStudyStore(f.pool).Create(context.Background(), db.StudyInput{
		DOI: &doi, Title: "Untagged", PublishedOn: "2024-01-01", ArticleURL: "https://doi.org/" + doi,
		Takeaway: "x", Details: "y",
	})
	if err != nil {
		t.Fatalf("seed: %v", err)
	}
	status, body := f.do("POST", "/admin/studies/"+untagged.ID+"/publish", "")
	if status != http.StatusUnprocessableEntity {
		t.Errorf("publish incomplete study: got %d %s, want 422", status, body)
	}
	if got := decodeStudyStatus(t, f, untagged.ID); got != db.StudyStatusDraft {
		t.Errorf("status after rejected publish = %q", got)
	}
}

// While the agent may still write a study, an admin cannot edit or publish
// it; once its draft has failed, they can.
func TestAdminStudies_PendingDraftBlocksEditAndPublish(t *testing.T) {
	f := setupAdminStudies(t)
	s := f.queueDraft()
	f.fillDraft(s.ID)
	edit, _ := json.Marshal(map[string]any{
		"pmid": "39400002", "title": s.Title, "published_on": s.PublishedOn, "article_url": s.ArticleURL,
		"study_type": "rct", "takeaway": "Hand-written takeaway.", "details": "Hand-written details.",
		"tags": []string{"hypertrophy"},
	})

	for _, state := range []string{db.DraftStateQueued, db.DraftStateDrafting} {
		f.setDraftState(s.ID, state, "")
		if status, body := f.do("PUT", "/admin/studies/"+s.ID, string(edit)); status != http.StatusConflict {
			t.Errorf("PUT while %s: got %d %s, want 409", state, status, body)
		}
		if status, body := f.do("POST", "/admin/studies/"+s.ID+"/publish", ""); status != http.StatusConflict {
			t.Errorf("publish while %s: got %d %s, want 409", state, status, body)
		}
		if got := decodeStudyStatus(t, f, s.ID); got != db.StudyStatusDraft {
			t.Errorf("status after blocked publish while %s = %q", state, got)
		}
	}
	if got, _ := db.NewStudyStore(f.pool).Get(context.Background(), s.ID); got.Takeaway == "Hand-written takeaway." {
		t.Error("a blocked PUT changed the study")
	}

	f.setDraftState(s.ID, db.DraftStateFailed, "paper has no abstract")
	status, body := f.do("PUT", "/admin/studies/"+s.ID, string(edit))
	if status != http.StatusOK {
		t.Fatalf("PUT after the draft failed: got %d %s, want 200", status, body)
	}
	if u := decodeStudy(t, body); u.Takeaway != "Hand-written takeaway." || strOrNil(u.DraftState) != "failed" ||
		strOrNil(u.DraftError) != "paper has no abstract" {
		t.Errorf("updated = takeaway %q draft_state %s draft_error %s", u.Takeaway, strOrNil(u.DraftState), strOrNil(u.DraftError))
	}
	status, body = f.do("POST", "/admin/studies/"+s.ID+"/publish", "")
	if status != http.StatusOK {
		t.Fatalf("publish after the draft failed: got %d %s, want 200", status, body)
	}
	if p := decodeStudy(t, body); p.Status != db.StudyStatusPublished || p.DraftState != nil || p.DraftError != nil {
		t.Errorf("published = status %q draft_state %s draft_error %s; publishing should clear the failure",
			p.Status, strOrNil(p.DraftState), strOrNil(p.DraftError))
	}
}

func TestAdminStudies_RedraftRequeues(t *testing.T) {
	f := setupAdminStudies(t)
	s := f.queueDraft()

	for _, state := range []string{db.DraftStateQueued, db.DraftStateDrafting} {
		f.setDraftState(s.ID, state, "")
		if status, body := f.do("POST", "/admin/studies/"+s.ID+"/redraft", ""); status != http.StatusConflict {
			t.Errorf("redraft while %s: got %d %s, want 409", state, status, body)
		}
	}
	if attempts, claimed, _ := f.queueRow(s.ID); attempts != 3 || !claimed {
		t.Errorf("a refused redraft touched the claim: attempts %d claimed %v", attempts, claimed)
	}

	// Retry of a failed draft, asked for by another admin.
	f.setDraftState(s.ID, db.DraftStateFailed, "gave up after 3 attempts")
	other := testutil.UserWithProfile(t, f.pool, "admin")
	resp := doRequest(t, "POST", f.base+"/admin/studies/"+s.ID+"/redraft", testutil.SignedToken(t, other, testSecret), "")
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("redraft of a failed draft: got %d %s, want 202", resp.StatusCode, raw)
	}
	if r := decodeStudy(t, string(raw)); strOrNil(r.DraftState) != "queued" || r.DraftError != nil {
		t.Errorf("after retry: draft_state %s draft_error %s, want queued and null", strOrNil(r.DraftState), strOrNil(r.DraftError))
	}
	if attempts, claimed, by := f.queueRow(s.ID); attempts != 0 || claimed || strOrNil(by) != other {
		t.Errorf("after retry: attempts %d claimed %v requested_by %s, want 0, false, the retrying admin", attempts, claimed, strOrNil(by))
	}

	// Redraft of a drafted study keeps what it has until the agent replaces it.
	f.fillDraft(s.ID)
	status, body := f.do("POST", "/admin/studies/"+s.ID+"/redraft", "")
	if status != http.StatusAccepted {
		t.Fatalf("redraft of a drafted study: got %d %s, want 202", status, body)
	}
	if r := decodeStudy(t, body); strOrNil(r.DraftState) != "queued" || r.Takeaway != "Train hard." || r.Status != db.StudyStatusDraft {
		t.Errorf("after redraft: draft_state %s takeaway %q status %q", strOrNil(r.DraftState), r.Takeaway, r.Status)
	}
}

func decodeStudyStatus(t *testing.T, f *studyAdminFixture, id string) string {
	t.Helper()
	_, body := f.do("GET", "/admin/studies/"+id, "")
	return decodeStudy(t, body).Status
}
