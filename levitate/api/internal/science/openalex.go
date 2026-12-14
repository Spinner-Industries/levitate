package science

import (
	"context"
	"net/http"
	"net/url"
	"strings"
)

// OpenAlex is the metadata fallback for DOIs PubMed does not index.
type OpenAlex struct {
	BaseURL string
	Mailto  string
}

func NewOpenAlex(mailto string) *OpenAlex {
	return &OpenAlex{BaseURL: "https://api.openalex.org", Mailto: mailto}
}

// Work returns the paper with this DOI, or ErrNotFound.
func (c *OpenAlex) Work(ctx context.Context, doi string) (*Paper, error) {
	u := c.BaseURL + "/works/doi:" + escapeDOI(doi)
	if c.Mailto != "" {
		u += "?" + url.Values{"mailto": {c.Mailto}}.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	var w struct {
		DOI             string `json:"doi"`
		Title           string `json:"title"`
		PublicationDate string `json:"publication_date"`
		Type            string `json:"type"`
		IDs             struct {
			PMID string `json:"pmid"`
		} `json:"ids"`
		PrimaryLocation struct {
			Source *struct {
				DisplayName string `json:"display_name"`
			} `json:"source"`
		} `json:"primary_location"`
		Authorships []struct {
			Author struct {
				DisplayName string `json:"display_name"`
			} `json:"author"`
		} `json:"authorships"`
		AbstractInvertedIndex map[string][]int `json:"abstract_inverted_index"`
		OpenAccess            struct {
			IsOA  bool   `json:"is_oa"`
			OAURL string `json:"oa_url"`
		} `json:"open_access"`
	}
	if err := getJSON(req, "OpenAlex", &w); err != nil {
		return nil, err
	}
	p := &Paper{
		PMID:             strings.TrimPrefix(w.IDs.PMID, "https://pubmed.ncbi.nlm.nih.gov/"),
		DOI:              strings.ToLower(strings.TrimPrefix(w.DOI, "https://doi.org/")),
		Title:            w.Title,
		PublishedOn:      w.PublicationDate,
		Authors:          []string{},
		PublicationTypes: []string{},
		OpenAccess:       w.OpenAccess.IsOA,
		OpenAccessURL:    w.OpenAccess.OAURL,
		Abstract:         invertedAbstract(w.AbstractInvertedIndex),
	}
	if p.DOI == "" {
		p.DOI = doi
	}
	if w.Type != "" {
		p.PublicationTypes = append(p.PublicationTypes, w.Type)
	}
	if w.PrimaryLocation.Source != nil {
		p.Journal = w.PrimaryLocation.Source.DisplayName
	}
	for _, a := range w.Authorships {
		p.Authors = append(p.Authors, a.Author.DisplayName)
	}
	p.ArticleURL = articleURL(p)
	return p, nil
}

// invertedAbstract rebuilds the text OpenAlex ships as word -> positions.
func invertedAbstract(index map[string][]int) string {
	var words []string
	for word, positions := range index {
		for _, pos := range positions {
			if pos < 0 || pos > 10000 {
				continue
			}
			for len(words) <= pos {
				words = append(words, "")
			}
			words[pos] = word
		}
	}
	return strings.Join(strings.Fields(strings.Join(words, " ")), " ")
}
