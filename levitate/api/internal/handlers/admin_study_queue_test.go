package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/science"
)

const validAIDraft = `{"study_type":"rct","population":"24 resistance-trained men, 18–30","sample_size":24,` +
	`"duration_weeks":8,"takeaway":"Lifting closer to failure built a bit more muscle.","details":"Two groups trained…",` +
	`"limitations":"Small sample of trained men; 8 weeks.","tags":["hypertrophy","proximity_to_failure"]}`

type claimResponse struct {
	Study db.Study `json:"study"`
	Paper struct {
		PMID     string `json:"pmid"`
		Title    string `json:"title"`
		Abstract string `json:"abstract"`
	} `json:"paper"`
	ToolSchema map[string]any `json:"tool_schema"`
}

// claim claims a study as the worker and decodes the 200.
func (f *studyAdminFixture) claim() claimResponse {
	f.t.Helper()
	status, body := f.do("POST", "/admin/studies/draft-queue/claim", "")
	if status != http.StatusOK {
		f.t.Fatalf("claim: got %d %s, want 200", status, body)
	}
	var c claimResponse
	if err := json.Unmarshal([]byte(body), &c); err != nil {
		f.t.Fatalf("decode claim %q: %v", body, err)
	}
	return c
}

func TestAdminStudyQueue_RequireAdmin(t *testing.T) {
	f := setupAdminStudies(t)
	s := f.queueDraft()
	for _, ep := range []struct{ method, path, body string }{
		{"POST", "/admin/studies/draft-queue/claim", ""},
		{"PUT", "/admin/studies/" + s.ID + "/ai-draft", validAIDraft},
		{"POST", "/admin/studies/" + s.ID + "/ai-draft/fail", `{"error":"boom"}`},
		{"POST", "/admin/studies/" + s.ID + "/ai-draft/release", ""},
	} {
		for token, want := range map[string]int{"": http.StatusUnauthorized, f.userToken: http.StatusForbidden} {
			resp := doRequest(t, ep.method, f.base+ep.path, token, ep.body)
			resp.Body.Close()
			if resp.StatusCode != want {
				t.Errorf("%s %s (token=%t): got %d, want %d", ep.method, ep.path, token != "", resp.StatusCode, want)
			}
		}
	}
	if attempts, claimed, _ := f.queueRow(s.ID); attempts != 0 || claimed {
		t.Errorf("non-admins touched the queue: attempts %d claimed %v", attempts, claimed)
	}
}

func TestAdminStudyQueue_ClaimEmptyQueueIs204(t *testing.T) {
	f := setupAdminStudies(t)
	if status, body := f.do("POST", "/admin/studies/draft-queue/claim", ""); status != http.StatusNoContent || body != "" {
		t.Errorf("claim an empty queue: got %d %q, want 204", status, body)
	}
	// A drafted study is not in the queue.
	s := f.queueDraft()
	f.fillDraft(s.ID)
	if status, _ := f.do("POST", "/admin/studies/draft-queue/claim", ""); status != http.StatusNoContent {
		t.Errorf("claim with only drafted studies: got %d, want 204", status)
	}
}

func TestAdminStudyQueue_ClaimHandsOverTheAbstractAndSchema(t *testing.T) {
	f := setupAdminStudies(t)
	s := f.queueDraft()
	c := f.claim()
	if c.Study.ID != s.ID || strOrNil(c.Study.DraftState) != db.DraftStateDrafting {
		t.Errorf("claimed study %s (%s), want %s drafting", c.Study.ID, strOrNil(c.Study.DraftState), s.ID)
	}
	if c.Paper.Abstract != "SECRET ABSTRACT" || c.Paper.PMID != "39400002" || c.Paper.Title != s.Title {
		t.Errorf("claimed paper = %+v", c.Paper)
	}
	props, _ := c.ToolSchema["properties"].(map[string]any)
	tags, _ := props["tags"].(map[string]any)
	items, _ := tags["items"].(map[string]any)
	if enum, _ := items["enum"].([]any); len(enum) != len(db.StudyTags) {
		t.Errorf("tool_schema tag enum = %v, want the taxonomy", items["enum"])
	}
	if attempts, claimed, _ := f.queueRow(s.ID); attempts != 1 || !claimed {
		t.Errorf("after claim: attempts %d claimed %v", attempts, claimed)
	}
	// The abstract went to the worker and nowhere else.
	if _, body := f.do("GET", "/admin/studies/"+s.ID, ""); strings.Contains(body, "SECRET ABSTRACT") {
		t.Errorf("the abstract was stored: %s", body)
	}
	if status, _ := f.do("POST", "/admin/studies/draft-queue/claim", ""); status != http.StatusNoContent {
		t.Errorf("claim while the only study is held: got %d, want 204", status)
	}
}

