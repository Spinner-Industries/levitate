package science_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/science"
)

type fakePubMed struct {
	abstracts map[string]string
	ids       []string
	total     int
	papers    map[string]science.Paper
	byDOI     map[string]string
	searchErr error
	searches  []string
}

func (f *fakePubMed) Search(_ context.Context, term string, lookbackDays, start, max int) ([]string, int, error) {
	f.searches = append(f.searches, fmt.Sprintf("%s|%d|%d|%d", term, lookbackDays, start, max))
	if f.searchErr != nil {
		return nil, 0, f.searchErr
	}
	return f.ids, f.total, nil
}

func (f *fakePubMed) Summaries(_ context.Context, pmids []string) ([]science.Paper, error) {
	papers := []science.Paper{}
	for _, id := range pmids {
		if p, ok := f.papers[id]; ok {
			papers = append(papers, p)
		}
	}
	return papers, nil
}

func (f *fakePubMed) FindByDOI(_ context.Context, doi string) (string, error) {
	if f.searchErr != nil {
		return "", f.searchErr
	}
	if id, ok := f.byDOI[doi]; ok {
		return id, nil
	}
	return "", science.ErrNotFound
}

func (f *fakePubMed) Abstract(_ context.Context, pmid string) (string, error) {
	if a, ok := f.abstracts[pmid]; ok {
		return a, nil
	}
	return "", science.ErrNotFound
}

type fakeOpenAlex map[string]science.Paper

func (f fakeOpenAlex) Work(_ context.Context, doi string) (*science.Paper, error) {
	if p, ok := f[doi]; ok {
		return &p, nil
	}
	return nil, science.ErrNotFound
}

type fakeUnpaywall struct {
	urls map[string]string
	err  error
}

func (f fakeUnpaywall) OpenAccessURL(_ context.Context, doi string) (string, error) {
	return f.urls[doi], f.err
}

func newService(pm *fakePubMed) *science.Service {
	return &science.Service{
		PubMed:    pm,
		OpenAlex:  fakeOpenAlex{"10.1234/preprint": {DOI: "10.1234/preprint", Title: "Preprint"}},
		Unpaywall: fakeUnpaywall{urls: map[string]string{"10.1234/a": "https://oa.example/a"}},
		Config:    science.Config{Queries: []string{"hypertrophy[tiab]", "protein[tiab]"}, LookbackDays: 60},
	}
}

func TestService_FeedIsNewestFirstAndPaginates(t *testing.T) {
	pm := &fakePubMed{ids: []string{"1", "2", "3"}, total: 45, papers: map[string]science.Paper{
		"1": {PMID: "1", PublishedOn: "2024-09-01"},
		"2": {PMID: "2", PublishedOn: "2024-10-10"},
		"3": {PMID: "3", PublishedOn: "2024-09-15"},
	}}
	svc := newService(pm)
	page, err := svc.Feed(context.Background(), "", "")
	if err != nil {
		t.Fatalf("Feed: %v", err)
	}
	var order []string
	for _, p := range page.Papers {
		order = append(order, p.PMID)
	}
	if fmt.Sprint(order) != "[2 3 1]" {
		t.Errorf("order = %v, want newest first", order)
	}
	if page.NextCursor == nil || *page.NextCursor != "3" {
		t.Errorf("next cursor = %v, want 3", page.NextCursor)
	}
	if want := "(hypertrophy[tiab]) OR (protein[tiab])|60|0|20"; pm.searches[0] != want {
		t.Errorf("search = %q, want %q", pm.searches[0], want)
	}

	if _, err := svc.Feed(context.Background(), "deload", "40"); err != nil {
		t.Fatalf("Feed page 3: %v", err)
	}
	if want := "deload|60|40|20"; pm.searches[1] != want {
		t.Errorf("search = %q, want %q", pm.searches[1], want)
	}

	pm.total = 3
	last, _ := svc.Feed(context.Background(), "sleep", "")
	if last.NextCursor != nil {
		t.Errorf("last page next cursor = %q, want none", *last.NextCursor)
	}

	for _, bad := range []string{"abc", "-1"} {
		if _, err := svc.Feed(context.Background(), "", bad); !errors.Is(err, science.ErrInvalidCursor) {
			t.Errorf("cursor %q: got %v, want ErrInvalidCursor", bad, err)
		}
	}
}

