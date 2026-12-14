package handlers

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"time"

	appmiddleware "github.com/Spinner-Industries/levitate/levitate/api/internal/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/seed"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// The QA agent signs in as one of two fixed users; the route only exists on
// staging (see config.QALoginFromEnv). The primary is an admin so the agent can
// reach the admin screens that most verification checks cover. The second is a
// plain member — the other side of a two-person flow (a coach's client, a
// message's sender) — which the agent drives over the API while it uses the app
// as the primary.
type qaUser struct {
	id, email, name, role string
}

var (
	qaPrimary = qaUser{"00000000-0000-0000-0000-0000000000a1", "qa-agent@levitate.internal", "QA Agent", "admin"}
	qaSecond  = qaUser{"00000000-0000-0000-0000-0000000000a2", "qa-agent-2@levitate.internal", "QA Second", "user"}
)

// The primary's id: the catalog-suggestion route accepts it.
var qaUserID = qaPrimary.id

// qaUserOf answers which QA user userID is, by address, and false for anyone
// else; the /qa routes answer only these two.
func qaUserOf(ctx context.Context, pool *pgxpool.Pool, userID string) (qaUser, bool) {
	var email string
	if err := pool.QueryRow(ctx, `SELECT email FROM users WHERE id = $1`, userID).Scan(&email); err != nil {
		return qaUser{}, false
	}
	for _, who := range []qaUser{qaPrimary, qaSecond} {
		if email == who.email {
			return who, true
		}
	}
	return qaUser{}, false
}

// QALoginHandler exchanges the shared QA secret for a JWT, so the staging QA
// agent can get past Sign in with Apple.
type QALoginHandler struct {
	pool      *pgxpool.Pool
	jwtSecret []byte
	secret    string
}

func NewQALoginHandler(pool *pgxpool.Pool, jwtSecret []byte, secret string) *QALoginHandler {
	return &QALoginHandler{pool: pool, jwtSecret: jwtSecret, secret: secret}
}

// Login handles POST /auth/qa with {"secret": "..."} and answers
// {"token": "<jwt>", "user_id": "..."}, the shape of POST /auth/apple plus the id.
// "user": "second" signs in as the second QA user instead; anything else but
// "" or "primary" is a 400, so a client never gets the primary by mistake.
func (h *QALoginHandler) Login(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Secret string `json:"secret"`
		User   string `json:"user"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	// Fail closed: ConstantTimeCompare("", "") is 1, so an unset secret must
	// never reach the comparison.
	if h.secret == "" || subtle.ConstantTimeCompare([]byte(body.Secret), []byte(h.secret)) != 1 {
		telemetry.Logf(r.Context(), "qa login: rejected ip=%s", clientIP(r))
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	var who qaUser
	switch body.User {
	case "", "primary":
		who = qaPrimary
	case "second":
		who = qaSecond
	default:
		http.Error(w, `user must be "primary" or "second"`, http.StatusBadRequest)
		return
	}
	userID, err := h.ensureQAUser(r, who)
	if err != nil {
		telemetry.Logf(r.Context(), "qa login: ensure user: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	token, err := appmiddleware.Tokens(h.pool).SignToken(r.Context(), h.jwtSecret, userID, 24*time.Hour)
	if err != nil {
		telemetry.Logf(r.Context(), "QALoginHandler.Login: %v", err)
		http.Error(w, "token generation failed", http.StatusInternalServerError)
		return
	}
	telemetry.Logf(r.Context(), "qa login: ok ip=%s user=%s", clientIP(r), userID)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"token": token, "user_id": userID})
}

// ensureQAUser creates the QA user who and its profile on first use and returns
// its id. The profile has terms accepted so the agent lands on the app, not the
// terms gate, and its role is reset to who's on every login. Looking the user up
// by email first keeps a database that was restored from another environment
// (where the address may already belong to a different id) working.
func (h *QALoginHandler) ensureQAUser(r *http.Request, who qaUser) (string, error) {
	ctx := r.Context()
	tx, err := h.pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit

	id := who.id
	err = tx.QueryRow(ctx, `SELECT id FROM users WHERE email = $1`, who.email).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		id = who.id
		if _, err := tx.Exec(ctx,
			`INSERT INTO users (id, email) VALUES ($1, $2) ON CONFLICT (id) DO NOTHING`, id, who.email,
		); err != nil {
			return "", err
		}
	} else if err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO user_profiles (id, name, email, role, terms_accepted_at)
		VALUES ($1, $2, $3, $4, now())
		ON CONFLICT (id) DO UPDATE SET role = $4, terms_accepted_at = COALESCE(user_profiles.terms_accepted_at, now())`,
		id, who.name, who.email, who.role,
	); err != nil {
		return "", err
	}
	// The staging training partner is the primary's friend, so a together
	// session can invite it (#2673).
	if who == qaPrimary {
		if err := seed.BefriendTrainingPartner(ctx, tx, id); err != nil {
			return "", err
		}
	}
	return id, tx.Commit(ctx)
}

func clientIP(r *http.Request) string {
	if fwd := r.Header.Get("X-Forwarded-For"); fwd != "" {
		return fwd
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
