package science_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/science"
)

// fixtureServer serves testdata files (recorded responses) by request path
// and records every request it gets.
func fixtureServer(t *testing.T, routes map[string]string) (*httptest.Server, *[]*http.Request) {
	t.Helper()
	var requests []*http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r)
		file, ok := routes[r.URL.EscapedPath()]
		if !ok {
			http.NotFound(w, r)
			return
		}
		if code, isCode := map[string]int{"500": 500, "429": 429}[file]; isCode {
			http.Error(w, "upstream down", code)
			return
		}
		body, err := os.ReadFile(filepath.Join("testdata", file))
		if err != nil {
			t.Errorf("read fixture %s: %v", file, err)
		}
		w.Write(body)
	}))
	t.Cleanup(srv.Close)
	return srv, &requests
}

func newPubMed(baseURL, apiKey string) *science.PubMed {
	c := science.NewPubMed("science@example.com", apiKey)
	c.BaseURL = baseURL
	c.MinInterval = 0
	return c
}

func TestPubMed_SearchSendsNCBIParamsAndParsesIDs(t *testing.T) {
	srv, reqs := fixtureServer(t, map[string]string{"/esearch.fcgi": "esearch.json"})
	ids, total, err := newPubMed(srv.URL, "key123").Search(context.Background(), `"resistance training"[tiab]`, 60, 20, 3)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if fmt.Sprint(ids) != "[39400003 39400002 39400001]" || total != 57 {
		t.Errorf("ids %v total %d", ids, total)
	}
	q := (*reqs)[0].URL.Query()
	want := url.Values{
		"db": {"pubmed"}, "tool": {"levitate"}, "email": {"science@example.com"}, "api_key": {"key123"},
		"term": {`"resistance training"[tiab]`}, "sort": {"pub_date"}, "datetype": {"pdat"}, "reldate": {"60"},
		"retstart": {"20"}, "retmax": {"3"}, "retmode": {"json"},
	}
	for k, v := range want {
		if q.Get(k) != v[0] {
			t.Errorf("param %s = %q, want %q", k, q.Get(k), v[0])
		}
	}
}

func TestPubMed_SearchWithoutAPIKeyOmitsItAndIsThrottled(t *testing.T) {
	srv, reqs := fixtureServer(t, map[string]string{"/esearch.fcgi": "esearch.json"})
	c := science.NewPubMed("science@example.com", "")
	c.BaseURL = srv.URL
	if c.MinInterval < 334*time.Millisecond {
		t.Errorf("keyless interval %v allows more than 3 requests a second", c.MinInterval)
	}
	c.MinInterval = 50 * time.Millisecond
	start := time.Now()
	for i := 0; i < 3; i++ {
		if _, _, err := c.Search(context.Background(), "x", 0, 0, 1); err != nil {
			t.Fatalf("Search: %v", err)
		}
	}
	if elapsed := time.Since(start); elapsed < 100*time.Millisecond {
		t.Errorf("3 requests took %v, want them spaced by MinInterval", elapsed)
	}
	if q := (*reqs)[0].URL.Query(); q.Has("api_key") || q.Has("reldate") {
		t.Errorf("unexpected params: %v", q)
	}
}

func TestPubMed_UpstreamFailuresAreUpstreamErrors(t *testing.T) {
	srv, _ := fixtureServer(t, map[string]string{"/esearch.fcgi": "esearch_error.json", "/esummary.fcgi": "500"})
	c := newPubMed(srv.URL, "")
	var upstream *science.UpstreamError
	if _, _, err := c.Search(context.Background(), "x", 0, 0, 1); !errors.As(err, &upstream) {
		t.Errorf("esearch ERROR body: got %v, want UpstreamError", err)
	}
	if _, err := c.Summaries(context.Background(), []string{"1"}); !errors.As(err, &upstream) || upstream.Service != "PubMed" {
		t.Errorf("HTTP 500: got %v, want PubMed UpstreamError", err)
	}

	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
	}))
	defer slow.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, _, err := newPubMed(slow.URL, "").Search(ctx, "x", 0, 0, 1); !errors.As(err, &upstream) {
		t.Errorf("timeout: got %v, want UpstreamError", err)
	}
}

