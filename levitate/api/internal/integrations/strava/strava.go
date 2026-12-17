// Package strava is the one client the API reaches Strava through: its
// authorization page, the token exchange and refresh, and deauthorizing. The
// base URL is configuration (STRAVA_BASE_URL), so tests and a local stack can
// point it at a stub. No token appears in an error it returns.
package strava

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
)

// Provider is Strava's key in the integrations registry.
const Provider = "strava"

const DefaultBaseURL = "https://www.strava.com"

// RefreshBefore is how long before an access token expires it is refreshed.
const RefreshBefore = 5 * time.Minute

// ReconnectMessage is the connection's last_error after Strava refuses a
// refresh.
const ReconnectMessage = "Strava no longer accepts Levitate's access. Connect Strava again."

var (
	// ErrRejected is Strava refusing a token request: a code or refresh
	// token it does not accept.
	ErrRejected = errors.New("strava rejected the request")
	// ErrNotFound is an activity Strava does not show this connection:
	// deleted, or private beyond the scope it was granted.
	ErrNotFound = errors.New("strava activity not found")
	// ErrUnauthorized is Strava refusing an access token (401): the athlete
	// revoked it, or it has expired.
	ErrUnauthorized = errors.New("strava refused the access token")
	// ErrNeedsReconnect is returned when Strava refused the connection's
	// refresh token; the connection is marked needs_reconnect.
	ErrNeedsReconnect = errors.New("strava connection needs reconnecting")
)

type Client struct {
	BaseURL      string
	ClientID     string
	clientSecret string
	HTTP         *http.Client
	// Now is the clock; tests move it.
	Now func() time.Time
	// Sleep waits out a rate-limit pause; tests record it instead.
	Sleep func(ctx context.Context, d time.Duration) error

	// pauseUntil is when the API may be called again, after a response
	// said the application is near or over a rate limit. The limits are
	// per application, so every user's requests share it.
	mu         sync.Mutex
	pauseUntil time.Time
}

// NewClient is a client for the Strava at baseURL (DefaultBaseURL when
// empty).
func NewClient(baseURL, clientID, clientSecret string) *Client {
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	return &Client{
		BaseURL: strings.TrimRight(baseURL, "/"), ClientID: clientID, clientSecret: clientSecret,
		HTTP: &http.Client{Timeout: 15 * time.Second}, Now: time.Now, Sleep: sleep,
	}
}

func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// FromEnv is the client STRAVA_BASE_URL, STRAVA_CLIENT_ID and
// STRAVA_CLIENT_SECRET configure.
func FromEnv(getenv func(string) string) *Client {
	return NewClient(getenv("STRAVA_BASE_URL"), getenv("STRAVA_CLIENT_ID"), getenv("STRAVA_CLIENT_SECRET"))
}

// AuthorizeURL is Strava's authorization page, asking for read and
// activity:read, or activity:read_all (which includes the athlete's private
// activities) when includePrivate.
func (c *Client) AuthorizeURL(redirectURI, state string, includePrivate bool) string {
	scope := "read,activity:read"
	if includePrivate {
		scope = "read,activity:read_all"
	}
	q := url.Values{
		"client_id": {c.ClientID}, "redirect_uri": {redirectURI}, "response_type": {"code"},
		"approval_prompt": {"auto"}, "scope": {scope}, "state": {state},
	}
	return c.BaseURL + "/oauth/authorize?" + q.Encode()
}

// HasActivityScope reports whether the scopes an athlete granted let the API
// read their activities.
func HasActivityScope(scopes []string) bool {
	return slices.Contains(scopes, "activity:read") || slices.Contains(scopes, "activity:read_all")
}

type Athlete struct {
	ID        int64  `json:"id"`
	Firstname string `json:"firstname"`
	Lastname  string `json:"lastname"`
}

func (a Athlete) Name() string {
	return strings.TrimSpace(a.Firstname + " " + a.Lastname)
}

type tokenResponse struct {
	AccessToken  string   `json:"access_token"`
	RefreshToken string   `json:"refresh_token"`
	ExpiresAt    int64    `json:"expires_at"`
	Athlete      *Athlete `json:"athlete"`
}

func (t tokenResponse) tokens() db.IntegrationTokens {
	tokens := db.IntegrationTokens{AccessToken: t.AccessToken, RefreshToken: t.RefreshToken}
	if t.ExpiresAt != 0 {
		expires := time.Unix(t.ExpiresAt, 0)
		tokens.ExpiresAt = &expires
	}
	return tokens
}

