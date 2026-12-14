package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/science"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

type fakeScience struct {
	page   *science.FeedPage
	paper  *science.Paper
	err    error
	cursor string
	// abstractFetches counts PaperForDrafting calls; queueing a draft must
	// not fetch the abstract.
	abstractFetches int
	// noAbstract lists ids PaperForDrafting finds no abstract for.
	noAbstract map[string]bool
}

func (f *fakeScience) Feed(ctx context.Context, query, cursor string) (*science.FeedPage, error) {
	f.cursor = cursor
	return f.page, f.err
}

func (f *fakeScience) Lookup(ctx context.Context, id string) (*science.Paper, error) {
	if f.err != nil {
		return nil, f.err
	}
	if _, _, err := science.ParseID(id); err != nil {
		return nil, err
	}
	if f.paper == nil {
		return nil, science.ErrNotFound
	}
	return f.paper, nil
}

func (f *fakeScience) PaperForDrafting(ctx context.Context, id string) (*science.Paper, error) {
	f.abstractFetches++
	if f.noAbstract[id] {
		return nil, science.ErrNoAbstract
	}
	paper, err := f.Lookup(ctx, id)
	if err != nil {
		return nil, err
	}
	if paper.Abstract == "" {
		return nil, science.ErrNoAbstract
	}
	copied := *paper
	return &copied, nil
}

type scienceFixture struct {
	url        string
	adminToken string
	userToken  string
}

func setupAdminScience(t *testing.T, fake *fakeScience) scienceFixture {
	pool := testutil.Connect(t)
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{Science: fake})
	testutil.Truncate(t, pool, "study_tags", "studies")
	doi := "10.1519/JSC.0000000000004900"
	if _, err := db.NewStudyStore(pool).Create(context.Background(), db.StudyInput{
		DOI: &doi, Title: "Imported", PublishedOn: "2024-09-01", ArticleURL: "https://doi.org/" + doi,
	}); err != nil {
		t.Fatalf("seed study: %v", err)
	}
	return scienceFixture{
		url:        srv.URL + "/levitate/v1/admin/science",
		adminToken: testutil.SignedToken(t, testutil.UserWithProfile(t, pool, "admin"), testSecret),
		userToken:  testutil.SignedToken(t, testutil.UserWithProfile(t, pool, "user"), testSecret),
	}
}

func recentPapers() *science.FeedPage {
	next := "20"
	return &science.FeedPage{
		Papers: []science.Paper{
			{PMID: "39400003", DOI: "10.1007/s40279-024-02069-2", Title: "Newest", PublishedOn: "2024-10-10",
				PublicationTypes: []string{"Meta-Analysis"}, OpenAccess: true, Abstract: "SECRET ABSTRACT"},
			{PMID: "39400002", DOI: "10.1519/jsc.0000000000004900", Title: "Imported", PublishedOn: "2024-09-01",
				PublicationTypes: []string{"Randomized Controlled Trial"}},
		},
		NextCursor: &next,
	}
}

func TestAdminScience_RequiresAdmin(t *testing.T) {
	f := setupAdminScience(t, &fakeScience{page: recentPapers()})
	for _, path := range []string{"/feed", "/lookup?id=39400003"} {
		resp := doRequest(t, "GET", f.url+path, "", "")
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("GET %s without token: got %d, want 401", path, resp.StatusCode)
		}
		resp = doRequest(t, "GET", f.url+path, f.userToken, "")
		resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Errorf("GET %s as non-admin: got %d, want 403", path, resp.StatusCode)
		}
	}
}

