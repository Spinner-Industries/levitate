package science

import (
	"context"
	"errors"
	"net/http"
	"testing"
)

type countingTransport struct{ requests int }

func (c *countingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	c.requests++
	return nil, errors.New("no network in tests")
}

// With sends off, every feed, lookup and draft fetch fails as an upstream
// error without a request, whatever contact email and API key are set.
func TestService_SendsOffMakesNoRequests(t *testing.T) {
	transport := &countingTransport{}
	saved := httpClient
	httpClient = &http.Client{Transport: transport}
	t.Cleanup(func() { httpClient = saved })

	s := NewService(Config{
		Queries: defaultQueries, LookbackDays: 60,
		ContactEmail: "science@example.com", PubMedAPIKey: "key", SendsOff: true,
	})
	ctx := context.Background()
	_, feedErr := s.Feed(ctx, "", "")
	_, doiErr := s.Lookup(ctx, "10.1234/abc")
	_, pmidErr := s.Lookup(ctx, "39400001")
	_, draftErr := s.PaperForDrafting(ctx, "10.1234/abc")
	for name, err := range map[string]error{"feed": feedErr, "doi lookup": doiErr, "pmid lookup": pmidErr, "draft": draftErr} {
		var upstream *UpstreamError
		if !errors.As(err, &upstream) || !errors.Is(err, ErrSendsOff) {
			t.Errorf("%s: err = %v, want an upstream error wrapping ErrSendsOff", name, err)
		}
	}
	if transport.requests != 0 {
		t.Fatalf("%d requests sent with sends off", transport.requests)
	}
}
