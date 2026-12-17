package handlers

import (
	"context"
	"errors"
	"net/http"

	"github.com/Spinner-Industries/levitate/auth-kit/apple"
	authkitdb "github.com/Spinner-Industries/levitate/auth-kit/db"
	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/integrations"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// appleRevoker revokes a refresh token through a named Apple client. Apple only
// honours a revocation from the client that issued the token, so the stored
// client ID is passed back in rather than assuming a single global client.
type appleRevoker interface {
	Revoke(ctx context.Context, clientID, refreshToken string) error
}

type AccountDeletionHandler struct {
	pool     *pgxpool.Pool
	revoker  appleRevoker
	cipher   *apple.TokenCipher
	sendsOff bool
	// integrations revokes the user's connected accounts with their
	// providers; nil skips revoking, and the rows are deleted either way.
	integrations     *integrations.Registry
	integrationStore *db.IntegrationConnectionStore
}

func NewAccountDeletionHandler(pool *pgxpool.Pool, revoker appleRevoker, cipher *apple.TokenCipher) *AccountDeletionHandler {
	return &AccountDeletionHandler{pool: pool, revoker: revoker, cipher: cipher}
}

// WithSendsOff makes deletion skip Apple revocation, on a copy of the API that
// sends nothing outward. Its stored tokens are the real users', so a
// copy revoking one would sign that person out of production.
func (h *AccountDeletionHandler) WithSendsOff(off bool) *AccountDeletionHandler {
	h.sendsOff = off
	return h
}

// WithIntegrations makes deletion revoke the user's connected accounts with
// their providers first, as disconnecting does.
func (h *AccountDeletionHandler) WithIntegrations(registry *integrations.Registry, store *db.IntegrationConnectionStore) *AccountDeletionHandler {
	h.integrations, h.integrationStore = registry, store
	return h
}

// privateTrainingDataDeletes run, in order, inside the deletion transaction.
// Catalog contributions (professional workouts, Marketplace progressions,
// submitted gyms) are left for the SET NULL anonymization, and so is anything
// another user depends on: deleting it would cascade into their history.
var privateTrainingDataDeletes = []struct {
	// kind keys the row count in the admin delete preview.
	kind  string
	query string
}{
	// The user's own session logs; set_logs and exercise_log_notes cascade.
	{"workout_logs", `DELETE FROM workout_logs WHERE created_by = $1`},
	// Personal workouts, every version, unless someone else has logged one.
	{"workouts", `DELETE FROM workouts w
	 WHERE w.created_by = $1 AND w.workout_type <> 'professional'
	   AND NOT EXISTS (SELECT 1 FROM workout_logs l WHERE l.workout_id = w.id)`},
	// Personal progressions, unless published or another user is enrolled.
	{"progressions", `DELETE FROM progressions p
	 WHERE p.created_by = $1
	   AND NOT EXISTS (SELECT 1 FROM progressions m WHERE m.root_id = p.root_id AND m.is_marketplace)
	   AND NOT EXISTS (SELECT 1 FROM progression_enrollments e JOIN progressions ep ON ep.id = e.progression_id
	                   WHERE ep.root_id = p.root_id AND e.user_id <> $1)`},
	// Private gyms nobody else belongs to.
	{"gyms", `DELETE FROM gyms g
	 WHERE g.created_by = $1 AND g.catalog_status = 'private'
	   AND NOT EXISTS (SELECT 1 FROM user_gyms ug WHERE ug.gym_id = g.id AND ug.user_id <> $1)`},
	// Private custom equipment; approved catalog entries survive anonymized.
	{"band_types", `DELETE FROM band_types
	 WHERE created_by = $1 AND is_custom AND catalog_status IN ('private', 'rejected')`},
	{"machine_types", `DELETE FROM machine_types
	 WHERE created_by = $1 AND is_custom AND catalog_status IN ('private', 'rejected')`},
	// In-app bug reports. The users cascade would remove them too;
	// deleting them here is what puts their count in the delete preview.
	{"bug_reports", `DELETE FROM bug_reports WHERE user_id = $1`},
	// iOS crash reports, likewise.
	{"crash_reports", `DELETE FROM crash_reports WHERE user_id = $1`},
	// Activities, likewise; their tombstones go with the users cascade.
	{"activities", `DELETE FROM activities WHERE user_id = $1`},
	// Connected accounts, already revoked with their providers.
	{"integration_connections", `DELETE FROM integration_connections WHERE user_id = $1`},
}

// accountDeletionError carries the HTTP response for a deletion that stopped
// before it committed; every early exit leaves the database untouched.
type accountDeletionError struct {
	status  int
	message string
}

func (e *accountDeletionError) Error() string { return e.message }

func writeAccountDeletionError(w http.ResponseWriter, r *http.Request, err error) {
	var deletionErr *accountDeletionError
	if errors.As(err, &deletionErr) {
		http.Error(w, deletionErr.message, deletionErr.status)
		return
	}
	telemetry.Logf(r.Context(), "writeAccountDeletionError: %v", err)
	http.Error(w, "database error", http.StatusInternalServerError)
}

// Apple revocation outcomes, recorded on an admin deletion's audit row.
const (
	appleRevocationRevoked             = "revoked"
	appleRevocationSkippedNoCredential = "skipped_no_credential"
	appleRevocationNotApple            = "not_apple"
	appleRevocationSkippedSendsOff     = "skipped_sends_off"
)

type accountDeletionOptions struct {
	// skipMissingAppleCredential deletes an Apple user who has no stored
	// credential instead of asking them to reauthenticate. Only an admin
	// deletion sets it: the user cannot reauthenticate on the admin's behalf.
	skipMissingAppleCredential bool
	// inTx runs inside the deletion transaction before the users row is
	// deleted, so a guard or audit row commits or rolls back with the delete.
	inTx func(ctx context.Context, tx pgx.Tx, appleRevocation string) error
}

// deleteAccount is the single deletion path behind both DELETE /users/me and
// the admin delete, so the privacy-policy guarantees cannot diverge: revoke
// every Apple credential, delete the user's private training data, then
// delete the user, which cascades through everything else.
func (h *AccountDeletionHandler) deleteAccount(ctx context.Context, userID string, opts accountDeletionOptions) error {
	var appleID *string
	err := h.pool.QueryRow(ctx, `SELECT apple_id FROM users WHERE id = $1`, userID).Scan(&appleID)
	if errors.Is(err, pgx.ErrNoRows) {
		return &accountDeletionError{http.StatusNotFound, "user not found"}
	}
	if err != nil {
		return err
	}

	appleRevocation := appleRevocationNotApple
	if appleID != nil && h.sendsOff {
		appleRevocation = appleRevocationSkippedSendsOff
	} else if appleID != nil {
		credentials, err := authkitdb.AppleCredentialsForUser(ctx, h.pool, userID)
		if err != nil {
			return err
		}
		switch {
		case len(credentials) == 0 && opts.skipMissingAppleCredential:
			appleRevocation = appleRevocationSkippedNoCredential
		case len(credentials) == 0 || (!opts.skipMissingAppleCredential && (h.cipher == nil || h.revoker == nil)):
			return &accountDeletionError{http.StatusConflict, "reauthenticate with Apple before retrying account deletion"}
		case h.cipher == nil || h.revoker == nil:
			return &accountDeletionError{http.StatusServiceUnavailable, "account deletion temporarily unavailable"}
		default:
			appleRevocation = appleRevocationRevoked
		}
		// A user who has signed in on both the web and iOS has one credential
		// per client; each must be revoked through its own client.
		for _, credential := range credentials {
			refreshToken, err := h.cipher.Decrypt(credential.EncryptedRefreshToken)
			if err != nil {
				telemetry.Logf(ctx, "account deletion: decrypt Apple credential failed userID=%s client_id=%s", userID, credential.ClientID)
				return &accountDeletionError{http.StatusServiceUnavailable, "account deletion temporarily unavailable"}
			}
			if err := h.revoker.Revoke(ctx, credential.ClientID, refreshToken); err != nil {
				telemetry.Logf(ctx, "account deletion: Apple revocation failed userID=%s client_id=%s category=%s",
					userID, credential.ClientID, apple.ErrorCategory(err))
				return &accountDeletionError{http.StatusServiceUnavailable, "account deletion temporarily unavailable; retry later"}
			}
		}
	}

	if h.integrations != nil {
		if err := h.integrations.RevokeAll(ctx, h.integrationStore, userID); err != nil {
			return err
		}
	}

	tx, err := h.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if opts.inTx != nil {
		if err := opts.inTx(ctx, tx, appleRevocation); err != nil {
			return err
		}
	}
	// The privacy policy promises deletion removes the user's workouts, logs and
	// equipment. Their foreign keys are SET NULL (so shared catalog content
	// survives), so the user's own training data is deleted explicitly first.
	for _, statement := range privateTrainingDataDeletes {
		if _, err := tx.Exec(ctx, statement.query, userID); err != nil {
			telemetry.Logf(ctx, "account deletion: private data delete failed userID=%s: %v", userID, err)
			return err
		}
	}
	result, err := tx.Exec(ctx, `DELETE FROM users WHERE id = $1`, userID)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return &accountDeletionError{http.StatusNotFound, "user not found"}
	}
	return tx.Commit(ctx)
}

func (h *AccountDeletionHandler) Delete(w http.ResponseWriter, r *http.Request) {
	if err := h.deleteAccount(r.Context(), authmiddleware.GetUserID(r), accountDeletionOptions{}); err != nil {
		writeAccountDeletionError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
