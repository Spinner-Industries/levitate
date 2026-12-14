package config_test

import (
	"strings"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/config"
)

func TestIsStaging_Unset_False(t *testing.T) {
	t.Setenv("APP_ENV", "")
	if config.IsStaging() {
		t.Fatal("expected false when APP_ENV is empty")
	}
}

func TestIsStaging_Production_False(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	if config.IsStaging() {
		t.Fatal("expected false when APP_ENV=production")
	}
}

func TestIsStaging_Staging_True(t *testing.T) {
	t.Setenv("APP_ENV", "staging")
	if !config.IsStaging() {
		t.Fatal("expected true when APP_ENV=staging")
	}
}

func TestIsStaging_OtherValue_False(t *testing.T) {
	t.Setenv("APP_ENV", "development")
	if config.IsStaging() {
		t.Fatal("expected false when APP_ENV=development")
	}
}

func TestQALoginFromEnv_DisabledByDefault(t *testing.T) {
	t.Setenv("APP_ENV", "staging")
	t.Setenv("QA_LOGIN_ENABLED", "")
	t.Setenv("QA_LOGIN_SECRET", "s3cret")
	qa, err := config.QALoginFromEnv()
	if err != nil || qa.Enabled {
		t.Fatalf("got enabled=%v err=%v, want disabled with no error", qa.Enabled, err)
	}
}

func TestQALoginFromEnv_RefusesOutsideStaging(t *testing.T) {
	for _, env := range []string{"", "production", "development"} {
		t.Setenv("APP_ENV", env)
		t.Setenv("QA_LOGIN_ENABLED", "true")
		t.Setenv("QA_LOGIN_SECRET", "s3cret")
		if _, err := config.QALoginFromEnv(); err == nil {
			t.Fatalf("APP_ENV=%q: expected an error when QA login is enabled", env)
		}
	}
}

func TestQALoginFromEnv_EnabledWithoutSecretIsOff(t *testing.T) {
	t.Setenv("APP_ENV", "staging")
	t.Setenv("QA_LOGIN_ENABLED", "true")
	t.Setenv("QA_LOGIN_SECRET", "")
	qa, err := config.QALoginFromEnv()
	if err != nil || qa.Enabled {
		t.Fatalf("got enabled=%v err=%v, want off without a secret", qa.Enabled, err)
	}
}

var longSecret = strings.Repeat("x", config.MinStagingSecretLength)

func TestQALoginFromEnv_EnabledOnStaging(t *testing.T) {
	t.Setenv("APP_ENV", "staging")
	t.Setenv("QA_LOGIN_ENABLED", "true")
	t.Setenv("QA_LOGIN_SECRET", longSecret)
	qa, err := config.QALoginFromEnv()
	if err != nil || !qa.Enabled || qa.Secret != longSecret {
		t.Fatalf("got %+v err=%v, want enabled with the secret", qa, err)
	}
}

func TestQALoginFromEnv_RefusesShortSecretOnStaging(t *testing.T) {
	t.Setenv("APP_ENV", "staging")
	t.Setenv("QA_LOGIN_ENABLED", "true")
	t.Setenv("QA_LOGIN_SECRET", longSecret[:31])
	_, err := config.QALoginFromEnv()
	if err == nil || !strings.Contains(err.Error(), "QA_LOGIN_SECRET") || !strings.Contains(err.Error(), "at least 32") {
		t.Fatalf("err = %v, want one naming QA_LOGIN_SECRET and the 32-character minimum", err)
	}
}

func TestStagingDebugSecretFromEnv_RefusesShortSecretOnStaging(t *testing.T) {
	t.Setenv("APP_ENV", "staging")
	t.Setenv("STAGING_DEBUG_SECRET", "short")
	_, err := config.StagingDebugSecretFromEnv()
	if err == nil || !strings.Contains(err.Error(), "STAGING_DEBUG_SECRET") || !strings.Contains(err.Error(), "at least 32") {
		t.Fatalf("err = %v, want one naming STAGING_DEBUG_SECRET and the 32-character minimum", err)
	}
}

