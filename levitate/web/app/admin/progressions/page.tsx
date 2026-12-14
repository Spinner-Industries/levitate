"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import CatalogTable, { CatalogColumn, CatalogFilter } from "@/app/admin/catalog-table";
import { InlineConfirm, selectionKey, useInlineConfirm } from "@/app/admin/inline-confirm";
import { api, AdminProgression } from "@/lib/api";
import { progressionsLoadError } from "@/lib/admin-progressions.mjs";

const COLUMNS: CatalogColumn<AdminProgression>[] = [
  { key: "name", label: "Progression", group: "Identity", value: (row) => row.name, required: true },
  { key: "id", label: "Progression ID", group: "Identity", value: (row) => row.id },
  { key: "category", label: "Category", group: "Identity", value: (row) => row.category },
  { key: "difficulty", label: "Difficulty", group: "Identity", value: (row) => row.difficulty },
  { key: "source", label: "Source", group: "Identity", value: (row) => row.source },
  { key: "is_marketplace", label: "Marketplace", group: "Catalog", value: (row) => (row.is_marketplace ? "published" : "private") },
  { key: "creator_name", label: "Owner", group: "Catalog", value: (row) => row.creator_name ?? row.created_by ?? "—" },
  { key: "total_weeks", label: "Weeks", group: "Plan", value: (row) => row.total_weeks },
  { key: "workouts_per_week", label: "Per week", group: "Plan", value: (row) => row.workouts_per_week },
  { key: "workout_ref_count", label: "Workouts", group: "Plan", value: (row) => row.workout_ref_count },
  {
    key: "missing_workout_count",
    label: "Broken workouts",
    group: "Plan",
    value: (row) => row.missing_workout_count,
    render: (row) => (row.missing_workout_count > 0 ? <span className="font-medium text-red-700">{row.missing_workout_count}</span> : "0"),
  },
  { key: "active_enrollment_count", label: "Active enrollments", group: "Usage", value: (row) => row.active_enrollment_count },
  { key: "enrollment_count", label: "All enrollments", group: "Usage", value: (row) => row.enrollment_count },
  { key: "version", label: "Version", group: "Versioning", value: (row) => row.version },
  { key: "updated_at", label: "Updated", group: "Versioning", value: (row) => new Date(row.updated_at).getTime(), render: (row) => new Date(row.updated_at).toLocaleDateString() },
];

const FILTERS: CatalogFilter<AdminProgression>[] = [
  { key: "marketplace", label: "Marketplace", value: (row) => (row.is_marketplace ? "published" : "private") },
  { key: "category", label: "Categories", value: (row) => row.category },
];

// A published progression is only worth reviewing if every workout it
// schedules still exists.
function gaps(row: AdminProgression): string[] {
  const missing: string[] = [];
  if (row.workout_ref_count === 0) missing.push("Workouts");
  if (row.missing_workout_count > 0) missing.push(`${row.missing_workout_count} deleted or missing workout${row.missing_workout_count === 1 ? "" : "s"}`);
  return missing;
}

export default function AdminProgressionsPage() {
  const [rows, setRows] = useState<AdminProgression[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [signIn, setSignIn] = useState(false);
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState("");
  const confirmAction = useInlineConfirm();

  useEffect(() => {
    api.listAdminProgressions()
      .then(setRows)
      .catch((reason) => { const failure = progressionsLoadError(reason); setError(failure.message); setSignIn(failure.signIn); })
      .finally(() => setLoading(false));
  }, []);

  async function setMarketplace(selected: AdminProgression[], clear: () => void, publish: boolean) {
    setBusy(true);
    const failures: string[] = [];
    const updated: AdminProgression[] = [];
    for (const row of selected) {
      try {
        updated.push(await api.setProgressionMarketplace(row.id, publish));
      } catch (reason) {
        failures.push(`${row.name}: ${reason instanceof Error ? reason.message : "failed"}`);
      }
    }
    setRows((current) => current.map((row) => updated.find((item) => item.root_id === row.root_id) ?? row));
    setMessage(`${publish ? "Published" : "Unpublished"} ${updated.length} of ${selected.length}.${failures.length ? ` ${failures.join(" ")}` : ""}`);
    if (!failures.length) clear();
    setBusy(false);
  }

  function confirmRemove(selected: AdminProgression[], clear: () => void) {
    const enrolled = selected.reduce((sum, row) => sum + row.enrollment_count, 0);
    confirmAction.ask(`Permanently delete ${selected.length} progression${selected.length === 1 ? "" : "s"} and every version?${enrolled ? `\n\n${enrolled} enrollment${enrolled === 1 ? "" : "s"} and their scheduled days will be deleted too.` : ""}\n\nThis cannot be undone.`, "Delete", () => remove(selected, clear), selectionKey(selected.map((row) => row.id)));
  }

  async function remove(selected: AdminProgression[], clear: () => void) {
    setBusy(true);
    const failures: string[] = [];
    const deleted = new Set<string>();
    for (const row of selected) {
      try {
        await api.deleteAdminProgression(row.id);
        deleted.add(row.id);
      } catch (reason) {
        failures.push(`${row.name}: ${reason instanceof Error ? reason.message : "failed"}`);
      }
    }
    setRows((current) => current.filter((row) => !deleted.has(row.id)));
    setMessage(`Deleted ${deleted.size} of ${selected.length}.${failures.length ? ` ${failures.join(" ")}` : ""}`);
    if (!failures.length) clear();
    setBusy(false);
  }

  return <div className="space-y-5">
    <div>
      <h1 className="text-3xl font-bold">Progressions</h1>
      <p className="mt-1 text-sm text-gray-500">Every progression from every owner. Published ones appear in the app&apos;s Marketplace; check that their workouts still exist before publishing.</p>
    </div>
    {message && <p role="status" className="text-sm text-gray-700">{message}</p>}
    {loading ? <div className="h-40 animate-pulse rounded-lg bg-gray-100" /> : error ? <div className="space-y-3"><p className="text-red-600">{error}</p>{signIn && <Link href="/sign-in" className="inline-block rounded-md bg-gray-900 px-4 py-2 text-sm font-medium text-white">Sign in</Link>}</div> : <CatalogTable
      rows={rows}
      columns={COLUMNS}
      defaultColumns={["name", "is_marketplace", "creator_name", "workout_ref_count", "missing_workout_count", "active_enrollment_count"]}
      filters={FILTERS}
      gaps={gaps}
      searchText={(row) => `${row.name} ${row.creator_name ?? ""} ${row.description ?? ""}`}
      storageKey="levitate_admin_progression_columns"
      editHref={(row) => `/admin/progressions/${row.id}`}
      emptyText="No progressions match these filters."
      bulkActions={(selected, clear) => <>
        <button type="button" disabled={busy} onClick={() => void setMarketplace(selected, clear, true)} className="h-9 rounded bg-blue-700 px-3 text-sm font-medium text-white hover:bg-blue-800 disabled:opacity-50">Publish</button>
        <button type="button" disabled={busy} onClick={() => void setMarketplace(selected, clear, false)} className="h-9 rounded border px-3 text-sm disabled:opacity-50">Unpublish</button>
        <button type="button" disabled={busy} onClick={() => confirmRemove(selected, clear)} className="h-9 rounded border border-red-700 px-3 text-sm text-red-700 disabled:opacity-50">Delete</button>
        <InlineConfirm state={confirmAction} id={selectionKey(selected.map((row) => row.id))} />
      </>}
    />}
  </div>;
}
