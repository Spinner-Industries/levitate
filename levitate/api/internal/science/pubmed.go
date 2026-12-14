package science

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// PubMed is a client for NCBI's E-utilities.
type PubMed struct {
	BaseURL string
	Email   string
	APIKey  string
	// MinInterval spaces requests out: NCBI allows 3 requests a second
	// without an API key and 10 with one.
	MinInterval time.Duration

	mu   sync.Mutex
	next time.Time
}

func NewPubMed(email, apiKey string) *PubMed {
	interval := 350 * time.Millisecond
	if apiKey != "" {
		interval = 110 * time.Millisecond
	}
	return &PubMed{
		BaseURL: "https://eutils.ncbi.nlm.nih.gov/entrez/eutils", Email: email, APIKey: apiKey,
		MinInterval: interval,
	}
}

// wait blocks until this request may go out under the rate limit.
func (c *PubMed) wait(ctx context.Context) error {
	c.mu.Lock()
	now := time.Now()
	at := c.next
	if at.Before(now) {
		at = now
	}
	c.next = at.Add(c.MinInterval)
	c.mu.Unlock()

	timer := time.NewTimer(time.Until(at))
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return &UpstreamError{Service: "PubMed", Err: ctx.Err()}
	case <-timer.C:
		return nil
	}
}

func (c *PubMed) request(ctx context.Context, endpoint string, params url.Values) (*http.Request, error) {
	if err := c.wait(ctx); err != nil {
		return nil, err
	}
	params.Set("db", "pubmed")
	params.Set("tool", "levitate")
	if c.Email != "" {
		params.Set("email", c.Email)
	}
	if c.APIKey != "" {
		params.Set("api_key", c.APIKey)
	}
	return http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/"+endpoint+"?"+params.Encode(), nil)
}

// Search returns one page of PMIDs matching term, newest publication first,
// limited to the last lookbackDays (0 = no limit), and the total match count.
func (c *PubMed) Search(ctx context.Context, term string, lookbackDays, start, max int) ([]string, int, error) {
	params := url.Values{
		"term": {term}, "sort": {"pub_date"}, "retmode": {"json"},
		"retstart": {strconv.Itoa(start)}, "retmax": {strconv.Itoa(max)},
	}
	if lookbackDays > 0 {
		params.Set("datetype", "pdat")
		params.Set("reldate", strconv.Itoa(lookbackDays))
	}
	req, err := c.request(ctx, "esearch.fcgi", params)
	if err != nil {
		return nil, 0, err
	}
	var out struct {
		Result struct {
			Count  string   `json:"count"`
			IDList []string `json:"idlist"`
			Error  string   `json:"ERROR"`
		} `json:"esearchresult"`
	}
	if err := getJSON(req, "PubMed", &out); err != nil {
		return nil, 0, err
	}
	if out.Result.Error != "" {
		return nil, 0, &UpstreamError{Service: "PubMed", Err: fmt.Errorf("%s", out.Result.Error)}
	}
	count, _ := strconv.Atoi(out.Result.Count)
	return out.Result.IDList, count, nil
}

type esummaryDoc struct {
	UID             string   `json:"uid"`
	Title           string   `json:"title"`
	FullJournalName string   `json:"fulljournalname"`
	Source          string   `json:"source"`
	SortPubDate     string   `json:"sortpubdate"`
	PubType         []string `json:"pubtype"`
	Authors         []struct {
		Name string `json:"name"`
	} `json:"authors"`
	ArticleIDs []struct {
		IDType string `json:"idtype"`
		Value  string `json:"value"`
	} `json:"articleids"`
	Error string `json:"error"`
}