func TestAdminStudyQueue_ClaimFailsAPaperWithNoAbstractAndMovesOn(t *testing.T) {
	f := setupAdminStudies(t)
	first := f.queueDraft()
	doi, pmid := "10.1234/second", "39400003"
	second, err := db.NewStudyStore(f.pool).CreateQueued(context.Background(), db.StudyInput{
		DOI: &doi, PMID: &pmid, Title: "Second", PublishedOn: "2024-01-01", ArticleURL: "https://doi.org/" + doi,
	}, f.adminID)
	if err != nil {
		t.Fatalf("seed: %v", err)
	}
	f.source.noAbstract = map[string]bool{"39400002": true}

	if c := f.claim(); c.Study.ID != second.ID {
		t.Errorf("claimed %s, want the second study %s", c.Study.ID, second.ID)
	}
	_, body := f.do("GET", "/admin/studies/"+first.ID, "")
	if got := decodeStudy(t, body); strOrNil(got.DraftState) != db.DraftStateFailed || strOrNil(got.DraftError) != "paper has no abstract" {
		t.Errorf("no-abstract study: state %s error %s, want failed", strOrNil(got.DraftState), strOrNil(got.DraftError))
	}
	if attempts, claimed, _ := f.queueRow(first.ID); attempts != 1 || claimed {
		t.Errorf("no-abstract study: attempts %d claimed %v, want 1 and released", attempts, claimed)
	}
}

func TestAdminStudyQueue_ClaimFetchErrorSpendsTheAttempt(t *testing.T) {
	f := setupAdminStudies(t)
	s := f.queueDraft()
	f.source.err = &science.UpstreamError{Service: "PubMed", Err: errors.New("HTTP 500")}
	if status, body := f.do("POST", "/admin/studies/draft-queue/claim", ""); status != http.StatusBadGateway {
		t.Errorf("claim with PubMed down: got %d %s, want 502", status, body)
	}
	_, body := f.do("GET", "/admin/studies/"+s.ID, "")
	if got := decodeStudy(t, body); strOrNil(got.DraftState) != db.DraftStateQueued ||
		!strings.Contains(strOrNil(got.DraftError), "PubMed") {
		t.Errorf("after fetch error: state %s error %s, want queued with the error", strOrNil(got.DraftState), strOrNil(got.DraftError))
	}
	if attempts, claimed, _ := f.queueRow(s.ID); attempts != 1 || claimed {
		t.Errorf("after fetch error: attempts %d claimed %v, want 1 and released", attempts, claimed)
	}
}

func TestAdminStudyQueue_SubmitWritesTheDraft(t *testing.T) {
	f := setupAdminStudies(t)
	s := f.queueDraft()
	path := "/admin/studies/" + s.ID + "/ai-draft"
	if status, body := f.do("PUT", path, validAIDraft); status != http.StatusConflict {
		t.Errorf("submit while queued: got %d %s, want 409", status, body)
	}
	f.claim()

	for name, body := range map[string]string{
		"bad JSON":      `{`,
		"unknown tag":   strings.Replace(validAIDraft, `"proximity_to_failure"`, `"bro_science"`, 1),
		"unknown type":  strings.Replace(validAIDraft, `"rct"`, `"anecdote"`, 1),
		"no tags":       strings.Replace(validAIDraft, `["hypertrophy","proximity_to_failure"]`, `[]`, 1),
		"zero sample":   strings.Replace(validAIDraft, `"sample_size":24`, `"sample_size":0`, 1),
		"extra field":   strings.Replace(validAIDraft, `{"study_type"`, `{"abstract":"copied","study_type"`, 1),
		"empty details": strings.Replace(validAIDraft, `"Two groups trained…"`, `""`, 1),
	} {
		if status, resp := f.do("PUT", path, body); status != http.StatusUnprocessableEntity {
			t.Errorf("submit %s: got %d %s, want 422", name, status, resp)
		}
	}
	if attempts, claimed, _ := f.queueRow(s.ID); attempts != 1 || !claimed {
		t.Errorf("a rejected submit touched the claim: attempts %d claimed %v", attempts, claimed)
	}

	status, body := f.do("PUT", path, validAIDraft)
	if status != http.StatusOK {
		t.Fatalf("submit: got %d %s, want 200", status, body)
	}
	got := decodeStudy(t, body)
	if !got.AIDrafted || got.DraftState != nil || got.DraftError != nil || strOrNil(got.StudyType) != "rct" ||
		got.Takeaway != "Lifting closer to failure built a bit more muscle." || len(got.Tags) != 2 || got.Status != db.StudyStatusDraft {
		t.Errorf("submitted = %+v", got)
	}
	if attempts, claimed, _ := f.queueRow(s.ID); attempts != 0 || claimed {
		t.Errorf("after submit: attempts %d claimed %v, want cleared", attempts, claimed)
	}
	if status, _ := f.do("PUT", path, validAIDraft); status != http.StatusConflict {
		t.Errorf("submit twice: got %d, want 409", status)
	}
	// Drafted, it is the admin's again.
	if status, body := f.do("POST", "/admin/studies/"+s.ID+"/publish", ""); status != http.StatusOK {
		t.Errorf("publish the submitted draft: got %d %s", status, body)
	}
	for _, id := range []string{"00000000-0000-0000-0000-000000000000", "nope"} {
		if status, _ := f.do("PUT", "/admin/studies/"+id+"/ai-draft", validAIDraft); status != http.StatusNotFound {
			t.Errorf("submit %s: got %d, want 404", id, status)
		}
	}
}