func TestStagingDebugSecretFromEnv_LongSecretOnStaging(t *testing.T) {
	t.Setenv("APP_ENV", "staging")
	t.Setenv("STAGING_DEBUG_SECRET", longSecret)
	if secret, err := config.StagingDebugSecretFromEnv(); err != nil || secret != longSecret {
		t.Fatalf("got %q, %v; want the secret", secret, err)
	}
}

func TestStagingDebugSecretFromEnv_UnsetOnStagingIsNotAnError(t *testing.T) {
	t.Setenv("APP_ENV", "staging")
	t.Setenv("STAGING_DEBUG_SECRET", "")
	if secret, err := config.StagingDebugSecretFromEnv(); err != nil || secret != "" {
		t.Fatalf("got %q, %v; want no secret and no error (the routes fail closed)", secret, err)
	}
}

func TestStagingDebugSecretFromEnv_ShortSecretOutsideStagingIsIgnored(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("STAGING_DEBUG_SECRET", "short")
	if _, err := config.StagingDebugSecretFromEnv(); err != nil {
		t.Fatalf("err = %v; the routes do not exist outside staging", err)
	}
}

func TestTogetherQABotUserFromEnv_UnsetIsNoBot(t *testing.T) {
	for _, env := range []string{"staging", "production", ""} {
		t.Setenv("APP_ENV", env)
		t.Setenv("TOGETHER_QA_BOT_USER", "")
		if user, err := config.TogetherQABotUserFromEnv(); user != "" || err != nil {
			t.Fatalf("APP_ENV=%q unset: got %q, %v; want no bot", env, user, err)
		}
	}
}

func TestTogetherQABotUserFromEnv_RefusesOutsideStaging(t *testing.T) {
	for _, env := range []string{"", "production", "development"} {
		t.Setenv("APP_ENV", env)
		t.Setenv("TOGETHER_QA_BOT_USER", "00000000-0000-0000-0000-000000000006")
		if _, err := config.TogetherQABotUserFromEnv(); err == nil {
			t.Fatalf("APP_ENV=%q: expected an error with the bot set", env)
		}
	}
}

func TestTogetherQABotUserFromEnv_OnStaging(t *testing.T) {
	t.Setenv("APP_ENV", "staging")
	t.Setenv("TOGETHER_QA_BOT_USER", "not-a-user")
	if _, err := config.TogetherQABotUserFromEnv(); err == nil {
		t.Fatal("expected an error for a value that is not a user id")
	}
	t.Setenv("TOGETHER_QA_BOT_USER", "00000000-0000-0000-0000-000000000006")
	if user, err := config.TogetherQABotUserFromEnv(); user != "00000000-0000-0000-0000-000000000006" || err != nil {
		t.Fatalf("got %q, %v; want the partner", user, err)
	}
}

func TestOutwardSendsOffFromEnv_OffByDefault(t *testing.T) {
	for _, value := range []string{"", "false"} {
		t.Setenv("OUTWARD_SENDS_OFF", value)
		if off, err := config.OutwardSendsOffFromEnv(); off || err != nil {
			t.Fatalf("OUTWARD_SENDS_OFF=%q: got %t, %v; want sends on", value, off, err)
		}
	}
}

func TestOutwardSendsOffFromEnv_On(t *testing.T) {
	t.Setenv("OUTWARD_SENDS_OFF", "true")
	if off, err := config.OutwardSendsOffFromEnv(); !off || err != nil {
		t.Fatalf("got %t, %v; want sends off", off, err)
	}
}

// A value that is neither true nor false is refused rather than read as
// false, so a typo cannot leave a copy sending.
func TestOutwardSendsOffFromEnv_RefusesOtherValues(t *testing.T) {
	for _, value := range []string{"1", "yes", "TRUE", "on"} {
		t.Setenv("OUTWARD_SENDS_OFF", value)
		if _, err := config.OutwardSendsOffFromEnv(); err == nil {
			t.Fatalf("OUTWARD_SENDS_OFF=%q: expected an error", value)
		}
	}
}