// post sends form to path and decodes the answer into out. Neither the form
// nor the answer appears in an error.
func (c *Client) post(ctx context.Context, path string, form url.Values, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+path, strings.NewReader(form.Encode()))
	if err != nil {
		return fmt.Errorf("strava %s: %w", path, err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("strava %s: %w", path, err)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return fmt.Errorf("strava %s: status %d: %w", path, resp.StatusCode, ErrRejected)
	case resp.StatusCode >= 300:
		return fmt.Errorf("strava %s: status %d", path, resp.StatusCode)
	}
	if out == nil {
		return nil
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(out); err != nil {
		return fmt.Errorf("strava %s: decode answer", path)
	}
	return nil
}

func (c *Client) tokenRequest(ctx context.Context, form url.Values) (tokenResponse, error) {
	form.Set("client_id", c.ClientID)
	form.Set("client_secret", c.clientSecret)
	var t tokenResponse
	if err := c.post(ctx, "/oauth/token", form, &t); err != nil {
		return tokenResponse{}, err
	}
	if t.AccessToken == "" {
		return tokenResponse{}, errors.New("strava /oauth/token: no access token in answer")
	}
	return t, nil
}

// Exchange trades the code Strava's authorization page returned for the
// athlete's tokens.
func (c *Client) Exchange(ctx context.Context, code string) (db.IntegrationTokens, Athlete, error) {
	t, err := c.tokenRequest(ctx, url.Values{"grant_type": {"authorization_code"}, "code": {code}})
	if err != nil {
		return db.IntegrationTokens{}, Athlete{}, err
	}
	if t.Athlete == nil || t.Athlete.ID == 0 {
		return db.IntegrationTokens{}, Athlete{}, errors.New("strava /oauth/token: no athlete in answer")
	}
	return t.tokens(), *t.Athlete, nil
}

// Refresh trades refreshToken for new tokens; ErrRejected when Strava no
// longer accepts it.
func (c *Client) Refresh(ctx context.Context, refreshToken string) (db.IntegrationTokens, error) {
	t, err := c.tokenRequest(ctx, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refreshToken}})
	if err != nil {
		return db.IntegrationTokens{}, err
	}
	return t.tokens(), nil
}

// Deauthorize tells Strava the athlete's tokens are no longer wanted, which
// revokes them all.
func (c *Client) Deauthorize(ctx context.Context, accessToken string) error {
	return c.post(ctx, "/oauth/deauthorize", url.Values{"access_token": {accessToken}}, nil)
}

// Revoke is Strava's revoke hook in the integrations registry: it
// deauthorizes, refreshing first when the access token has expired, as
// Strava accepts only a live one.
func (c *Client) Revoke(ctx context.Context, tokens db.IntegrationTokens) error {
	access := tokens.AccessToken
	if tokens.ExpiresAt != nil && !c.Now().Before(*tokens.ExpiresAt) && tokens.RefreshToken != "" {
		fresh, err := c.Refresh(ctx, tokens.RefreshToken)
		if err != nil {
			return err
		}
		access = fresh.AccessToken
	}
	return c.Deauthorize(ctx, access)
}

// AccessToken returns userID's Strava access token, refreshed first when it
// expires within RefreshBefore. Refreshes run one at a time per connection
// (store.LockTokens), so concurrent callers share one. A refresh Strava
// rejects marks the connection needs_reconnect and returns
// ErrNeedsReconnect; pgx.ErrNoRows when userID has not connected Strava.
func (c *Client) AccessToken(ctx context.Context, store *db.IntegrationConnectionStore, userID string) (string, error) {
	tokens, err := store.LockTokens(ctx, userID, Provider, func(current db.IntegrationTokens) (*db.IntegrationTokens, error) {
		if current.ExpiresAt == nil || c.Now().Add(RefreshBefore).Before(*current.ExpiresAt) {
			return nil, nil
		}
		fresh, err := c.Refresh(ctx, current.RefreshToken)
		if err != nil {
			return nil, err
		}
		return &fresh, nil
	})
	if errors.Is(err, ErrRejected) {
		if err := store.MarkNeedsReconnect(ctx, userID, Provider, ReconnectMessage); err != nil {
			return "", err
		}
		return "", ErrNeedsReconnect
	}
	if err != nil {
		return "", err
	}
	return tokens.AccessToken, nil
}