func TestService_FeedCachesPagesForAShortTTL(t *testing.T) {
	pm := &fakePubMed{ids: []string{"1"}, total: 1, papers: map[string]science.Paper{"1": {PMID: "1"}}}
	svc := newService(pm)
	now := time.Date(2024, 10, 16, 12, 0, 0, 0, time.UTC)
	svc.Now = func() time.Time { return now }
	ctx := context.Background()

	svc.Feed(ctx, "", "")
	svc.Feed(ctx, "", "")
	if len(pm.searches) != 1 {
		t.Errorf("%d searches for a repeated page, want 1", len(pm.searches))
	}
	svc.Feed(ctx, "", "20")
	if len(pm.searches) != 2 {
		t.Errorf("another page should miss the cache")
	}
	now = now.Add(11 * time.Minute)
	svc.Feed(ctx, "", "")
	if len(pm.searches) != 3 {
		t.Errorf("an expired page should be fetched again")
	}

	pm.searchErr = &science.UpstreamError{Service: "PubMed", Err: errors.New("HTTP 429")}
	if _, err := svc.Feed(ctx, "new", ""); !errors.As(err, new(*science.UpstreamError)) {
		t.Errorf("upstream failure: got %v", err)
	}
}

func TestService_Lookup(t *testing.T) {
	pm := &fakePubMed{
		papers: map[string]science.Paper{"11": {PMID: "11", DOI: "10.1234/a", Title: "Indexed"}},
		byDOI:  map[string]string{"10.1234/a": "11"},
	}
	svc := newService(pm)
	ctx := context.Background()

	byPMID, err := svc.Lookup(ctx, "11")
	if err != nil || byPMID.Title != "Indexed" || !byPMID.OpenAccess || byPMID.OpenAccessURL != "https://oa.example/a" {
		t.Errorf("by PMID = %+v, %v", byPMID, err)
	}
	if byDOI, err := svc.Lookup(ctx, "https://doi.org/10.1234/A"); err != nil || byDOI.PMID != "11" {
		t.Errorf("by DOI = %+v, %v", byDOI, err)
	}
	if fallback, err := svc.Lookup(ctx, "10.1234/preprint"); err != nil || fallback.Title != "Preprint" {
		t.Errorf("OpenAlex fallback = %+v, %v", fallback, err)
	}
	for id, want := range map[string]error{"99": science.ErrNotFound, "10.1234/nowhere": science.ErrNotFound, "nope": science.ErrInvalidID} {
		if _, err := svc.Lookup(ctx, id); !errors.Is(err, want) {
			t.Errorf("Lookup(%q): got %v, want %v", id, err, want)
		}
	}

	svc.Unpaywall = fakeUnpaywall{err: &science.UpstreamError{Service: "Unpaywall", Err: errors.New("HTTP 500")}}
	if _, err := svc.Lookup(ctx, "11"); !errors.As(err, new(*science.UpstreamError)) {
		t.Errorf("Unpaywall failure: got %v, want UpstreamError", err)
	}
	svc.Unpaywall = nil
	if p, err := svc.Lookup(ctx, "11"); err != nil || p.OpenAccess {
		t.Errorf("without Unpaywall = %+v, %v", p, err)
	}
}

func TestService_PaperForDraftingAddsTheAbstract(t *testing.T) {
	pm := &fakePubMed{
		papers:    map[string]science.Paper{"11": {PMID: "11", DOI: "10.1234/a"}, "12": {PMID: "12"}},
		abstracts: map[string]string{"11": "PubMed abstract."},
	}
	svc := newService(pm)
	svc.OpenAlex = fakeOpenAlex{
		"10.1234/preprint": {DOI: "10.1234/preprint", Title: "Preprint", Abstract: "OpenAlex abstract."},
	}
	ctx := context.Background()

	if p, err := svc.PaperForDrafting(ctx, "11"); err != nil || p.Abstract != "PubMed abstract." {
		t.Errorf("PubMed paper = %+v, %v", p, err)
	}
	if p, err := svc.PaperForDrafting(ctx, "10.1234/preprint"); err != nil || p.Abstract != "OpenAlex abstract." {
		t.Errorf("OpenAlex paper = %+v, %v", p, err)
	}
	if _, err := svc.PaperForDrafting(ctx, "12"); !errors.Is(err, science.ErrNoAbstract) {
		t.Errorf("no abstract anywhere: got %v, want ErrNoAbstract", err)
	}
	if _, err := svc.PaperForDrafting(ctx, "99"); !errors.Is(err, science.ErrNotFound) {
		t.Errorf("unknown paper: got %v, want ErrNotFound", err)
	}
}
