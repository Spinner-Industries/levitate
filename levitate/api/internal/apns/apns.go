// Package apns sends push notifications through Apple's HTTP/2 provider API
// with token (.p8 key) authentication.
package apns

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	productionURL = "https://api.push.apple.com"
	sandboxURL    = "https://api.sandbox.push.apple.com"

	// Apple rejects a provider token older than an hour and throttles one
	// refreshed more often than every twenty minutes.
	tokenLifetime = 50 * time.Minute
)

// Notification is one push to one device.
type Notification struct {
	Token string
	// Sandbox sends through the development host, for a token from a
	// development build.
	Sandbox bool
	// BundleID is the app the device says it registered from, "" when it did
	// not say. It is the client's word, so it only picks among the topics the
	// Config allows.
	BundleID string
	Payload  []byte
}

// Sender delivers notifications. Client is the real one; Fake records them.
type Sender interface {
	Send(ctx context.Context, n Notification) error
}

// Error is APNs refusing a notification.
type Error struct {
	Status int
	Reason string
}

func (e *Error) Error() string {
	return fmt.Sprintf("apns: %d %s", e.Status, e.Reason)
}

// IsUnregistered reports whether err means the device token will never work
// again, so it should be forgotten rather than retried.
func IsUnregistered(err error) bool {
	var apnsErr *Error
	if !errors.As(err, &apnsErr) {
		return false
	}
	switch {
	case apnsErr.Status == http.StatusGone:
		return true
	case apnsErr.Status == http.StatusBadRequest:
		return apnsErr.Reason == "BadDeviceToken" || apnsErr.Reason == "DeviceTokenNotForTopic"
	}
	return false
}

// IsPermanent reports whether retrying err cannot succeed: APNs refused the
// request itself rather than failing to deliver it.
func IsPermanent(err error) bool {
	var apnsErr *Error
	return errors.As(err, &apnsErr) && apnsErr.Status >= 400 && apnsErr.Status < 500 &&
		apnsErr.Status != http.StatusTooManyRequests && apnsErr.Status != http.StatusForbidden
}

// Config is the APNs key and the app it sends to.
type Config struct {
	TeamID string
	KeyID  string
	// PrivateKey is the .p8 key's PEM text.
	PrivateKey string
	// Topic is the app's bundle ID.
	Topic string
	// AllowedTopics are the bundle IDs a notification may be sent to instead
	// of Topic, when its device registered from one of them.
	AllowedTopics []string
}

// topicFor is bundleID if it is an allowed topic, and Topic otherwise.
func (c Config) topicFor(bundleID string) string {
	if slices.Contains(c.AllowedTopics, bundleID) {
		return bundleID
	}
	return c.Topic
}

// ConfigFromEnv reads APNS_KEY_ID, APNS_PRIVATE_KEY (literal "\n" allowed
// for newlines, as APPLE_PRIVATE_KEY is), APNS_TOPIC and APNS_TEAM_ID, which
// falls back to APPLE_TEAM_ID. ok is false when any is missing. The optional
// APNS_ALLOWED_TOPICS is a comma-separated list of other bundle IDs to send to.
func ConfigFromEnv() (cfg Config, ok bool) {
	cfg = Config{
		TeamID:     os.Getenv("APNS_TEAM_ID"),
		KeyID:      os.Getenv("APNS_KEY_ID"),
		PrivateKey: strings.ReplaceAll(os.Getenv("APNS_PRIVATE_KEY"), `\n`, "\n"),
		Topic:      os.Getenv("APNS_TOPIC"),
	}
	if cfg.TeamID == "" {
		cfg.TeamID = os.Getenv("APPLE_TEAM_ID")
	}
	for _, topic := range strings.Split(os.Getenv("APNS_ALLOWED_TOPICS"), ",") {
		if topic = strings.TrimSpace(topic); topic != "" {
			cfg.AllowedTopics = append(cfg.AllowedTopics, topic)
		}
	}
	return cfg, cfg.TeamID != "" && cfg.KeyID != "" && cfg.PrivateKey != "" && cfg.Topic != ""
}

// Client sends to APNs. It is safe for concurrent use.
type Client struct {
	cfg        Config
	key        *ecdsa.PrivateKey
	http       *http.Client
	production string
	sandbox    string

	mu       sync.Mutex
	token    string
	issuedAt time.Time
}

func NewClient(cfg Config) (*Client, error) {
	key, err := jwt.ParseECPrivateKeyFromPEM([]byte(cfg.PrivateKey))
	if err != nil {
		return nil, fmt.Errorf("apns: parse private key: %w", err)
	}
	// The default transport negotiates HTTP/2, which APNs requires.
	return &Client{
		cfg:        cfg,
		key:        key,
		http:       &http.Client{Timeout: 15 * time.Second},
		production: productionURL,
		sandbox:    sandboxURL,
	}, nil
}

func (c *Client) providerToken(now time.Time) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.token != "" && now.Sub(c.issuedAt) < tokenLifetime {
		return c.token, nil
	}
	t := jwt.NewWithClaims(jwt.SigningMethodES256, jwt.MapClaims{
		"iss": c.cfg.TeamID,
		"iat": now.Unix(),
	})
	t.Header["kid"] = c.cfg.KeyID
	signed, err := t.SignedString(c.key)
	if err != nil {
		return "", err
	}
	c.token, c.issuedAt = signed, now
	return signed, nil
}

func (c *Client) Send(ctx context.Context, n Notification) error {
	token, err := c.providerToken(time.Now())
	if err != nil {
		return err
	}
	base := c.production
	if n.Sandbox {
		base = c.sandbox
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/3/device/"+n.Token, bytes.NewReader(n.Payload))
	if err != nil {
		return err
	}
	req.Header.Set("authorization", "bearer "+token)
	req.Header.Set("apns-topic", c.cfg.topicFor(n.BundleID))
	req.Header.Set("apns-push-type", "alert")
	req.Header.Set("apns-priority", "10")
	req.Header.Set("content-type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		return nil
	}
	var body struct {
		Reason string `json:"reason"`
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	_ = json.Unmarshal(raw, &body)
	if resp.StatusCode == http.StatusForbidden && body.Reason == "ExpiredProviderToken" {
		c.mu.Lock()
		c.token = ""
		c.mu.Unlock()
	}
	return &Error{Status: resp.StatusCode, Reason: body.Reason}
}

// Fake records what it is asked to send. Errs makes sends to a token fail.
type Fake struct {
	mu   sync.Mutex
	sent []Notification
	Errs map[string]error
}

func (f *Fake) Send(_ context.Context, n Notification) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.Errs[n.Token]; err != nil {
		return err
	}
	f.sent = append(f.sent, n)
	return nil
}

// Sent returns the notifications delivered so far.
func (f *Fake) Sent() []Notification {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]Notification(nil), f.sent...)
}
