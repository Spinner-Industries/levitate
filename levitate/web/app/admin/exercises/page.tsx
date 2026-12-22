"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import { api, ExerciseLaterality, GoExercise } from "@/lib/api";
import { MAX_COLUMN_WIDTH, MIN_COLUMN_WIDTH, useColumnWidths } from "@/app/admin/use-column-widths";
import { runBulkUpdate } from "@/app/admin/bulk-update";
import BulkPermanentDelete from "@/app/admin/bulk-permanent-delete";
import { InlineConfirm, selectionKey, useInlineConfirm } from "@/app/admin/inline-confirm";
import { removeSuccessfulRows } from "@/lib/bulk-lifecycle.mjs";
import { exerciseDisplayName } from "@/lib/exercise-naming.mjs";
import { EXERCISE_LATERALITIES, lateralityName } from "@/lib/admin-exercise-form.mjs";
import { aliasesMatch } from "@/lib/exercise-aliases.mjs";

const COLUMN_KEY = "levitate_admin_exercise_columns";
const FETCH_SIZE = 200;

type ColumnKey =
  | "name"
  | "movement_name"
  | "movement_category"
  | "movement_notes"
  | "laterality"
  | "exercise_type"
  | "suggested_sets"
  | "suggested_reps"
  | "resistance_type"
  | "weight_type"
  | "band_type_name"
  | "machine_type_name"
  | "equipment_name"
  | "suggested_duration"
  | "suggested_distance"
  | "distance_unit"
  | "notes"
  | "catalog_status"
  | "catalog_note"
  | "is_custom"
  | "created_by"
  | "created_at";

type SortDir = "asc" | "desc";
type BilateralFilter = "all" | "bilateral" | "unilateral";
type CompletenessFilter = "all" | "incomplete";

/**
 * Every exercise parameter the admin API returns, grouped the way the columns
 * menu presents them. `group` only drives the menu headings — the table renders
 * columns in this order.
 */
const COLUMNS: Array<{ key: ColumnKey; label: string; group: string; required?: boolean }> = [
  { key: "name", label: "Exercise", group: "Identity", required: true },
  { key: "movement_name", label: "Movement", group: "Identity" },
  { key: "movement_category", label: "Movement category", group: "Identity" },
  { key: "movement_notes", label: "Movement notes", group: "Identity" },
  { key: "exercise_type", label: "Type", group: "Identity" },
  { key: "laterality", label: "Laterality", group: "Identity" },
  { key: "suggested_sets", label: "Sets", group: "Set & reps" },
  { key: "suggested_reps", label: "Reps", group: "Set & reps" },
  { key: "resistance_type", label: "Resistance", group: "Set & reps" },
  { key: "weight_type", label: "Weight type", group: "Set & reps" },
  { key: "band_type_name", label: "Band", group: "Equipment" },
  { key: "machine_type_name", label: "Machine", group: "Equipment" },
  { key: "equipment_name", label: "Equipment", group: "Equipment" },
  { key: "suggested_duration", label: "Duration", group: "Timer & distance" },
  { key: "suggested_distance", label: "Distance", group: "Timer & distance" },
  { key: "distance_unit", label: "Distance unit", group: "Timer & distance" },
  { key: "notes", label: "Notes", group: "Catalog" },
  { key: "catalog_status", label: "Status", group: "Catalog" },
  { key: "catalog_note", label: "Catalog note", group: "Catalog" },
  { key: "is_custom", label: "Custom", group: "Catalog" },
  { key: "created_by", label: "Created by", group: "Catalog" },
  { key: "created_at", label: "Created", group: "Catalog" },
];

const COLUMN_GROUPS = [...new Set(COLUMNS.map((column) => column.group))];

/** Free text — never title-cased or underscore-stripped on the way to the cell. */
const RAW_TEXT_COLUMNS = new Set<ColumnKey>([
  "movement_name",
  "movement_notes",
  "band_type_name",
  "machine_type_name",
  "equipment_name",
  "notes",
  "catalog_note",
  "created_by",
]);