func TestPubMed_SummariesParsesMetadataInOrder(t *testing.T) {
	srv, reqs := fixtureServer(t, map[string]string{"/esummary.fcgi": "esummary.json"})
	papers, err := newPubMed(srv.URL, "").Summaries(context.Background(), []string{"39400003", "39400002", "39400001", "1"})
	if err != nil {
		t.Fatalf("Summaries: %v", err)
	}
	if got := (*reqs)[0].URL.Query().Get("id"); got != "39400003,39400002,39400001,1" {
		t.Errorf("id param = %q", got)
	}
	if len(papers) != 3 {
		t.Fatalf("got %d papers, want 3 (unknown PMIDs dropped)", len(papers))
	}
	p := papers[0]
	if p.PMID != "39400003" || p.DOI != "10.1007/s40279-024-02069-2" || p.PublishedOn != "2024-10-10" ||
		p.Journal != "Sports medicine (Auckland, N.Z.)" || fmt.Sprint(p.PublicationTypes) != "[Journal Article Meta-Analysis]" ||
		fmt.Sprint(p.Authors) != "[Pelland JC Zourdos MC]" || !p.OpenAccess ||
		p.OpenAccessURL != "https://pmc.ncbi.nlm.nih.gov/articles/PMC1234567/" ||
		p.ArticleURL != "https://doi.org/10.1007/s40279-024-02069-2" {
		t.Errorf("paper 0 = %+v", p)
	}
	if papers[1].OpenAccess {
		t.Errorf("paper without a PMC id marked open access")
	}
	if p := papers[2]; p.Journal != "Nutrients" || p.DOI != "" || p.ArticleURL != "https://pubmed.ncbi.nlm.nih.gov/39400001/" {
		t.Errorf("paper 2 = %+v, want the short journal name and a PubMed link", p)
	}
}

func TestPubMed_FindByDOI(t *testing.T) {
	srv, reqs := fixtureServer(t, map[string]string{"/esearch.fcgi": "esearch.json"})
	pmid, err := newPubMed(srv.URL, "").FindByDOI(context.Background(), "10.1519/jsc.0000000000004900")
	if err != nil || pmid != "39400003" {
		t.Errorf("FindByDOI = %q, %v", pmid, err)
	}
	if got := (*reqs)[0].URL.Query().Get("term"); got != `"10.1519/jsc.0000000000004900"[doi]` {
		t.Errorf("term = %q", got)
	}
}

func TestPubMed_AbstractIsReadButNeverSerialized(t *testing.T) {
	srv, _ := fixtureServer(t, map[string]string{"/efetch.fcgi": "efetch.xml"})
	abstract, err := newPubMed(srv.URL, "").Abstract(context.Background(), "39400003")
	if err != nil {
		t.Fatalf("Abstract: %v", err)
	}
	want := "BACKGROUND: Volume and frequency are key variables.\n\nCONCLUSIONS: More sets & more growth."
	if abstract != want {
		t.Errorf("abstract = %q, want %q", abstract, want)
	}
}

func TestOpenAlex_Work(t *testing.T) {
	srv, reqs := fixtureServer(t, map[string]string{"/works/doi:10.31236/osf.io/abcd1": "openalex_work.json"})
	c := science.NewOpenAlex("science@example.com")
	c.BaseURL = srv.URL
	p, err := c.Work(context.Background(), "10.31236/osf.io/abcd1")
	if err != nil {
		t.Fatalf("Work: %v", err)
	}
	if (*reqs)[0].URL.Query().Get("mailto") != "science@example.com" {
		t.Errorf("mailto not sent: %v", (*reqs)[0].URL)
	}
	if p.DOI != "10.31236/osf.io/abcd1" || p.Title != "Lengthened partials and hypertrophy: a preprint" ||
		p.Journal != "SportRxiv" || p.PublishedOn != "2024-09-20" || !p.OpenAccess ||
		p.OpenAccessURL != "https://sportrxiv.org/index.php/server/preprint/view/400" ||
		fmt.Sprint(p.Authors) != "[Milo Wolf]" || fmt.Sprint(p.PublicationTypes) != "[preprint]" ||
		p.Abstract != "Lengthened partials grew the calves more the" {
		t.Errorf("paper = %+v", p)
	}
	if _, err := c.Work(context.Background(), "10.1/missing"); !errors.Is(err, science.ErrNotFound) {
		t.Errorf("unknown DOI: got %v, want ErrNotFound", err)
	}
}

