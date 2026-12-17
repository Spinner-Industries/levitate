"use client";

import { use, useEffect, useState } from "react";
import Link from "next/link";
import { api, AdminUserAction, AdminUserDeletePreview, AdminUserDetail, AdminUserUpdate } from "@/lib/api";
import { RoleBadge, SignInBadge, SuspendedBadge } from "@/app/admin/users/badges";
import EntitlementsPanel from "@/app/admin/users/[id]/entitlements-panel";
import { describeEntitlementChange } from "@/lib/admin-entitlements.mjs";

const PREVIEW_LABELS: Record<string, string> = {
  workout_logs: "Workout logs",
  workouts: "Personal workouts",
  progressions: "Personal progressions",
  gyms: "Private gyms",
  band_types: "Custom bands",
  machine_types: "Custom machines",
  bug_reports: "Bug reports",
  crash_reports: "Crash reports",
  activities: "Activities",
  integration_connections: "Connected accounts",
};

const APPLE_REVOCATION: Record<AdminUserDeletePreview["apple_revocation"], string> = {
  will_revoke: "Their Sign in with Apple token will be revoked with Apple first.",
  no_credential: "Apple user with no stored Apple credential — nothing can be revoked, so deletion skips it and records that.",
  not_apple: "Password account — no Apple token to revoke.",
  sends_off: "Apple user, but this copy of the API sends nothing outward — deletion skips revoking their token and records that.",
};

function formatValue(value: unknown) {
  return value === null || value === undefined || value === "" ? "—" : String(value);
}

function describeAction(action: AdminUserAction) {
  const { before, after } = action.details;
  switch (action.action) {
    case "name_change": return `Renamed from ${formatValue(before)} to ${formatValue(after)}`;
    case "role_change": return `Role changed from ${formatValue(before)} to ${formatValue(after)}`;
    case "suspend": return `Suspended: ${formatValue(after)}`;
    case "unsuspend": return `Unsuspended (was: ${formatValue(before)})`;
    case "delete": return `Deleted (Apple revocation: ${formatValue(action.details.apple_revocation)})`;
    case "entitlement": return describeEntitlementChange(action.details);
  }
}

function DeleteDialog({ user, onClose }: { user: AdminUserDetail; onClose: () => void }) {
  const [preview, setPreview] = useState<AdminUserDeletePreview | null>(null);
  const [confirmation, setConfirmation] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  // A user can have an empty email; the ID is the fallback confirmation text.
  const expected = user.email || user.id;

  useEffect(() => {
    api.getAdminUserDeletePreview(user.id).then(setPreview).catch((reason) => setError(reason instanceof Error ? reason.message : "Could not load the delete preview."));
  }, [user.id]);

  async function remove() {
    setBusy(true);
    setError("");
    try {
      await api.deleteAdminUser(user.id);
      window.location.href = "/admin/users";
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "Could not delete.");
      setBusy(false);
    }
  }

  return <div role="dialog" aria-modal="true" aria-label="Confirm user deletion" className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 p-4">
    <div className="w-full max-w-lg space-y-4 rounded bg-white p-5 shadow-xl">
      <h2 className="text-lg font-semibold">Delete {user.name || user.email || "this user"}</h2>
      <p className="text-sm">This permanently deletes the account, exactly as if they deleted it themselves. It cannot be undone. Catalog content they contributed stays, anonymized.</p>
      {!preview && !error && <p role="status" className="text-sm text-gray-500">Loading what will be deleted…</p>}
      {preview && <>
        <ul className="grid grid-cols-2 gap-x-4 gap-y-1 text-sm">
          {Object.entries(preview.counts).map(([kind, count]) => <li key={kind} className="flex justify-between">
            <span className="text-gray-600">{PREVIEW_LABELS[kind] ?? kind}</span><span className="font-medium">{count}</span>
          </li>)}
        </ul>
        <p className={`rounded border p-2 text-sm ${preview.apple_revocation === "no_credential" ? "border-amber-200 bg-amber-50 text-amber-900" : "bg-gray-50 text-gray-700"}`}>{APPLE_REVOCATION[preview.apple_revocation]}</p>
      </>}
      <label className="block text-sm">
        Type <strong>{expected}</strong> to confirm.
        <input value={confirmation} onChange={(event) => setConfirmation(event.target.value)} className="mt-1 block w-full rounded border p-2" />
      </label>
      {error && <p role="alert" className="text-sm text-red-600">{error}</p>}
      <div className="flex justify-end gap-2">
        <button type="button" disabled={busy} onClick={onClose} className="rounded border px-3 py-2">Cancel</button>
        <button type="button" disabled={busy || !preview || confirmation.trim() !== expected} onClick={() => void remove()} className="rounded bg-red-700 px-3 py-2 text-white disabled:opacity-40">
          {busy ? "Deleting…" : "Delete user"}
        </button>
      </div>
    </div>
  </div>;
}

