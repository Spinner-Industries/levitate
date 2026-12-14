"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import CatalogTable, { CatalogColumn, CatalogFilter } from "@/app/admin/catalog-table";
import { api, GoMovement } from "@/lib/api";
import { runBulkUpdate } from "@/app/admin/bulk-update";
import BulkPermanentDelete from "@/app/admin/bulk-permanent-delete";
import { InlineConfirm, selectionKey, useInlineConfirm } from "@/app/admin/inline-confirm";
import { removeSuccessfulRows } from "@/lib/bulk-lifecycle.mjs";
import { pendingEditRows } from "@/lib/pending-revisions.mjs";

const COLUMNS: CatalogColumn<GoMovement>[] = [
  { key: "name", label: "Movement", group: "Identity", value: (row) => row.name, required: true },
  { key: "id", label: "Movement ID", group: "Identity", value: (row) => row.id },
  { key: "slug", label: "Slug", group: "Identity", value: (row) => row.slug },
  { key: "icon", label: "Icon", group: "Identity", value: (row) => row.icon },
  { key: "category", label: "Category", group: "Classification", value: (row) => row.category },
  { key: "muscle_targeted", label: "Target muscles", group: "Classification", value: (row) => row.muscle_targeted, render: (row) => <span title={row.muscle_targeted.join(", ")}>{row.muscle_targeted.length} muscles</span> },
  { key: "muscle_links", label: "Muscle links", group: "Classification", value: (row) => row.muscle_links, render: (row) => <span title={row.muscle_links.map((link) => `${link.name} (${link.is_primary ? "primary" : "secondary"})`).join(", ")}>{row.muscle_links.length} muscles</span> },
  { key: "secondary_muscles", label: "Secondary muscles", group: "Classification", value: (row) => row.secondary_muscles, render: (row) => <ArraySummary values={row.secondary_muscles} unit="muscles" /> },
  { key: "instructions", label: "Instructions", group: "Content", value: (row) => row.instructions, render: (row) => <ArraySummary values={row.instructions} unit="steps" /> },
  { key: "common_mistakes", label: "Common mistakes", group: "Content", value: (row) => row.common_mistakes, render: (row) => <LongText value={row.common_mistakes} /> },
  { key: "cues", label: "Cues", group: "Content", value: (row) => row.cues, render: (row) => <LongText value={row.cues} /> },
  { key: "notes", label: "Notes", group: "Content", value: (row) => row.notes, render: (row) => <LongText value={row.notes} /> },
  { key: "video_url", label: "Video URL", group: "Content", value: (row) => row.video_url, render: (row) => <LongText value={row.video_url} /> },
  { key: "catalog_status", label: "Status", group: "Catalog", value: (row) => row.catalog_status },
  { key: "catalog_note", label: "Catalog note", group: "Catalog", value: (row) => row.catalog_note, render: (row) => <LongText value={row.catalog_note} /> },
  { key: "has_photo", label: "Photo", group: "Catalog", value: (row) => row.has_photo },
  { key: "is_custom", label: "Custom", group: "Catalog", value: (row) => row.is_custom },
  { key: "created_by", label: "Created by", group: "Catalog", value: (row) => row.created_by },
  { key: "current_revision_id", label: "Current revision", group: "Catalog", value: (row) => row.current_revision_id },
  { key: "created_at", label: "Created", group: "Catalog", value: (row) => new Date(row.created_at).getTime(), render: (row) => new Date(row.created_at).toLocaleDateString() },
];

function ArraySummary({ values, unit }: { values?: string[] | null; unit: string }) {
  if (!values?.length) return <>—</>;
  return <span title={values.join(", ")}>{values.length} {unit}</span>;
}

function LongText({ value }: { value?: string | null }) {
  if (!value) return <>—</>;
  return <span title={value}>{value}</span>;
}

function missingParameters(row: GoMovement): string[] {
  if (row.catalog_status !== "approved" && row.catalog_status !== "pending") return [];
  const missing: string[] = [];
  if (!row.category) missing.push("Category");
  if (!row.muscle_targeted.length) missing.push("Target muscles");
  if (!row.instructions?.length) missing.push("Instructions");
  return missing;
}