func TestUnpaywall_OpenAccessURL(t *testing.T) {
	srv, reqs := fixtureServer(t, map[string]string{
		"/10.1519/jsc.0000000000004900": "unpaywall.json",
		"/10.1007/s40279-024-02069-2":   "unpaywall_closed.json",
		"/10.1/down":                    "500",
	})
	c := science.NewUnpaywall("science@example.com")
	c.BaseURL = srv.URL
	ctx := context.Background()

	if u, err := c.OpenAccessURL(ctx, "10.1519/jsc.0000000000004900"); err != nil || u != "https://journals.lww.com/nsca-jscr/fulltext/2024/09000/x.aspx" {
		t.Errorf("open paper = %q, %v", u, err)
	}
	if (*reqs)[0].URL.Query().Get("email") != "science@example.com" {
		t.Errorf("email not sent: %v", (*reqs)[0].URL)
	}
	if u, err := c.OpenAccessURL(ctx, "10.1007/s40279-024-02069-2"); err != nil || u != "" {
		t.Errorf("closed paper = %q, %v", u, err)
	}
	if u, err := c.OpenAccessURL(ctx, "10.1/unknown"); err != nil || u != "" {
		t.Errorf("unknown DOI = %q, %v; want no URL and no error", u, err)
	}
	var upstream *science.UpstreamError
	if _, err := c.OpenAccessURL(ctx, "10.1/down"); !errors.As(err, &upstream) || upstream.Service != "Unpaywall" {
		t.Errorf("HTTP 500: got %v, want Unpaywall UpstreamError", err)
	}
}

func TestParseID(t *testing.T) {
	for raw, want := range map[string][2]string{
		"39400003":                             {"39400003", ""},
		" PMID: 39400003 ":                     {"39400003", ""},
		"https://pubmed.ncbi.nlm.nih.gov/123/": {"123", ""},
		"10.1519/JSC.0000000000004900":         {"", "10.1519/jsc.0000000000004900"},
		"doi:10.1007/s40279-024-02069-2":       {"", "10.1007/s40279-024-02069-2"},
		"https://doi.org/10.31236/osf.io/abc":  {"", "10.31236/osf.io/abc"},
	} {
		pmid, doi, err := science.ParseID(raw)
		if err != nil || pmid != want[0] || doi != want[1] {
			t.Errorf("ParseID(%q) = %q, %q, %v; want %v", raw, pmid, doi, err, want)
		}
	}
	for _, bad := range []string{"", "hello", "10.1/", "12345678901", "doi:"} {
		if _, _, err := science.ParseID(bad); !errors.Is(err, science.ErrInvalidID) {
			t.Errorf("ParseID(%q): got %v, want ErrInvalidID", bad, err)
		}
	}
}

func TestUserAgent(t *testing.T) {
	if got := science.UserAgent("https://levitate.example"); got != "Levitate/1.0 (https://levitate.example)" {
		t.Errorf("UserAgent(site) = %q", got)
	}
	if got := science.UserAgent(""); got != "Levitate/1.0" {
		t.Errorf("UserAgent(\"\") = %q", got)
	}
}

func TestConfigFromEnv(t *testing.T) {
	t.Setenv("SCIENCE_PUBMED_QUERIES", `["hypertrophy[tiab]","\"strength training\"[tiab]"]`)
	t.Setenv("SCIENCE_LOOKBACK_DAYS", "30")
	t.Setenv("SCIENCE_CONTACT_EMAIL", "science@example.com")
	t.Setenv("PUBMED_API_KEY", "")
	cfg, err := science.ConfigFromEnv()
	if err != nil || len(cfg.Queries) != 2 || cfg.LookbackDays != 30 || cfg.ContactEmail != "science@example.com" {
		t.Errorf("ConfigFromEnv = %+v, %v", cfg, err)
	}

	t.Setenv("SCIENCE_PUBMED_QUERIES", "")
	t.Setenv("SCIENCE_LOOKBACK_DAYS", "")
	if cfg, err := science.ConfigFromEnv(); err != nil || len(cfg.Queries) == 0 || cfg.LookbackDays != 60 {
		t.Errorf("defaults = %+v, %v", cfg, err)
	}

	for key, bad := range map[string]string{"SCIENCE_PUBMED_QUERIES": "not json", "SCIENCE_LOOKBACK_DAYS": "-1"} {
		t.Setenv(key, bad)
		if _, err := science.ConfigFromEnv(); err == nil {
			t.Errorf("%s=%q: want an error", key, bad)
		}
		t.Setenv(key, "")
	}
}
