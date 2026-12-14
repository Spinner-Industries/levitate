import assert from "node:assert/strict";
import test from "node:test";
import * as entitlements from "./admin-entitlements.mjs";
import { axisState, describeEntitlementChange, entitlementGrant, expiryFromInput, expiryInputValue } from "./admin-entitlements.mjs";

test("finds the effective row and the admin row for an axis", () => {
  const detail = {
    effective_entitlements: [{ axis: "features", tier: "pro", source: "admin" }],
    entitlement_rows: [
      { axis: "features", tier: "plus", source: "purchase" },
      { axis: "features", tier: "pro", source: "admin" },
    ],
  };
  assert.deepEqual(axisState(detail, "features"), {
    effective: { axis: "features", tier: "pro", source: "admin" },
    admin: { axis: "features", tier: "pro", source: "admin" },
  });
  assert.deepEqual(axisState(detail, "ai"), { effective: null, admin: null });
  assert.deepEqual(axisState({}, "ai"), { effective: null, admin: null });
});

test("converts between ISO expiries and date inputs", () => {
  assert.equal(expiryInputValue("2027-01-31T23:59:59Z"), "2027-01-31");
  assert.equal(expiryInputValue(null), "");
  assert.equal(expiryFromInput("2027-01-31"), "2027-01-31T23:59:59Z");
  assert.equal(expiryFromInput(""), null);
});

test("builds a grant, leaving out an empty expiry", () => {
  assert.deepEqual(entitlementGrant("ai", "full", ""), [{ axis: "ai", tier: "full" }]);
  assert.deepEqual(entitlementGrant("coaching", "10", "2027-01-31"), [{ axis: "coaching", tier: "10", expires_at: "2027-01-31T23:59:59Z" }]);
});

test("describes entitlement audit rows", () => {
  assert.equal(describeEntitlementChange({ axis: "features", before: null, after: { tier: "pro", expires_at: null } }),
    "Features entitlement set to pro (was none)");
  assert.equal(describeEntitlementChange({ axis: "coaching", before: { tier: "4", expires_at: null }, after: { tier: "10", expires_at: "2027-01-31T23:59:59Z" } }),
    "Coaching seats entitlement set to 10 until 2027-01-31 (was 4)");
  assert.equal(describeEntitlementChange({ axis: "ai", before: { tier: "full", expires_at: null }, after: null }),
    "AI entitlement removed (was full)");
});

// No feature waits on a level (ADR 069), so nothing here names or sets one.
test("exports no level helpers", () => {
  for (const name of ["LEVELS", "COACH_CLIENT_COUNTS", "levelLabel", "adminLevel", "levelChange"]) {
    assert.equal(name in entitlements, false, name);
  }
});
