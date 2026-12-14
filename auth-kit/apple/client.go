package apple

import (
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Failure categories reported by ErrorCategory. Every value is a fixed string
// chosen here — never a fragment of an Apple response — so it is always safe to
// log.
const (
	categoryClientAuthentication = "client_authentication"
	categoryRequest              = "request"
	categoryNetwork              = "network"
	categoryMalformedResponse    = "malformed_response"
	categoryUnknownClient        = "unknown_client"
	categoryUnrecognized         = "unrecognized_apple_error"
	categoryUnknown              = "unknown"
)

// appleErrorCodes is the set of OAuth error codes Apple documents for
// /auth/token and /auth/revoke. Anything outside it is reported as
// categoryUnrecognized so an unexpected response body can never reach a log.
var appleErrorCodes = map[string]bool{
	"invalid_request":        true,
	"invalid_client":         true,
	"invalid_grant":          true,
	"unauthorized_client":    true,
	"unsupported_grant_type": true,
	"invalid_scope":          true,
}

type ClientConfig struct {
	TeamID, KeyID, ClientID string
	PrivateKey              []byte
	// RedirectURI is sent with the authorization-code exchange. Apple requires
	// it for web (Services ID) flows and must match the redirect_uri the JS SDK
	// was initialised with; native app flows leave it empty.
	RedirectURI string
	BaseURL     string
	HTTPClient  *http.Client
}

type Client struct {
	teamID, keyID, clientID string
	privateKey              *ecdsa.PrivateKey
	redirectURI             string
	baseURL                 string
	httpClient              *http.Client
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

// ErrorCategory returns a fixed, log-safe label for an Apple client failure.
// It never contains credentials, tokens, or any text taken from an Apple
// response body.
func ErrorCategory(err error) string {
	var target *clientError
	if errors.As(err, &target) && target.category != "" {
		return target.category
	}
	return categoryUnknown
}

func NewClient(config ClientConfig) (*Client, error) {
	key, err := jwt.ParseECPrivateKeyFromPEM(config.PrivateKey)
	if err != nil {
		return nil, fmt.Errorf("invalid Apple private signing key")
	}
	if config.ClientID == "" {
		return nil, fmt.Errorf("Apple client ID is required")
	}
	baseURL := strings.TrimRight(config.BaseURL, "/")
	if baseURL == "" {
		baseURL = "https://appleid.apple.com"
	}
	httpClient := config.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 10 * time.Second}
	}
	return &Client{
		teamID:      config.TeamID,
		keyID:       config.KeyID,
		clientID:    config.ClientID,
		privateKey:  key,
		redirectURI: config.RedirectURI,
		baseURL:     baseURL,
		httpClient:  httpClient,
	}, nil
}

// ClientID reports which Apple client this instance authenticates as. It is a
// public identifier (a bundle ID or Services ID), safe to log.
func (c *Client) ClientID() string { return c.clientID }

func (c *Client) clientSecret() (string, error) {
	now := time.Now()
	token := jwt.NewWithClaims(jwt.SigningMethodES256, jwt.MapClaims{
		"iss": c.teamID, "iat": now.Unix(), "exp": now.Add(5 * time.Minute).Unix(),
		"aud": "https://appleid.apple.com", "sub": c.clientID,
	})
	token.Header["kid"] = c.keyID
	return token.SignedString(c.privateKey)
}

// CodeExchange is what Apple returns for an authorization code: the refresh
// token to store, and the "sub" of the id_token issued with it, which the
// caller must compare with the identity token it verified so a code from one
// Apple account cannot be paired with another account's identity token.
type CodeExchange struct {
	RefreshToken string
	Subject      string
}

