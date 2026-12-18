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
	c, err := s.check(state, provider)
	if err == nil && c.userID != userID {
		err = ErrStateInvalid
	}
	if err == nil {
		err = s.spend(ctx, c)
	}
	return err
}

// Redeem checks state for provider, spends it, and returns the user it was
// issued to. It is for a provider's callback, which the provider sends the
// browser to without the user's session: the signed state is what says
// whose connection it is.
func (s *States) Redeem(ctx context.Context, state, provider string) (string, error) {
	c, err := s.check(state, provider)
	if err != nil {
		return "", err
	}
	if err := s.spend(ctx, c); err != nil {
		return "", err
	}
	return c.userID, nil
}

type checkedState struct {
	userID, nonce string
	expires       time.Time
}

// check verifies state's signature, provider and expiry without spending it.
func (s *States) check(state, provider string) (checkedState, error) {
	payload, sig, ok := strings.Cut(state, ".")
	if !ok || !hmac.Equal([]byte(sig), []byte(s.sign(payload))) {
		return checkedState{}, ErrStateInvalid
	}
	raw, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return checkedState{}, ErrStateInvalid
	}
	parts := strings.Split(string(raw), "|")
	if len(parts) != 4 || parts[1] != provider {
		return checkedState{}, ErrStateInvalid
	}
	expiresUnix, err := strconv.ParseInt(parts[3], 10, 64)
	if err != nil {
		return checkedState{}, ErrStateInvalid
	}
	c := checkedState{userID: parts[0], nonce: parts[2], expires: time.Unix(expiresUnix, 0)}
	if !s.Now().Before(c.expires) {
		return checkedState{}, ErrStateExpired
	}
	return c, nil
}

// spend records c's nonce as used; ErrStateUsed when it already was.
func (s *States) spend(ctx context.Context, c checkedState) error {
	if _, err := s.pool.Exec(ctx, `DELETE FROM integration_oauth_states WHERE expires_at < now()`); err != nil {
		return err
	}
	tag, err := s.pool.Exec(ctx,
		`INSERT INTO integration_oauth_states (nonce, user_id, expires_at) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`,
		c.nonce, c.userID, c.expires)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrStateUsed
	}
	return nil
}
