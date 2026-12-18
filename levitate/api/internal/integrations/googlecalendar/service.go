package googlecalendar

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/integrations"
	"github.com/jackc/pgx/v5"
)

var (
	// ErrDenied is a consent that did not grant Scope.
	ErrDenied = errors.New("google calendar access not granted")
	// ErrNeedsReconnect is a connection that cannot be used until the user
	// connects again; its last_error says why.
	ErrNeedsReconnect = errors.New("google calendar needs reconnecting")
)

// The messages a user reads as a connection's last_error.
const (
	CalendarDeletedMessage = "The Levitate calendar was deleted from Google Calendar. Connect again to make a new one."
	RefusedMessage         = "Google refused Levitate's access to your calendar. Connect again."
)

// Settings is what a connection's settings hold.
type Settings struct {
	CalendarID string `json:"calendar_id"`
}

// Service is the integration's flows over a user's connection.
type Service struct {
	client *Client
	store  *db.IntegrationConnectionStore
	queue  *db.GoogleCalendarSyncStore
	// Now is the clock; tests move it.
	Now func() time.Time
}

func NewService(client *Client, store *db.IntegrationConnectionStore, queue *db.GoogleCalendarSyncStore) *Service {
	return &Service{client: client, store: store, queue: queue, Now: time.Now}
}

// Register builds the Service from the registry's google_calendar client and
// cfg, and gives the provider its revoke and calendar-deleting hooks.
func Register(registry *integrations.Registry, store *db.IntegrationConnectionStore, queue *db.GoogleCalendarSyncStore, cfg Config) *Service {
	p, _ := registry.Get(Provider)
	cfg.ClientID, cfg.ClientSecret = p.ClientID, p.ClientSecret()
	s := NewService(NewClient(cfg), store, queue)
	registry.Configure(Provider, func(p *integrations.Provider) {
		p.Revoke = s.client.Revoke
		p.RemoveData = s.DeleteCalendar
	})
	return s
}

// AuthURL is Google's consent page for state.
func (s *Service) AuthURL(state string) string { return s.client.AuthURL(state) }

// Connect finishes the consent: it trades code for tokens, makes the
// Levitate calendar (or keeps the one an earlier connection made, if it is
// still there), saves the connection with the calendar's id and queues the
// scheduled workouts to be written to it.
func (s *Service) Connect(ctx context.Context, userID, code string) (db.IntegrationConnection, error) {
	tokens, scopes, email, err := s.client.Exchange(ctx, code)
	if err != nil {
		return db.IntegrationConnection{}, err
	}
	if !slices.Contains(scopes, Scope) {
		return db.IntegrationConnection{}, ErrDenied
	}

	var calendarID string
	existing, err := s.store.Get(ctx, userID, Provider)
	switch {
	case err == nil:
		var prior Settings
		if json.Unmarshal(existing.Settings, &prior) == nil && prior.CalendarID != "" {
			_, err := s.client.GetCalendar(ctx, tokens.AccessToken, prior.CalendarID)
			if err == nil {
				calendarID = prior.CalendarID
			} else if !errors.Is(err, ErrNotFound) {
				return db.IntegrationConnection{}, err
			}
		}
	case !errors.Is(err, pgx.ErrNoRows):
		return db.IntegrationConnection{}, err
	}
	if calendarID == "" {
		if calendarID, err = s.client.CreateCalendar(ctx, tokens.AccessToken); err != nil {
			return db.IntegrationConnection{}, err
		}
	}

	settings, err := json.Marshal(Settings{CalendarID: calendarID})
	if err != nil {
		return db.IntegrationConnection{}, err
	}
	var accountName *string
	if email != "" {
		accountName = &email
	}
	conn, err := s.store.Save(ctx, userID, db.IntegrationConnectionInput{
		Provider: Provider, ExternalAccountID: calendarID, ExternalAccountName: accountName,
		Scopes: scopes, Tokens: tokens, Settings: settings,
	})
	if err != nil {
		return conn, err
	}
	return conn, s.queue.Enqueue(ctx, userID)
}

// Target is where a sync writes: the connection, a working access token,
// and the Levitate calendar with its time zone.
type Target struct {
	Connection  db.IntegrationConnection
	AccessToken string
	CalendarID  string
	TimeZone    string
}

