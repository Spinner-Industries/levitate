package db

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Google users are keyed by google_id alone. Nothing here matches on email, so
// a Google sign-in never links to an Apple or password account that shares it.
const (
	upsertGoogleUserSQL = `INSERT INTO users (google_id, email) VALUES ($1, $2)
		 ON CONFLICT (google_id) WHERE google_id IS NOT NULL DO UPDATE SET
		     email = CASE WHEN EXCLUDED.email != '' THEN EXCLUDED.email ELSE users.email END
		 RETURNING id`
	upsertGoogleCredentialSQL = `INSERT INTO google_credentials (user_id, client_id, encrypted_refresh_token) VALUES ($1, $2, $3)
		 ON CONFLICT (user_id, client_id) DO UPDATE SET encrypted_refresh_token = EXCLUDED.encrypted_refresh_token, updated_at = now()`
)

// GoogleCredential is a stored Google refresh token together with the Google
// client that obtained it.
type GoogleCredential struct {
	ClientID              string
	EncryptedRefreshToken []byte
}

// UpsertGoogleUser creates the user for a Google subject if one does not exist
// and returns its UUID. A non-empty email replaces the stored one.
func UpsertGoogleUser(ctx context.Context, pool *pgxpool.Pool, googleID, email string) (string, error) {
	var userID string
	if err := pool.QueryRow(ctx, upsertGoogleUserSQL, googleID, email).Scan(&userID); err != nil {
		return "", fmt.Errorf("upsert Google user: %w", err)
	}
	return userID, nil
}

// UpsertGoogleUserWithCredential upserts the user and records the refresh
// token under the client that issued it, in one transaction. Google issues a
// refresh token only on first consent, so a user saved without it could never
// have it revoked.
func UpsertGoogleUserWithCredential(ctx context.Context, pool *pgxpool.Pool, googleID, email, clientID string, encryptedRefreshToken []byte) (string, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return "", fmt.Errorf("begin Google user upsert: %w", err)
	}
	defer tx.Rollback(ctx)
	var userID string
	if err := tx.QueryRow(ctx, upsertGoogleUserSQL, googleID, email).Scan(&userID); err != nil {
		return "", fmt.Errorf("upsert Google user: %w", err)
	}
	if _, err := tx.Exec(ctx, upsertGoogleCredentialSQL, userID, clientID, encryptedRefreshToken); err != nil {
		return "", fmt.Errorf("upsert Google credential: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return "", fmt.Errorf("commit Google user upsert: %w", err)
	}
	return userID, nil
}

// UpsertGoogleCredential records a user's refresh token for one Google client,
// replacing any earlier token from that client.
func UpsertGoogleCredential(ctx context.Context, pool *pgxpool.Pool, userID, clientID string, encryptedRefreshToken []byte) error {
	if _, err := pool.Exec(ctx, upsertGoogleCredentialSQL, userID, clientID, encryptedRefreshToken); err != nil {
		return fmt.Errorf("upsert Google credential: %w", err)
	}
	return nil
}

// GoogleCredentialsForUser returns every stored Google credential for a user,
// one per client the user has signed in with.
func GoogleCredentialsForUser(ctx context.Context, pool *pgxpool.Pool, userID string) ([]GoogleCredential, error) {
	rows, err := pool.Query(ctx,
		`SELECT client_id, encrypted_refresh_token FROM google_credentials WHERE user_id = $1 ORDER BY client_id`,
		userID,
	)
	if err != nil {
		return nil, fmt.Errorf("load Google credentials: %w", err)
	}
	defer rows.Close()
	var credentials []GoogleCredential
	for rows.Next() {
		var credential GoogleCredential
		if err := rows.Scan(&credential.ClientID, &credential.EncryptedRefreshToken); err != nil {
			return nil, fmt.Errorf("scan Google credential: %w", err)
		}
		credentials = append(credentials, credential)
	}
	return credentials, rows.Err()
}