function PendingEdits() {
  const [rows, setRows] = useState<ReturnType<typeof pendingEditRows> | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    api.listPendingRevisions()
      .then((revisions) => setRows(pendingEditRows(revisions)))
      .catch((reason) => setError(reason instanceof Error ? reason.message : "Failed to load pending edits."));
  }, []);

  return <section aria-labelledby="pending-edits-heading" className="space-y-2">
    <h2 id="pending-edits-heading" className="text-xl font-semibold">Pending edits{rows ? ` (${rows.length})` : ""}</h2>
    {error ? <p className="text-red-600">{error}</p> : !rows ? <div className="h-16 animate-pulse rounded-lg bg-gray-100" /> : !rows.length ? <p className="text-sm text-gray-500">No member edits are waiting for review.</p> : <div className="overflow-x-auto rounded-lg border">
      <table className="min-w-full text-sm">
        <thead className="bg-gray-50 text-left text-gray-600"><tr><th className="px-3 py-2 font-medium">Movement</th><th className="px-3 py-2 font-medium">Submitter</th><th className="px-3 py-2 font-medium">Summary</th><th className="px-3 py-2 font-medium">Changes</th><th className="px-3 py-2 font-medium">Submitted</th><th className="px-3 py-2"><span className="sr-only">Review</span></th></tr></thead>
        <tbody className="divide-y">{rows.map((row) => <tr key={row.id}>
          <td className="px-3 py-2 font-medium">{row.movement}</td>
          <td className="px-3 py-2">{row.submitter}</td>
          <td className="px-3 py-2">{row.summary}</td>
          <td className="px-3 py-2 text-gray-600">{row.changed.join(", ") || "—"}</td>
          <td className="px-3 py-2 text-gray-600">{new Date(row.createdAt).toLocaleDateString()}</td>
          <td className="px-3 py-2 text-right"><Link href={row.href} className="text-blue-700 hover:underline">Review</Link></td>
        </tr>)}</tbody>
      </table>
    </div>}
  </section>;
}

const FILTERS: CatalogFilter<GoMovement>[] = [
  { key: "status", label: "Statuses", value: (row) => row.catalog_status },
  { key: "is_custom", label: "Custom", value: (row) => row.is_custom ? "yes" : "no" },
  { key: "category", label: "Categories", value: (row) => row.category },
];

