package science

import (
	"context"
	"net/http"
	"net/url"
)

// Unpaywall finds a legal open-access copy of a paper by DOI.
type Unpaywall struct {
	BaseURL string
	Email   string
}

func NewUnpaywall(email string) *Unpaywall {
	return &Unpaywall{BaseURL: "https://api.unpaywall.org/v2", Email: email}
}

// OpenAccessURL returns the best open-access URL for doi, or "" when there is
// none or Unpaywall does not know the DOI.
func (c *Unpaywall) OpenAccessURL(ctx context.Context, doi string) (string, error) {
	u := c.BaseURL + "/" + escapeDOI(doi) + "?" + url.Values{"email": {c.Email}}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return "", err
	}
	var out struct {
		IsOA         bool `json:"is_oa"`
		BestLocation *struct {
			URL string `json:"url"`
		} `json:"best_oa_location"`
	}
	err = getJSON(req, "Unpaywall", &out)
	if err == ErrNotFound {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if !out.IsOA || out.BestLocation == nil {
		return "", nil
	}
	return out.BestLocation.URL, nil
}
