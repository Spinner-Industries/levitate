package science

import (
	"context"
	"errors"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The clients the Service composes; tests substitute fakes.
type (
	PubMedClient interface {
		Search(ctx context.Context, term string, lookbackDays, start, max int) ([]string, int, error)
		Summaries(ctx context.Context, pmids []string) ([]Paper, error)
		FindByDOI(ctx context.Context, doi string) (string, error)
		Abstract(ctx context.Context, pmid string) (string, error)
	}
	OpenAlexClient interface {
		Work(ctx context.Context, doi string) (*Paper, error)
	}
	UnpaywallClient interface {
		OpenAccessURL(ctx context.Context, doi string) (string, error)
	}
)

// ErrInvalidCursor rejects a feed cursor that is not a non-negative offset.
var ErrInvalidCursor = errors.New("invalid cursor")

const (
	feedPageSize = 20
	feedCacheTTL = 10 * time.Minute
)

// FeedPage is one page of recent papers, newest first.
type FeedPage struct {
	Papers     []Paper `json:"papers"`
	NextCursor *string `json:"next_cursor"`
}

// Service is the recent-papers feed and paper lookup.
type Service struct {
	PubMed    PubMedClient
	OpenAlex  OpenAlexClient
	Unpaywall UnpaywallClient
	Config    Config
	// Now is the cache clock; nil means time.Now.
	Now func() time.Time

	mu    sync.Mutex
	cache map[string]cachedPage
}

type cachedPage struct {
	page    *FeedPage
	expires time.Time
}

// NewService wires the real clients from cfg, or with cfg.SendsOff clients
// that send nothing.
func NewService(cfg Config) *Service {
	if cfg.SendsOff {
		return &Service{
			PubMed:    sendsOff{"PubMed"},
			OpenAlex:  sendsOff{"OpenAlex"},
			Unpaywall: sendsOff{"Unpaywall"},
			Config:    cfg,
		}
	}
	var unpaywall UnpaywallClient
	if cfg.ContactEmail != "" {
		// Unpaywall rejects requests without an email.
		unpaywall = NewUnpaywall(cfg.ContactEmail)
	}
	return &Service{
		PubMed:    NewPubMed(cfg.ContactEmail, cfg.PubMedAPIKey),
		OpenAlex:  NewOpenAlex(cfg.ContactEmail),
		Unpaywall: unpaywall,
		Config:    cfg,
	}
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// Feed returns a page of papers published within the lookback window that
// match query, or any configured query when query is empty. Pages are cached
// briefly so browsing does not hammer PubMed.
func (s *Service) Feed(ctx context.Context, query, cursor string) (*FeedPage, error) {
	start := 0
	if cursor != "" {
		n, err := strconv.Atoi(cursor)
		if err != nil || n < 0 {
			return nil, ErrInvalidCursor
		}
		start = n
	}
	term := strings.TrimSpace(query)
	if term == "" {
		parts := make([]string, len(s.Config.Queries))
		for i, q := range s.Config.Queries {
			parts[i] = "(" + q + ")"
		}
		term = strings.Join(parts, " OR ")
	}

	key := term + "\x00" + strconv.Itoa(start)
	s.mu.Lock()
	if c, ok := s.cache[key]; ok && s.now().Before(c.expires) {
		s.mu.Unlock()
		return c.page, nil
	}
	s.mu.Unlock()

	pmids, total, err := s.PubMed.Search(ctx, term, s.Config.LookbackDays, start, feedPageSize)
	if err != nil {
		return nil, err
	}
	papers, err := s.PubMed.Summaries(ctx, pmids)
	if err != nil {
		return nil, err
	}
	// esearch's pub_date sort is coarse (it mixes print and electronic dates),
	// so order the page by the date we actually show.
	sort.SliceStable(papers, func(i, j int) bool { return papers[i].PublishedOn > papers[j].PublishedOn })
	page := &FeedPage{Papers: papers}
	if next := start + len(pmids); len(pmids) > 0 && next < total {
		cursor := strconv.Itoa(next)
		page.NextCursor = &cursor
	}

	s.mu.Lock()
	if s.cache == nil {
		s.cache = map[string]cachedPage{}
	}
	now := s.now()
	for k, c := range s.cache {
		if !now.Before(c.expires) {
			delete(s.cache, k)
		}
	}
	s.cache[key] = cachedPage{page: page, expires: now.Add(feedCacheTTL)}
	s.mu.Unlock()
	return page, nil
}

// Lookup returns one paper's metadata by DOI or PMID: from PubMed when it
// indexes the paper, otherwise from OpenAlex, with Unpaywall's open-access
// link when it has one.
func (s *Service) Lookup(ctx context.Context, id string) (*Paper, error) {
	pmid, doi, err := ParseID(id)
	if err != nil {
		return nil, err
	}
	if pmid == "" {
		pmid, err = s.PubMed.FindByDOI(ctx, doi)
		if err != nil && !errors.Is(err, ErrNotFound) {
			return nil, err
		}
	}
	var paper *Paper
	if pmid != "" {
		papers, err := s.PubMed.Summaries(ctx, []string{pmid})
		if err != nil {
			return nil, err
		}
		if len(papers) > 0 {
			paper = &papers[0]
		}
	}
	if paper == nil && doi != "" {
		if paper, err = s.OpenAlex.Work(ctx, doi); err != nil {
			return nil, err
		}
	}
	if paper == nil {
		return nil, ErrNotFound
	}
	if paper.DOI != "" && s.Unpaywall != nil {
		oaURL, err := s.Unpaywall.OpenAccessURL(ctx, paper.DOI)
		if err != nil {
			return nil, err
		}
		if oaURL != "" {
			paper.OpenAccess, paper.OpenAccessURL = true, oaURL
		}
	}
	return paper, nil
}

// ErrNoAbstract means neither PubMed nor OpenAlex has an abstract to draft
// from.
var ErrNoAbstract = errors.New("no abstract is available for this paper")

// PaperForDrafting is Lookup plus the abstract, which the drafter reads and
// nothing else may return or store.
func (s *Service) PaperForDrafting(ctx context.Context, id string) (*Paper, error) {
	paper, err := s.Lookup(ctx, id)
	if err != nil {
		return nil, err
	}
	if paper.Abstract == "" && paper.PMID != "" {
		abstract, err := s.PubMed.Abstract(ctx, paper.PMID)
		if err != nil && !errors.Is(err, ErrNotFound) {
			return nil, err
		}
		paper.Abstract = abstract
	}
	if paper.Abstract == "" && paper.DOI != "" {
		work, err := s.OpenAlex.Work(ctx, paper.DOI)
		if err != nil && !errors.Is(err, ErrNotFound) {
			return nil, err
		}
		if work != nil {
			paper.Abstract = work.Abstract
		}
	}
	if paper.Abstract == "" {
		return nil, ErrNoAbstract
	}
	return paper, nil
}