export default function AdminUserPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = use(params);
  const [user, setUser] = useState<AdminUserDetail | null>(null);
  const [name, setName] = useState("");
  const [role, setRole] = useState<AdminUserDetail["role"]>("user");
  const [reason, setReason] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [deleting, setDeleting] = useState(false);

  function load(detail: AdminUserDetail) {
    setUser(detail);
    setName(detail.name);
    setRole(detail.role);
    setReason("");
  }

  useEffect(() => {
    api.getAdminUser(id).then(load).catch((reason) => setError(reason instanceof Error ? reason.message : "Failed to load user."));
  }, [id]);

  async function save(update: AdminUserUpdate) {
    setBusy(true);
    setError("");
    try {
      load(await api.updateAdminUser(id, update));
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "Could not update.");
    } finally {
      setBusy(false);
    }
  }

  if (error && !user) return <p className="text-red-600">{error}</p>;
  if (!user) return <div className="h-40 animate-pulse rounded-lg bg-gray-100" />;

  const selfNote = user.is_self ? "You can't change your own role, suspend or delete yourself here. Delete your own account from your profile." : "";
  return <div className="max-w-3xl space-y-6">
    <Link href="/admin/users" className="text-sm text-blue-700 hover:underline">← Users</Link>
    <div className="flex flex-wrap items-start gap-3">
      <div className="flex-1">
        <h1 className="text-3xl font-bold">{user.name || <span className="italic text-gray-400">No name</span>}</h1>
        <p className="mt-1 text-sm text-gray-500">{user.email || "No email"} · joined {new Date(user.created_at).toLocaleDateString()} · terms {user.terms_accepted_at ? `accepted ${new Date(user.terms_accepted_at).toLocaleDateString()}` : "not accepted"}</p>
        <p className="mt-1 font-mono text-xs text-gray-400">{user.id}</p>
      </div>
      <RoleBadge role={user.role} />
      <SignInBadge method={user.sign_in_method} />
      {user.suspended_at && <SuspendedBadge />}
    </div>
    {selfNote && <p className="rounded border border-blue-200 bg-blue-50 p-3 text-sm text-blue-900">{selfNote}</p>}
    {error && <p role="alert" className="text-sm text-red-600">{error}</p>}

    <section className="space-y-4 rounded-lg border p-4">
      <label className="block text-sm">
        <span className="font-medium text-gray-700">Name</span>
        <div className="mt-1 flex gap-2">
          <input value={name} onChange={(event) => setName(event.target.value)} className="flex-1 rounded border p-2" />
          <button type="button" disabled={busy || !name.trim() || name.trim() === user.name} onClick={() => void save({ name })} className="h-10 rounded bg-blue-700 px-3 text-sm font-medium text-white hover:bg-blue-800 disabled:opacity-50">Save</button>
        </div>
      </label>
      <label className="block text-sm">
        <span className="font-medium text-gray-700">Email</span>
        <input value={user.email} readOnly disabled className="mt-1 block w-full rounded border bg-gray-50 p-2 text-gray-500" />
        <span className="mt-1 block text-xs text-gray-500">Read-only: it is the login for password accounts and comes from Apple for Apple accounts.</span>
      </label>
      <label className="block text-sm">
        <span className="font-medium text-gray-700">Role</span>
        <div className="mt-1 flex gap-2">
          <select value={role} disabled={busy || user.is_self} onChange={(event) => setRole(event.target.value as AdminUserDetail["role"])} className="flex-1 rounded border p-2 disabled:bg-gray-50">
            <option value="user">user</option>
            <option value="admin">admin</option>
          </select>
          <button type="button" disabled={busy || user.is_self || role === user.role} onClick={() => void save({ role })} className="h-10 rounded bg-blue-700 px-3 text-sm font-medium text-white hover:bg-blue-800 disabled:opacity-50">Save</button>
        </div>
      </label>
      <div className="text-sm">
        <span className="font-medium text-gray-700">Suspension</span>
        {user.suspended_at ? <div className="mt-1 flex flex-wrap items-center gap-3">
          <span>Suspended {new Date(user.suspended_at).toLocaleString()}: <span className="text-gray-700">{user.suspension_reason}</span></span>
          <button type="button" disabled={busy} onClick={() => void save({ suspended: false })} className="h-9 rounded border px-3 disabled:opacity-50">Unsuspend</button>
        </div> : <div className="mt-1 flex gap-2">
          <input aria-label="Suspension reason" placeholder="Reason (required)" value={reason} disabled={busy || user.is_self} onChange={(event) => setReason(event.target.value)} className="flex-1 rounded border p-2 disabled:bg-gray-50" />
          <button type="button" disabled={busy || user.is_self || !reason.trim()} onClick={() => void save({ suspended: true, suspension_reason: reason })} className="h-10 rounded border border-red-700 px-3 text-red-700 disabled:opacity-50">Suspend</button>
        </div>}
      </div>
    </section>

    <EntitlementsPanel user={user} onChange={setUser} />

    <section className="flex items-center justify-between rounded-lg border border-red-200 p-4">
      <div className="text-sm">
        <p className="font-medium text-red-800">Delete account</p>
        <p className="text-gray-600">Removes the account and its private data, the same as self-deletion.</p>
      </div>
      <button type="button" disabled={busy || user.is_self} onClick={() => setDeleting(true)} className="h-9 rounded border border-red-700 px-3 text-sm text-red-700 disabled:opacity-50">Delete…</button>
    </section>

    <section className="rounded-lg border">
      <h2 className="border-b bg-gray-50 px-4 py-2 text-sm font-semibold">Admin history</h2>
      {user.actions.length === 0 ? <p className="px-4 py-3 text-sm text-gray-500">No admin actions yet.</p> : <ul className="divide-y">
        {user.actions.map((action) => <li key={action.id} className="flex flex-wrap gap-x-3 px-4 py-2 text-sm">
          <span className="text-gray-900">{describeAction(action)}</span>
          <span className="ml-auto text-gray-500">{action.actor_email ?? action.actor_id ?? "unknown admin"} · {new Date(action.created_at).toLocaleString()}</span>
        </li>)}
      </ul>}
    </section>

    {deleting && <DeleteDialog user={user} onClose={() => setDeleting(false)} />}
  </div>;
}
