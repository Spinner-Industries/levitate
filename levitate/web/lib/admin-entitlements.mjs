// Helpers for the admin Entitlements panel on /admin/users/[id] (ADR 060).

/** The axes and tiers an admin can grant, matching the API's allow-list. */
export const ENTITLEMENT_AXES = [
  { axis: "features", label: "Features", tiers: ["plus"] },
  { axis: "ai", label: "AI", tiers: ["limited", "full"] },
  { axis: "coaching", label: "Coaching seats", tiers: ["4", "10", "25"] },
];

/** The effective entitlement and the admin-sourced row for one axis. */
export function axisState(detail, axis) {
  return {
    effective: (detail.effective_entitlements ?? []).find((row) => row.axis === axis) ?? null,
    admin: (detail.entitlement_rows ?? []).find((row) => row.axis === axis && row.source === "admin") ?? null,
  };
}

/** The YYYY-MM-DD a date input shows for an ISO expiry, or "". */
export function expiryInputValue(iso) {
  return iso ? iso.slice(0, 10) : "";
}

/** The ISO expiry for a date input's value: the end of that day, UTC. */
export function expiryFromInput(value) {
  return value ? `${value}T23:59:59Z` : null;
}

/** The PUT /admin/users/{id}/entitlements body for one axis. */
export function entitlementGrant(axis, tier, expiryInput) {
  const expires_at = expiryFromInput(expiryInput);
  return [expires_at ? { axis, tier, expires_at } : { axis, tier }];
}

function describeState(state) {
  if (!state) return "none";
  return state.expires_at ? `${state.tier} until ${state.expires_at.slice(0, 10)}` : state.tier;
}

/** One line for an "entitlement" audit row: axis, before and after. */
export function describeEntitlementChange(details) {
  const label = ENTITLEMENT_AXES.find((entry) => entry.axis === details.axis)?.label ?? details.axis;
  if (!details.after) return `${label} entitlement removed (was ${describeState(details.before)})`;
  return `${label} entitlement set to ${describeState(details.after)} (was ${describeState(details.before)})`;
}