/**
 * Only catalog-bound rows are audited. A `private` exercise is something a user
 * made for themselves and a `rejected` one is already dealt with; neither is
 * catalog data, and holding them to catalog completeness would flag the
 * catalog's own users for leaving optional fields blank.
 */
function isAudited(exercise: GoExercise): boolean {
  return exercise.catalog_status === "approved" || exercise.catalog_status === "pending";
}

/**
 * Which parameters an exercise should have filled in, mirroring the rules the
 * app itself writes by (`EditMarketExerciseView.swift`): resistance applies to
 * set and timer exercises, and its sub-classification — weight type, band, or
 * machine — depends on which resistance was chosen. A parameter that does not
 * apply to this exercise is not a gap, so it is never counted as missing.
 *
 * Equipment is deliberately absent: migration 080 makes it optional even on the
 * bodyweight exercises it was added for.
 */
function requiredParameters(exercise: GoExercise): Array<keyof GoExercise> {
  const required: Array<keyof GoExercise> = [];

  // The API only demands a movement at the approved transition
  // (`handlers/exercises.go`), so a pending row is legitimately unmatched —
  // that is the review queue working, not a gap. An *approved* exercise
  // without one predates that rule and is a genuine inconsistency.
  if (exercise.catalog_status === "approved") required.push("movement_id");

  required.push("suggested_sets");
  if (exercise.exercise_type === "set") required.push("suggested_reps");
  if (exercise.exercise_type === "timer") required.push("suggested_duration");
  if (exercise.exercise_type === "distance") required.push("suggested_distance", "distance_unit");

  if (exercise.exercise_type === "set" || exercise.exercise_type === "timer") {
    required.push("resistance_type");
    if (exercise.resistance_type === "weight") required.push("weight_type");
    if (exercise.resistance_type === "band") required.push("band_type_id");
    if (exercise.resistance_type === "machine") required.push("machine_type_id");
  }

  return required;
}

/** Labels for required parameters that are not themselves columns. */
const EXTRA_LABELS: Partial<Record<keyof GoExercise, string>> = {
  movement_id: "Movement",
  band_type_id: "Band",
  machine_type_id: "Machine",
};

/** Parameter names that are blank on this exercise but should not be. */
function missingParameters(exercise: GoExercise): string[] {
  if (!isAudited(exercise)) return [];
  return requiredParameters(exercise)
    .filter((key) => exercise[key] == null || exercise[key] === "")
    .map(
      (key) =>
        EXTRA_LABELS[key] ?? COLUMNS.find((column) => column.key === key)?.label ?? key.replaceAll("_", " ")
    );
}

/** Seconds as m:ss, matching how durations read in the app. */
function formatDuration(seconds: number | null): string {
  if (seconds == null) return "—";
  const minutes = Math.floor(seconds / 60);
  return minutes ? `${minutes}:${String(seconds % 60).padStart(2, "0")}` : `${seconds}s`;
}

const DEFAULT_COLUMNS: ColumnKey[] = [
  "name",
  "movement_name",
  "laterality",
  "exercise_type",
  "catalog_status",
];

const STATUS_BADGE: Record<string, string> = {
  pending: "bg-yellow-100 text-yellow-800",
  approved: "bg-green-100 text-green-800",
  rejected: "bg-red-100 text-red-700",
  private: "bg-gray-100 text-gray-700",
};

function formatValue(value: unknown): string {
  if (value == null || value === "") return "—";
  if (typeof value === "boolean") return value ? "Yes" : "No";
  return String(value).replaceAll("_", " ");
}

function sortValue(exercise: GoExercise, key: ColumnKey): string | number | boolean {
  const value = exercise[key];
  if (key === "created_at") return new Date(String(value)).getTime();
  return value ?? "";
}

async function loadAllExercises(deleted: boolean): Promise<GoExercise[]> {
  const all: GoExercise[] = [];
  let offset = 0;
  while (true) {
		const page = await api.listAdminExercises({ limit: FETCH_SIZE, offset, ...(deleted ? { deleted: "only" as const } : {}) });
    all.push(...page);
    if (page.length < FETCH_SIZE) return all;
    offset += FETCH_SIZE;
  }
}