func (c *Client) ExchangeAuthorizationCode(ctx context.Context, code string) (CodeExchange, error) {
	secret, err := c.clientSecret()
	if err != nil {
		return CodeExchange{}, &clientError{category: categoryClientAuthentication, message: "Apple client authentication failed"}
	}
	values := url.Values{"client_id": {c.clientID}, "client_secret": {secret}, "code": {code}, "grant_type": {"authorization_code"}}
	if c.redirectURI != "" {
		values.Set("redirect_uri", c.redirectURI)
	}
	resp, err := c.postForm(ctx, "/auth/token", values)
	if err != nil {
		return CodeExchange{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return CodeExchange{}, &clientError{
			retryable: resp.StatusCode >= 500,
			category:  responseErrorCategory(resp),
			message:   fmt.Sprintf("Apple token exchange failed with status %d", resp.StatusCode),
		}
	}
	var body struct {
		RefreshToken string `json:"refresh_token"`
		IDToken      string `json:"id_token"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&body); err != nil || body.RefreshToken == "" {
		return CodeExchange{}, &clientError{retryable: true, category: categoryMalformedResponse, message: "Apple token exchange returned a malformed response"}
	}
	// The id_token came straight from Apple's token endpoint over TLS, so its
	// claims are read without re-verifying the signature (OIDC Core 3.1.3.7).
	subject := ""
	if idToken, _, err := new(jwt.Parser).ParseUnverified(body.IDToken, jwt.MapClaims{}); err == nil {
		subject, _ = idToken.Claims.(jwt.MapClaims)["sub"].(string)
	}
	if subject == "" {
		return CodeExchange{}, &clientError{retryable: true, category: categoryMalformedResponse, message: "Apple token exchange returned a malformed response"}
	}
	return CodeExchange{RefreshToken: body.RefreshToken, Subject: subject}, nil
}

func (c *Client) Revoke(ctx context.Context, refreshToken string) error {
	secret, err := c.clientSecret()
	if err != nil {
		return &clientError{category: categoryClientAuthentication, message: "Apple client authentication failed"}
	}
	values := url.Values{"client_id": {c.clientID}, "client_secret": {secret}, "token": {refreshToken}, "token_type_hint": {"refresh_token"}}
	resp, err := c.postForm(ctx, "/auth/revoke", values)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	category := responseErrorCategory(resp)
	if resp.StatusCode == http.StatusBadRequest && (category == "invalid_token" || category == "invalid_grant") {
		return nil
	}
	return &clientError{retryable: true, category: category, message: fmt.Sprintf("Apple revocation failed with status %d", resp.StatusCode)}
}

func (c *Client) postForm(ctx context.Context, path string, values url.Values) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, strings.NewReader(values.Encode()))
	if err != nil {
		return nil, &clientError{retryable: true, category: categoryRequest, message: "Apple request creation failed"}
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, &clientError{retryable: true, category: categoryNetwork, message: "Apple request failed"}
	}
	return resp, nil
}

// responseErrorCategory reads Apple's OAuth error code off a failed response
// and maps it onto the fixed allowlist. Unlisted codes collapse to
// categoryUnrecognized so nothing Apple sends is echoed verbatim.
func responseErrorCategory(resp *http.Response) string {
	var body struct {
		Error string `json:"error"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&body)
	if body.Error == "" {
		return categoryUnrecognized
	}
	// invalid_token is undocumented for /auth/token but is what Apple returns
	// for an already-revoked refresh token, which Revoke treats as success.
	if appleErrorCodes[body.Error] || body.Error == "invalid_token" {
		return body.Error
	}
	return categoryUnrecognized
}

// ClientSet holds one configured Apple client per client ID (the iOS bundle ID
// and the web Services ID), so a request is exchanged and revoked against the
// same client that issued its identity token. Selection is always by an
// explicitly configured ID — an unknown ID is rejected, never defaulted.
type ClientSet struct {
	clients map[string]*Client
}

// NewClientSet builds a ClientSet from explicit per-client configuration.
// Duplicate client IDs are a configuration error.
func NewClientSet(configs ...ClientConfig) (*ClientSet, error) {
	set := &ClientSet{clients: make(map[string]*Client, len(configs))}
	for _, config := range configs {
		client, err := NewClient(config)
		if err != nil {
			return nil, err
		}
		if _, exists := set.clients[client.clientID]; exists {
			return nil, fmt.Errorf("duplicate Apple client configuration for %s", client.clientID)
		}
		set.clients[client.clientID] = client
	}
	if len(set.clients) == 0 {
		return nil, fmt.Errorf("no Apple clients configured")
	}
	return set, nil
}

// ClientIDs returns the configured client IDs in sorted order, for diagnostics.
func (s *ClientSet) ClientIDs() []string {
	ids := make([]string, 0, len(s.clients))
	for id := range s.clients {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// Has reports whether a client is configured for the given ID.
func (s *ClientSet) Has(clientID string) bool {
	_, ok := s.clients[clientID]
	return ok
}

func (s *ClientSet) client(clientID string) (*Client, error) {
	client, ok := s.clients[clientID]
	if !ok {
		return nil, &clientError{
			category: categoryUnknownClient,
			message:  fmt.Sprintf("no Apple client configured for %s", clientID),
		}
	}
	return client, nil
}

// ExchangeAuthorizationCode exchanges a code using the client identified by
// clientID, which must be a verified audience — never a caller-supplied value.
func (s *ClientSet) ExchangeAuthorizationCode(ctx context.Context, clientID, code string) (CodeExchange, error) {
	client, err := s.client(clientID)
	if err != nil {
		return CodeExchange{}, err
	}
	return client.ExchangeAuthorizationCode(ctx, code)
}

// Revoke revokes a refresh token using the client that originally obtained it.
func (s *ClientSet) Revoke(ctx context.Context, clientID, refreshToken string) error {
	client, err := s.client(clientID)
	if err != nil {
		return err
	}
	return client.Revoke(ctx, refreshToken)
}