// Calendar returns the Target for userID, refreshing the token when it has
// expired. Every sync starts here. When the token is refused or the calendar
// was deleted it marks the connection needs_reconnect, saying which, and
// returns ErrNeedsReconnect.
func (s *Service) Calendar(ctx context.Context, userID string) (Target, error) {
	conn, err := s.store.Get(ctx, userID, Provider)
	if err != nil {
		return Target{}, err
	}
	if conn.Status == "needs_reconnect" {
		return Target{}, ErrNeedsReconnect
	}
	accessToken, err := s.accessToken(ctx, userID)
	if err != nil {
		return Target{}, err
	}
	var settings Settings
	_ = json.Unmarshal(conn.Settings, &settings)
	if settings.CalendarID == "" {
		return Target{}, s.needsReconnect(ctx, userID, CalendarDeletedMessage)
	}
	calendar, err := s.client.GetCalendar(ctx, accessToken, settings.CalendarID)
	if errors.Is(err, ErrNotFound) {
		return Target{}, s.needsReconnect(ctx, userID, CalendarDeletedMessage)
	}
	if err != nil {
		return Target{}, err
	}
	return Target{Connection: conn, AccessToken: accessToken, CalendarID: settings.CalendarID, TimeZone: calendar.TimeZone}, nil
}

// DeleteCalendar deletes userID's Levitate calendar and its events, as a
// disconnect may ask. A calendar already gone is not an error.
func (s *Service) DeleteCalendar(ctx context.Context, userID string) error {
	conn, err := s.store.Get(ctx, userID, Provider)
	if err != nil {
		return err
	}
	var settings Settings
	if json.Unmarshal(conn.Settings, &settings) != nil || settings.CalendarID == "" {
		return nil
	}
	accessToken, err := s.accessToken(ctx, userID)
	if err != nil {
		return err
	}
	if err := s.client.DeleteCalendar(ctx, accessToken, settings.CalendarID); err != nil && !errors.Is(err, ErrNotFound) {
		return err
	}
	return nil
}

// accessToken returns userID's access token, refreshing and storing it when
// it expires within a minute.
func (s *Service) accessToken(ctx context.Context, userID string) (string, error) {
	tokens, err := s.store.Tokens(ctx, userID, Provider)
	if err != nil {
		return "", err
	}
	if tokens.ExpiresAt == nil || s.Now().Add(time.Minute).Before(*tokens.ExpiresAt) {
		return tokens.AccessToken, nil
	}
	if tokens.RefreshToken == "" {
		return "", s.needsReconnect(ctx, userID, RefusedMessage)
	}
	fresh, err := s.client.Refresh(ctx, tokens.RefreshToken)
	if errors.Is(err, ErrInvalidGrant) {
		return "", s.needsReconnect(ctx, userID, RefusedMessage)
	}
	if err != nil {
		return "", err
	}
	if err := s.store.UpdateTokens(ctx, userID, Provider, fresh); err != nil {
		return "", err
	}
	return fresh.AccessToken, nil
}

func (s *Service) needsReconnect(ctx context.Context, userID, message string) error {
	if err := s.store.MarkNeedsReconnect(ctx, userID, Provider, message); err != nil {
		return err
	}
	return ErrNeedsReconnect
}

var (
	// ErrUnknownChannel is a notification for a channel this API did not
	// open, or has since replaced.
	ErrUnknownChannel = errors.New("unknown google calendar channel")
	// ErrForgedChannel is a notification whose token is not its channel's.
	ErrForgedChannel = errors.New("google calendar channel token does not match")
)

// Notified handles Google's notification that the calendar watched by
// channelID changed: it trusts nothing but the channel id and token, which
// must match a channel this API opened, and queues that connection's sync.
func (s *Service) Notified(ctx context.Context, channelID, token string) error {
	watch, err := s.queue.WatchByChannel(ctx, channelID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrUnknownChannel
	}
	if err != nil {
		return err
	}
	if watch.ChannelTokenHash == nil || subtle.ConstantTimeCompare([]byte(tokenHash(token)), []byte(*watch.ChannelTokenHash)) != 1 {
		return ErrForgedChannel
	}
	return s.queue.Enqueue(ctx, watch.UserID)
}
