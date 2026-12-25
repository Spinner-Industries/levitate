package integrations_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/integrations"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

func env(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func TestFromEnv_AvailableOnlyWhenConfigured(t *testing.T) {
	names := func(r *integrations.Registry) (out []string) {
		for _, p := range r.Providers() {
			out = append(out, p.Name)
		}
		return out
	}
	none := integrations.FromEnv(env(nil), false, false)
	if got := strings.Join(names(none), ","); got != "strava,google_calendar,wahoo,apple_health" {
		t.Fatalf("providers = %s, want strava,google_calendar,wahoo,apple_health", got)
	}
	// Apple Health has nothing to configure: the app sends its workouts.
	if h, _ := none.Get("apple_health"); !h.Available || h.Kind != integrations.KindDevice {
		t.Errorf("apple_health = %+v, want an available device", h)
	}
	for _, p := range none.Providers() {
		if p.Available && p.Kind != integrations.KindDevice {
			t.Errorf("%s available with nothing configured", p.Name)
		}
	}

	strava := map[string]string{"STRAVA_CLIENT_ID": "id", "STRAVA_CLIENT_SECRET": "secret"}
	for _, tc := range []struct {
		name     string
		env      map[string]string
		key      bool
		sendsOff bool
		want     bool
	}{
		{"client and key", strava, true, false, true},
		{"no token key", strava, false, false, false},
		{"no secret", map[string]string{"STRAVA_CLIENT_ID": "id"}, true, false, false},
		{"outward sends off", strava, true, true, false},
	} {
		p, ok := integrations.FromEnv(env(tc.env), tc.key, tc.sendsOff).Get("strava")
		if !ok || p.Available != tc.want {
			t.Errorf("%s: strava available = %v, want %v", tc.name, p.Available, tc.want)
		}
		if p.ClientID != tc.env["STRAVA_CLIENT_ID"] || p.ClientSecret() != tc.env["STRAVA_CLIENT_SECRET"] {
			t.Errorf("%s: client credentials not read", tc.name)
		}
	}
	if g, _ := integrations.FromEnv(env(strava), true, false).Get("google_calendar"); g.Available {
		t.Errorf("google_calendar available with only Strava configured")
	}
	wahoo := map[string]string{"WAHOO_CLIENT_ID": "wid", "WAHOO_CLIENT_SECRET": "wsecret"}
	if w, _ := integrations.FromEnv(env(wahoo), true, false).Get("wahoo"); !w.Available || w.ClientID != "wid" || w.ClientSecret() != "wsecret" {
		t.Errorf("wahoo = available %v, client %q; want available with WAHOO_CLIENT_ID", w.Available, w.ClientID)
	}
	if w, _ := integrations.FromEnv(env(wahoo), false, false).Get("wahoo"); w.Available {
		t.Errorf("wahoo available without INTEGRATION_TOKEN_KEY")
	}
	if w, _ := integrations.FromEnv(env(strava), true, false).Get("wahoo"); w.Available {
		t.Errorf("wahoo available with only Strava configured")
	}
	if _, ok := none.Get("myspace"); ok {
		t.Errorf("Get of an unknown provider succeeded")
	}
}

func TestStates(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id = ANY($1)`, []string{userID, otherID}) })

	states := integrations.NewStates(pool, []byte("test-secret"))
	state, err := states.Issue(userID, "strava")
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}
	if err := states.Consume(ctx, state, otherID, "strava"); !errors.Is(err, integrations.ErrStateInvalid) {
		t.Errorf("another user's state: got %v, want ErrStateInvalid", err)
	}
	if err := states.Consume(ctx, state, userID, "google_calendar"); !errors.Is(err, integrations.ErrStateInvalid) {
		t.Errorf("another provider's state: got %v, want ErrStateInvalid", err)
	}
	if err := states.Consume(ctx, state, userID, "strava"); err != nil {
		t.Fatalf("Consume: %v", err)
	}
	if err := states.Consume(ctx, state, userID, "strava"); !errors.Is(err, integrations.ErrStateUsed) {
		t.Errorf("reused state: got %v, want ErrStateUsed", err)
	}

	fresh, err := states.Issue(userID, "strava")
	if err != nil {
		t.Fatal(err)
	}
	payload, sig, _ := strings.Cut(fresh, ".")
	flip := func(s string) string {
		b := []byte(s)
		if b[0] == 'A' {
			b[0] = 'B'
		} else {
			b[0] = 'A'
		}
		return string(b)
	}
	other, _ := states.Issue(otherID, "strava")
	otherPayload, _, _ := strings.Cut(other, ".")
	for name, tampered := range map[string]string{
		"payload changed":         flip(payload) + "." + sig,
		"signature changed":       payload + "." + flip(sig),
		"another state's payload": otherPayload + "." + sig,
		"no signature":            payload,
		"garbage":                 "not-a-state",
		"empty":                   "",
	} {
		if err := states.Consume(ctx, tampered, userID, "strava"); !errors.Is(err, integrations.ErrStateInvalid) {
			t.Errorf("%s: got %v, want ErrStateInvalid", name, err)
		}
	}
	if err := integrations.NewStates(pool, []byte("another-secret")).Consume(ctx, fresh, userID, "strava"); !errors.Is(err, integrations.ErrStateInvalid) {
		t.Errorf("state signed with another key: got %v, want ErrStateInvalid", err)
	}
	// Refused states were not spent: the real one still works once.
	if err := states.Consume(ctx, fresh, userID, "strava"); err != nil {
		t.Errorf("Consume after refusals: %v", err)
	}

	issuedAt := time.Now().Add(-integrations.StateTTL - time.Second)
	states.Now = func() time.Time { return issuedAt }
	old, err := states.Issue(userID, "strava")
	if err != nil {
		t.Fatal(err)
	}
	states.Now = time.Now
	if err := states.Consume(ctx, old, userID, "strava"); !errors.Is(err, integrations.ErrStateExpired) {
		t.Errorf("expired state: got %v, want ErrStateExpired", err)
	}
}

func TestStates_Redeem(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	states := integrations.NewStates(pool, []byte("test-secret"))
	state, err := states.Issue(userID, "strava")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := states.Redeem(ctx, state, "google_calendar"); !errors.Is(err, integrations.ErrStateInvalid) {
		t.Errorf("another provider's state: got %v, want ErrStateInvalid", err)
	}
	if _, err := states.Redeem(ctx, state+"x", "strava"); !errors.Is(err, integrations.ErrStateInvalid) {
		t.Errorf("tampered state: got %v, want ErrStateInvalid", err)
	}
	got, err := states.Redeem(ctx, state, "strava")
	if err != nil || got != userID {
		t.Fatalf("Redeem = %q, %v; want the user it was issued to", got, err)
	}
	if _, err := states.Redeem(ctx, state, "strava"); !errors.Is(err, integrations.ErrStateUsed) {
		t.Errorf("reused state: got %v, want ErrStateUsed", err)
	}

	states.Now = func() time.Time { return time.Now().Add(-integrations.StateTTL - time.Second) }
	old, _ := states.Issue(userID, "strava")
	states.Now = time.Now
	if _, err := states.Redeem(ctx, old, "strava"); !errors.Is(err, integrations.ErrStateExpired) {
		t.Errorf("expired state: got %v, want ErrStateExpired", err)
	}
}

func TestFromEnv_ImportsActivities(t *testing.T) {
	want := map[string]bool{"strava": true, "google_calendar": false, "wahoo": true, "apple_health": true}
	for _, p := range integrations.FromEnv(env(nil), false, false).Providers() {
		if p.ImportsActivities != want[p.Name] {
			t.Errorf("%s: imports activities = %v, want %v", p.Name, p.ImportsActivities, want[p.Name])
		}
	}
}
