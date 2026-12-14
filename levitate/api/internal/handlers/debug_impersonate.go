package handlers

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	appmiddleware "github.com/Spinner-Industries/levitate/levitate/api/internal/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
)

// stagingPersonaEmails names the staging personas. free, plus and coach are
// one per level (ADR 064); basic is the old name for plus, and pro and admin
// stay for the follow graph and the admin screens.
var stagingPersonaEmails = map[string]string{
	"free":  "persona.free@staging.internal",
	"plus":  "persona.basic@staging.internal",
	"coach": "persona.coach@staging.internal",
	"basic": "persona.basic@staging.internal",
	"pro":   "persona.pro@staging.internal",
	"admin": "persona.admin@staging.internal",
}

// The "new" persona is recreated on every login so onboarding can be tested
// repeatedly without a fresh Apple ID. It gets a users row and nothing else:
// GET /user-profile creates the profile with no name and no terms acceptance,
// exactly as it does after a real first Sign in with Apple.
const (
	newUserPersona   = "new"
	newUserPersonaID = "00000000-0000-0000-0000-000000000006"
	newUserEmail     = "persona.new@staging.internal"
)

type DebugImpersonateHandler struct {
	pool      *pgxpool.Pool
	jwtSecret []byte
	secret    string
}

func NewDebugImpersonateHandler(pool *pgxpool.Pool, jwtSecret []byte, secret string) *DebugImpersonateHandler {
	return &DebugImpersonateHandler{pool: pool, jwtSecret: jwtSecret, secret: secret}
}

func (h *DebugImpersonateHandler) Impersonate(w http.ResponseWriter, r *http.Request) {
	// When the secret is unconfigured, ConstantTimeCompare("", "") returns 1,
	// which would leave this endpoint publicly writable. Reject unconditionally
	// so a missing STAGING_DEBUG_SECRET fails closed.
	if h.secret == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte(h.secret)) != 1 {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	var body struct {
		Persona string `json:"persona"`
		UserID  string `json:"user_id"`
		Email   string `json:"email"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	var (
		userID string
		err    error
	)

	switch {
	case body.Persona == newUserPersona:
		userID, err = h.recreateNewUser(r.Context())
		if err != nil {
			telemetry.Logf(r.Context(), "DebugImpersonateHandler.Impersonate: %v", err)
			http.Error(w, "database error", http.StatusInternalServerError)
			return
		}
	case body.Persona != "":
		email, ok := stagingPersonaEmails[body.Persona]
		if !ok {
			http.Error(w, "unknown persona", http.StatusNotFound)
			return
		}
		userID, err = h.lookupByEmail(r.Context(), email)
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "persona user not found", http.StatusNotFound)
			return
		}
		if err != nil {
			telemetry.Logf(r.Context(), "DebugImpersonateHandler.Impersonate: %v", err)
			http.Error(w, "database error", http.StatusInternalServerError)
			return
		}
	case body.UserID != "":
		userID, err = h.lookupByID(r.Context(), body.UserID)
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "user not found", http.StatusNotFound)
			return
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			http.Error(w, "invalid user_id: must be a valid UUID", http.StatusBadRequest)
			return
		}
		if err != nil {
			telemetry.Logf(r.Context(), "DebugImpersonateHandler.Impersonate: %v", err)
			http.Error(w, "database error", http.StatusInternalServerError)
			return
		}
	case body.Email != "":
		userID, err = h.lookupByEmail(r.Context(), body.Email)
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "user not found", http.StatusNotFound)
			return
		}
		if err != nil {
			telemetry.Logf(r.Context(), "DebugImpersonateHandler.Impersonate: %v", err)
			http.Error(w, "database error", http.StatusInternalServerError)
			return
		}
	default:
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	token, err := appmiddleware.Tokens(h.pool).SignToken(r.Context(), h.jwtSecret, userID, 30*24*time.Hour)
	if err != nil {
		telemetry.Logf(r.Context(), "DebugImpersonateHandler.Impersonate: %v", err)
		http.Error(w, "token generation failed", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"token": token})
}

// recreateNewUser deletes the "new" persona and inserts it again, so each login
// starts from first launch. Deleting by email as well clears any row that took
// the address under another id, which would otherwise fail the insert.
func (h *DebugImpersonateHandler) recreateNewUser(ctx context.Context) (string, error) {
	tx, err := h.pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit

	if _, err := tx.Exec(ctx,
		`DELETE FROM users WHERE id = $1 OR email = $2`, newUserPersonaID, newUserEmail,
	); err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO users (id, email) VALUES ($1, $2)`, newUserPersonaID, newUserEmail,
	); err != nil {
		return "", err
	}
	return newUserPersonaID, tx.Commit(ctx)
}

func (h *DebugImpersonateHandler) lookupByEmail(ctx context.Context, email string) (string, error) {
	var id string
	err := h.pool.QueryRow(ctx, `SELECT id FROM users WHERE email = $1`, email).Scan(&id)
	return id, err
}

