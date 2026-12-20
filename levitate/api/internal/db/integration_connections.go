package db

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/Spinner-Industries/levitate/auth-kit/apple"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrIntegrationsOff is returned when a token must be written or read and
// INTEGRATION_TOKEN_KEY is not configured.
var ErrIntegrationsOff = errors.New("integrations are not configured")

// IntegrationConnection is a user's link to another service, without its
// tokens: this is what may be shown or logged.
type IntegrationConnection struct {
	ID                  string          `json:"id"`
	Provider            string          `json:"provider"`
	ExternalAccountID   string          `json:"external_account_id"`
	ExternalAccountName *string         `json:"external_account_name"`
	Scopes              []string        `json:"scopes"`
	ExpiresAt           *time.Time      `json:"expires_at"`
	Status              string          `json:"status"`
	LastSyncAt          *time.Time      `json:"last_sync_at"`
	LastError           *string         `json:"last_error"`
	Settings            json.RawMessage `json:"settings"`
	CreatedAt           time.Time       `json:"created_at"`
	UpdatedAt           time.Time       `json:"updated_at"`
	// ImportedCount is how many of the user's activities came from the
	// provider; List fills it.
	ImportedCount int `json:"imported_count"`
}

// IntegrationTokens are a connection's decrypted tokens. They format as
// "[redacted]" so a log line that prints them shows neither.
type IntegrationTokens struct {
	AccessToken  string
	RefreshToken string
	ExpiresAt    *time.Time
}

func (IntegrationTokens) String() string   { return "[redacted]" }
func (IntegrationTokens) GoString() string { return "[redacted]" }

// IntegrationConnectionInput is a connection as a provider's connect flow
// saves it.
type IntegrationConnectionInput struct {
	Provider            string
	ExternalAccountID   string
	ExternalAccountName *string
	Scopes              []string
	Tokens              IntegrationTokens
	// Settings defaults to {}.
	Settings json.RawMessage
}

// IntegrationConnectionStore keeps connections with their tokens encrypted
// by cipher (INTEGRATION_TOKEN_KEY). With a nil cipher the rows can still be
// listed and deleted, but no token can be written or read.
type IntegrationConnectionStore struct {
	pool   *pgxpool.Pool
	cipher *apple.TokenCipher
}

func NewIntegrationConnectionStore(pool *pgxpool.Pool, cipher *apple.TokenCipher) *IntegrationConnectionStore {
	return &IntegrationConnectionStore{pool: pool, cipher: cipher}
}

const integrationConnectionCols = `id, provider, external_account_id, external_account_name, scopes, expires_at,
	status, last_sync_at, last_error, settings, created_at, updated_at`

func scanIntegrationConnection(row interface{ Scan(...any) error }, c *IntegrationConnection) error {
	return row.Scan(&c.ID, &c.Provider, &c.ExternalAccountID, &c.ExternalAccountName, &c.Scopes, &c.ExpiresAt,
		&c.Status, &c.LastSyncAt, &c.LastError, &c.Settings, &c.CreatedAt, &c.UpdatedAt)
}

// encryptTokens returns the access and refresh tokens encrypted; an empty
// refresh token is stored as NULL.
func (s *IntegrationConnectionStore) encryptTokens(t IntegrationTokens) (access, refresh []byte, err error) {
	if s.cipher == nil {
		return nil, nil, ErrIntegrationsOff
	}
	if access, err = s.cipher.Encrypt(t.AccessToken); err != nil {
		return nil, nil, err
	}
	if t.RefreshToken != "" {
		if refresh, err = s.cipher.Encrypt(t.RefreshToken); err != nil {
			return nil, nil, err
		}
	}
	return access, refresh, nil
}

