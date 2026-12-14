// Package science finds and looks up exercise-science papers for the Science
// library (epic #1630): PubMed for search and metadata, OpenAlex as a metadata
// fallback by DOI, and Unpaywall for open-access links.
package science

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Paper is one article's metadata. Abstract is filled only for drafting and
// is never serialized: abstracts are copyrighted and never shown or stored.
type Paper struct {
	PMID             string   `json:"pmid,omitempty"`
	DOI              string   `json:"doi,omitempty"`
	Title            string   `json:"title"`
	Authors          []string `json:"authors"`
	Journal          string   `json:"journal"`
	PublishedOn      string   `json:"published_on"` // "YYYY-MM-DD", or "" when unknown
	PublicationTypes []string `json:"publication_types"`
	ArticleURL       string   `json:"article_url"`
	OpenAccess       bool     `json:"open_access"`
	OpenAccessURL    string   `json:"open_access_url,omitempty"`
	Abstract         string   `json:"-"`
}

var (
	// ErrNotFound means no service knows the paper.
	ErrNotFound = errors.New("paper not found")
	// ErrInvalidID rejects a lookup id that is neither a DOI nor a PMID.
	ErrInvalidID = errors.New("id must be a DOI or a PubMed ID")
)

// UpstreamError is a failed or timed-out call to PubMed, OpenAlex or Unpaywall.
type UpstreamError struct {
	Service string
	Err     error
}

func (e *UpstreamError) Error() string { return e.Service + " request failed: " + e.Err.Error() }
func (e *UpstreamError) Unwrap() error { return e.Err }

// Config is the server's science configuration.
type Config struct {
	// Queries are the PubMed searches the feed runs; an empty feed query ORs
	// them all together.
	Queries      []string
	LookbackDays int
	// ContactEmail goes to PubMed (email), OpenAlex (mailto) and Unpaywall
	// (email), each of which asks callers to identify themselves.
	ContactEmail string
	PubMedAPIKey string
	// SendsOff replaces all three services with ones that fail without a
	// request (OUTWARD_SENDS_OFF, ADR 073).
	SendsOff bool
}

var defaultQueries = []string{
	`"resistance training"[tiab]`,
	`"strength training"[tiab]`,
	`hypertrophy[tiab] AND muscle[tiab]`,
	`"protein supplementation"[tiab]`,
}

// ConfigFromEnv reads SCIENCE_PUBMED_QUERIES (a JSON array of strings),
// SCIENCE_LOOKBACK_DAYS, SCIENCE_CONTACT_EMAIL and the optional
// PUBMED_API_KEY.
func ConfigFromEnv() (Config, error) {
	cfg := Config{
		Queries:      defaultQueries,
		LookbackDays: 60,
		ContactEmail: os.Getenv("SCIENCE_CONTACT_EMAIL"),
		PubMedAPIKey: os.Getenv("PUBMED_API_KEY"),
	}
	if raw := os.Getenv("SCIENCE_PUBMED_QUERIES"); raw != "" {
		var queries []string
		if err := json.Unmarshal([]byte(raw), &queries); err != nil || len(queries) == 0 {
			return Config{}, fmt.Errorf("SCIENCE_PUBMED_QUERIES must be a non-empty JSON array of strings")
		}
		cfg.Queries = queries
	}
	if raw := os.Getenv("SCIENCE_LOOKBACK_DAYS"); raw != "" {
		days, err := strconv.Atoi(raw)
		if err != nil || days < 1 {
			return Config{}, fmt.Errorf("SCIENCE_LOOKBACK_DAYS must be a positive integer")
		}
		cfg.LookbackDays = days
	}
	return cfg, nil
}

// userAgent identifies the API to PubMed, OpenAlex and Unpaywall, naming the
// deployment's site when PUBLIC_SITE_URL is set.
var userAgent = UserAgent(os.Getenv("PUBLIC_SITE_URL"))

// UserAgent is the User-Agent header for a deployment at siteURL, or the bare
// product token when there is none (a local stack).
func UserAgent(siteURL string) string {
	if siteURL == "" {
		return "Levitate/1.0"
	}
	return "Levitate/1.0 (" + siteURL + ")"
}

var httpClient = &http.Client{Timeout: 15 * time.Second}

// getJSON fetches url into out. A 404 is ErrNotFound; anything else that is
// not a 200, and any transport error or timeout, is an UpstreamError.
func getJSON(req *http.Request, service string, out any) error {
	body, err := get(req, service)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(body, out); err != nil {
		return &UpstreamError{Service: service, Err: fmt.Errorf("decode response: %w", err)}
	}
	return nil
}

func get(req *http.Request, service string) ([]byte, error) {
	req.Header.Set("User-Agent", userAgent)
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, &UpstreamError{Service: service, Err: err}
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		return nil, &UpstreamError{Service: service, Err: err}
	}
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return nil, ErrNotFound
	case resp.StatusCode != http.StatusOK:
		return nil, &UpstreamError{Service: service, Err: fmt.Errorf("HTTP %d", resp.StatusCode)}
	}
	return body, nil
}

var (
	pmidPattern = regexp.MustCompile(`^[0-9]{1,9}$`)
	doiPattern  = regexp.MustCompile(`^10\.[0-9]{4,9}/\S+$`)
)

// ParseID classifies a pasted identifier, accepting a bare PMID or DOI as
// well as "PMID:", "doi:" and doi.org / pubmed URL forms. DOIs are lowercased;
// they are case-insensitive.
func ParseID(raw string) (pmid, doi string, err error) {
	id := strings.TrimSpace(raw)
	lower := strings.ToLower(id)
	for _, prefix := range []string{"https://pubmed.ncbi.nlm.nih.gov/", "http://pubmed.ncbi.nlm.nih.gov/", "pmid:"} {
		if strings.HasPrefix(lower, prefix) {
			id = strings.TrimSpace(strings.TrimSuffix(id[len(prefix):], "/"))
			lower = strings.ToLower(id)
			break
		}
	}
	if pmidPattern.MatchString(id) {
		return id, "", nil
	}
	for _, prefix := range []string{"https://doi.org/", "http://doi.org/", "https://dx.doi.org/", "http://dx.doi.org/", "doi:"} {
		if strings.HasPrefix(lower, prefix) {
			lower = strings.TrimSpace(lower[len(prefix):])
			break
		}
	}
	if doiPattern.MatchString(lower) {
		return "", lower, nil
	}
	return "", "", ErrInvalidID
}

func articleURL(p *Paper) string {
	if p.DOI != "" {
		return "https://doi.org/" + p.DOI
	}
	return "https://pubmed.ncbi.nlm.nih.gov/" + p.PMID + "/"
}

// escapeDOI escapes a DOI for a URL path, keeping its slashes.
func escapeDOI(doi string) string {
	return strings.ReplaceAll(url.PathEscape(doi), "%2F", "/")
}