func TestAdminStudyQueue_FailRequeuesThenGivesUp(t *testing.T) {
	f := setupAdminStudies(t)
	s := f.queueDraft()
	path := "/admin/studies/" + s.ID + "/ai-draft/fail"
	if status, body := f.do("POST", path, `{"error":"boom"}`); status != http.StatusConflict {
		t.Errorf("fail while queued: got %d %s, want 409", status, body)
	}
	for attempt := 1; attempt <= db.MaxDraftAttempts; attempt++ {
		f.claim()
		if attempt == 1 {
			for name, body := range map[string]string{"empty": `{"error":"  "}`, "missing": `{}`, "bad JSON": `{`} {
				if status, _ := f.do("POST", path, body); status != http.StatusBadRequest {
					t.Errorf("fail with %s error: got %d, want 400", name, status)
				}
			}
		}
		status, body := f.do("POST", path, `{"error":"malformed draft"}`)
		if status != http.StatusOK {
			t.Fatalf("fail %d: got %d %s", attempt, status, body)
		}
		want := db.DraftStateQueued
		if attempt == db.MaxDraftAttempts {
			want = db.DraftStateFailed
		}
		if got := decodeStudy(t, body); strOrNil(got.DraftState) != want || strOrNil(got.DraftError) != "malformed draft" {
			t.Errorf("after failure %d: state %s error %s, want %s", attempt, strOrNil(got.DraftState), strOrNil(got.DraftError), want)
		}
	}
	if status, _ := f.do("POST", "/admin/studies/draft-queue/claim", ""); status != http.StatusNoContent {
		t.Errorf("claim after the study failed: got %d, want 204", status)
	}
	if status, _ := f.do("POST", "/admin/studies/00000000-0000-0000-0000-000000000000/ai-draft/fail", `{"error":"x"}`); status != http.StatusNotFound {
		t.Errorf("fail unknown: got %d, want 404", status)
	}
}

func TestAdminStudyQueue_ReleaseReturnsTheStudyUntried(t *testing.T) {
	f := setupAdminStudies(t)
	s := f.queueDraft()
	path := "/admin/studies/" + s.ID + "/ai-draft/release"
	if status, body := f.do("POST", path, ""); status != http.StatusConflict {
		t.Errorf("release while queued: got %d %s, want 409", status, body)
	}
	f.claim()
	status, body := f.do("POST", path, "")
	if status != http.StatusOK {
		t.Fatalf("release: got %d %s", status, body)
	}
	if got := decodeStudy(t, body); strOrNil(got.DraftState) != db.DraftStateQueued {
		t.Errorf("released: state %s, want queued", strOrNil(got.DraftState))
	}
	if attempts, claimed, _ := f.queueRow(s.ID); attempts != 0 || claimed {
		t.Errorf("after release: attempts %d claimed %v, want 0 and false", attempts, claimed)
	}
	if c := f.claim(); c.Study.ID != s.ID {
		t.Errorf("reclaimed %s, want %s", c.Study.ID, s.ID)
	}
	if status, _ := f.do("POST", "/admin/studies/00000000-0000-0000-0000-000000000000/ai-draft/release", ""); status != http.StatusNotFound {
		t.Errorf("release unknown: got %d, want 404", status)
	}
}
