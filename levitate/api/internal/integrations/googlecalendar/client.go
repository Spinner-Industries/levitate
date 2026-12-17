// Package googlecalendar connects a user's Google Calendar: the OAuth flow,
// the Levitate calendar it makes in their account, and keeping its token
// fresh. Everything it writes goes on that one calendar; with the
// calendar.app.created scope it cannot read or change any other.
package googlecalendar

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
)

// Provider is the integration's key.
const Provider = "google_calendar"

// Scope lets the app make its own calendars and manage events on them, and
// nothing else in the user's account.
const Scope = "https://www.googleapis.com/auth/calendar.app.created"

// CalendarName is the summary of the calendar made in the user's account.
const CalendarName = "Levitate"

var (
	// ErrInvalidGrant is Google refusing a code or refresh token.
	ErrInvalidGrant = errors.New("google refused the grant")
	// ErrNotFound is a calendar or event that no longer exists.
	ErrNotFound = errors.New("google calendar not found")
	// ErrConflict is an event id already taken.
	ErrConflict = errors.New("google calendar event already exists")
)

// Client is the few Google endpoints this integration calls. With BaseURL
// set every endpoint is under it, so a test can stand in for Google.
type Client struct {
	clientID, clientSecret, redirectURI  string
	authURL, tokenURL, revokeURL, apiURL string
	httpClient                           *http.Client
}

// Config is a Client's OAuth client and where Google is.
type Config struct {
	ClientID, ClientSecret string
	// RedirectURI is where Google sends the browser back to after consent;
	// it must be listed on the OAuth client.
	RedirectURI string
	// BaseURL replaces every Google host (GOOGLE_API_BASE_URL); empty is
	// Google itself.
	BaseURL    string
	HTTPClient *http.Client
}

func NewClient(cfg Config) *Client {
	c := &Client{
		clientID: cfg.ClientID, clientSecret: cfg.ClientSecret, redirectURI: cfg.RedirectURI,
		authURL:    "https://accounts.google.com/o/oauth2/v2/auth",
		tokenURL:   "https://oauth2.googleapis.com/token",
		revokeURL:  "https://oauth2.googleapis.com/revoke",
		apiURL:     "https://www.googleapis.com/calendar/v3",
		httpClient: cfg.HTTPClient,
	}
	if base := strings.TrimRight(cfg.BaseURL, "/"); base != "" {
		c.authURL, c.tokenURL, c.revokeURL, c.apiURL = base+"/o/oauth2/v2/auth", base+"/token", base+"/revoke", base+"/calendar/v3"
	}
	if c.httpClient == nil {
		c.httpClient = &http.Client{Timeout: 15 * time.Second}
	}
	return c
}

// AuthURL is Google's consent page for state. It asks for offline access and
// forces the consent screen so that Google returns a refresh token every
// time.
func (c *Client) AuthURL(state string) string {
	q := url.Values{
		"client_id":     {c.clientID},
		"redirect_uri":  {c.redirectURI},
		"response_type": {"code"},
		"scope":         {Scope},
		"access_type":   {"offline"},
		"prompt":        {"consent"},
		"state":         {state},
	}
	return c.authURL + "?" + q.Encode()
}

type tokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
	Scope        string `json:"scope"`
}

// Exchange trades an authorization code for tokens and the scopes granted.
func (c *Client) Exchange(ctx context.Context, code string) (db.IntegrationTokens, []string, error) {
	t, err := c.token(ctx, url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {c.redirectURI}})
	if err != nil {
		return db.IntegrationTokens{}, nil, err
	}
	return c.tokens(t), strings.Fields(t.Scope), nil
}

// Refresh trades a refresh token for a new access token. Google keeps the
// refresh token, so the result's RefreshToken is usually empty.
func (c *Client) Refresh(ctx context.Context, refreshToken string) (db.IntegrationTokens, error) {
	t, err := c.token(ctx, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refreshToken}})
	if err != nil {
		return db.IntegrationTokens{}, err
	}
	return c.tokens(t), nil
}

func (c *Client) tokens(t tokenResponse) db.IntegrationTokens {
	out := db.IntegrationTokens{AccessToken: t.AccessToken, RefreshToken: t.RefreshToken}
	if t.ExpiresIn > 0 {
		expires := time.Now().Add(time.Duration(t.ExpiresIn) * time.Second)
		out.ExpiresAt = &expires
	}
	return out
}