func TestAdminScience_FeedFlagsImportedPapersAndHidesAbstracts(t *testing.T) {
	fake := &fakeScience{page: recentPapers()}
	f := setupAdminScience(t, fake)
	resp := doRequest(t, "GET", f.url+"/feed?cursor=0", f.adminToken, "")
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /feed: got %d, want 200: %s", resp.StatusCode, body)
	}
	if strings.Contains(string(body), "SECRET ABSTRACT") || strings.Contains(string(body), "abstract") {
		t.Errorf("feed leaked an abstract: %s", body)
	}
	var page struct {
		Papers []struct {
			PMID             string   `json:"pmid"`
			Title            string   `json:"title"`
			PublicationTypes []string `json:"publication_types"`
			OpenAccess       bool     `json:"open_access"`
			AlreadyImported  bool     `json:"already_imported"`
		} `json:"papers"`
		NextCursor *string `json:"next_cursor"`
	}
	if err := json.Unmarshal(body, &page); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(page.Papers) != 2 || page.Papers[0].Title != "Newest" || page.NextCursor == nil || *page.NextCursor != "20" {
		t.Fatalf("page = %+v", page)
	}
	if page.Papers[0].AlreadyImported || !page.Papers[1].AlreadyImported {
		t.Errorf("already_imported = %v, %v; want false, true (DOI matched case-insensitively)",
			page.Papers[0].AlreadyImported, page.Papers[1].AlreadyImported)
	}
	if !page.Papers[0].OpenAccess || len(page.Papers[1].PublicationTypes) != 1 {
		t.Errorf("metadata lost: %+v", page.Papers)
	}
	if fake.cursor != "0" {
		t.Errorf("cursor passed = %q", fake.cursor)
	}
}

func TestAdminScience_FeedErrors(t *testing.T) {
	fake := &fakeScience{err: science.ErrInvalidCursor}
	f := setupAdminScience(t, fake)
	expect := func(want int, contains string) {
		t.Helper()
		resp := doRequest(t, "GET", f.url+"/feed", f.adminToken, "")
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != want || !strings.Contains(string(body), contains) {
			t.Errorf("GET /feed: got %d %q, want %d containing %q", resp.StatusCode, body, want, contains)
		}
	}
	expect(http.StatusBadRequest, "invalid cursor")

	fake.err = &science.UpstreamError{Service: "PubMed", Err: errors.New("HTTP 429")}
	expect(http.StatusBadGateway, "PubMed request failed: HTTP 429")

	fake.err = errors.New("boom")
	expect(http.StatusInternalServerError, "internal error")
}

func TestAdminScience_Lookup(t *testing.T) {
	fake := &fakeScience{paper: &science.Paper{
		PMID: "39400002", DOI: "10.1519/jsc.0000000000004900", Title: "Imported", Abstract: "SECRET ABSTRACT",
	}}
	f := setupAdminScience(t, fake)

	resp := doRequest(t, "GET", f.url+"/lookup?id=10.1519/JSC.0000000000004900", f.adminToken, "")
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /lookup: got %d, want 200: %s", resp.StatusCode, body)
	}
	var paper struct {
		Title           string `json:"title"`
		AlreadyImported bool   `json:"already_imported"`
	}
	if err := json.Unmarshal(body, &paper); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if paper.Title != "Imported" || !paper.AlreadyImported || strings.Contains(string(body), "SECRET") {
		t.Errorf("lookup = %s", body)
	}

	for query, want := range map[string]int{"": 400, "?id=hello": 400, "?id=12345": 404} {
		if query == "?id=12345" {
			fake.paper = nil
		}
		resp := doRequest(t, "GET", f.url+"/lookup"+query, f.adminToken, "")
		resp.Body.Close()
		if resp.StatusCode != want {
			t.Errorf("GET /lookup%s: got %d, want %d", query, resp.StatusCode, want)
		}
	}

	fake.err = &science.UpstreamError{Service: "OpenAlex", Err: context.DeadlineExceeded}
	resp = doRequest(t, "GET", f.url+"/lookup?id=12345", f.adminToken, "")
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadGateway || !strings.Contains(string(body), "OpenAlex") {
		t.Errorf("upstream timeout: got %d %q, want 502 naming OpenAlex", resp.StatusCode, body)
	}
}
