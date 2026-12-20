// Package wahoo is the one client the API reaches Wahoo through: its
// authorization page, the token exchange, refresh and revocation, the
// connected user, and revoking the application's access. The base URL is
// configuration (WAHOO_BASE_URL), so tests and a local stack can point it at
// a stub. No token appears in an error it returns.
package wahoo

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
)

// Provider is Wahoo's key in the integrations registry.
const Provider = "wahoo"

const DefaultBaseURL = "https://api.wahooligan.com"

// Scope is what the connect flow asks for: the user's name, their workouts,
// and a refresh token.
const Scope = "user_read workouts_read offline_data"

// RefreshBefore is how long before an access token expires it is refreshed.
// Wahoo's last about two hours.
const RefreshBefore = 5 * time.Minute

// ReconnectMessage is the connection's last_error after Wahoo refuses a
// refresh.
const ReconnectMessage = "Wahoo no longer accepts Levitate's access. Connect Wahoo again."

// maxAttempts is how often one request is tried when Wahoo answers 429.
const maxAttempts = 3

// InteractiveWait is the longest a request made while a user waits
// (Interactive) pauses for the rate limits; past it, ErrRateLimited.
const InteractiveWait = 5 * time.Second

// interactiveReserve is how many of a day's requests background work leaves
// for interactive ones (at most a tenth of the day's), so a connect or
// disconnect still goes through after a backfill has used the rest.
const interactiveReserve = 10

var (
	// ErrRejected is Wahoo refusing a token request: a code or refresh token
	// it does not accept.
	ErrRejected = errors.New("wahoo rejected the request")
	// ErrNotFound is something Wahoo does not have, such as a summary of a
	// workout not yet finished (404).
	ErrNotFound = errors.New("wahoo: not found")
	// ErrUnauthorized is Wahoo refusing an access token (401).
	ErrUnauthorized = errors.New("wahoo refused the access token")
	// ErrNeedsReconnect is returned when Wahoo refused the connection's
	// refresh token; the connection is marked needs_reconnect.
	ErrNeedsReconnect = errors.New("wahoo connection needs reconnecting")
	// ErrRateLimited is an interactive request that would have to wait
	// longer than InteractiveWait for Wahoo's rate limits.
	ErrRateLimited = errors.New("wahoo rate limit reached; try again later")
)

type interactiveKey struct{}

// Interactive marks ctx as a request a user is waiting on (a connect, a
// disconnect): Wahoo's rate limits refuse it with ErrRateLimited rather
// than pause it for longer than InteractiveWait. Background work (the
// backfill, webhook imports) is not marked, and waits.
func Interactive(ctx context.Context) context.Context {
	return context.WithValue(ctx, interactiveKey{}, true)
}

func isInteractive(ctx context.Context) bool {
	v, _ := ctx.Value(interactiveKey{}).(bool)
	return v
}

// Limit is at most Max requests in any Window.
type Limit struct {
	Window time.Duration
	Max    int
}

// SandboxLimits are a new Wahoo application's: 25 requests in 5 minutes and
// 250 a day.
var SandboxLimits = []Limit{{Window: 5 * time.Minute, Max: 25}, {Window: 24 * time.Hour, Max: 250}}

type Client struct {
	BaseURL      string
	ClientID     string
	clientSecret string
	HTTP         *http.Client
	// Limits are the application's rate limits, which requests wait for
	// rather than fail on.
	Limits []Limit
	// Now is the clock; tests move it.
	Now func() time.Time
	// Sleep waits out a rate-limit pause; tests record it instead.
	Sleep func(ctx context.Context, d time.Duration) error

	// sent are when recent requests went out, oldest first, and pauseUntil
	// is when Wahoo may be called again after it answered 429. The limits
	// are per application, so every user's requests share them.
	mu         sync.Mutex
	sent       []time.Time
	pauseUntil time.Time
}

