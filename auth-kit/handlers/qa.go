package handlers

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log"
	"net"
	"net/http"
	"time"

	"github.com/Spinner-Industries/levitate/auth-kit/db"
	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// QALogin is the staging-only QA login configuration.
type QALogin struct {
	// Enabled is true only when the route should exist: the flag is on, a
	// secret is set, and the environment is staging.
	Enabled bool
	Secret  string
}

// QALoginFromEnv reads QA_LOGIN_ENABLED and QA_LOGIN_SECRET through getenv.
// It returns an error — which the server treats as fatal — when QA login is
// switched on with any APP_ENV but staging, so a misconfigured production
// release refuses to start instead of exposing a login that mints tokens from
// a shared secret. Enabled without a secret is not an error: the route is
// simply not registered until the secret is created.
func QALoginFromEnv(getenv func(string) string) (QALogin, error) {
	if getenv("QA_LOGIN_ENABLED") != "true" {
		return QALogin{}, nil
	}
	if getenv("APP_ENV") != "staging" {
		return QALogin{}, errors.New("QA_LOGIN_ENABLED=true is only allowed when APP_ENV=staging")
	}
	secret := getenv("QA_LOGIN_SECRET")
	return QALogin{Enabled: secret != "", Secret: secret}, nil
}

// QALoginHandler exchanges the shared QA secret for a session as one fixed QA
// user, so automated QA on staging can get past Sign in with Apple. Register it
// only when QALoginFromEnv says it is enabled.
type QALoginHandler struct {
	pool      *pgxpool.Pool
	jwtSecret []byte
	secret    string
	email     string
}

// NewQALoginHandler signs in the user with address email, created on first use.
func NewQALoginHandler(pool *pgxpool.Pool, jwtSecret []byte, secret, email string) *QALoginHandler {
	return &QALoginHandler{pool: pool, jwtSecret: jwtSecret, secret: secret, email: email}
}

// Login handles POST /auth/qa.
//
// Request body:  { "secret": "<shared QA secret>" }
// Response body: { "token": "<app-issued JWT>", "user_id": "<the QA user>" }
//
// There is one QA user: "user" may be omitted or "primary", and anything else
// is a 400, so a client asking for a second user never gets this one instead.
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
		log.Printf("qa login: rejected ip=%s", clientIP(r))
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if body.User != "" && body.User != "primary" {
		http.Error(w, `user must be "primary"; this app has one QA user`, http.StatusBadRequest)
		return
	}
	userID, err := db.EnsureQAUser(r.Context(), h.pool, h.email)
	if err != nil {
		log.Printf("qa login: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub": userID,
		"iat": time.Now().Unix(),
		"exp": time.Now().Add(24 * time.Hour).Unix(),
	}).SignedString(h.jwtSecret)
	if err != nil {
		log.Printf("qa login: sign token: %v", err)
		http.Error(w, "token generation failed", http.StatusInternalServerError)
		return
	}
	log.Printf("qa login: ok ip=%s user=%s", clientIP(r), userID)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"token": token, "user_id": userID})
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
