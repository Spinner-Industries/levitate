"use client";

import { useState } from "react";
import { api, AdminEntitlement, AdminUserDetail } from "@/lib/api";
import { axisState, ENTITLEMENT_AXES, entitlementGrant, expiryInputValue } from "@/lib/admin-entitlements.mjs";

type Axis = (typeof ENTITLEMENT_AXES)[number];

function describeEffective(effective: AdminEntitlement | null) {
  if (!effective) return "None";
  const until = effective.expires_at ? ` · until ${new Date(effective.expires_at).toLocaleDateString()}` : "";
  return `${effective.tier} · ${effective.source}${until}`;
}

function EntitlementRow({ user, entry, busy, run }: {
  user: AdminUserDetail;
  entry: Axis;
  busy: boolean;
  run: (action: () => Promise<AdminUserDetail>) => Promise<void>;
}) {
  const { effective, admin } = axisState(user, entry.axis);
  const [tier, setTier] = useState<string>(admin?.tier ?? entry.tiers[0]);
  const [expiry, setExpiry] = useState(expiryInputValue(admin?.expires_at ?? null));
  const unchanged = admin !== null && admin.tier === tier && expiryInputValue(admin.expires_at) === expiry;
  const axis = entry.axis as AdminEntitlement["axis"];

  return <div role="group" aria-label={`${entry.label} entitlement`} className="flex flex-wrap items-center gap-2 px-4 py-3 text-sm">
    <div className="w-40">
      <p className="font-medium text-gray-700">{entry.label}</p>
      <p className="text-xs text-gray-500" data-testid={`effective-${entry.axis}`}>{describeEffective(effective)}</p>
    </div>
    <select aria-label={`${entry.label} tier`} value={tier} disabled={busy} onChange={(event) => setTier(event.target.value)} className="rounded border p-2 disabled:bg-gray-50">
      {entry.tiers.map((option) => <option key={option} value={option}>{option}</option>)}
    </select>
    <input type="date" aria-label={`${entry.label} expiry`} value={expiry} disabled={busy} onChange={(event) => setExpiry(event.target.value)} className="rounded border p-2 disabled:bg-gray-50" />
    <div className="ml-auto flex gap-2">
      <button type="button" disabled={busy || unchanged} onClick={() => void run(() => api.setAdminUserEntitlements(user.id, entitlementGrant(axis, tier, expiry)))} className="h-9 rounded bg-blue-700 px-3 font-medium text-white hover:bg-blue-800 disabled:opacity-50">Save</button>
      <button type="button" disabled={busy || !admin} onClick={() => void run(() => api.removeAdminUserEntitlement(user.id, axis))} className="h-9 rounded border px-3 disabled:opacity-50">Remove</button>
    </div>
  </div>;
}

/** Admin-granted tiers per axis (ADR 060). Purchases and invites are shown in
 * the effective tier but only the admin-sourced row is edited here. No
 * feature waits on a tier (ADR 069), so there is no level to set. */
export default function EntitlementsPanel({ user, onChange }: { user: AdminUserDetail; onChange: (detail: AdminUserDetail) => void }) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  async function run(action: () => Promise<AdminUserDetail>) {
    setBusy(true);
    setError("");
    try {
      onChange(await action());
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "Could not update entitlements.");
    } finally {
      setBusy(false);
    }
  }

  return <section className="rounded-lg border" aria-label="Entitlements">
    <div className="border-b bg-gray-50 px-4 py-2">
      <h2 className="text-sm font-semibold">Entitlements</h2>
      <p className="text-xs text-gray-500">Every feature is free; these rows unlock nothing. Effective tier and its source: Save grants an admin tier; Remove deletes only the admin grant, never a purchase.{user.role === "admin" && " Admins hold the top tier on every axis regardless."}</p>
    </div>
    {error && <p role="alert" className="px-4 pt-3 text-sm text-red-600">{error}</p>}
    <div className="divide-y">
      {ENTITLEMENT_AXES.map((entry) => {
        const admin = axisState(user, entry.axis).admin;
        return <EntitlementRow key={`${entry.axis}-${admin?.updated_at ?? "none"}`} user={user} entry={entry} busy={busy} run={run} />;
      })}
    </div>
  </section>;
}
