"use client";

import { useEffect, useState } from "react";
import CatalogTable, { CatalogColumn, CatalogFilter } from "@/app/admin/catalog-table";
import { api, GoWorkout } from "@/lib/api";
import { runBulkUpdate } from "@/app/admin/bulk-update";
import BulkPermanentDelete from "@/app/admin/bulk-permanent-delete";
import { InlineConfirm, selectionKey, useInlineConfirm } from "@/app/admin/inline-confirm";
import { removeSuccessfulRows } from "@/lib/bulk-lifecycle.mjs";

const FETCH_SIZE = 200;

const COLUMNS: CatalogColumn<GoWorkout>[] = [
  { key: "name", label: "Workout", group: "Identity", value: (row) => row.name, required: true },
  { key: "id", label: "Workout ID", group: "Identity", value: (row) => row.id },
  { key: "workout_type", label: "Type", group: "Identity", value: (row) => row.workout_type },
  { key: "sport_name", label: "Sport", group: "Identity", value: (row) => row.sport_name },
  { key: "sport_id", label: "Sport ID", group: "Identity", value: (row) => row.sport_id },
  { key: "exercise_count", label: "Exercises", group: "Session", value: (row) => row.exercise_count },
  { key: "default_session_mode", label: "Session mode", group: "Session", value: (row) => row.default_session_mode },
  { key: "default_rest_duration", label: "Default rest", group: "Session", value: (row) => row.default_rest_duration, render: (row) => `${row.default_rest_duration}s` },
  { key: "setup_duration", label: "Setup duration", group: "Session", value: (row) => row.setup_duration, render: (row) => `${row.setup_duration}s` },
  { key: "notes", label: "Notes", group: "Catalog", value: (row) => row.notes },
  { key: "catalog_status", label: "Status", group: "Catalog", value: (row) => row.catalog_status },
  { key: "catalog_note", label: "Catalog note", group: "Catalog", value: (row) => row.catalog_note },
  { key: "created_by", label: "Created by", group: "Catalog", value: (row) => row.created_by },
  { key: "root_id", label: "Root ID", group: "Versioning", value: (row) => row.root_id },
  { key: "version", label: "Version", group: "Versioning", value: (row) => row.version },
  { key: "edit_permission", label: "Edit permission", group: "Versioning", value: (row) => row.edit_permission },
  { key: "created_at", label: "Created", group: "Versioning", value: (row) => new Date(row.created_at).getTime(), render: (row) => new Date(row.created_at).toLocaleDateString() },
  { key: "updated_at", label: "Updated", group: "Versioning", value: (row) => new Date(row.updated_at).getTime(), render: (row) => new Date(row.updated_at).toLocaleDateString() },
];

function missingParameters(row: GoWorkout): string[] {
  if (row.catalog_status !== "approved" && row.catalog_status !== "pending") return [];
  const missing: string[] = [];
  if (row.exercise_count === 0) missing.push("Exercises");
  return missing;
}

const FILTERS: CatalogFilter<GoWorkout>[] = [
  { key: "status", label: "Statuses", value: (row) => row.catalog_status },
  { key: "type", label: "Types", value: (row) => row.workout_type },
];

async function loadAll(deleted: boolean) {
  const rows: GoWorkout[] = [];
  for (let offset = 0; ; offset += FETCH_SIZE) {
		const page = await api.listAdminWorkouts({ limit: FETCH_SIZE, offset, ...(deleted ? { deleted: "only" as const } : {}) });
    rows.push(...page);
    if (page.length < FETCH_SIZE) return rows;
  }
}