export default function AdminMovementsPage() {
  const [rows, setRows] = useState<GoMovement[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [bulkStatus, setBulkStatus] = useState("approved");
  const [rejectNote, setRejectNote] = useState("");
  const [bulkBusy, setBulkBusy] = useState(false);
  const [bulkMessage, setBulkMessage] = useState("");
	const [scope, setScope] = useState<"active" | "deleted">("active");
	const confirmAction = useInlineConfirm();

  useEffect(() => {
		setLoading(true);
		api.listAdminMovements(scope === "deleted" ? { deleted: "only" } : {})
      .then(setRows)
      .catch((reason) => setError(reason instanceof Error ? reason.message : "Failed to load movements."))
      .finally(() => setLoading(false));
	}, [scope]);

	function confirmLifecycle(selected: GoMovement[], clear: () => void, action: "delete" | "restore" | "permanent") {
		const label = action === "delete" ? "Soft-delete" : action === "restore" ? "Restore" : "Permanently delete";
		confirmAction.ask(`${label} ${selected.length} movement${selected.length === 1 ? "" : "s"}?${action === "permanent" ? "\n\nThis cannot be undone." : ""}`, label, () => applyLifecycle(selected, clear, action), selectionKey(selected.map((row) => row.id)));
	}

	async function applyLifecycle(selected: GoMovement[], clear: () => void, action: "delete" | "restore" | "permanent") {
		const label = action === "delete" ? "soft-delete" : action === "restore" ? "restore" : "permanently delete";
		setBulkBusy(true); setBulkMessage("");
		let completed = 0; const failures: string[] = []; const failedIds = new Set<string>();
		for (const row of selected) try {
			if (action === "delete") await api.softDeleteMovement(row.id);
			else if (action === "restore") await api.restoreMovement(row.id);
			else await api.permanentlyDeleteMovement(row.id);
			completed++;
		} catch (error) { failedIds.add(row.id); failures.push(`${row.name}: ${error instanceof Error ? error.message : "failed"}`); }
		setRows((current) => removeSuccessfulRows(current, selected, failedIds));
		setBulkMessage(`${completed} of ${selected.length} movements ${label}d.${failures.length ? ` ${failures.join(" ")}` : ""}`);
		if (!failures.length) clear(); setBulkBusy(false);
	}

  async function applyBulk(selected: GoMovement[], clear: () => void) {
    if (bulkStatus === "rejected" && !rejectNote.trim()) {
      setBulkMessage("Add a rejection note before applying this change.");
      return;
    }
    setBulkBusy(true);
    try {
      setBulkMessage("");
      const { updated, failed } = await runBulkUpdate(selected, (row) => bulkStatus === "approved" ? api.approveMovement(row.id) : api.rejectMovement(row.id, rejectNote.trim()));
      setRows((current) => current.map((row) => updated.find((item) => item.id === row.id) ?? row));
      setBulkMessage(failed ? `Updated ${updated.length}; ${failed} failed.` : `Updated ${updated.length} movements.`);
      if (!failed) clear();
    } finally {
      setBulkBusy(false);
    }
  }

  return <div className="space-y-5">
		<div><h1 className="text-3xl font-bold">Movement catalog</h1><p className="mt-1 text-sm text-gray-500">Filter, sort, and choose the fields you need for movement cleanup.</p></div>
		<PendingEdits />
		<select aria-label="Catalog lifecycle" value={scope} onChange={(event) => { setScope(event.target.value as "active" | "deleted"); confirmAction.cancel(); }} className="rounded border p-2"><option value="active">Active</option><option value="deleted">Deleted</option></select>
    {bulkMessage && <p role="status" className="text-sm text-gray-700">{bulkMessage}</p>}
		{loading ? <div className="h-40 animate-pulse rounded-lg bg-gray-100" /> : error ? <p className="text-red-600">{error}</p> : <CatalogTable rows={rows} columns={COLUMNS} defaultColumns={["name", "category", "catalog_status"]} filters={FILTERS} gaps={missingParameters} searchText={(row) => `${row.name} ${row.category} ${row.notes ?? ""}`} storageKey="levitate_admin_movement_columns" editHref={(row) => `/admin/review/${row.id}?type=movement`} emptyText={`No ${scope} movements match these filters.`} bulkActions={(selected, clear) => <>{scope === "active" ? <><select value={bulkStatus} onChange={(event) => setBulkStatus(event.target.value)} className="h-9 rounded border border-blue-300 bg-white px-2 text-sm"><option value="approved">Mark approved</option><option value="rejected">Mark rejected</option></select>{bulkStatus === "rejected" && <input value={rejectNote} onChange={(event) => setRejectNote(event.target.value)} placeholder="Rejection note" className="h-9 min-w-52 rounded border border-blue-300 px-2 text-sm" />}<button type="button" disabled={bulkBusy} onClick={() => applyBulk(selected, clear)} className="h-9 rounded bg-blue-700 px-3 text-sm font-medium text-white hover:bg-blue-800 disabled:opacity-50">{bulkBusy ? "Applying…" : "Apply"}</button><button disabled={bulkBusy} onClick={() => confirmLifecycle(selected, clear, "delete")} className="h-9 rounded border border-red-700 px-3 text-sm text-red-700">Soft-delete</button><BulkPermanentDelete entity="movements" cascade rows={selected} disabled={bulkBusy} onResult={(deleted, failures) => { setRows((current) => current.filter((row) => !deleted.includes(row.id))); setBulkMessage(`${deleted.length} of ${selected.length} deleted.${Object.keys(failures).length ? ` Failed: ${Object.entries(failures).map(([id, failure]) => `${id}: ${failure.error}`).join(", ")}. Preview and confirm again to retry.` : ""}`); if (!Object.keys(failures).length) clear(); }} /></> : <><button disabled={bulkBusy} onClick={() => confirmLifecycle(selected, clear, "restore")} className="h-9 rounded border px-3 text-sm">Restore</button><BulkPermanentDelete entity="movements" rows={selected} disabled={bulkBusy} onResult={(deleted, failures) => { setRows((current) => current.filter((row) => !deleted.includes(row.id))); setBulkMessage(`${deleted.length} of ${selected.length} deleted.${Object.keys(failures).length ? ` Failed: ${Object.entries(failures).map(([id, failure]) => `${id}: ${failure.error}`).join(", ")}. Preview and confirm again to retry.` : ""}`); if (!Object.keys(failures).length) clear(); }} /></>}<InlineConfirm state={confirmAction} id={selectionKey(selected.map((row) => row.id))} /></>} />}
  </div>;
}
