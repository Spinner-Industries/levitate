package db

import (
	"testing"
	"time"
)

func TestEffectiveEntitlementsPicksBestUnexpiredPerAxis(t *testing.T) {
	now := time.Now()
	past, future := now.Add(-time.Hour), now.Add(time.Hour)
	rows := []Entitlement{
		{Axis: "ai", Tier: "full", Source: "admin", ExpiresAt: &past},
		{Axis: "ai", Tier: "limited", Source: "purchase"},
		{Axis: "coaching", Tier: "4", Source: "admin"},
		{Axis: "coaching", Tier: "10", Source: "purchase", ExpiresAt: &future},
		{Axis: "features", Tier: "plus", Source: "admin", ExpiresAt: &past},
		{Axis: "features", Tier: "plus", Source: "purchase"},
	}
	got := effectiveEntitlements("u", UserRoleUser, rows, now)
	want := map[string]string{"ai": "limited", "coaching": "10", "features": "plus"}
	if len(got) != len(want) {
		t.Fatalf("effective = %+v, want %v", got, want)
	}
	for _, e := range got {
		if want[e.Axis] != e.Tier {
			t.Errorf("%s = %s, want %s", e.Axis, e.Tier, want[e.Axis])
		}
	}

	admin := effectiveEntitlements("u", UserRoleAdmin, rows, now)
	for _, e := range admin {
		if e.Tier != adminTierForAxis(e.Axis) || e.Source != "admin" {
			t.Errorf("admin %s = %+v, want implicit max tier", e.Axis, e)
		}
	}
	if len(effectiveEntitlements("u", UserRoleUser, nil, now)) != 0 {
		t.Error("no rows should give no entitlements")
	}
}

func TestValidAdminEntitlementTier(t *testing.T) {
	for _, c := range []struct {
		axis, tier string
		want       bool
	}{
		{"features", "plus", true}, {"features", "pro", false}, {"features", "full", false},
		{"ai", "limited", true}, {"ai", "full", true}, {"ai", "pro", false},
		{"coaching", "4", true}, {"coaching", "10", true}, {"coaching", "25", true}, {"coaching", "5", false},
		{"social", "plus", false},
	} {
		if got := ValidAdminEntitlementTier(c.axis, c.tier); got != c.want {
			t.Errorf("ValidAdminEntitlementTier(%q, %q) = %v, want %v", c.axis, c.tier, got, c.want)
		}
	}
}
