package config

import (
	"errors"
	"fmt"
	"os"

	"github.com/google/uuid"
)

// IsStaging reports whether the API is running in the staging environment.
// APP_ENV must be set explicitly to "staging"; any other value (including
// empty) is treated as production so a missing var can never accidentally
// enable staging-only behaviour in prod.
func IsStaging() bool {
	return os.Getenv("APP_ENV") == "staging"
}

// QALogin is the staging-only QA login configuration.
type QALogin struct {
	// Enabled is true only when the route should exist: the flag is on, a secret
	// is set, and the environment is staging.
	Enabled bool
	Secret  string
}

// QALoginFromEnv reads QA_LOGIN_ENABLED and QA_LOGIN_SECRET. It returns an
// error — which the server treats as fatal — when QA login is switched on
// outside staging, so a misconfigured production release refuses to start
// instead of exposing a login that mints tokens from a shared secret. Enabled
// without a secret is not an error: the route is simply not registered, which
// is how the deployment sits between the chart change and the secret being
// created.
func QALoginFromEnv() (QALogin, error) {
	if os.Getenv("QA_LOGIN_ENABLED") != "true" {
		return QALogin{}, nil
	}
	if !IsStaging() {
		return QALogin{}, errors.New("QA_LOGIN_ENABLED=true is only allowed when APP_ENV=staging")
	}
	secret := os.Getenv("QA_LOGIN_SECRET")
	if err := checkSecretLength("QA_LOGIN_SECRET", secret); err != nil {
		return QALogin{}, err
	}
	return QALogin{Enabled: secret != "", Secret: secret}, nil
}

// MinStagingSecretLength is the shortest STAGING_DEBUG_SECRET or
// QA_LOGIN_SECRET a staging API will start with (#3385). Either one mints a
// session for any user on a public host, so a value short enough to guess
// must never be deployed.
const MinStagingSecretLength = 32

// StagingDebugSecretFromEnv reads STAGING_DEBUG_SECRET, the secret behind
// /debug/impersonate and /debug/users. On staging, where those routes exist,
// a set value shorter than MinStagingSecretLength is an error — fatal to the
// server. Unset is not: the routes then refuse every request.
func StagingDebugSecretFromEnv() (string, error) {
	secret := os.Getenv("STAGING_DEBUG_SECRET")
	if !IsStaging() {
		return secret, nil
	}
	if err := checkSecretLength("STAGING_DEBUG_SECRET", secret); err != nil {
		return "", err
	}
	return secret, nil
}

func checkSecretLength(name, secret string) error {
	if secret != "" && len(secret) < MinStagingSecretLength {
		return fmt.Errorf("%s is %d characters; staging needs at least %d (openssl rand -base64 32)", name, len(secret), MinStagingSecretLength)
	}
	return nil
}

// TogetherQABotUserFromEnv reads TOGETHER_QA_BOT_USER, the user the staging
// partner bot plays in together sessions (ADR 063): "" when unset, which
// means no bot. Like QA login it is an error — fatal to the server — outside
// staging, and so is a value that is not a user id.
func TogetherQABotUserFromEnv() (string, error) {
	user := os.Getenv("TOGETHER_QA_BOT_USER")
	if user == "" {
		return "", nil
	}
	if !IsStaging() {
		return "", errors.New("TOGETHER_QA_BOT_USER is only allowed when APP_ENV=staging")
	}
	if uuid.Validate(user) != nil {
		return "", errors.New("TOGETHER_QA_BOT_USER must be a user id")
	}
	return user, nil
}

// OutwardSendsOffFromEnv reads OUTWARD_SENDS_OFF, the switch that makes the
// API a copy that sends nothing outward (ADR 073): no push, no Apple calls
// made for a user, no model calls and no paper lookups, whatever credentials
// are present. Unset or "false" leaves sends on. Any value but "true" or
// "false" is an error — fatal to the server — so a typo cannot leave a copy
// sending.
func OutwardSendsOffFromEnv() (bool, error) {
	switch value := os.Getenv("OUTWARD_SENDS_OFF"); value {
	case "", "false":
		return false, nil
	case "true":
		return true, nil
	default:
		return false, fmt.Errorf("OUTWARD_SENDS_OFF must be true or false, not %q", value)
	}
}