export default function AdminExercisesPage() {
  const [exercises, setExercises] = useState<GoExercise[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [search, setSearch] = useState("");
  const [statusFilter, setStatusFilter] = useState("all");
  const [typeFilter, setTypeFilter] = useState("all");
  const [bilateralFilter, setBilateralFilter] = useState<BilateralFilter>("all");
  const [completenessFilter, setCompletenessFilter] = useState<CompletenessFilter>("all");
  const [sortKey, setSortKey] = useState<ColumnKey>("name");
  const [sortDir, setSortDir] = useState<SortDir>("asc");
  const [visibleColumns, setVisibleColumns] = useState<ColumnKey[]>(DEFAULT_COLUMNS);
  const [columnsOpen, setColumnsOpen] = useState(false);
  const [savingIds, setSavingIds] = useState<Set<string>>(new Set());
  const [saveError, setSaveError] = useState<string | null>(null);
  const [selectedIds, setSelectedIds] = useState<Set<string>>(new Set());
  const [bulkField, setBulkField] = useState<"bilateral" | "status">("bilateral");
  const [bulkValue, setBulkValue] = useState("bilateral");
  const [bulkBusy, setBulkBusy] = useState(false);
  const [bulkMessage, setBulkMessage] = useState<string | null>(null);
	const [scope, setScope] = useState<"active" | "deleted">("active");
	const confirmAction = useInlineConfirm();
  const columnsRef = useRef<HTMLDivElement>(null);
  const columnsButtonRef = useRef<HTMLButtonElement>(null);
  const { widths, startResize, resizeWithKeyboard, resetWidths } = useColumnWidths(COLUMN_KEY);

  useEffect(() => {
    const stored = localStorage.getItem(COLUMN_KEY);
    if (stored) {
      try {
        // The laterality column was saved as is_bilateral before it replaced that boolean.
        const parsed = (JSON.parse(stored) as string[]).map((key) => (key === "is_bilateral" ? "laterality" : key)) as ColumnKey[];
        const valid = parsed.filter((key) => COLUMNS.some((column) => column.key === key));
        if (valid.includes("name")) setVisibleColumns(valid);
      } catch {
        localStorage.removeItem(COLUMN_KEY);
      }
    }
  }, []);

  useEffect(() => {
    setLoading(true);
    setError(null);
		loadAllExercises(scope === "deleted")
      .then(setExercises)
      .catch((reason: Error) => setError(reason.message.includes("401") ? "Sign in to manage exercises." : reason.message.includes("403") ? "An admin account is required." : "Failed to load exercises."))
      .finally(() => setLoading(false));
	}, [scope]);

  useEffect(() => {
    function closeColumns(event: MouseEvent) {
      if (!columnsRef.current?.contains(event.target as Node)) setColumnsOpen(false);
    }
    document.addEventListener("mousedown", closeColumns);
    return () => document.removeEventListener("mousedown", closeColumns);
  }, []);

  const statuses = useMemo(
    () => [...new Set(exercises.map((exercise) => exercise.catalog_status))].sort(),
    [exercises]
  );
  const types = useMemo(
    () => [...new Set(exercises.map((exercise) => exercise.exercise_type))].sort(),
    [exercises]
  );

  const gaps = useMemo(() => {
    const map = new Map<string, string[]>();
    exercises.forEach((exercise) => map.set(exercise.id, missingParameters(exercise)));
    return map;
  }, [exercises]);

  const filtered = useMemo(() => {
    const query = search.trim().toLowerCase();
    return exercises
      .filter((exercise) => {
        const matchesSearch =
          !query ||
          exerciseDisplayName(exercise.name, exercise.resistance_type, exercise.weight_type).toLowerCase().includes(query) ||
          exercise.movement_name?.toLowerCase().includes(query) ||
          aliasesMatch(exercise.aliases, query);
        const matchesStatus = statusFilter === "all" || exercise.catalog_status === statusFilter;
        const matchesType = typeFilter === "all" || exercise.exercise_type === typeFilter;
        const matchesBilateral =
          bilateralFilter === "all" ||
          exercise.laterality === bilateralFilter;
        const matchesCompleteness =
          completenessFilter === "all" || (gaps.get(exercise.id)?.length ?? 0) > 0;
        return matchesSearch && matchesStatus && matchesType && matchesBilateral && matchesCompleteness;
      })
      .sort((a, b) => {
        const av = sortValue(a, sortKey);
        const bv = sortValue(b, sortKey);
        const comparison =
          typeof av === "number" && typeof bv === "number"
            ? av - bv
            : String(av).localeCompare(String(bv), undefined, { numeric: true });
        return sortDir === "asc" ? comparison : -comparison;
      });
  }, [bilateralFilter, completenessFilter, exercises, gaps, search, sortDir, sortKey, statusFilter, typeFilter]);

  const selectedFiltered = useMemo(
    () => filtered.filter((exercise) => selectedIds.has(exercise.id)),
    [filtered, selectedIds]
  );

  function handleSort(key: ColumnKey) {
    if (sortKey === key) setSortDir((current) => (current === "asc" ? "desc" : "asc"));
    else {
      setSortKey(key);
      setSortDir("asc");
    }
  }

  function toggleColumn(key: ColumnKey) {
    const column = COLUMNS.find((item) => item.key === key);
    if (column?.required) return;
    const next = visibleColumns.includes(key)
      ? visibleColumns.filter((item) => item !== key)
      : [...visibleColumns, key];
    setVisibleColumns(next);
    localStorage.setItem(COLUMN_KEY, JSON.stringify(next));
  }

  /** Show every parameter at once for a full-catalog audit, or drop back to the default set. */
  function setAllColumns(all: boolean) {
    const next = all ? COLUMNS.map((column) => column.key) : DEFAULT_COLUMNS;
    setVisibleColumns(next);
    localStorage.setItem(COLUMN_KEY, JSON.stringify(next));
  }

  async function updateLaterality(exercise: GoExercise, laterality: ExerciseLaterality) {
    if (savingIds.has(exercise.id)) return;
    setSaveError(null);
    setSavingIds((current) => new Set(current).add(exercise.id));
    setExercises((current) =>
      current.map((item) => (item.id === exercise.id ? { ...item, laterality, is_bilateral: laterality === "bilateral" } : item))
    );
    try {
      const updated = await api.patchAdminExercise(exercise.id, { laterality });
      setExercises((current) => current.map((item) => (item.id === updated.id ? updated : item)));
    } catch {
      setExercises((current) =>
        current.map((item) =>
          item.id === exercise.id ? { ...item, laterality: exercise.laterality, is_bilateral: exercise.is_bilateral } : item
        )
      );
      setSaveError(`Could not update “${exerciseDisplayName(exercise.name, exercise.resistance_type, exercise.weight_type)}”. Your change was reverted.`);
    } finally {
      setSavingIds((current) => {
        const next = new Set(current);
        next.delete(exercise.id);
        return next;
      });
    }
  }

  async function applyBulk() {
    const selected = selectedFiltered.filter((exercise) => !savingIds.has(exercise.id));
    if (!selected.length) return;
    setBulkBusy(true);
    try {
      setSaveError(null);
      setBulkMessage(null);
      const body = bulkField === "bilateral"
        ? { laterality: bulkValue as ExerciseLaterality }
        : { catalog_status: bulkValue };
      const { updated, failed } = await runBulkUpdate(selected, (exercise) => api.patchAdminExercise(exercise.id, body));
      setExercises((current) => current.map((exercise) => updated.find((item) => item.id === exercise.id) ?? exercise));
      setBulkMessage(failed ? `Updated ${updated.length}; ${failed} failed validation or could not be saved.` : `Updated ${updated.length} exercises.`);
      if (!failed) setSelectedIds(new Set());
    } finally {
      setBulkBusy(false);
    }
  }

	function confirmLifecycle(action: "delete" | "restore" | "permanent") {
		const selected = selectedFiltered;
		const label = action === "delete" ? "Soft-delete" : action === "restore" ? "Restore" : "Permanently delete";
		confirmAction.ask(`${label} ${selected.length} exercise${selected.length === 1 ? "" : "s"}?${action === "permanent" ? "\n\nThis cannot be undone." : ""}`, label, () => applyLifecycle(selected, action), selectionKey(selected.map((exercise) => exercise.id)));
	}

	async function applyLifecycle(selected: GoExercise[], action: "delete" | "restore" | "permanent") {
		setBulkBusy(true); setBulkMessage(null); const failures: string[] = []; const failedIds = new Set<string>(); let completed = 0;
		for (const exercise of selected) try { if (action === "delete") await api.softDeleteExercise(exercise.id); else if (action === "restore") await api.restoreExercise(exercise.id); else await api.permanentlyDeleteExercise(exercise.id); completed++; } catch (error) { failedIds.add(exercise.id); failures.push(`${exerciseDisplayName(exercise.name, exercise.resistance_type, exercise.weight_type)}: ${error instanceof Error ? error.message : "failed"}`); }
		setExercises((current) => removeSuccessfulRows(current, selected, failedIds));
		setBulkMessage(`${completed} of ${selected.length} lifecycle changes saved.${failures.length ? ` ${failures.join(" ")}` : ""}`);
		if (!failures.length) setSelectedIds(new Set()); setBulkBusy(false);
	}

  const shownColumns = COLUMNS.filter((column) => visibleColumns.includes(column.key));
  const filtersActive =
    search || statusFilter !== "all" || typeFilter !== "all" || bilateralFilter !== "all" || completenessFilter !== "all";
  const incompleteCount = filtered.filter((exercise) => (gaps.get(exercise.id)?.length ?? 0) > 0).length;
  const controlClass =
    "h-10 rounded-md border border-gray-300 bg-white px-3 text-sm text-gray-700 outline-none focus:border-blue-500 focus:ring-2 focus:ring-blue-100";

  return (
    <div className="space-y-5">
      <div>
        <h1 className="text-3xl font-bold">Exercise catalog</h1>
        <p className="mt-1 text-sm text-gray-500">
          Filter the catalog, choose the fields you need, and update laterality in place.
        </p>
      </div>
		<select aria-label="Catalog lifecycle" value={scope} onChange={(event) => { setScope(event.target.value as "active" | "deleted"); setSelectedIds(new Set()); confirmAction.cancel(); }} className="rounded border p-2"><option value="active">Active</option><option value="deleted">Deleted</option></select>

      {selectedFiltered.length > 0 && (
        <div className="flex flex-wrap items-center gap-3 rounded-lg border border-blue-200 bg-blue-50 p-3">
          <span className="text-sm font-semibold text-blue-900">{selectedFiltered.length} selected</span>
				{scope === "active" ? <><select value={bulkField} onChange={(event) => { const field = event.target.value as "bilateral" | "status"; setBulkField(field); setBulkValue(field === "bilateral" ? "bilateral" : "approved"); }} className="h-9 rounded border border-blue-300 bg-white px-2 text-sm"><option value="bilateral">Laterality</option><option value="status">Status</option></select><select value={bulkValue} onChange={(event) => setBulkValue(event.target.value)} className="h-9 rounded border border-blue-300 bg-white px-2 text-sm">{bulkField === "bilateral" ? EXERCISE_LATERALITIES.map((x) => <option key={x} value={x}>{lateralityName(x)}</option>) : <><option value="pending">Pending</option><option value="approved">Approved</option><option value="rejected">Rejected</option><option value="private">Private</option></>}</select><button type="button" disabled={bulkBusy} onClick={applyBulk} className="h-9 rounded bg-blue-700 px-3 text-sm font-medium text-white hover:bg-blue-800 disabled:opacity-50">{bulkBusy ? "Applying…" : "Apply"}</button><button type="button" disabled={bulkBusy} onClick={() => confirmLifecycle("delete")} className="h-9 rounded border border-red-700 px-3 text-sm text-red-700">Soft-delete</button></> : <><button type="button" disabled={bulkBusy} onClick={() => confirmLifecycle("restore")} className="h-9 rounded border px-3 text-sm">Restore</button><BulkPermanentDelete entity="exercises" rows={selectedFiltered} disabled={bulkBusy} onResult={(deleted, failures) => { setExercises((current) => current.filter((row) => !deleted.includes(row.id))); setBulkMessage(`${deleted.length} of ${selectedFiltered.length} deleted.${Object.keys(failures).length ? ` Failed: ${Object.entries(failures).map(([id, failure]) => `${id}: ${failure.error}`).join(", ")}. Preview and confirm again to retry.` : ""}`); if (!Object.keys(failures).length) setSelectedIds(new Set()); }} /></>}
          <button type="button" onClick={() => setSelectedIds(new Set())} className="ml-auto text-sm text-blue-700 hover:text-blue-900">Clear selection</button>
          <InlineConfirm state={confirmAction} id={selectionKey(selectedFiltered.map((exercise) => exercise.id))} />
        </div>
      )}

      <div className="flex flex-wrap items-center gap-3 rounded-lg border border-gray-200 bg-gray-50 p-3">
        <input
          type="search"
          value={search}
          onChange={(event) => setSearch(event.target.value)}
          placeholder="Search exercise, alias or movement…"
          aria-label="Search exercises"
          className={`${controlClass} min-w-64 flex-1`}
        />
        <select value={bilateralFilter} onChange={(event) => setBilateralFilter(event.target.value as BilateralFilter)} aria-label="Filter by laterality" className={controlClass}>
          <option value="all">All sides</option>
          <option value="bilateral">{lateralityName("bilateral")}</option>
          <option value="unilateral">{lateralityName("unilateral")}</option>
        </select>
        <select value={completenessFilter} onChange={(event) => setCompletenessFilter(event.target.value as CompletenessFilter)} aria-label="Filter by parameter completeness" className={controlClass}>
          <option value="all">All exercises</option>
          <option value="incomplete">Missing parameters</option>
        </select>
        <select value={statusFilter} onChange={(event) => setStatusFilter(event.target.value)} aria-label="Filter by status" className={controlClass}>
          <option value="all">All statuses</option>
          {statuses.map((status) => <option key={status} value={status}>{formatValue(status)}</option>)}
        </select>
        <select value={typeFilter} onChange={(event) => setTypeFilter(event.target.value)} aria-label="Filter by exercise type" className={controlClass}>
          <option value="all">All types</option>
          {types.map((type) => <option key={type} value={type}>{formatValue(type)}</option>)}
        </select>
        <div className="relative" ref={columnsRef} onKeyDown={(event) => { if (event.key === "Escape" && columnsOpen) { event.preventDefault(); setColumnsOpen(false); columnsButtonRef.current?.focus(); } }}>
          <button type="button" ref={columnsButtonRef} onClick={() => setColumnsOpen((open) => !open)} aria-expanded={columnsOpen} className={`${controlClass} inline-flex items-center gap-2`}>
            Columns <span className="text-gray-400">▾</span>
          </button>
          {columnsOpen && (
            <div className="absolute right-0 z-20 mt-2 max-h-96 w-60 overflow-y-auto rounded-lg border border-gray-200 bg-white p-2 shadow-lg">
              <div className="flex items-center justify-between px-2 pb-1 text-xs">
                <button type="button" onClick={() => setAllColumns(true)} className="font-medium text-blue-700 hover:text-blue-900">Show all</button>
                <button type="button" onClick={() => setAllColumns(false)} className="font-medium text-blue-700 hover:text-blue-900">Reset</button>
              </div>
              {COLUMN_GROUPS.map((group) => (
                <div key={group}>
                  <p className="px-2 pt-2 text-xs font-semibold uppercase tracking-wide text-gray-400">{group}</p>
                  {COLUMNS.filter((column) => column.group === group).map((column) => (
                    <label key={column.key} className={`flex items-center gap-2 rounded px-2 py-1.5 text-sm ${column.required ? "text-gray-400" : "cursor-pointer text-gray-700 hover:bg-gray-50"}`}>
                      <input type="checkbox" checked={visibleColumns.includes(column.key)} disabled={column.required} onChange={() => toggleColumn(column.key)} />
                      {column.label}
                    </label>
                  ))}
                </div>
              ))}
            </div>
          )}
        </div>
        {filtersActive && (
          <button type="button" onClick={() => { setSearch(""); setStatusFilter("all"); setTypeFilter("all"); setBilateralFilter("all"); setCompletenessFilter("all"); }} className="text-sm font-medium text-blue-700 hover:text-blue-900">
            Clear filters
          </button>
        )}
      </div>

      {saveError && <p role="alert" className="rounded-md bg-red-50 px-3 py-2 text-sm text-red-700">{saveError}</p>}
      {bulkMessage && <p role="status" className="rounded-md bg-blue-50 px-3 py-2 text-sm text-blue-800">{bulkMessage}</p>}

      {loading ? (
        <div className="space-y-3">{Array.from({ length: 7 }).map((_, index) => <div key={index} className="h-12 animate-pulse rounded-lg bg-gray-100" />)}</div>
      ) : error ? (
        <p className="text-red-600">{error}</p>
      ) : (
        <>
          <div className="flex flex-wrap items-center justify-between gap-2 text-sm text-gray-500">
            <span>
              Showing {filtered.length} of {exercises.length} exercises
              {incompleteCount > 0 && <span className="ml-2 text-amber-700">· {incompleteCount} missing parameters</span>}
            </span>
            <span>Changes save automatically · Drag column edges or use ←/→ to resize · <button type="button" onClick={resetWidths} className="text-blue-700 hover:text-blue-900">Reset widths</button></span>
          </div>
          <div className="max-h-[70vh] overflow-auto rounded-lg border border-gray-200">
            <table className="table-fixed text-sm" style={{ width: shownColumns.reduce((total, column) => total + (widths[column.key] ?? 160), 48) }}>
              <colgroup>
                <col style={{ width: 48 }} />
                {shownColumns.map((column) => <col key={column.key} style={{ width: widths[column.key] ?? 160 }} />)}
              </colgroup>
              <thead className="sticky top-0 z-10 border-b border-gray-200 bg-gray-50 shadow-sm">
                <tr>
                  <th className="px-4 py-3"><input type="checkbox" aria-label="Select all filtered exercises" checked={filtered.length > 0 && filtered.every((exercise) => selectedIds.has(exercise.id))} onChange={() => setSelectedIds((current) => { const next = new Set(current); const allSelected = filtered.length > 0 && filtered.every((exercise) => current.has(exercise.id)); if (allSelected) filtered.forEach((exercise) => next.delete(exercise.id)); else filtered.forEach((exercise) => next.add(exercise.id)); return next; })} /></th>
                  {shownColumns.map((column) => (
                    <th key={column.key} scope="col" aria-sort={sortKey === column.key ? (sortDir === "asc" ? "ascending" : "descending") : "none"} className="relative whitespace-nowrap px-4 py-3 text-left font-medium text-gray-600">
                      <button type="button" onClick={() => handleSort(column.key)} className="hover:text-gray-900">
                        {column.label}{sortKey === column.key && <span className="ml-1 text-gray-400">{sortDir === "asc" ? "↑" : "↓"}</span>}
                      </button>
                      <button type="button" role="separator" aria-orientation="vertical" aria-valuenow={Math.round(widths[column.key] ?? 160)} aria-valuemin={MIN_COLUMN_WIDTH} aria-valuemax={MAX_COLUMN_WIDTH} aria-label={`Resize ${column.label} column`} onKeyDown={(event) => resizeWithKeyboard(event, column.key, event.currentTarget.parentElement?.getBoundingClientRect().width ?? 160)} onPointerDown={(event) => startResize(event, column.key, event.currentTarget.parentElement?.getBoundingClientRect().width ?? 160)} className="absolute inset-y-0 right-0 w-2 cursor-col-resize touch-none border-r border-transparent hover:border-blue-500 focus:border-blue-500" />
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody className="divide-y divide-gray-100 bg-white">
                {filtered.map((exercise) => (
                  <tr key={exercise.id} className="hover:bg-gray-50">
                    <td className="px-4 py-3"><input type="checkbox" aria-label={`Select ${exerciseDisplayName(exercise.name, exercise.resistance_type, exercise.weight_type)}`} checked={selectedIds.has(exercise.id)} onChange={() => setSelectedIds((current) => { const next = new Set(current); if (next.has(exercise.id)) next.delete(exercise.id); else next.add(exercise.id); return next; })} /></td>
                    {shownColumns.map((column) => (
                      <td key={column.key} title={column.key === "laterality" ? lateralityName(exercise.laterality) : String(exercise[column.key] ?? "")} className={`overflow-hidden text-ellipsis whitespace-nowrap px-4 py-3 ${column.key === "name" ? "font-medium text-gray-900" : RAW_TEXT_COLUMNS.has(column.key) ? "text-gray-600" : "capitalize text-gray-600"}`}>
                        {column.key === "name" ? (
                          <>
                            <a href={`/admin/exercises/${exercise.id}`} className="font-medium text-blue-700 hover:text-blue-900 hover:underline">{exerciseDisplayName(exercise.name, exercise.resistance_type, exercise.weight_type)}</a>
                            {(gaps.get(exercise.id)?.length ?? 0) > 0 && (
                              <span title={`Missing: ${gaps.get(exercise.id)!.join(", ")}`} className="ml-2 inline-flex rounded-full bg-amber-100 px-1.5 text-xs font-medium text-amber-800">
                                {gaps.get(exercise.id)!.length} missing
                              </span>
                            )}
                          </>
                        ) : column.key === "suggested_duration" ? (
                          formatDuration(exercise.suggested_duration)
                        ) : column.key === "suggested_distance" ? (
                          exercise.suggested_distance == null ? "—" : `${exercise.suggested_distance}${exercise.distance_unit ? ` ${exercise.distance_unit}` : ""}`
                        ) : RAW_TEXT_COLUMNS.has(column.key) ? (
                          exercise[column.key] == null || exercise[column.key] === "" ? "—" : String(exercise[column.key])
                        ) : column.key === "laterality" ? (
                          <span className="inline-flex items-center gap-2" onClick={(event) => event.stopPropagation()}>
                            <select value={exercise.laterality} disabled={savingIds.has(exercise.id)} onChange={(event) => updateLaterality(exercise, event.target.value as ExerciseLaterality)} aria-label={`Laterality of ${exerciseDisplayName(exercise.name, exercise.resistance_type, exercise.weight_type)}`} className="h-7 rounded border border-gray-300 bg-white px-1 text-sm normal-case">
                              {EXERCISE_LATERALITIES.map((x) => <option key={x} value={x}>{lateralityName(x)}</option>)}
                            </select>
                            {savingIds.has(exercise.id) && <span className="normal-case">Saving…</span>}
                          </span>
                        ) : column.key === "catalog_status" ? (
                          <span className={`inline-flex rounded-full px-2 py-0.5 text-xs font-medium ${STATUS_BADGE[exercise.catalog_status] ?? "bg-gray-100 text-gray-600"}`}>{formatValue(exercise.catalog_status)}</span>
                        ) : column.key === "created_at" ? (
                          new Date(exercise.created_at).toLocaleDateString()
                        ) : (
                          formatValue(exercise[column.key])
                        )}
                      </td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </table>
            {filtered.length === 0 && <p className="p-10 text-center text-gray-500">No exercises match these filters.</p>}
          </div>
        </>
      )}
    </div>
  );
}
