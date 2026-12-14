"use client";

import { useState } from "react";
import { api, BulkDeletePreviewMap, CatalogDeleteEntity, GoMovement } from "@/lib/api";
import MovementTypeahead from "@/app/admin/movement-typeahead";

type Row = { id: string; name: string };
type Resolution = { cascade: true } | { reassign_to: string };

const MOVEMENT_REFERENCE_KEYS = ["exercises", "workout_exercises", "workout_exercise_alternatives"] as const;

function movementReferences(preview: Record<string, unknown>): number {
  return MOVEMENT_REFERENCE_KEYS.reduce((sum, key) => {
    const counts = preview[key] as { total?: number } | undefined;
    return sum + (counts?.total ?? 0);
  }, 0);
}

function sumMovementCount(preview: BulkDeletePreviewMap, key: (typeof MOVEMENT_REFERENCE_KEYS)[number], field: "total" | "user_owned"): number {
  return Object.values(preview).reduce((sum, item) => {
    const counts = item[key] as { total?: number; user_owned?: number } | undefined;
    return sum + (counts?.[field] ?? 0);
  }, 0);
}

// `cascade` (movements only) is the one-confirm path: every referenced row is
// resolved with cascade, so the dialog is a single summary and a Confirm.
export default function BulkPermanentDelete({
  entity,
  rows,
  disabled,
  cascade = false,
  onResult,
}: {
  entity: CatalogDeleteEntity;
  rows: Row[];
  disabled?: boolean;
  cascade?: boolean;
  onResult: (deleted: string[], failures: Record<string, { error: string }>) => void;
}) {
  const [preview, setPreview] = useState<BulkDeletePreviewMap | null>(null);
  const [resolutions, setResolutions] = useState<Record<string, Resolution>>({});
  const [confirmation, setConfirmation] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [movementOptions, setMovementOptions] = useState<GoMovement[]>([]);
  const [replacementQueries, setReplacementQueries] = useState<Record<string, string>>({});

  async function open() {
    setBusy(true); setError("");
    try {
      const [nextPreview, nextMovements] = await Promise.all([
        api.bulkDeletePreview(entity, rows.map((row) => row.id)),
        entity === "movements" && !cascade ? api.listAdminMovements({}) : Promise.resolve([]),
      ]);
      if (cascade) {
        setResolutions(Object.fromEntries(rows
          .filter((row) => movementReferences(nextPreview[row.id] ?? {}) > 0)
          .map((row) => [row.id, { cascade: true } as Resolution])));
      }
      setPreview(nextPreview);
      setMovementOptions(nextMovements);
    }
    catch (reason) { setError(reason instanceof Error ? reason.message : "Could not load delete preview."); }
    finally { setBusy(false); }
  }

  const totalLogs = entity === "workouts" && preview
    ? Object.values(preview).reduce((sum, item) => sum + Number(item.workout_logs ?? 0), 0)
    : 0;
  const workoutsWithHistory = entity === "workouts" && preview
    ? Object.values(preview).filter((item) => Number(item.workout_logs ?? 0) > 0).length
    : 0;
  const totalReferences = entity === "movements" && preview
    ? Object.values(preview).reduce((sum, item) => sum + movementReferences(item), 0)
    : 0;
  const resolutionsValid = entity !== "movements" || !preview || rows.every((row) => {
    if (movementReferences(preview[row.id] ?? {}) === 0) return true;
    const resolution = resolutions[row.id];
    return Boolean(resolution && ("cascade" in resolution || resolution.reassign_to.trim()));
  });
  const canConfirm = resolutionsValid && (totalLogs === 0 || confirmation === String(totalLogs));

  async function execute() {
    if (!preview || !canConfirm) return;
    setBusy(true); setError("");
    try {
      const items = rows.map((row) => ({
        id: row.id,
        expected_counts: preview[row.id],
        ...(entity === "movements" && resolutions[row.id] ? { resolution: resolutions[row.id] } : {}),
        ...(entity === "workouts" && Number(preview[row.id]?.workout_logs ?? 0) > 0
          ? { confirmation: String(preview[row.id].workout_logs) }
          : {}),
      }));
      const result = await api.bulkDeleteCatalog(entity, items);
      onResult(result.deleted, result.failures);
      setPreview(null);
      setResolutions({});
      setReplacementQueries({});
      setConfirmation("");
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "Could not delete selection.");
    } finally { setBusy(false); }
  }

  return <>
    <button type="button" disabled={disabled || busy || rows.length === 0} onClick={() => void open()} className="h-9 rounded border border-red-700 px-3 text-sm text-red-700 disabled:opacity-50">
      {busy ? "Loading…" : cascade ? "Delete + cascade" : "Permanently delete"}
    </button>
    {error && <span role="alert" className="text-sm text-red-700">{error}</span>}
    {preview && <div role="dialog" aria-modal="true" aria-label="Confirm permanent delete" className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 p-4">
      <div className="max-h-[90vh] w-full max-w-xl space-y-4 overflow-auto rounded bg-white p-5 shadow-xl">
        <h2 className="text-lg font-semibold">Confirm permanent delete</h2>
        {cascade ? <ul className="list-disc space-y-1 pl-5 text-sm">
          <li>{rows.length} movements deleted</li>
          <li>{sumMovementCount(preview, "exercises", "total")} exercises deleted ({sumMovementCount(preview, "exercises", "user_owned")} user-owned)</li>
          <li>{sumMovementCount(preview, "workout_exercises", "total")} workout entries removed ({sumMovementCount(preview, "workout_exercises", "user_owned")} in users’ own workouts); the workouts are kept</li>
          <li>{sumMovementCount(preview, "workout_exercise_alternatives", "total")} alternatives removed</li>
        </ul>
        : <p>{rows.length} rows{entity === "workouts" ? ` · ${workoutsWithHistory} workouts have history · ${totalLogs} logs will be deleted` : entity === "movements" ? ` · ${totalReferences} references must be resolved` : ""}</p>}
        {entity === "movements" && !cascade && rows.filter((row) => movementReferences(preview[row.id] ?? {}) > 0).map((row) => {
          const current = resolutions[row.id];
          return <div key={row.id} className="space-y-2 rounded border p-3">
            <p className="font-medium">{row.name} · {movementReferences(preview[row.id])} references</p>
            <select aria-label={`Resolution for ${row.name}`} value={current ? ("cascade" in current ? "cascade" : "reassign") : ""} onChange={(event) => setResolutions((old) => ({ ...old, [row.id]: event.target.value === "cascade" ? { cascade: true } : { reassign_to: "" } }))} className="rounded border p-2">
              <option value="">Choose resolution</option><option value="cascade">Cascade</option><option value="reassign">Reassign</option>
            </select>
            {current && "reassign_to" in current && <MovementTypeahead id={`replacement_${row.id}`} movements={movementOptions} movementId={current.reassign_to} movementName={replacementQueries[row.id] ?? ""} excludeId={row.id} onChange={(movementId, movementName) => { setResolutions((old) => ({ ...old, [row.id]: { reassign_to: movementId } })); setReplacementQueries((old) => ({ ...old, [row.id]: movementName })); }} />}
          </div>;
        })}
        {totalLogs > 0 && <label className="block text-sm">Type <strong>{totalLogs}</strong> to confirm deletion of workout history.<input value={confirmation} onChange={(event) => setConfirmation(event.target.value)} className="mt-1 block w-full rounded border p-2" /></label>}
        <p className="text-sm text-red-700">This cannot be undone.</p>
        <div className="flex justify-end gap-2"><button disabled={busy} onClick={() => setPreview(null)} className="rounded border px-3 py-2">Cancel</button><button disabled={busy || !canConfirm} onClick={() => void execute()} className="rounded bg-red-700 px-3 py-2 text-white disabled:opacity-40">Delete {rows.length}</button></div>
      </div>
    </div>}
  </>;
}
