// Package handlers provides HTTP handlers for the auth-kit login flow.
package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/Spinner-Industries/levitate/auth-kit/apple"
	"github.com/Spinner-Industries/levitate/auth-kit/db"
	"github.com/Spinner-Industries/levitate/auth-kit/google"
	"github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

// AppleCodeExchanger exchanges an authorization code using a specific Apple
// client. The client ID is always a signature-verified token audience, so the
// caller can never steer the exchange at an arbitrary client.
type AppleCodeExchanger interface {
	ExchangeAuthorizationCode(ctx context.Context, clientID, code string) (apple.CodeExchange, error)
}

// appleClientDirectory is implemented by *apple.ClientSet and lets failure logs
// name the clients that were actually configured.
type appleClientDirectory interface {
	ClientIDs() []string
}

// AppleTokenVerifier verifies an Apple identity token. Production always uses
// apple.VerifyToken; the seam exists so tests can exercise client selection
// without reaching Apple's JWKS endpoint.
type AppleTokenVerifier func(ctx context.Context, identityToken string, allowedAudiences []string) (apple.TokenResult, error)

// GoogleTokenVerifier verifies a Google ID token. Production always uses
// google.VerifyToken; the seam exists so tests need not reach Google's JWKS.
type GoogleTokenVerifier func(ctx context.Context, idToken string, allowedAudiences []string) (google.TokenResult, error)

// AuthHandler handles Apple identity token exchange and JWT issuance.
type AuthHandler struct {
	pool             *pgxpool.Pool
	jwtSecret        []byte
	allowedAudiences []string
	appleSDKStub     bool
	appleClients     AppleCodeExchanger
	appleVerifier    AppleTokenVerifier
	tokenCipher      *apple.TokenCipher
	googleClient     *google.Client
	googleVerifier   GoogleTokenVerifier
	googleCipher     *apple.TokenCipher
	tokens           middleware.TokenConfig
	sendsOff         bool
}

// AuthHandlerConfig controls optional Apple token verification behaviour.
type AuthHandlerConfig struct {
	AllowedAudiences []string
	AppleSDKStub     bool
	// AppleClients holds every configured Apple client (iOS bundle ID and web
	// Services ID), keyed by client ID.
	AppleClients AppleCodeExchanger
	// AppleVerifier overrides identity-token verification. Leave nil outside
	// tests so apple.VerifyToken is used.
	AppleVerifier AppleTokenVerifier
	TokenCipher   *apple.TokenCipher
	// GoogleClient enables POST /auth/google; nil leaves it answering 503.
	GoogleClient *google.Client
	// GoogleVerifier overrides ID-token verification. Leave nil outside tests
	// so google.VerifyToken is used.
	GoogleVerifier GoogleTokenVerifier
	// GoogleCipher encrypts Google refresh tokens at rest.
	GoogleCipher *apple.TokenCipher
	// Tokens sets the issuer, audience and generation the issued JWTs carry;
	// pass the same value to middleware.JWTAuthWithConfig.
	Tokens middleware.TokenConfig
	// SendsOff refuses Apple and Google sign-in with a 503 before Apple or
	// Google is reached, whatever clients are configured: a copy of the API
	// that sends nothing outward (ADR 073). The local SDK stub still works.
	SendsOff bool
}

// NewAuthHandler creates an AuthHandler. The pool is used to upsert users on first sign-in.
func NewAuthHandler(pool *pgxpool.Pool, jwtSecret []byte) *AuthHandler {
	return NewAuthHandlerWithConfig(pool, jwtSecret, AuthHandlerConfig{})
}