// Save connects userID to in.Provider, replacing an earlier connection to it:
// one row per user and provider. The connection starts connected with no
// error.
func (s *IntegrationConnectionStore) Save(ctx context.Context, userID string, in IntegrationConnectionInput) (IntegrationConnection, error) {
	access, refresh, err := s.encryptTokens(in.Tokens)
	if err != nil {
		return IntegrationConnection{}, err
	}
	settings := in.Settings
	if len(settings) == 0 {
		settings = json.RawMessage(`{}`)
	}
	scopes := in.Scopes
	if scopes == nil {
		scopes = []string{}
	}
	var c IntegrationConnection
	err = scanIntegrationConnection(s.pool.QueryRow(ctx,
		`INSERT INTO integration_connections (user_id, provider, external_account_id, external_account_name, scopes,
		                                      access_token_encrypted, refresh_token_encrypted, expires_at, settings)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		 ON CONFLICT (user_id, provider) DO UPDATE SET
		     external_account_id = EXCLUDED.external_account_id, external_account_name = EXCLUDED.external_account_name,
		     scopes = EXCLUDED.scopes, access_token_encrypted = EXCLUDED.access_token_encrypted,
		     refresh_token_encrypted = EXCLUDED.refresh_token_encrypted, expires_at = EXCLUDED.expires_at,
		     settings = EXCLUDED.settings, status = 'connected', last_error = NULL, updated_at = now()
		 RETURNING `+integrationConnectionCols,
		userID, in.Provider, in.ExternalAccountID, in.ExternalAccountName, scopes, access, refresh, in.Tokens.ExpiresAt, settings,
	), &c)
	return c, err
}

// List returns userID's connections, without tokens, each with how many
// activities it imported.
func (s *IntegrationConnectionStore) List(ctx context.Context, userID string) ([]IntegrationConnection, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+integrationConnectionCols+`,
		        (SELECT count(*)::int FROM activities a WHERE a.user_id = c.user_id AND a.source = c.provider)
		 FROM integration_connections c WHERE c.user_id=$1 ORDER BY c.provider`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	connections := []IntegrationConnection{}
	for rows.Next() {
		var c IntegrationConnection
		if err := rows.Scan(&c.ID, &c.Provider, &c.ExternalAccountID, &c.ExternalAccountName, &c.Scopes, &c.ExpiresAt,
			&c.Status, &c.LastSyncAt, &c.LastError, &c.Settings, &c.CreatedAt, &c.UpdatedAt, &c.ImportedCount); err != nil {
			return nil, err
		}
		connections = append(connections, c)
	}
	return connections, rows.Err()
}

// Get returns userID's connection to provider, without tokens; pgx.ErrNoRows
// when not connected.
func (s *IntegrationConnectionStore) Get(ctx context.Context, userID, provider string) (IntegrationConnection, error) {
	var c IntegrationConnection
	err := scanIntegrationConnection(s.pool.QueryRow(ctx,
		`SELECT `+integrationConnectionCols+` FROM integration_connections WHERE user_id=$1 AND provider=$2`, userID, provider), &c)
	return c, err
}

// Tokens returns userID's decrypted tokens for provider; pgx.ErrNoRows when
// not connected.
func (s *IntegrationConnectionStore) Tokens(ctx context.Context, userID, provider string) (IntegrationTokens, error) {
	if s.cipher == nil {
		return IntegrationTokens{}, ErrIntegrationsOff
	}
	var access, refresh []byte
	var t IntegrationTokens
	if err := s.pool.QueryRow(ctx,
		`SELECT access_token_encrypted, refresh_token_encrypted, expires_at FROM integration_connections WHERE user_id=$1 AND provider=$2`,
		userID, provider,
	).Scan(&access, &refresh, &t.ExpiresAt); err != nil {
		return IntegrationTokens{}, err
	}
	return s.decryptTokens(access, refresh, t)
}

func (s *IntegrationConnectionStore) decryptTokens(access, refresh []byte, t IntegrationTokens) (IntegrationTokens, error) {
	var err error
	if t.AccessToken, err = s.cipher.Decrypt(access); err != nil {
		return IntegrationTokens{}, err
	}
	if refresh != nil {
		if t.RefreshToken, err = s.cipher.Decrypt(refresh); err != nil {
			return IntegrationTokens{}, err
		}
	}
	return t, nil
}

