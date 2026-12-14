package google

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
)

// Failure categories reported by ErrorCategory. Every value is a fixed string
// chosen here — never a fragment of a Google response — so it is always safe to
// log.
const (
	categoryRequest           = "request"
	categoryNetwork           = "network"
	categoryMalformedResponse = "malformed_response"
	categoryKeys              = "keys_unavailable"
	categoryInvalidToken      = "invalid_id_token"
	categoryUnrecognized      = "unrecognized_google_error"
	categoryUnknown           = "unknown"
)

// googleErrorCodes is the set of OAuth error codes Google returns from /token
// and /revoke. Anything outside it is reported as categoryUnrecognized so an
// unexpected response body can never reach a log.
var googleErrorCodes = map[string]bool{
	"invalid_request":        true,
	"invalid_client":         true,
	"invalid_grant":          true,
	"invalid_token":          true,
	"unauthorized_client":    true,
	"unsupported_grant_type": true,
	"invalid_scope":          true,
	"redirect_uri_mismatch":  true,
}

// exchangeRedirectURI is what Google Identity Services' popup code flow
// requires on the code exchange: the code came back via postMessage, not a
// redirect.
const exchangeRedirectURI = "postmessage"

type ClientConfig struct {
	ClientID, ClientSecret string
	BaseURL                string
	HTTPClient             *http.Client
}

// Client exchanges and revokes tokens for one Google OAuth client.
type Client struct {
	clientID, clientSecret string
	baseURL                string
	httpClient             *http.Client
}

type clientError struct {
	retryable bool
	category  string
	message   string
}

func (e *clientError) Error() string { return e.message }

func IsRetryable(err error) bool {
	var target *clientError
	return errors.As(err, &target) && target.retryable
}

// ErrorCategory returns a fixed, log-safe label for a Google client or
// verification failure. It never contains credentials, tokens, or any text
// taken from a Google response body.
func ErrorCategory(err error) string {
	var target *clientError
	if errors.As(err, &target) && target.category != "" {
		return target.category
	}
	return categoryUnknown
}

func NewClient(config ClientConfig) (*Client, error) {
	if config.ClientID == "" {
		return nil, fmt.Errorf("Google client ID is required")
	}
	if config.ClientSecret == "" {
		return nil, fmt.Errorf("Google client secret is required")
	}
	baseURL := strings.TrimRight(config.BaseURL, "/")
	if baseURL == "" {
		baseURL = "https://oauth2.googleapis.com"
	}
	httpClient := config.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 10 * time.Second}
	}
	return &Client{
		clientID:     config.ClientID,
		clientSecret: config.ClientSecret,
		baseURL:      baseURL,
		httpClient:   httpClient,
	}, nil
}

// ClientID reports which Google client this instance authenticates as. It is
// a public identifier, safe to log.
func (c *Client) ClientID() string { return c.clientID }

// ExchangeResult is what a code exchange returns. RefreshToken is empty when
// Google does not issue one, which it does only on a user's first consent.
type ExchangeResult struct {
	IDToken      string
	RefreshToken string
}

func (c *Client) Exchange(ctx context.Context, code string) (ExchangeResult, error) {
	values := url.Values{
		"client_id": {c.clientID}, "client_secret": {c.clientSecret}, "code": {code},
		"grant_type": {"authorization_code"}, "redirect_uri": {exchangeRedirectURI},
	}
	resp, err := c.postForm(ctx, "/token", values)
	if err != nil {
		return ExchangeResult{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ExchangeResult{}, &clientError{
			retryable: resp.StatusCode >= 500,
			category:  responseErrorCategory(resp),
			message:   fmt.Sprintf("Google token exchange failed with status %d", resp.StatusCode),
		}
	}
	var body struct {
		IDToken      string `json:"id_token"`
		RefreshToken string `json:"refresh_token"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&body); err != nil || body.IDToken == "" {
		return ExchangeResult{}, &clientError{retryable: true, category: categoryMalformedResponse, message: "Google token exchange returned a malformed response"}
	}
	return ExchangeResult{IDToken: body.IDToken, RefreshToken: body.RefreshToken}, nil
}

// Revoke revokes a refresh (or access) token. A token Google already considers
// expired or revoked counts as revoked. As with Exchange, only a 5xx or a
// failure to reach Google is retryable: any other refusal will not change on
// retry.
func (c *Client) Revoke(ctx context.Context, token string) error {
	resp, err := c.postForm(ctx, "/revoke", url.Values{"token": {token}})
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	category := responseErrorCategory(resp)
	if resp.StatusCode == http.StatusBadRequest && category == "invalid_token" {
		return nil
	}
	return &clientError{retryable: resp.StatusCode >= 500, category: category, message: fmt.Sprintf("Google revocation failed with status %d", resp.StatusCode)}
}

func (c *Client) postForm(ctx context.Context, path string, values url.Values) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, strings.NewReader(values.Encode()))
	if err != nil {
		return nil, &clientError{retryable: true, category: categoryRequest, message: "Google request creation failed"}
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, &clientError{retryable: true, category: categoryNetwork, message: "Google request failed"}
	}
	return resp, nil
}

// responseErrorCategory reads Google's OAuth error code off a failed response
// and maps it onto the fixed allowlist. Unlisted codes collapse to
// categoryUnrecognized so nothing Google sends is echoed verbatim.
func responseErrorCategory(resp *http.Response) string {
	var body struct {
		Error string `json:"error"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&body)
	if googleErrorCodes[body.Error] {
		return body.Error
	}
	return categoryUnrecognized
}
