package main

import (
	"fmt"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/apns"
)

// pushSender is the APNs client the push worker drains the outbox through
// (ADR 060), or nil and the line to log when push is disabled. With sends off
// (OUTWARD_SENDS_OFF, ADR 073) it is nil whatever key is set, and main's own
// line says why.
func pushSender(sendsOff bool) (apns.Sender, string) {
	if sendsOff {
		return nil, ""
	}
	cfg, ok := apns.ConfigFromEnv()
	if !ok {
		return nil, "push disabled: APNS_KEY_ID, APNS_PRIVATE_KEY, APNS_TOPIC and APNS_TEAM_ID (or APPLE_TEAM_ID) are not all set"
	}
	client, err := apns.NewClient(cfg)
	if err != nil {
		return nil, fmt.Sprintf("push disabled: %v", err)
	}
	return client, fmt.Sprintf("push enabled: topic=%s key_id=%s", cfg.Topic, cfg.KeyID)
}

// modelBinary is the claude binary the injury handler runs, or "" — no model
// calls — with sends off.
func modelBinary(sendsOff bool) string {
	if sendsOff {
		return ""
	}
	return getEnv("CLAUDE_BIN", "")
}
