package handlers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Spinner-Industries/levitate/auth-kit/handlers"
	"github.com/Spinner-Industries/levitate/auth-kit/internal/testdb"
	"github.com/golang-jwt/jwt/v5"
)

const qaEmail = "qa-agent@app.internal"

func env(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func TestQALoginFromEnvIsOffByDefault(t *testing.T) {
	qa, err := handlers.QALoginFromEnv(env(map[string]string{"APP_ENV": "staging", "QA_LOGIN_SECRET": "s3cret"}))
	if err != nil || qa.Enabled {
		t.Fatalf("got enabled=%v err=%v, want disabled with no error", qa.Enabled, err)
	}
}

func TestQALoginFromEnvRefusesOutsideStaging(t *testing.T) {
	for _, appEnv := range []string{"", "production", "development"} {
		_, err := handlers.QALoginFromEnv(env(map[string]string{
			"APP_ENV": appEnv, "QA_LOGIN_ENABLED": "true", "QA_LOGIN_SECRET": "s3cret",
		}))
		if err == nil {
			t.Fatalf("APP_ENV=%q: expected an error when QA login is enabled", appEnv)
		}
	}
}

func TestQALoginFromEnvWithoutASecretIsOff(t *testing.T) {
	qa, err := handlers.QALoginFromEnv(env(map[string]string{"APP_ENV": "staging", "QA_LOGIN_ENABLED": "true"}))
	if err != nil || qa.Enabled {
		t.Fatalf("got enabled=%v err=%v, want off without a secret", qa.Enabled, err)
	}
}

func TestQALoginFromEnvOnStaging(t *testing.T) {
	qa, err := handlers.QALoginFromEnv(env(map[string]string{
		"APP_ENV": "staging", "QA_LOGIN_ENABLED": "true", "QA_LOGIN_SECRET": "s3cret",
	}))
	if err != nil || !qa.Enabled || qa.Secret != "s3cret" {
		t.Fatalf("got %+v err=%v, want enabled with the secret", qa, err)
	}
}

func postQA(t *testing.T, h *handlers.QALoginHandler, body string) *httptest.ResponseRecorder {
	t.Helper()
	recorder := httptest.NewRecorder()
	h.Login(recorder, httptest.NewRequest(http.MethodPost, "/auth/qa", strings.NewReader(body)))
	return recorder
}

// The refusals happen before the database is touched, so they need none.
func TestQALoginRefusesAWrongOrMissingSecret(t *testing.T) {
	for _, tc := range []struct {
		name, secret, body string
		want               int
	}{
		{"wrong secret", "s3cret", `{"secret":"nope"}`, http.StatusUnauthorized},
		{"no secret configured", "", `{"secret":""}`, http.StatusUnauthorized},
		{"bad body", "s3cret", `{`, http.StatusBadRequest},
		{"second user", "s3cret", `{"secret":"s3cret","user":"second"}`, http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := handlers.NewQALoginHandler(nil, jwtSecret, tc.secret, qaEmail)
			if got := postQA(t, h, tc.body).Code; got != tc.want {
				t.Fatalf("status = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestQALoginSignsInOneFixedUser(t *testing.T) {
	pool, _ := testdb.Connect(t)
	h := handlers.NewQALoginHandler(pool, jwtSecret, "s3cret", qaEmail)

	var ids []string
	for _, body := range []string{`{"secret":"s3cret"}`, `{"secret":"s3cret","user":"primary"}`} {
		recorder := postQA(t, h, body)
		if recorder.Code != http.StatusOK {
			t.Fatalf("status = %d, body %q", recorder.Code, recorder.Body.String())
		}
		var resp struct {
			Token  string `json:"token"`
			UserID string `json:"user_id"`
		}
		if err := json.NewDecoder(recorder.Body).Decode(&resp); err != nil {
			t.Fatal(err)
		}
		claims := jwt.MapClaims{}
		if _, err := jwt.ParseWithClaims(resp.Token, claims, func(*jwt.Token) (any, error) { return jwtSecret, nil }); err != nil {
			t.Fatalf("token: %v", err)
		}
		if claims["sub"] != resp.UserID {
			t.Fatalf("sub = %v, want %s", claims["sub"], resp.UserID)
		}
		ids = append(ids, resp.UserID)
	}
	if ids[0] != ids[1] {
		t.Fatalf("signed in two users %v, want one", ids)
	}

	var email string
	var password *string
	if err := pool.QueryRow(context.Background(),
		`SELECT email, password_hash FROM users WHERE id = $1`, ids[0]).Scan(&email, &password); err != nil {
		t.Fatal(err)
	}
	if email != qaEmail || password != nil {
		t.Fatalf("QA user = %q (password %v), want %q with no password", email, password, qaEmail)
	}
}