// LockTokens calls fn with userID's decrypted tokens for provider while
// holding the connection's row locked, so a token refresh runs one at a time
// per connection: a second caller waits, then reads what the first stored.
// When fn returns tokens they replace the stored ones as UpdateTokens does
// (an empty refresh token keeps the stored one). It returns the tokens in
// force afterwards, fn's error when it fails (nothing is stored), and
// pgx.ErrNoRows when not connected.
func (s *IntegrationConnectionStore) LockTokens(ctx context.Context, userID, provider string,
	fn func(IntegrationTokens) (*IntegrationTokens, error)) (IntegrationTokens, error) {
	if s.cipher == nil {
		return IntegrationTokens{}, ErrIntegrationsOff
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return IntegrationTokens{}, err
	}
	defer tx.Rollback(ctx)
	var access, refresh []byte
	var current IntegrationTokens
	if err := tx.QueryRow(ctx,
		`SELECT access_token_encrypted, refresh_token_encrypted, expires_at FROM integration_connections
		 WHERE user_id=$1 AND provider=$2 FOR UPDATE`,
		userID, provider,
	).Scan(&access, &refresh, &current.ExpiresAt); err != nil {
		return IntegrationTokens{}, err
	}
	if current, err = s.decryptTokens(access, refresh, current); err != nil {
		return IntegrationTokens{}, err
	}
	next, err := fn(current)
	if err != nil {
		return IntegrationTokens{}, err
	}
	if next == nil {
		return current, tx.Commit(ctx)
	}
	if next.RefreshToken == "" {
		next.RefreshToken = current.RefreshToken
	}
	if access, refresh, err = s.encryptTokens(*next); err != nil {
		return IntegrationTokens{}, err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE integration_connections
		 SET access_token_encrypted=$3, refresh_token_encrypted=$4, expires_at=$5,
		     status='connected', last_error=NULL, updated_at=now()
		 WHERE user_id=$1 AND provider=$2`,
		userID, provider, access, refresh, next.ExpiresAt); err != nil {
		return IntegrationTokens{}, err
	}
	return *next, tx.Commit(ctx)
}

func execOne(ctx context.Context, pool *pgxpool.Pool, query string, args ...any) error {
	tag, err := pool.Exec(ctx, query, args...)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

// UpdateTokens stores refreshed tokens and marks the connection connected.
func (s *IntegrationConnectionStore) UpdateTokens(ctx context.Context, userID, provider string, t IntegrationTokens) error {
	access, refresh, err := s.encryptTokens(t)
	if err != nil {
		return err
	}
	return execOne(ctx, s.pool,
		`UPDATE integration_connections
		 SET access_token_encrypted=$3, refresh_token_encrypted=COALESCE($4, refresh_token_encrypted), expires_at=$5,
		     status='connected', last_error=NULL, updated_at=now()
		 WHERE user_id=$1 AND provider=$2`,
		userID, provider, access, refresh, t.ExpiresAt)
}

// MarkNeedsReconnect records that the connection's token no longer works
// (a refresh failed), with message, which the user reads, as last_error.
func (s *IntegrationConnectionStore) MarkNeedsReconnect(ctx context.Context, userID, provider, message string) error {
	return execOne(ctx, s.pool,
		`UPDATE integration_connections SET status='needs_reconnect', last_error=$3, updated_at=now()
		 WHERE user_id=$1 AND provider=$2`,
		userID, provider, message)
}

// RecordSync records a successful sync at at, clearing any error.
func (s *IntegrationConnectionStore) RecordSync(ctx context.Context, userID, provider string, at time.Time) error {
	return execOne(ctx, s.pool,
		`UPDATE integration_connections SET last_sync_at=$3, last_error=NULL, updated_at=now()
		 WHERE user_id=$1 AND provider=$2`,
		userID, provider, at)
}

// RecordSyncError records message, which the user reads, as last_error,
// leaving the connection connected: a sync failed, not its token.
func (s *IntegrationConnectionStore) RecordSyncError(ctx context.Context, userID, provider, message string) error {
	return execOne(ctx, s.pool,
		`UPDATE integration_connections SET last_error=$3, updated_at=now() WHERE user_id=$1 AND provider=$2`,
		userID, provider, message)
}

// Delete removes userID's connection to provider; pgx.ErrNoRows when there is
// none.
func (s *IntegrationConnectionStore) Delete(ctx context.Context, userID, provider string) error {
	return execOne(ctx, s.pool, `DELETE FROM integration_connections WHERE user_id=$1 AND provider=$2`, userID, provider)
}

// DeleteActivities removes userID's activities that came from provider, as a
// disconnect that asks to. It records no tombstones: connecting again may
// bring them back.
func (s *IntegrationConnectionStore) DeleteActivities(ctx context.Context, userID, provider string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM activities WHERE user_id=$1 AND source=$2`, userID, provider)
	return err
}

// UsersByExternalAccount returns the users connected to provider as the
// account externalID, which is how a provider's webhook names them.
func (s *IntegrationConnectionStore) UsersByExternalAccount(ctx context.Context, provider, externalID string) ([]string, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT user_id::text FROM integration_connections WHERE provider=$1 AND external_account_id=$2 ORDER BY user_id`,
		provider, externalID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
