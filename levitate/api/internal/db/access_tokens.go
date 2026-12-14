package db

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Personal access tokens (ADR 070) let a non-interactive client, such as the
// data MCP server, call the API as a user. Only a token's SHA-256 is stored.

// AccessTokenPrefix starts every personal access token, which is how the auth
// middleware tells one from a JWT.
const AccessTokenPrefix = "lvt_"

const (
	accessTokenBytes = 32
	// accessTokenTouchInterval is how stale last_used_at may get before a use
	// writes it again, so a busy client does not write on every request.
	accessTokenTouchInterval = time.Minute
	// AccessTokenLifetime is how long a token made by Create lasts (#3389).
	AccessTokenLifetime = 365 * 24 * time.Hour
)

// ErrAccessTokenNotFound rejects a token that is unknown, revoked or expired.
var ErrAccessTokenNotFound = errors.New("access token not found")

type AccessToken struct {
	ID         string     `json:"id"`
	UserID     string     `json:"user_id"`
	Name       string     `json:"name"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
	RevokedAt  *time.Time `json:"revoked_at"`
	// ExpiresAt is nil for a token that never expires.
	ExpiresAt *time.Time `json:"expires_at"`
}

type AccessTokenStore struct {
	pool *pgxpool.Pool
}

func NewAccessTokenStore(pool *pgxpool.Pool) *AccessTokenStore {
	return &AccessTokenStore{pool: pool}
}

// HashAccessToken is the token_hash stored for token: hex SHA-256, which SQL
// can reproduce as encode(sha256(convert_to(token, 'UTF8')), 'hex').
func HashAccessToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// Create makes a token for userID that expires after AccessTokenLifetime and
// returns it with its row. The returned token is the only copy: it cannot be
// read back later.
func (s *AccessTokenStore) Create(ctx context.Context, userID, name string) (string, *AccessToken, error) {
	expiresAt := time.Now().Add(AccessTokenLifetime)
	return s.CreateWithExpiry(ctx, userID, name, &expiresAt)
}

// CreateWithExpiry is Create with an explicit expiry; nil never expires.
func (s *AccessTokenStore) CreateWithExpiry(ctx context.Context, userID, name string, expiresAt *time.Time) (string, *AccessToken, error) {
	b := make([]byte, accessTokenBytes)
	if _, err := rand.Read(b); err != nil {
		return "", nil, err
	}
	token := AccessTokenPrefix + base64.RawURLEncoding.EncodeToString(b)
	t := &AccessToken{}
	err := s.pool.QueryRow(ctx,
		`INSERT INTO personal_access_tokens (user_id, name, token_hash, expires_at) VALUES ($1, $2, $3, $4)
		 RETURNING id, user_id, name, created_at, last_used_at, revoked_at, expires_at`,
		userID, name, HashAccessToken(token), expiresAt,
	).Scan(&t.ID, &t.UserID, &t.Name, &t.CreatedAt, &t.LastUsedAt, &t.RevokedAt, &t.ExpiresAt)
	if err != nil {
		return "", nil, err
	}
	return token, t, nil
}

// Authenticate returns the user a live token belongs to, recording the use at
// most once per accessTokenTouchInterval. An unknown, revoked or expired token
// is ErrAccessTokenNotFound.
func (s *AccessTokenStore) Authenticate(ctx context.Context, token string) (string, error) {
	var id, userID string
	var lastUsedAt *time.Time
	err := s.pool.QueryRow(ctx,
		`SELECT id, user_id, last_used_at FROM personal_access_tokens
		 WHERE token_hash = $1 AND revoked_at IS NULL
		   AND (expires_at IS NULL OR expires_at > now())`,
		HashAccessToken(token),
	).Scan(&id, &userID, &lastUsedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrAccessTokenNotFound
	}
	if err != nil {
		return "", err
	}
	if lastUsedAt == nil || time.Since(*lastUsedAt) >= accessTokenTouchInterval {
		// The WHERE repeats the interval check so concurrent requests that all
		// read a stale value still write once.
		if _, err := s.pool.Exec(ctx,
			`UPDATE personal_access_tokens SET last_used_at = now()
			 WHERE id = $1 AND (last_used_at IS NULL OR last_used_at <= now() - $2::interval)`,
			id, accessTokenTouchInterval,
		); err != nil {
			return "", err
		}
	}
	return userID, nil
}
