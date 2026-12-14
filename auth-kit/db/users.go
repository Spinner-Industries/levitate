// Package db provides database helpers used by auth-kit.
package db

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// UpsertUser creates a user row for the given Apple ID if one does not exist,
// and returns the user's internal UUID. Safe to call on every sign-in.
// email may be empty — Apple only includes it on the first sign-in; existing values are preserved.
func UpsertUser(ctx context.Context, pool *pgxpool.Pool, appleID, email string) (string, error) {
	var userID string
	err := pool.QueryRow(ctx,
		`INSERT INTO users (apple_id, email) VALUES ($1, $2)
		 ON CONFLICT (apple_id) DO UPDATE SET
		     email = CASE WHEN EXCLUDED.email != '' THEN EXCLUDED.email ELSE users.email END
		 RETURNING id`,
		appleID, email,
	).Scan(&userID)
	return userID, err
}

// AppleCredential is a stored refresh token together with the Apple client that
// obtained it. Revocation must use the same client, so the pair travels
// together.
type AppleCredential struct {
	ClientID              string
	EncryptedRefreshToken []byte
}

// UpsertAppleUserWithCredential records the refresh token under the Apple
// client that issued it. Credentials are keyed by (user, client), so signing in
// on the web does not discard the iOS credential (or the reverse) — both remain
// revocable at account deletion.
func UpsertAppleUserWithCredential(ctx context.Context, pool *pgxpool.Pool, appleID, email, clientID string, encryptedRefreshToken []byte) (string, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return "", fmt.Errorf("begin Apple user upsert: %w", err)
	}
	defer tx.Rollback(ctx)
	var userID string
	if err := tx.QueryRow(ctx,
		`INSERT INTO users (apple_id, email) VALUES ($1, $2)
		 ON CONFLICT (apple_id) DO UPDATE SET
		     email = CASE WHEN EXCLUDED.email != '' THEN EXCLUDED.email ELSE users.email END
		 RETURNING id`, appleID, email,
	).Scan(&userID); err != nil {
		return "", fmt.Errorf("upsert Apple user: %w", err)
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO apple_credentials (user_id, client_id, encrypted_refresh_token) VALUES ($1, $2, $3)
		 ON CONFLICT (user_id, client_id) DO UPDATE SET encrypted_refresh_token = EXCLUDED.encrypted_refresh_token, updated_at = now()`,
		userID, clientID, encryptedRefreshToken,
	); err != nil {
		return "", fmt.Errorf("upsert Apple credential: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return "", fmt.Errorf("commit Apple user upsert: %w", err)
	}
	return userID, nil
}

// AppleCredentialsForUser returns every stored Apple credential for a user, one
// per client the user has signed in with.
func AppleCredentialsForUser(ctx context.Context, pool *pgxpool.Pool, userID string) ([]AppleCredential, error) {
	rows, err := pool.Query(ctx,
		`SELECT client_id, encrypted_refresh_token FROM apple_credentials WHERE user_id = $1 ORDER BY client_id`,
		userID,
	)
	if err != nil {
		return nil, fmt.Errorf("load Apple credentials: %w", err)
	}
	defer rows.Close()
	var credentials []AppleCredential
	for rows.Next() {
		var credential AppleCredential
		if err := rows.Scan(&credential.ClientID, &credential.EncryptedRefreshToken); err != nil {
			return nil, fmt.Errorf("scan Apple credential: %w", err)
		}
		credentials = append(credentials, credential)
	}
	return credentials, rows.Err()
}

// BackfillAppleCredentialClientIDs stamps the native client ID onto credentials
// migrated from the single-client schema, which stored no client ID. Only the
// iOS app could have created them, so the native client is the correct owner.
// It is idempotent: after the first run no unattributed rows remain.
func BackfillAppleCredentialClientIDs(ctx context.Context, pool *pgxpool.Pool, nativeClientID string) error {
	if nativeClientID == "" {
		return nil
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin Apple credential backfill: %w", err)
	}
	defer tx.Rollback(ctx)
	// A user who has already re-signed in on iOS since the migration owns both
	// an unattributed row and a native-client row; the newer attributed row wins.
	if _, err := tx.Exec(ctx,
		`DELETE FROM apple_credentials legacy
		 WHERE legacy.client_id = ''
		   AND EXISTS (SELECT 1 FROM apple_credentials current
		               WHERE current.user_id = legacy.user_id AND current.client_id = $1)`,
		nativeClientID,
	); err != nil {
		return fmt.Errorf("prune superseded Apple credentials: %w", err)
	}
	if _, err := tx.Exec(ctx,
		`UPDATE apple_credentials SET client_id = $1 WHERE client_id = ''`, nativeClientID,
	); err != nil {
		return fmt.Errorf("backfill Apple credential client IDs: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit Apple credential backfill: %w", err)
	}
	return nil
}

// CreateEmailUser inserts a new email/password user and returns the new UUID.
// Returns an error if the email is already registered.
func CreateEmailUser(ctx context.Context, pool *pgxpool.Pool, email, passwordHash string) (string, error) {
	var userID string
	err := pool.QueryRow(ctx,
		`INSERT INTO users (email, password_hash) VALUES ($1, $2) RETURNING id`,
		email, passwordHash,
	).Scan(&userID)
	if err != nil {
		return "", fmt.Errorf("create email user: %w", err)
	}
	return userID, nil
}

// FindUserByEmail looks up an email/password user by email address. Apple and
// Google users are never password logins, even when they share the email.
// Returns the user's UUID and bcrypt password hash.
// Returns an error (pgx.ErrNoRows) if no matching user exists.
func FindUserByEmail(ctx context.Context, pool *pgxpool.Pool, email string) (id, passwordHash string, err error) {
	err = pool.QueryRow(ctx,
		`SELECT id, COALESCE(password_hash, '') FROM users WHERE email = $1 AND apple_id IS NULL AND google_id IS NULL`,
		email,
	).Scan(&id, &passwordHash)
	return
}

// EnsureQAUser returns the id of the staging QA user signed in by email,
// creating it on first use. It is an email user with no password, so it is
// reachable only through the QA login, never through /auth/email/login.
func EnsureQAUser(ctx context.Context, pool *pgxpool.Pool, email string) (string, error) {
	var userID string
	err := pool.QueryRow(ctx,
		`INSERT INTO users (email) VALUES ($1)
		 ON CONFLICT (email) WHERE apple_id IS NULL AND google_id IS NULL AND email != ''
		 DO UPDATE SET email = EXCLUDED.email
		 RETURNING id`,
		email,
	).Scan(&userID)
	if err != nil {
		return "", fmt.Errorf("ensure QA user: %w", err)
	}
	return userID, nil
}

// TokenGeneration returns userID's current token generation, which every
// app-issued JWT carries as its "gen" claim. It is pgx.ErrNoRows for an
// unknown user.
func TokenGeneration(ctx context.Context, pool *pgxpool.Pool, userID string) (int64, error) {
	var generation int64
	err := pool.QueryRow(ctx, `SELECT token_generation FROM users WHERE id = $1`, userID).Scan(&generation)
	return generation, err
}

// TokenGenerationLookup is TokenGeneration bound to pool, in the shape
// middleware.TokenConfig.Generation takes.
func TokenGenerationLookup(pool *pgxpool.Pool) func(ctx context.Context, userID string) (int64, error) {
	return func(ctx context.Context, userID string) (int64, error) {
		return TokenGeneration(ctx, pool, userID)
	}
}

// BumpTokenGeneration invalidates every JWT issued to userID so far: sign-out
// everywhere, suspension and a role change call it. q may be a pool or a
// transaction, so the bump commits with the change that caused it.
func BumpTokenGeneration(ctx context.Context, q interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}, userID string) error {
	_, err := q.Exec(ctx, `UPDATE users SET token_generation = token_generation + 1 WHERE id = $1`, userID)
	return err
}
