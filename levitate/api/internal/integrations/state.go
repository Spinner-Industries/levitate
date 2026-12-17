package integrations

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// StateTTL is how long an OAuth state is accepted after it is issued.
const StateTTL = 10 * time.Minute

var (
	ErrStateInvalid = errors.New("invalid OAuth state")
	ErrStateExpired = errors.New("OAuth state expired")
	ErrStateUsed    = errors.New("OAuth state already used")
)

// States issues and checks the state a provider's connect flow sends through
// the provider and back: signed, bound to the user and provider, expiring
// after StateTTL, and accepted once (integration_oauth_states records the
// ones used).
type States struct {
	pool *pgxpool.Pool
	key  []byte
	// Now is the clock; tests move it.
	Now func() time.Time
}

// NewStates signs with a key derived from secret (the API's JWT secret), so a
// state cannot be passed off as a session token or the reverse.
func NewStates(pool *pgxpool.Pool, secret []byte) *States {
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte("levitate integration oauth state"))
	return &States{pool: pool, key: mac.Sum(nil), Now: time.Now}
}

func (s *States) sign(payload string) string {
	mac := hmac.New(sha256.New, s.key)
	mac.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// Issue returns a state for userID connecting provider.
func (s *States) Issue(userID, provider string) (string, error) {
	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil {
		return "", fmt.Errorf("generate state nonce: %w", err)
	}
	raw := strings.Join([]string{userID, provider, base64.RawURLEncoding.EncodeToString(nonce),
		strconv.FormatInt(s.Now().Add(StateTTL).Unix(), 10)}, "|")
	payload := base64.RawURLEncoding.EncodeToString([]byte(raw))
	return payload + "." + s.sign(payload), nil
}

// Consume checks state for userID and provider and spends it. A state that
// is refused is not spent.
func (s *States) Consume(ctx context.Context, state, userID, provider string) error {
	payload, sig, ok := strings.Cut(state, ".")
	if !ok || !hmac.Equal([]byte(sig), []byte(s.sign(payload))) {
		return ErrStateInvalid
	}
	raw, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return ErrStateInvalid
	}
	parts := strings.Split(string(raw), "|")
	if len(parts) != 4 || parts[0] != userID || parts[1] != provider {
		return ErrStateInvalid
	}
	expiresUnix, err := strconv.ParseInt(parts[3], 10, 64)
	if err != nil {
		return ErrStateInvalid
	}
	expires := time.Unix(expiresUnix, 0)
	if !s.Now().Before(expires) {
		return ErrStateExpired
	}

	if _, err := s.pool.Exec(ctx, `DELETE FROM integration_oauth_states WHERE expires_at < now()`); err != nil {
		return err
	}
	tag, err := s.pool.Exec(ctx,
		`INSERT INTO integration_oauth_states (nonce, user_id, expires_at) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`,
		parts[2], userID, expires)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrStateUsed
	}
	return nil
}
