// Package integrations is what every link to another service shares: the
// providers this API knows and whether each is configured, the OAuth state
// their connect flows sign, and disconnecting. A connection's row and tokens
// live in db.IntegrationConnectionStore.
package integrations

import (
	"context"
	"errors"
	"fmt"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/jackc/pgx/v5"
)

// Provider is one service a user can connect.
type Provider struct {
	// Name is the provider's key: integration_connections.provider and the
	// URL segment.
	Name  string
	Label string
	// Kind is how the user links it: KindOAuth through the provider's
	// consent page, KindDevice from the app, which sends what it reads.
	Kind string
	// Available is true when the deployment can connect it: its client id
	// and secret and INTEGRATION_TOKEN_KEY are configured, and outward sends
	// are on. An unavailable provider is listed, not connectable.
	Available bool
	// ImportsActivities is true for a provider whose connection brings the
	// user's activities in; the getting started checklist counts those.
	ImportsActivities bool
	ClientID          string
	clientSecret      string
	// Revoke, when set, tells the provider a disconnected user's tokens are
	// no longer wanted.
	Revoke func(ctx context.Context, tokens db.IntegrationTokens) error
	// RemoveData, when set, deletes what the integration wrote in the
	// user's account at the provider, for a disconnect that asks to.
	RemoveData func(ctx context.Context, userID string) error
}

const (
	KindOAuth  = "oauth"
	KindDevice = "device"
)

var (
	// ErrNoDataToRemove is a disconnect asking to remove data from a
	// provider that has none to remove, or is not available.
	ErrNoDataToRemove = errors.New("provider has no data to remove")
	// ErrRemoveData wraps the provider's failure to remove data.
	ErrRemoveData = errors.New("could not remove data at the provider")
)

// ClientSecret is the provider's OAuth client secret. It is not a field so
// that printing a Provider cannot show it.
func (p Provider) ClientSecret() string { return p.clientSecret }

// Registry is the providers this API knows, in the order they are listed.
type Registry struct {
	providers []Provider
}

func NewRegistry(providers ...Provider) *Registry {
	return &Registry{providers: providers}
}

// known are the providers, the environment variables holding their OAuth
// client id and secret, and whether they import activities.
var known = []struct {
	name, label, idEnv, secretEnv string
	importsActivities             bool
}{
	{"strava", "Strava", "STRAVA_CLIENT_ID", "STRAVA_CLIENT_SECRET", true},
	{"google_calendar", "Google Calendar", "GOOGLE_CALENDAR_CLIENT_ID", "GOOGLE_CALENDAR_CLIENT_SECRET", false},
	{"wahoo", "Wahoo", "WAHOO_CLIENT_ID", "WAHOO_CLIENT_SECRET", true},
}

// AppleHealth is the iOS app's Health workouts. It has no tokens and nothing
// to configure, so it is always available; its connection row is made by the
// first batch the app sends.
func AppleHealth() Provider {
	return Provider{Name: "apple_health", Label: "Apple Health", Kind: KindDevice, Available: true, ImportsActivities: true}
}

// FromEnv is every known provider, configured from getenv. tokenKey says
// whether INTEGRATION_TOKEN_KEY is set: without it no token can be stored,
// so no OAuth provider is available. Nor is any when outward sends are off.
func FromEnv(getenv func(string) string, tokenKey, sendsOff bool) *Registry {
	r := &Registry{}
	for _, k := range known {
		p := Provider{Name: k.name, Label: k.label, Kind: KindOAuth, ImportsActivities: k.importsActivities,
			ClientID: getenv(k.idEnv), clientSecret: getenv(k.secretEnv)}
		p.Available = tokenKey && !sendsOff && p.ClientID != "" && p.clientSecret != ""
		r.providers = append(r.providers, p)
	}
	r.providers = append(r.providers, AppleHealth())
	return r
}

// WithRevoke sets provider's revoke hook. The server passes its own client's,
// so revoking reaches the provider the way everything else does (sharing,
// for Strava, its rate-limit pause).
func (r *Registry) WithRevoke(provider string, revoke func(ctx context.Context, tokens db.IntegrationTokens) error) *Registry {
	for i := range r.providers {
		if r.providers[i].Name == provider {
			r.providers[i].Revoke = revoke
		}
	}
	return r
}

func (r *Registry) Providers() []Provider { return r.providers }

func (r *Registry) Get(name string) (Provider, bool) {
	for _, p := range r.providers {
		if p.Name == name {
			return p, true
		}
	}
	return Provider{}, false
}

// Configure changes the named provider in place, as a provider's package
// sets its hooks.
func (r *Registry) Configure(name string, change func(*Provider)) {
	for i := range r.providers {
		if r.providers[i].Name == name {
			change(&r.providers[i])
		}
	}
}

// Disconnect removes userID's connection to provider, first calling the
// provider's revoke hook when it has one and is available. Revoking is best
// effort: a failure is logged (without the token) and the row is removed
// anyway. With removeData it first calls the provider's RemoveData hook, and
// a failure there (ErrRemoveData) keeps the connection. pgx.ErrNoRows when
// there is no connection.
func (r *Registry) Disconnect(ctx context.Context, store *db.IntegrationConnectionStore, userID, provider string, removeData bool) error {
	if removeData {
		p, _ := r.Get(provider)
		if !p.Available || p.RemoveData == nil {
			return ErrNoDataToRemove
		}
		if err := p.RemoveData(ctx, userID); errors.Is(err, pgx.ErrNoRows) {
			return err
		} else if err != nil {
			return fmt.Errorf("%w: %w", ErrRemoveData, err)
		}
	}
	r.revoke(ctx, store, userID, provider)
	return store.Delete(ctx, userID, provider)
}

// RevokeAll calls the revoke hook of each of userID's connections, as
// Disconnect does; account deletion then removes the rows.
func (r *Registry) RevokeAll(ctx context.Context, store *db.IntegrationConnectionStore, userID string) error {
	connections, err := store.List(ctx, userID)
	if err != nil {
		return err
	}
	for _, c := range connections {
		r.revoke(ctx, store, userID, c.Provider)
	}
	return nil
}

func (r *Registry) revoke(ctx context.Context, store *db.IntegrationConnectionStore, userID, provider string) {
	p, ok := r.Get(provider)
	if !ok || !p.Available || p.Revoke == nil {
		return
	}
	tokens, err := store.Tokens(ctx, userID, provider)
	if errors.Is(err, pgx.ErrNoRows) {
		return
	}
	if err != nil {
		telemetry.Logf(ctx, "integrations: read tokens to revoke failed provider=%s userID=%s", provider, userID)
		return
	}
	if err := p.Revoke(ctx, tokens); err != nil {
		telemetry.Logf(ctx, "integrations: revoke failed provider=%s userID=%s", provider, userID)
	}
}