func (h *DebugImpersonateHandler) lookupByID(ctx context.Context, id string) (string, error) {
	var found string
	err := h.pool.QueryRow(ctx, `SELECT id FROM users WHERE id = $1`, id).Scan(&found)
	return found, err
}

type debugUserEntry struct {
	ID           string              `json:"id"`
	Email        string              `json:"email"`
	Name         string              `json:"name"`
	Role         string              `json:"role"`
	Entitlements []debugEntitlement  `json:"entitlements"`
}

type debugEntitlement struct {
	Axis string `json:"axis"`
	Tier string `json:"tier"`
}

func (h *DebugImpersonateHandler) ListUsers(w http.ResponseWriter, r *http.Request) {
	if h.secret == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte(h.secret)) != 1 {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	q := r.URL.Query()
	query := q.Get("query")
	limit := 50
	if l, err := strconv.Atoi(q.Get("limit")); err == nil && l > 0 && l <= 200 {
		limit = l
	}
	offset := 0
	if o, err := strconv.Atoi(q.Get("offset")); err == nil && o >= 0 {
		offset = o
	}

	// One repeatable-read snapshot for the count, the page, and the
	// entitlements below. Read committed (the default) takes a fresh snapshot
	// per statement, so a concurrent insert could leave `total` disagreeing
	// with the rows actually returned and strand the client's "Load More".
	tx, err := h.pool.BeginTx(r.Context(), pgx.TxOptions{
		IsoLevel:   pgx.RepeatableRead,
		AccessMode: pgx.ReadOnly,
	})
	if err != nil {
		telemetry.Logf(r.Context(), "DebugImpersonateHandler.ListUsers: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck // read-only; nothing to commit

	var total int
	err = tx.QueryRow(r.Context(), `
		SELECT COUNT(*)
		FROM users u
		LEFT JOIN user_profiles up ON up.id = u.id
		WHERE $1 = '' OR u.email ILIKE '%' || $1 || '%' OR up.name ILIKE '%' || $1 || '%'`,
		query,
	).Scan(&total)
	if err != nil {
		telemetry.Logf(r.Context(), "DebugImpersonateHandler.ListUsers: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}

	rows, err := tx.Query(r.Context(), `
		SELECT u.id, u.email, COALESCE(up.name, ''), COALESCE(up.role, 'user')
		FROM users u
		LEFT JOIN user_profiles up ON up.id = u.id
		WHERE $1 = '' OR u.email ILIKE '%' || $1 || '%' OR up.name ILIKE '%' || $1 || '%'
		ORDER BY u.email
		LIMIT $2 OFFSET $3`,
		query, limit, offset,
	)
	if err != nil {
		telemetry.Logf(r.Context(), "DebugImpersonateHandler.ListUsers: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	users := []debugUserEntry{}
	userIndex := map[string]int{}
	for rows.Next() {
		var u debugUserEntry
		u.Entitlements = []debugEntitlement{}
		if err := rows.Scan(&u.ID, &u.Email, &u.Name, &u.Role); err != nil {
			telemetry.Logf(r.Context(), "DebugImpersonateHandler.ListUsers: %v", err)
			http.Error(w, "database error", http.StatusInternalServerError)
			return
		}
		userIndex[u.ID] = len(users)
		users = append(users, u)
	}
	if err := rows.Err(); err != nil {
		telemetry.Logf(r.Context(), "DebugImpersonateHandler.ListUsers: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	// Both queries now share one connection via tx, so this result set has to
	// be released before the next one starts. (Close is idempotent — the defer
	// above still stands for the early-return paths.)
	rows.Close()

	if len(users) > 0 {
		ids := make([]string, len(users))
		for i, u := range users {
			ids[i] = u.ID
		}
		eRows, err := tx.Query(r.Context(), `
			SELECT user_id, axis, tier
			FROM user_entitlements
			WHERE user_id = ANY($1::uuid[])
			  AND (expires_at IS NULL OR expires_at > NOW())
			ORDER BY user_id, axis`,
			ids,
		)
		if err != nil {
			telemetry.Logf(r.Context(), "DebugImpersonateHandler.ListUsers: %v", err)
			http.Error(w, "database error", http.StatusInternalServerError)
			return
		}
		defer eRows.Close()
		for eRows.Next() {
			var userID, axis, tier string
			if err := eRows.Scan(&userID, &axis, &tier); err != nil {
				telemetry.Logf(r.Context(), "DebugImpersonateHandler.ListUsers: %v", err)
				http.Error(w, "database error", http.StatusInternalServerError)
				return
			}
			if idx, ok := userIndex[userID]; ok {
				users[idx].Entitlements = append(users[idx].Entitlements, debugEntitlement{Axis: axis, Tier: tier})
			}
		}
		if err := eRows.Err(); err != nil {
			telemetry.Logf(r.Context(), "DebugImpersonateHandler.ListUsers: %v", err)
			http.Error(w, "database error", http.StatusInternalServerError)
			return
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"users":  users,
		"total":  total,
		"limit":  limit,
		"offset": offset,
	})
}
