package middleware_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5"

	"github.com/Spinner-Industries/levitate/auth-kit/middleware"
)

var secret = []byte("test-secret")

// generations stands in for users.token_generation.
type generations map[string]int64

func (g generations) lookup(_ context.Context, userID string) (int64, error) {
	generation, ok := g[userID]
	if !ok {
		return 0, pgx.ErrNoRows
	}
	return generation, nil
}

func serve(t *testing.T, config middleware.TokenConfig, token string) int {
	t.Helper()
	handler := middleware.JWTAuthWithConfig(secret, config)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if middleware.GetUserID(r) != "user-1" {
			t.Errorf("user ID = %q", middleware.GetUserID(r))
		}
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec.Code
}

func sign(t *testing.T, claims jwt.MapClaims) string {
	t.Helper()
	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(secret)
	if err != nil {
		t.Fatal(err)
	}
	return signed
}

func TestSignedTokenIsAccepted(t *testing.T) {
	users := generations{"user-1": 3}
	config := middleware.TokenConfig{Issuer: "levitate-api", Audience: "levitate", Generation: users.lookup}
	token, err := config.SignToken(context.Background(), secret, "user-1", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if code := serve(t, config, token); code != http.StatusOK {
		t.Fatalf("status = %d, want 200", code)
	}
}

func TestTokenIssuedBeforeAGenerationBumpIsRejected(t *testing.T) {
	users := generations{"user-1": 0}
	config := middleware.TokenConfig{Generation: users.lookup}
	token, err := config.SignToken(context.Background(), secret, "user-1", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if code := serve(t, config, token); code != http.StatusOK {
		t.Fatalf("before the bump: status = %d, want 200", code)
	}

	users["user-1"]++
	if code := serve(t, config, token); code != http.StatusUnauthorized {
		t.Fatalf("after the bump: status = %d, want 401", code)
	}
	fresh, err := config.SignToken(context.Background(), secret, "user-1", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if code := serve(t, config, fresh); code != http.StatusOK {
		t.Fatalf("token signed after the bump: status = %d, want 200", code)
	}
}

// A token signed before generations existed has no "gen" and counts as 0, so
// it stays valid until its user's first bump and not after.
func TestTokenWithoutGenerationIsGenerationZero(t *testing.T) {
	users := generations{"user-1": 0}
	config := middleware.TokenConfig{Generation: users.lookup}
	token := sign(t, jwt.MapClaims{"sub": "user-1", "exp": time.Now().Add(time.Hour).Unix()})
	if code := serve(t, config, token); code != http.StatusOK {
		t.Fatalf("status = %d, want 200", code)
	}
	users["user-1"] = 1
	if code := serve(t, config, token); code != http.StatusUnauthorized {
		t.Fatalf("after a bump: status = %d, want 401", code)
	}
}

func TestGenerationLookupFailures(t *testing.T) {
	token := sign(t, jwt.MapClaims{"sub": "user-1", "gen": 0, "exp": time.Now().Add(time.Hour).Unix()})

	unknown := middleware.TokenConfig{Generation: generations{}.lookup}
	if code := serve(t, unknown, token); code != http.StatusUnauthorized {
		t.Fatalf("unknown user: status = %d, want 401", code)
	}

	down := middleware.TokenConfig{Generation: func(context.Context, string) (int64, error) {
		return 0, errors.New("connection refused")
	}}
	if code := serve(t, down, token); code != http.StatusServiceUnavailable {
		t.Fatalf("lookup error: status = %d, want 503", code)
	}

	nonNumeric := sign(t, jwt.MapClaims{"sub": "user-1", "gen": "0", "exp": time.Now().Add(time.Hour).Unix()})
	if code := serve(t, middleware.TokenConfig{Generation: generations{"user-1": 0}.lookup}, nonNumeric); code != http.StatusUnauthorized {
		t.Fatalf("non-numeric gen: status = %d, want 401", code)
	}
}

func TestIssuerAndAudienceAreRequired(t *testing.T) {
	config := middleware.TokenConfig{Issuer: "levitate-api", Audience: "levitate"}
	exp := time.Now().Add(time.Hour).Unix()
	for _, tc := range []struct {
		name   string
		claims jwt.MapClaims
		want   int
	}{
		{"both match", jwt.MapClaims{"sub": "user-1", "iss": "levitate-api", "aud": "levitate", "exp": exp}, http.StatusOK},
		{"no issuer or audience", jwt.MapClaims{"sub": "user-1", "exp": exp}, http.StatusUnauthorized},
		{"another issuer", jwt.MapClaims{"sub": "user-1", "iss": "macro-ratio", "aud": "levitate", "exp": exp}, http.StatusUnauthorized},
		{"another audience", jwt.MapClaims{"sub": "user-1", "iss": "levitate-api", "aud": "macro-ratio", "exp": exp}, http.StatusUnauthorized},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if code := serve(t, config, sign(t, tc.claims)); code != tc.want {
				t.Fatalf("status = %d, want %d", code, tc.want)
			}
		})
	}
}

// JWTAuth with no config keeps accepting bare tokens, for apps that have not
// adopted issuer, audience or generations.
func TestJWTAuthAcceptsBareTokens(t *testing.T) {
	token := sign(t, jwt.MapClaims{"sub": "user-1", "exp": time.Now().Add(time.Hour).Unix()})
	if code := serve(t, middleware.TokenConfig{}, token); code != http.StatusOK {
		t.Fatalf("status = %d, want 200", code)
	}
}

// With AcceptUnscoped, a token minted before the app named an issuer and
// audience still works, but one naming another app does not.
func TestAcceptUnscoped(t *testing.T) {
	config := middleware.TokenConfig{Issuer: "levitate-api", Audience: "levitate", AcceptUnscoped: true}
	exp := time.Now().Add(time.Hour).Unix()
	for _, tc := range []struct {
		name   string
		claims jwt.MapClaims
		want   int
	}{
		{"no issuer or audience", jwt.MapClaims{"sub": "user-1", "exp": exp}, http.StatusOK},
		{"both match", jwt.MapClaims{"sub": "user-1", "iss": "levitate-api", "aud": "levitate", "exp": exp}, http.StatusOK},
		{"audience in a list", jwt.MapClaims{"sub": "user-1", "iss": "levitate-api", "aud": []string{"other", "levitate"}, "exp": exp}, http.StatusOK},
		{"issuer only", jwt.MapClaims{"sub": "user-1", "iss": "levitate-api", "exp": exp}, http.StatusUnauthorized},
		{"another audience", jwt.MapClaims{"sub": "user-1", "iss": "levitate-api", "aud": "macro-ratio", "exp": exp}, http.StatusUnauthorized},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if code := serve(t, config, sign(t, tc.claims)); code != tc.want {
				t.Fatalf("status = %d, want %d", code, tc.want)
			}
		})
	}
}