// NewAuthHandlerWithConfig creates an AuthHandler with Apple verifier options.
func NewAuthHandlerWithConfig(pool *pgxpool.Pool, jwtSecret []byte, config AuthHandlerConfig) *AuthHandler {
	if config.AppleVerifier == nil {
		config.AppleVerifier = apple.VerifyToken
	}
	if config.GoogleVerifier == nil {
		config.GoogleVerifier = google.VerifyToken
	}
	return &AuthHandler{
		pool:             pool,
		jwtSecret:        jwtSecret,
		allowedAudiences: config.AllowedAudiences,
		appleSDKStub:     config.AppleSDKStub,
		appleClients:     config.AppleClients,
		appleVerifier:    config.AppleVerifier,
		tokenCipher:      config.TokenCipher,
		googleClient:     config.GoogleClient,
		googleVerifier:   config.GoogleVerifier,
		googleCipher:     config.GoogleCipher,
		tokens:           config.Tokens,
		sendsOff:         config.SendsOff,
	}
}

// logAppleFailure emits a structured, log-safe line describing why an Apple
// sign-in failed. Client IDs are public identifiers and the category comes from
// a fixed allowlist — identity tokens, authorization codes, refresh tokens,
// private keys, and client secrets are never included.
func (h *AuthHandler) logAppleFailure(stage, clientID, category string) {
	configured := "unavailable"
	if directory, ok := h.appleClients.(appleClientDirectory); ok {
		configured = strings.Join(directory.ClientIDs(), ",")
	}
	if clientID == "" {
		clientID = "none"
	}
	log.Printf("apple sign-in failed: stage=%s token_audience=%s configured_clients=%s category=%s",
		stage, clientID, configured, category)
}

// maxAuthBody caps a sign-in request body. These routes are public, and every
// body they take is a few short strings.
const maxAuthBody = 64 << 10

// decodeAuthBody decodes a capped JSON body into v, answering 413 or 400 and
// returning false when it cannot.
func decodeAuthBody(w http.ResponseWriter, r *http.Request, v any) bool {
	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxAuthBody)).Decode(v)
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
		return false
	}
	if err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return false
	}
	return true
}

// SignInWithApple handles POST /auth/apple.
// It verifies the Apple identity token, creates the user if new, and returns a JWT.
//
// Request body:  { "identity_token": "<apple-issued JWT>", "authorization_code": "<single-use code>" }
// Response body: { "token": "<app-issued JWT>" }
func (h *AuthHandler) SignInWithApple(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IdentityToken     string `json:"identity_token"`
		AuthorizationCode string `json:"authorization_code"`
	}
	if !decodeAuthBody(w, r, &body) {
		return
	}
	if body.IdentityToken == "" || body.AuthorizationCode == "" {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	localStub := h.appleSDKStub && body.IdentityToken == apple.LocalSDKStubToken
	if h.sendsOff && !localStub {
		h.logAppleFailure("configuration", "", "sends_off")
		http.Error(w, "Apple sign-in is off on this copy of the API", http.StatusServiceUnavailable)
		return
	}

	var result apple.TokenResult
	if localStub {
		result = apple.TokenResult{
			UserID:   "local-apple-sdk-user",
			Email:    "apple-sdk-stub@localhost",
			Audience: apple.LocalSDKClientID,
		}
	} else {
		var err error
		result, err = h.appleVerifier(r.Context(), body.IdentityToken, h.allowedAudiences)
		if err != nil {
			h.logAppleFailure("identity_token_verification", "", "rejected_identity_token")
			http.Error(w, "invalid identity token", http.StatusUnauthorized)
			return
		}
	}

	// The Apple client is chosen from the verified aud claim: the iOS bundle ID
	// for the app, the Services ID for the web popup. Exchanging a web code
	// against the native client (or the reverse) fails at Apple, so an audience
	// with no configured client is rejected rather than defaulted.
	clientID := result.Audience

	var refreshToken string
	if localStub {
		refreshToken = "local-apple-sdk-refresh-token-" + body.AuthorizationCode
	} else {
		if h.appleClients == nil || h.tokenCipher == nil {
			h.logAppleFailure("client_selection", clientID, "apple_client_not_configured")
			http.Error(w, "Apple sign-in temporarily unavailable", http.StatusServiceUnavailable)
			return
		}
		if clientID == "" {
			h.logAppleFailure("client_selection", clientID, "missing_token_audience")
			http.Error(w, "invalid identity token", http.StatusUnauthorized)
			return
		}
		exchange, err := h.appleClients.ExchangeAuthorizationCode(r.Context(), clientID, body.AuthorizationCode)
		if err != nil {
			h.logAppleFailure("code_exchange", clientID, apple.ErrorCategory(err))
			if apple.IsRetryable(err) {
				http.Error(w, "Apple sign-in temporarily unavailable", http.StatusServiceUnavailable)
				return
			}
			http.Error(w, "Apple authorization code exchange failed", http.StatusUnauthorized)
			return
		}
		// The code must belong to the account the identity token names.
		// Otherwise someone holding a victim's unexpired identity token could
		// pair it with a code from their own Apple account and sign in as the
		// victim.
		if exchange.Subject != result.UserID {
			h.logAppleFailure("code_binding", clientID, "subject_mismatch")
			http.Error(w, "Apple authorization code does not match the identity token", http.StatusUnauthorized)
			return
		}
		refreshToken = exchange.RefreshToken
	}

	if h.tokenCipher == nil {
		http.Error(w, "Apple sign-in temporarily unavailable", http.StatusServiceUnavailable)
		return
	}
	encrypted, err := h.tokenCipher.Encrypt(refreshToken)
	if err != nil {
		log.Printf("apple sign-in: encrypt refresh token: %v", err)
		http.Error(w, "credential storage failed", http.StatusInternalServerError)
		return
	}
	userID, err := db.UpsertAppleUserWithCredential(r.Context(), h.pool, result.UserID, result.Email, clientID, encrypted)
	if err != nil {
		h.logAppleFailure("credential_storage", clientID, "database_error")
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}

	h.issueToken(w, r, userID)
}