// NewClient is a client for the Wahoo at baseURL (DefaultBaseURL when empty).
func NewClient(baseURL, clientID, clientSecret string) *Client {
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	return &Client{
		BaseURL: strings.TrimRight(baseURL, "/"), ClientID: clientID, clientSecret: clientSecret,
		HTTP: &http.Client{Timeout: 15 * time.Second}, Limits: SandboxLimits, Now: time.Now, Sleep: sleep,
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

// FromEnv is the client WAHOO_BASE_URL, WAHOO_CLIENT_ID and
// WAHOO_CLIENT_SECRET configure.
func FromEnv(getenv func(string) string) *Client {
	return NewClient(getenv("WAHOO_BASE_URL"), getenv("WAHOO_CLIENT_ID"), getenv("WAHOO_CLIENT_SECRET"))
}

// AuthorizeURL is Wahoo's authorization page, asking for Scope.
func (c *Client) AuthorizeURL(redirectURI, state string) string {
	q := url.Values{
		"client_id": {c.ClientID}, "redirect_uri": {redirectURI}, "response_type": {"code"},
		"scope": {Scope}, "state": {state},
	}
	return c.BaseURL + "/oauth/authorize?" + q.Encode()
}

// HasRequiredScopes reports whether the scopes a user granted let the API
// read their workouts and keep doing so with a refresh token.
func HasRequiredScopes(scopes []string) bool {
	return slices.Contains(scopes, "workouts_read") && slices.Contains(scopes, "offline_data")
}

type User struct {
	ID    int64  `json:"id"`
	First string `json:"first"`
	Last  string `json:"last"`
}

func (u User) Name() string {
	return strings.TrimSpace(u.First + " " + u.Last)
}

type tokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
	Scope        string `json:"scope"`
}

func (c *Client) tokens(t tokenResponse) db.IntegrationTokens {
	tokens := db.IntegrationTokens{AccessToken: t.AccessToken, RefreshToken: t.RefreshToken}
	if t.ExpiresIn != 0 {
		expires := c.Now().Add(time.Duration(t.ExpiresIn) * time.Second)
		tokens.ExpiresAt = &expires
	}
	return tokens
}

// reserve waits until a request may go out under the rate limits and any
// pause a 429 asked for, then counts it. An Interactive request that would
// wait longer than InteractiveWait gets ErrRateLimited instead.
func (c *Client) reserve(ctx context.Context) error {
	interactive := isInteractive(ctx)
	for {
		c.mu.Lock()
		now := c.Now()
		d := c.pauseUntil.Sub(now)
		if d <= 0 {
			d = c.limitWait(now, interactive)
		}
		if d <= 0 {
			c.sent = append(c.sent, now)
			c.mu.Unlock()
			return nil
		}
		c.mu.Unlock()
		if interactive && d > InteractiveWait {
			return ErrRateLimited
		}
		if err := c.Sleep(ctx, d); err != nil {
			return err
		}
	}
}

// limitWait drops requests older than every window and returns how long
// until one more fits all of them; background requests leave a day's
// interactive reserve unused. c.mu is held.
func (c *Client) limitWait(now time.Time, interactive bool) time.Duration {
	var longest time.Duration
	for _, l := range c.Limits {
		longest = max(longest, l.Window)
	}
	c.sent = slices.DeleteFunc(c.sent, func(t time.Time) bool { return now.Sub(t) >= longest })
	var wait time.Duration
	for _, l := range c.Limits {
		allowed := l.Max
		if !interactive && l.Window >= 24*time.Hour {
			allowed -= min(interactiveReserve, l.Max/10)
		}
		inWindow := 0
		for _, t := range c.sent {
			if now.Sub(t) < l.Window {
				inWindow++
			}
		}
		if allowed <= 0 {
			wait = max(wait, l.Window)
		} else if inWindow >= allowed {
			// The request that must age out for one more to fit.
			wait = max(wait, c.sent[len(c.sent)-allowed].Add(l.Window).Sub(now))
		}
	}
	return wait
}

// pause holds later requests after a 429: for Retry-After when Wahoo gives
// one, otherwise until the 5-minute window resets.
func (c *Client) pause(resp *http.Response) {
	now := c.Now()
	until := now.Truncate(5 * time.Minute).Add(5 * time.Minute)
	if seconds, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && seconds > 0 {
		until = now.Add(time.Duration(seconds) * time.Second)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if until.After(c.pauseUntil) {
		c.pauseUntil = until
	}
}

// do sends method to path, with form as the body and accessToken as the
// bearer when set, and decodes the answer into out. It waits for the rate
// limits rather than failing on them. A 400, 401 or 403 from an /oauth path
// is ErrRejected; a 401 elsewhere is ErrUnauthorized, a 404 ErrNotFound. Neither the form, the
// token nor the answer appears in an error.
func (c *Client) do(ctx context.Context, method, path string, form url.Values, accessToken string, out any) error {
	for attempt := 1; ; attempt++ {
		if err := c.reserve(ctx); err != nil {
			return err
		}
		var body io.Reader
		if form != nil {
			body = strings.NewReader(form.Encode())
		}
		req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, body)
		if err != nil {
			return fmt.Errorf("wahoo %s: %w", path, err)
		}
		if form != nil {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		if accessToken != "" {
			req.Header.Set("Authorization", "Bearer "+accessToken)
		}
		resp, err := c.HTTP.Do(req)
		if err != nil {
			return fmt.Errorf("wahoo %s: %w", path, err)
		}
		if resp.StatusCode == http.StatusTooManyRequests {
			c.pause(resp)
			resp.Body.Close()
			if attempt < maxAttempts {
				continue
			}
			return fmt.Errorf("wahoo %s: status %d", path, resp.StatusCode)
		}
		return decode(resp, path, out)
	}
}

func decode(resp *http.Response, path string, out any) error {
	defer resp.Body.Close()
	oauth := strings.HasPrefix(path, "/oauth/")
	switch {
	case oauth && (resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden):
		return fmt.Errorf("wahoo %s: status %d: %w", path, resp.StatusCode, ErrRejected)
	case resp.StatusCode == http.StatusUnauthorized:
		return fmt.Errorf("wahoo %s: status %d: %w", path, resp.StatusCode, ErrUnauthorized)
	case resp.StatusCode == http.StatusNotFound:
		return fmt.Errorf("wahoo %s: status %d: %w", path, resp.StatusCode, ErrNotFound)
	case resp.StatusCode >= 300:
		return fmt.Errorf("wahoo %s: status %d", path, resp.StatusCode)
	}
	if out == nil {
		return nil
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(out); err != nil {
		return fmt.Errorf("wahoo %s: decode answer", path)
	}
	return nil
}

func (c *Client) tokenRequest(ctx context.Context, form url.Values) (tokenResponse, error) {
	form.Set("client_id", c.ClientID)
	form.Set("client_secret", c.clientSecret)
	var t tokenResponse
	if err := c.do(ctx, http.MethodPost, "/oauth/token", form, "", &t); err != nil {
		return tokenResponse{}, err
	}
	if t.AccessToken == "" {
		return tokenResponse{}, errors.New("wahoo /oauth/token: no access token in answer")
	}
	return t, nil
}

// Exchange trades the code Wahoo's authorization page returned for the
// user's tokens and the scopes they granted. redirectURI is the one the
// authorization page was given. A user is waiting on it (Interactive).
func (c *Client) Exchange(ctx context.Context, code, redirectURI string) (db.IntegrationTokens, []string, error) {
	ctx = Interactive(ctx)
	t, err := c.tokenRequest(ctx, url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {redirectURI}})
	if err != nil {
		return db.IntegrationTokens{}, nil, err
	}
	return c.tokens(t), strings.Fields(t.Scope), nil
}

// Refresh trades refreshToken for new tokens; ErrRejected when Wahoo no
// longer accepts it. Wahoo rotates the refresh token: the old one is spent.
func (c *Client) Refresh(ctx context.Context, refreshToken string) (db.IntegrationTokens, error) {
	t, err := c.tokenRequest(ctx, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refreshToken}})
	if err != nil {
		return db.IntegrationTokens{}, err
	}
	return c.tokens(t), nil
}

