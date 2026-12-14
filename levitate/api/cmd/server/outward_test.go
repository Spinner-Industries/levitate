package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"testing"
)

func setAPNsEnv(t *testing.T) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("APNS_TEAM_ID", "TEAM123456")
	t.Setenv("APNS_KEY_ID", "KEY1234567")
	t.Setenv("APNS_PRIVATE_KEY", string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})))
	t.Setenv("APNS_TOPIC", "ScotSpinner.Levitate")
}

func TestPushSender_ConfiguredKeySends(t *testing.T) {
	setAPNsEnv(t)
	if sender, reason := pushSender(false); sender == nil {
		t.Fatalf("no sender with a complete key: %s", reason)
	}
}

// A complete APNs key does not override the switch: no sender, so no push
// worker, and no line of its own beside the one saying sends are off.
func TestPushSender_SendsOff(t *testing.T) {
	setAPNsEnv(t)
	if sender, reason := pushSender(true); sender != nil || reason != "" {
		t.Fatalf("sends off: sender=%v reason=%q, want none", sender, reason)
	}
}

func TestPushSender_NoKey(t *testing.T) {
	for _, key := range []string{"APNS_TEAM_ID", "APPLE_TEAM_ID", "APNS_KEY_ID", "APNS_PRIVATE_KEY", "APNS_TOPIC"} {
		t.Setenv(key, "")
	}
	if sender, reason := pushSender(false); sender != nil || reason == "" {
		t.Fatalf("no key: sender=%v reason=%q, want none and a reason", sender, reason)
	}
}

// The injury handler runs no model with sends off, even with CLAUDE_BIN set.
func TestModelBinary(t *testing.T) {
	t.Setenv("CLAUDE_BIN", "/usr/local/bin/claude")
	if bin := modelBinary(false); bin != "/usr/local/bin/claude" {
		t.Fatalf("sends on: %q, want CLAUDE_BIN", bin)
	}
	if bin := modelBinary(true); bin != "" {
		t.Fatalf("sends off: %q, want none", bin)
	}
}