// logGoogleFailure emits a log-safe line describing why a Google sign-in
// failed. The category comes from a fixed allowlist; codes, tokens and the
// client secret are never included.
func (h *AuthHandler) logGoogleFailure(stage, category string) {
	clientID := "none"
	if h.googleClient != nil {
		clientID = h.googleClient.ClientID()
	}
	log.Printf("google sign-in failed: stage=%s client=%s category=%s", stage, clientID, category)
}

// SignInWithGoogle handles POST /auth/google.
// It exchanges the authorization code from Google's popup code flow, verifies
// the returned ID token, creates the user if new, and returns a JWT. Users are
// matched by Google ID only, never by email, so accounts are never linked.
//
// Request body:  { "code": "<single-use authorization code>" }
// Response body: { "token": "<app-issued JWT>" }
func (h *AuthHandler) SignInWithGoogle(w http.ResponseWriter, r *http.Request) {
	if h.sendsOff {
		h.logGoogleFailure("configuration", "sends_off")
		http.Error(w, "Google sign-in is off on this copy of the API", http.StatusServiceUnavailable)
		return
	}
	if h.googleClient == nil || h.googleCipher == nil {
		h.logGoogleFailure("configuration", "google_client_not_configured")
		http.Error(w, "Google sign-in temporarily unavailable", http.StatusServiceUnavailable)
		return
	}
	var body struct {
		Code string `json:"code"`
	}
	if !decodeAuthBody(w, r, &body) {
		return
	}
	if body.Code == "" {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	exchanged, err := h.googleClient.Exchange(r.Context(), body.Code)
	if err != nil {
		h.logGoogleFailure("code_exchange", google.ErrorCategory(err))
		if google.IsRetryable(err) {
			http.Error(w, "Google sign-in temporarily unavailable", http.StatusServiceUnavailable)
			return
		}
		http.Error(w, "Google authorization code exchange failed", http.StatusUnauthorized)
		return
	}

	// The token came straight from Google, but it is still verified: aud must
	// be this client, and the email must be verified.
	clientID := h.googleClient.ClientID()
	result, err := h.googleVerifier(r.Context(), exchanged.IDToken, []string{clientID})
	if err != nil {
		h.logGoogleFailure("id_token_verification", google.ErrorCategory(err))
		if google.IsRetryable(err) {
			http.Error(w, "Google sign-in temporarily unavailable", http.StatusServiceUnavailable)
			return
		}
		http.Error(w, "invalid ID token", http.StatusUnauthorized)
		return
	}

	var userID string
	if exchanged.RefreshToken == "" {
		// A returning user: Google sends a refresh token only on first
		// consent, so the stored credential is kept as it is.
		userID, err = db.UpsertGoogleUser(r.Context(), h.pool, result.UserID, result.Email)
	} else {
		encrypted, encryptErr := h.googleCipher.Encrypt(exchanged.RefreshToken)
		if encryptErr != nil {
			log.Printf("google sign-in: encrypt refresh token: %v", encryptErr)
			http.Error(w, "credential storage failed", http.StatusInternalServerError)
			return
		}
		userID, err = db.UpsertGoogleUserWithCredential(r.Context(), h.pool, result.UserID, result.Email, clientID, encrypted)
	}
	if err != nil {
		h.logGoogleFailure("credential_storage", "database_error")
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}

	h.issueToken(w, r, userID)
}

// RegisterWithEmail handles POST /auth/email/register.
// Creates a new email/password account and returns a JWT.
//
// Request body:  { "email": "...", "password": "..." }
// Response body: { "token": "<app-issued JWT>" }
func (h *AuthHandler) RegisterWithEmail(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !decodeAuthBody(w, r, &body) {
		return
	}

	body.Email = strings.TrimSpace(strings.ToLower(body.Email))
	if body.Email == "" || !strings.Contains(body.Email, "@") {
		http.Error(w, "valid email required", http.StatusBadRequest)
		return
	}
	if len(body.Password) < 8 {
		http.Error(w, "password must be at least 8 characters", http.StatusBadRequest)
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(body.Password), bcrypt.DefaultCost)
	if err != nil {
		log.Printf("register: hash password: %v", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	userID, err := db.CreateEmailUser(r.Context(), h.pool, body.Email, string(hash))
	if err != nil {
		// Unique constraint violation → email already registered.
		http.Error(w, "email already registered", http.StatusConflict)
		return
	}

	h.issueToken(w, r, userID)
}

// LoginWithEmail handles POST /auth/email/login.
// Verifies email + password and returns a JWT.
//
// Request body:  { "email": "...", "password": "..." }
// Response body: { "token": "<app-issued JWT>" }
func (h *AuthHandler) LoginWithEmail(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !decodeAuthBody(w, r, &body) {
		return
	}

	body.Email = strings.TrimSpace(strings.ToLower(body.Email))

	userID, hash, err := db.FindUserByEmail(r.Context(), h.pool, body.Email)
	if err != nil || hash == "" {
		http.Error(w, "invalid credentials", http.StatusUnauthorized)
		return
	}

	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(body.Password)); err != nil {
		http.Error(w, "invalid credentials", http.StatusUnauthorized)
		return
	}

	h.issueToken(w, r, userID)
}

// LogoutEverywhere handles POST /auth/logout-all, behind the JWT middleware.
// It bumps the caller's token generation, so every JWT issued to them so far,
// the one making this request included, is refused from now on.
func (h *AuthHandler) LogoutEverywhere(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r)
	if userID == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if err := db.BumpTokenGeneration(r.Context(), h.pool, userID); err != nil {
		log.Printf("logout everywhere: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// sessionTTL is how long an app-issued JWT lasts.
const sessionTTL = 30 * 24 * time.Hour

// issueToken signs a JWT for the given user ID and writes it to the response.
func (h *AuthHandler) issueToken(w http.ResponseWriter, r *http.Request, userID string) {
	token, err := h.tokens.SignToken(r.Context(), h.jwtSecret, userID, sessionTTL)
	if err != nil {
		log.Printf("issue token: %v", err)
		http.Error(w, "token generation failed", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"token": token})
}