// RevokeToken revokes one token (access or refresh, which revokes its pair),
// so it stops counting against Wahoo's cap on unrevoked tokens per user. A
// user is waiting on it (Interactive).
func (c *Client) RevokeToken(ctx context.Context, token string) error {
	ctx = Interactive(ctx)
	return c.do(ctx, http.MethodPost, "/oauth/revoke",
		url.Values{"token": {token}, "client_id": {c.ClientID}, "client_secret": {c.clientSecret}}, "", nil)
}

// Retire revokes tokens that are being replaced or were never used.
func (c *Client) Retire(ctx context.Context, tokens db.IntegrationTokens) error {
	token := tokens.RefreshToken
	if token == "" {
		token = tokens.AccessToken
	}
	return c.RevokeToken(ctx, token)
}

// User reads the user accessToken belongs to.
func (c *Client) User(ctx context.Context, accessToken string) (User, error) {
	var u User
	if err := c.do(ctx, http.MethodGet, "/v1/user", nil, accessToken, &u); err != nil {
		return User{}, err
	}
	if u.ID == 0 {
		return User{}, errors.New("wahoo /v1/user: no id in answer")
	}
	return u, nil
}

// Deauthorize revokes the application's access to the user accessToken
// belongs to: every token it holds for them. A user is waiting on it
// (Interactive).
func (c *Client) Deauthorize(ctx context.Context, accessToken string) error {
	ctx = Interactive(ctx)
	return c.do(ctx, http.MethodDelete, "/v1/permissions", nil, accessToken, nil)
}

// Revoke is Wahoo's revoke hook in the integrations registry: it
// deauthorizes, refreshing first when the access token has expired, as
// Wahoo accepts only a live one. A user is waiting on it (a disconnect, an
// account deletion), so it is Interactive: rather than wait out a rate limit
// it fails with ErrRateLimited, which the registry logs before removing the
// connection anyway.
func (c *Client) Revoke(ctx context.Context, tokens db.IntegrationTokens) error {
	ctx = Interactive(ctx)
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

// AccessToken returns userID's Wahoo access token, refreshed first when it
// expires within RefreshBefore. Refreshes run one at a time per connection
// (store.LockTokens), so concurrent callers share one and the rotated
// refresh token is stored in the same transaction that read the old one. A
// refresh Wahoo rejects marks the connection needs_reconnect and returns
// ErrNeedsReconnect; pgx.ErrNoRows when userID has not connected Wahoo.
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