// Summaries returns metadata for pmids, in the order given. PMIDs PubMed does
// not know are left out.
func (c *PubMed) Summaries(ctx context.Context, pmids []string) ([]Paper, error) {
	if len(pmids) == 0 {
		return []Paper{}, nil
	}
	req, err := c.request(ctx, "esummary.fcgi", url.Values{"id": {strings.Join(pmids, ",")}, "retmode": {"json"}})
	if err != nil {
		return nil, err
	}
	var out struct {
		Result map[string]json.RawMessage `json:"result"`
	}
	if err := getJSON(req, "PubMed", &out); err != nil {
		return nil, err
	}
	papers := []Paper{}
	for _, pmid := range pmids {
		raw, ok := out.Result[pmid]
		if !ok {
			continue
		}
		var doc esummaryDoc
		if err := json.Unmarshal(raw, &doc); err != nil {
			return nil, &UpstreamError{Service: "PubMed", Err: fmt.Errorf("decode summary %s: %w", pmid, err)}
		}
		if doc.Error != "" || doc.UID == "" {
			continue
		}
		p := Paper{
			PMID:             doc.UID,
			Title:            strings.TrimSpace(doc.Title),
			Journal:          doc.FullJournalName,
			PublishedOn:      sortPubDate(doc.SortPubDate),
			PublicationTypes: doc.PubType,
			Authors:          []string{},
		}
		if p.Journal == "" {
			p.Journal = doc.Source
		}
		if p.PublicationTypes == nil {
			p.PublicationTypes = []string{}
		}
		for _, a := range doc.Authors {
			p.Authors = append(p.Authors, a.Name)
		}
		for _, id := range doc.ArticleIDs {
			switch id.IDType {
			case "doi":
				p.DOI = strings.ToLower(id.Value)
			case "pmc":
				// A PubMed Central copy is free to read.
				p.OpenAccess = true
				p.OpenAccessURL = "https://pmc.ncbi.nlm.nih.gov/articles/" + id.Value + "/"
			}
		}
		p.ArticleURL = articleURL(&p)
		papers = append(papers, p)
	}
	return papers, nil
}

// sortPubDate turns esummary's "2024/03/05 00:00" into "2024-03-05".
func sortPubDate(s string) string {
	date, _, _ := strings.Cut(s, " ")
	date = strings.ReplaceAll(date, "/", "-")
	if _, err := time.Parse("2006-01-02", date); err != nil {
		return ""
	}
	return date
}

// FindByDOI returns the PMID PubMed has for doi, or ErrNotFound.
func (c *PubMed) FindByDOI(ctx context.Context, doi string) (string, error) {
	ids, _, err := c.Search(ctx, `"`+doi+`"[doi]`, 0, 0, 1)
	if err != nil {
		return "", err
	}
	if len(ids) == 0 {
		return "", ErrNotFound
	}
	return ids[0], nil
}

var xmlTag = regexp.MustCompile(`<[^>]*>`)

// Abstract returns a paper's abstract, for drafting only: callers must never
// return it to a client or store it.
func (c *PubMed) Abstract(ctx context.Context, pmid string) (string, error) {
	req, err := c.request(ctx, "efetch.fcgi", url.Values{"id": {pmid}, "rettype": {"abstract"}, "retmode": {"xml"}})
	if err != nil {
		return "", err
	}
	body, err := get(req, "PubMed")
	if err != nil {
		return "", err
	}
	var set struct {
		Articles []struct {
			Sections []struct {
				Label string `xml:"Label,attr"`
				Text  string `xml:",innerxml"`
			} `xml:"MedlineCitation>Article>Abstract>AbstractText"`
		} `xml:"PubmedArticle"`
	}
	if err := xml.Unmarshal(body, &set); err != nil {
		return "", &UpstreamError{Service: "PubMed", Err: fmt.Errorf("decode efetch: %w", err)}
	}
	if len(set.Articles) == 0 {
		return "", ErrNotFound
	}
	var parts []string
	for _, s := range set.Articles[0].Sections {
		text := strings.TrimSpace(xmlUnescape(xmlTag.ReplaceAllString(s.Text, "")))
		if s.Label != "" {
			text = s.Label + ": " + text
		}
		parts = append(parts, text)
	}
	return strings.Join(parts, "\n\n"), nil
}

func xmlUnescape(s string) string {
	var out string
	if err := xml.Unmarshal([]byte("<x>"+s+"</x>"), &out); err != nil {
		return s
	}
	return out
}