export default function AdminWorkoutsPage() {
  const [rows, setRows] = useState<GoWorkout[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [bulkStatus, setBulkStatus] = useState("approved");
  const [bulkBusy, setBulkBusy] = useState(false);
  const [bulkMessage, setBulkMessage] = useState("");
	const [scope, setScope] = useState<"active" | "deleted">("active");
	const confirmAction = useInlineConfirm();

  useEffect(() => {
		setLoading(true); loadAll(scope === "deleted").then(setRows).catch((reason) => setError(reason instanceof Error ? reason.message : "Failed to load workouts.")).finally(() => setLoading(false));
	}, [scope]);

	function confirmLifecycle(selected: GoWorkout[], clear: () => void, action: "delete" | "restore" | "permanent") {
		const label = action === "permanent" ? "Permanently delete" : action === "delete" ? "Soft-delete" : "Restore";
		confirmAction.ask(`${label} ${selected.length} workout${selected.length === 1 ? "" : "s"}?${action === "permanent" ? "\n\nThis cannot be undone." : ""}`, label, () => applyLifecycle(selected, clear, action), selectionKey(selected.map((row) => row.id)));
	}

	async function applyLifecycle(selected: GoWorkout[], clear: () => void, action: "delete" | "restore" | "permanent") {
		setBulkBusy(true); let completed = 0; const failures: string[] = []; const failedIds = new Set<string>();
		for (const row of selected) try { if (action === "delete") await api.softDeleteWorkout(row.id); else if (action === "restore") await api.restoreWorkout(row.id); else await api.permanentlyDeleteWorkout(row.id); completed++; } catch (error) { failedIds.add(row.id); failures.push(`${row.name}: ${error instanceof Error ? error.message : "failed"}`); }
		setRows((current) => removeSuccessfulRows(current, selected, failedIds));
		setBulkMessage(`${completed} of ${selected.length} lifecycle changes saved.${failures.length ? ` ${failures.join(" ")}` : ""}`); if (!failures.length) clear(); setBulkBusy(false);
	}

  async function applyBulk(selected: GoWorkout[], clear: () => void) {
    setBulkBusy(true);
    try {
      setBulkMessage("");
      const { updated, failed } = await runBulkUpdate(selected, (row) => api.patchAdminWorkout(row.id, { catalog_status: bulkStatus }));
      setRows((current) => current.map((row) => updated.find((item) => item.id === row.id) ?? row));
      setBulkMessage(failed ? `Updated ${updated.length}; ${failed} failed.` : `Updated ${updated.length} workouts.`);
      if (!failed) clear();
    } finally {
      setBulkBusy(false);
    }
  }

  return <div className="space-y-5">
    <div><h1 className="text-3xl font-bold">Workout catalog</h1><p className="mt-1 text-sm text-gray-500">Filter, sort, and choose the fields you need for workout cleanup.</p></div>
		<select aria-label="Catalog lifecycle" value={scope} onChange={(event) => { setScope(event.target.value as "active" | "deleted"); confirmAction.cancel(); }} className="rounded border p-2"><option value="active">Active</option><option value="deleted">Deleted</option></select>
    {bulkMessage && <p role="status" className="text-sm text-gray-700">{bulkMessage}</p>}
		{loading ? <div className="h-40 animate-pulse rounded-lg bg-gray-100" /> : error ? <p className="text-red-600">{error}</p> : <CatalogTable rows={rows} columns={COLUMNS} defaultColumns={["name", "workout_type", "exercise_count", "catalog_status"]} filters={FILTERS} gaps={missingParameters} searchText={(row) => `${row.name} ${row.sport_name ?? ""} ${row.notes ?? ""}`} storageKey="levitate_admin_workout_columns" editHref={(row) => `/admin/workouts/${row.id}`} emptyText={`No ${scope} workouts match these filters.`} bulkActions={(selected, clear) => <>{scope === "active" ? <><select value={bulkStatus} onChange={(event) => setBulkStatus(event.target.value)} className="h-9 rounded border border-blue-300 bg-white px-2 text-sm"><option value="pending">Mark pending</option><option value="approved">Mark approved</option><option value="rejected">Mark rejected</option></select><button type="button" disabled={bulkBusy} onClick={() => applyBulk(selected, clear)} className="h-9 rounded bg-blue-700 px-3 text-sm font-medium text-white hover:bg-blue-800 disabled:opacity-50">{bulkBusy ? "Applying…" : "Apply"}</button><button disabled={bulkBusy} onClick={() => confirmLifecycle(selected, clear, "delete")} className="h-9 rounded border border-red-700 px-3 text-sm text-red-700">Soft-delete</button></> : <><button disabled={bulkBusy} onClick={() => confirmLifecycle(selected, clear, "restore")} className="h-9 rounded border px-3 text-sm">Restore</button><BulkPermanentDelete entity="workouts" rows={selected} disabled={bulkBusy} onResult={(deleted, failures) => { setRows((current) => current.filter((row) => !deleted.includes(row.id))); setBulkMessage(`${deleted.length} of ${selected.length} deleted.${Object.keys(failures).length ? ` Failed: ${Object.entries(failures).map(([id, failure]) => `${id}: ${failure.error}`).join(", ")}. Preview and confirm again to retry.` : ""}`); if (!Object.keys(failures).length) clear(); }} /></>}<InlineConfirm state={confirmAction} id={selectionKey(selected.map((row) => row.id))} /></>} />}
  </div>;
}