func (c *Client) token(ctx context.Context, form url.Values) (tokenResponse, error) {
	form.Set("client_id", c.clientID)
	form.Set("client_secret", c.clientSecret)
	resp, err := c.postForm(ctx, c.tokenURL, form)
	if err != nil {
		return tokenResponse{}, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	if resp.StatusCode != http.StatusOK {
		var e struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(body, &e) == nil && e.Error == "invalid_grant" {
			return tokenResponse{}, ErrInvalidGrant
		}
		return tokenResponse{}, fmt.Errorf("google token endpoint: status %d", resp.StatusCode)
	}
	var t tokenResponse
	if err := json.Unmarshal(body, &t); err != nil || t.AccessToken == "" {
		return tokenResponse{}, errors.New("google token endpoint: malformed response")
	}
	return t, nil
}

// Revoke tells Google the tokens are no longer wanted. Revoking the refresh
// token revokes the whole grant.
func (c *Client) Revoke(ctx context.Context, tokens db.IntegrationTokens) error {
	token := tokens.RefreshToken
	if token == "" {
		token = tokens.AccessToken
	}
	resp, err := c.postForm(ctx, c.revokeURL, url.Values{"token": {token}})
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("google revoke: status %d", resp.StatusCode)
	}
	return nil
}

func (c *Client) postForm(ctx context.Context, endpoint string, form url.Values) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return c.httpClient.Do(req)
}

// CreateCalendar makes a secondary calendar named CalendarName and returns
// its id.
func (c *Client) CreateCalendar(ctx context.Context, accessToken string) (string, error) {
	var out struct {
		ID string `json:"id"`
	}
	if err := c.call(ctx, accessToken, http.MethodPost, "/calendars", map[string]string{"summary": CalendarName}, &out); err != nil {
		return "", err
	}
	if out.ID == "" {
		return "", errors.New("google create calendar: no id")
	}
	return out.ID, nil
}

// Calendar is a calendar as Google describes it.
type Calendar struct {
	ID string `json:"id"`
	// TimeZone is the calendar's IANA time zone, which Google sets from the
	// account's when it makes the calendar.
	TimeZone string `json:"timeZone"`
}

// GetCalendar reads the calendar; ErrNotFound when it was deleted.
func (c *Client) GetCalendar(ctx context.Context, accessToken, calendarID string) (Calendar, error) {
	var out Calendar
	err := c.call(ctx, accessToken, http.MethodGet, "/calendars/"+url.PathEscape(calendarID), nil, &out)
	return out, err
}

// DeleteCalendar deletes the calendar and its events; ErrNotFound when it is
// already gone.
func (c *Client) DeleteCalendar(ctx context.Context, accessToken, calendarID string) error {
	return c.call(ctx, accessToken, http.MethodDelete, "/calendars/"+url.PathEscape(calendarID), nil, nil)
}

// EventTime is an event's start or end: Date for an all-day event, or
// DateTime (local, without an offset) in TimeZone.
type EventTime struct {
	Date     string `json:"date,omitempty"`
	DateTime string `json:"dateTime,omitempty"`
	TimeZone string `json:"timeZone,omitempty"`
}

// ExtendedProperties are an event's properties only this app sees.
type ExtendedProperties struct {
	Private map[string]string `json:"private"`
}

// Event is an event as this integration writes it.
type Event struct {
	ID                 string             `json:"id,omitempty"`
	Status             string             `json:"status,omitempty"`
	Summary            string             `json:"summary"`
	Description        string             `json:"description"`
	Start              EventTime          `json:"start"`
	End                EventTime          `json:"end"`
	ExtendedProperties ExtendedProperties `json:"extendedProperties"`
	ETag               string             `json:"etag,omitempty"`
}

func eventsPath(calendarID string) string {
	return "/calendars/" + url.PathEscape(calendarID) + "/events"
}

// InsertEvent creates event, with the id it carries; ErrConflict when an
// event with that id already exists (or did, and was deleted).
func (c *Client) InsertEvent(ctx context.Context, accessToken, calendarID string, event Event) (Event, error) {
	var out Event
	err := c.call(ctx, accessToken, http.MethodPost, eventsPath(calendarID), event, &out)
	return out, err
}

// UpdateEvent replaces the event eventID with event, restoring it if it was
// deleted; ErrNotFound when there is no such event.
func (c *Client) UpdateEvent(ctx context.Context, accessToken, calendarID, eventID string, event Event) (Event, error) {
	var out Event
	err := c.call(ctx, accessToken, http.MethodPut, eventsPath(calendarID)+"/"+url.PathEscape(eventID), event, &out)
	return out, err
}

// DeleteEvent deletes the event; ErrNotFound when it is already gone.
func (c *Client) DeleteEvent(ctx context.Context, accessToken, calendarID, eventID string) error {
	return c.call(ctx, accessToken, http.MethodDelete, eventsPath(calendarID)+"/"+url.PathEscape(eventID), nil, nil)
}

func (c *Client) call(ctx context.Context, accessToken, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		raw, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = strings.NewReader(string(raw))
	}
	req, err := http.NewRequestWithContext(ctx, method, c.apiURL+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone:
		return ErrNotFound
	case resp.StatusCode == http.StatusConflict:
		return ErrConflict
	case resp.StatusCode < 200 || resp.StatusCode > 299:
		return fmt.Errorf("google calendar %s %s: status %d", method, strings.SplitN(path, "/", 3)[1], resp.StatusCode)
	case out != nil:
		return json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(out)
	}
	return nil
}
