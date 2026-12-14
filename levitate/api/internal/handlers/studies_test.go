package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

type studyFixture struct {
	srv     string
	token   string
	store   *db.StudyStore
	userID  string
	ctx     context.Context
	t       *testing.T
	counter int
}

func setupStudyHandlers(t *testing.T) *studyFixture {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "study_tags", "studies")
	userID := testutil.UserWithProfile(t, pool, "user")
	return &studyFixture{
		srv: srv.URL + "/levitate/v1", token: testutil.SignedToken(t, userID, testSecret),
		store: db.NewStudyStore(pool), userID: userID, ctx: context.Background(), t: t,
	}
}

// study creates a study and moves it to status.
func (f *studyFixture) study(status, title, publishedOn string, tags ...string) *db.Study {
	f.t.Helper()
	f.counter++
	doi := fmt.Sprintf("10.1/h%d", f.counter)
	rct := "rct"
	s, err := f.store.Create(f.ctx, db.StudyInput{
		DOI: &doi, Title: title, PublishedOn: publishedOn, ArticleURL: "https://doi.org/" + doi,
		StudyType: &rct, Takeaway: "Train hard.", Details: "Details.", Tags: tags,
	})
	if err != nil {
		f.t.Fatalf("Create %q: %v", title, err)
	}
	if status != db.StudyStatusDraft {
		if s, err = f.store.Publish(f.ctx, s.ID, f.userID); err != nil {
			f.t.Fatalf("Publish %q: %v", title, err)
		}
	}
	if status == db.StudyStatusArchived {
		if s, err = f.store.Archive(f.ctx, s.ID); err != nil {
			f.t.Fatalf("Archive %q: %v", title, err)
		}
	}
	return s
}

func (f *studyFixture) list(query url.Values) (int, db.StudyPage) {
	f.t.Helper()
	resp := doRequest(f.t, "GET", f.srv+"/studies?"+query.Encode(), f.token, "")
	defer resp.Body.Close()
	var page db.StudyPage
	if resp.StatusCode == http.StatusOK {
		if err := json.NewDecoder(resp.Body).Decode(&page); err != nil {
			f.t.Fatalf("decode page: %v", err)
		}
	}
	return resp.StatusCode, page
}

func pageTitles(page db.StudyPage) string {
	titles := []string{}
	for _, s := range page.Studies {
		titles = append(titles, s.Title)
	}
	return fmt.Sprint(titles)
}

func TestStudies_RequireAuth(t *testing.T) {
	f := setupStudyHandlers(t)
	s := f.study(db.StudyStatusPublished, "Published", "2024-01-01", "strength")
	for _, path := range []string{"/studies", "/studies/tags", "/studies/" + s.ID} {
		resp := doRequest(t, "GET", f.srv+path, "", "")
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("GET %s without token: got %d, want 401", path, resp.StatusCode)
		}
	}
}

func TestStudies_ListTags(t *testing.T) {
	f := setupStudyHandlers(t)
	resp := doRequest(t, "GET", f.srv+"/studies/tags", f.token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /studies/tags: got %d, want 200", resp.StatusCode)
	}
	var tags []string
	if err := json.NewDecoder(resp.Body).Decode(&tags); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if fmt.Sprint(tags) != fmt.Sprint(db.StudyTags) {
		t.Errorf("tags = %v, want %v", tags, db.StudyTags)
	}
}

func TestStudies_ListShowsOnlyPublishedNewestFirst(t *testing.T) {
	f := setupStudyHandlers(t)
	f.study(db.StudyStatusDraft, "Draft squat", "2024-06-01", "strength")
	f.study(db.StudyStatusArchived, "Archived squat", "2024-05-01", "strength")
	f.study(db.StudyStatusPublished, "Older squat", "2023-01-01", "strength")
	f.study(db.StudyStatusPublished, "Newer squat", "2024-01-01", "strength", "protein")

	for _, query := range []url.Values{{}, {"q": {"squat"}}, {"tag": {"strength"}}} {
		status, page := f.list(query)
		if status != http.StatusOK {
			t.Fatalf("GET /studies?%s: got %d, want 200", query.Encode(), status)
		}
		if got := pageTitles(page); got != "[Newer squat Older squat]" {
			t.Errorf("GET /studies?%s = %s, want only published, newest first", query.Encode(), got)
		}
	}

	if _, page := f.list(url.Values{"tag": {"protein"}}); pageTitles(page) != "[Newer squat]" {
		t.Errorf("tag=protein = %s, want [Newer squat]", pageTitles(page))
	}
	if _, page := f.list(url.Values{"q": {"deadlift"}}); len(page.Studies) != 0 {
		t.Errorf("q=deadlift = %s, want nothing", pageTitles(page))
	}
}

func TestStudies_ListPaginates(t *testing.T) {
	f := setupStudyHandlers(t)
	for i := 0; i < 3; i++ {
		f.study(db.StudyStatusPublished, fmt.Sprintf("Study %d", i), fmt.Sprintf("2024-0%d-01", i+1), "strength")
	}

	_, first := f.list(url.Values{"limit": {"2"}})
	if pageTitles(first) != "[Study 2 Study 1]" || first.NextCursor == nil {
		t.Fatalf("first page = %s, next_cursor %v", pageTitles(first), first.NextCursor)
	}
	_, second := f.list(url.Values{"limit": {"2"}, "cursor": {*first.NextCursor}})
	if pageTitles(second) != "[Study 0]" || second.NextCursor != nil {
		t.Errorf("second page = %s, next_cursor %v", pageTitles(second), second.NextCursor)
	}
}

func TestStudies_ListRejectsBadInput(t *testing.T) {
	f := setupStudyHandlers(t)
	for _, query := range []url.Values{
		{"tag": {"bro_science"}},
		{"cursor": {"garbage!"}},
		{"limit": {"0"}},
		{"limit": {"500"}},
	} {
		if status, _ := f.list(query); status != http.StatusBadRequest {
			t.Errorf("GET /studies?%s: got %d, want 400", query.Encode(), status)
		}
	}
}

func TestStudies_GetReturnsOnlyPublished(t *testing.T) {
	f := setupStudyHandlers(t)
	live := f.study(db.StudyStatusPublished, "Live", "2024-01-01", "strength")
	draft := f.study(db.StudyStatusDraft, "Draft", "2024-01-01", "strength")
	archived := f.study(db.StudyStatusArchived, "Archived", "2024-01-01", "strength")

	resp := doRequest(t, "GET", f.srv+"/studies/"+live.ID, f.token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET published study: got %d, want 200", resp.StatusCode)
	}
	var got db.Study
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.ID != live.ID || got.Takeaway != "Train hard." || fmt.Sprint(got.Tags) != "[strength]" {
		t.Errorf("study = %+v", got)
	}

	for _, id := range []string{draft.ID, archived.ID, "00000000-0000-0000-0000-000000000000", "not-a-uuid"} {
		resp := doRequest(t, "GET", f.srv+"/studies/"+id, f.token, "")
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("GET /studies/%s: got %d, want 404", id, resp.StatusCode)
		}
	}
}
