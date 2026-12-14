"use client";

import { ReactNode, useEffect, useMemo, useRef, useState } from "react";
import { MAX_COLUMN_WIDTH, MIN_COLUMN_WIDTH, useColumnWidths } from "@/app/admin/use-column-widths";
import { aliasesMatch } from "@/lib/exercise-aliases.mjs";

export type CatalogColumn<T> = {
  key: string;
  label: string;
  value: (row: T) => unknown;
  render?: (row: T) => ReactNode;
  required?: boolean;
  group?: string;
};

export type CatalogFilter<T> = {
  key: string;
  label: string;
  value: (row: T) => string;
  /** Selected when the table opens; "All" is still a choice. */
  defaultValue?: string;
};

export default function CatalogTable<T extends { id: string }>({
  rows,
  columns,
  defaultColumns,
  filters = [],
  searchText,
  storageKey,
  editHref,
  emptyText,
  bulkActions,
  gaps,
	selectable = () => true,
}: {
  rows: T[];
  columns: CatalogColumn<T>[];
  defaultColumns: string[];
  filters?: CatalogFilter<T>[];
  searchText: (row: T) => string;
  storageKey: string;
  editHref: (row: T) => string;
  emptyText: string;
  bulkActions?: (selectedRows: T[], clearSelection: () => void) => ReactNode;
  gaps?: (row: T) => string[];
	selectable?: (row: T) => boolean;
}) {
  const [search, setSearch] = useState("");
  const [activeFilters, setActiveFilters] = useState<Record<string, string>>(
    () => Object.fromEntries(filters.flatMap((filter) => filter.defaultValue ? [[filter.key, filter.defaultValue]] : []))
  );
  const [visible, setVisible] = useState(defaultColumns);
  const [sortKey, setSortKey] = useState(defaultColumns[0]);
  const [sortDesc, setSortDesc] = useState(false);
  const [columnsOpen, setColumnsOpen] = useState(false);
  const [selectedIds, setSelectedIds] = useState<Set<string>>(new Set());
  const [missingOnly, setMissingOnly] = useState(false);
  const menuRef = useRef<HTMLDivElement>(null);
  const columnsButtonRef = useRef<HTMLButtonElement>(null);
  const { widths, startResize, resizeWithKeyboard, resetWidths } = useColumnWidths(storageKey);

  useEffect(() => {
    const saved = localStorage.getItem(storageKey);
    if (!saved) return;
    try {
      const parsed = JSON.parse(saved) as string[];
      const valid = parsed.filter((key) => columns.some((column) => column.key === key));
      if (valid.length) setVisible(valid);
    } catch {
      localStorage.removeItem(storageKey);
    }
  }, [columns, storageKey]);

  useEffect(() => {
    function close(event: MouseEvent) {
      if (!menuRef.current?.contains(event.target as Node)) setColumnsOpen(false);
    }
    document.addEventListener("mousedown", close);
    return () => document.removeEventListener("mousedown", close);
  }, []);

  const filterOptions = useMemo(
    // The default stays a choice when no row has it, so an empty queue still
    // shows which filter is on.
    () => Object.fromEntries(filters.map((filter) => [filter.key, [...new Set([...rows.map(filter.value), filter.defaultValue].filter(Boolean))].sort()])),
    [filters, rows]
  );
  const columnGroups = [...new Set(columns.map((column) => column.group ?? "Columns"))];
  const rowGaps = useMemo(
    () => new Map(rows.map((row) => [row.id, gaps?.(row) ?? []])),
    [gaps, rows]
  );

  const displayed = useMemo(() => {
    const query = search.trim().toLowerCase();
    const sortColumn = columns.find((column) => column.key === sortKey) ?? columns[0];
    return rows
      // A row with aliases (an exercise, ADR 068) is found by any of them too.
      .filter((row) => !query || searchText(row).toLowerCase().includes(query) || aliasesMatch((row as { aliases?: string[] }).aliases, query))
      .filter((row) => filters.every((filter) => !activeFilters[filter.key] || filter.value(row) === activeFilters[filter.key]))
      .filter((row) => !missingOnly || (rowGaps.get(row.id)?.length ?? 0) > 0)
      .sort((a, b) => {
        const av = sortColumn.value(a) ?? "";
        const bv = sortColumn.value(b) ?? "";
        const result = typeof av === "number" && typeof bv === "number"
          ? av - bv
          : String(av).localeCompare(String(bv), undefined, { numeric: true });
        return sortDesc ? -result : result;
      });
  }, [activeFilters, columns, filters, missingOnly, rowGaps, rows, search, searchText, sortDesc, sortKey]);

  const shownColumns = columns.filter((column) => visible.includes(column.key));
	const selectableRows = displayed.filter(selectable);
  const selectedRows = selectableRows.filter((row) => selectedIds.has(row.id));
  const allDisplayedSelected = selectableRows.length > 0 && selectableRows.every((row) => selectedIds.has(row.id));
  const controlClass = "h-10 rounded-md border border-gray-300 bg-white px-3 text-sm text-gray-700 outline-none focus:border-blue-500 focus:ring-2 focus:ring-blue-100";

  function format(value: unknown) {
    if (value == null || value === "") return "—";
    if (typeof value === "boolean") return value ? "Yes" : "No";
    return String(value).replaceAll("_", " ");
  }

  function toggleColumn(column: CatalogColumn<T>) {
    if (column.required) return;
    const next = visible.includes(column.key) ? visible.filter((key) => key !== column.key) : [...visible, column.key];
    setVisible(next);
    localStorage.setItem(storageKey, JSON.stringify(next));
  }

  function setAllColumns(all: boolean) {
    const next = all ? columns.map((column) => column.key) : defaultColumns;
    setVisible(next);
    localStorage.setItem(storageKey, JSON.stringify(next));
  }

  const incompleteCount = displayed.filter((row) => (rowGaps.get(row.id)?.length ?? 0) > 0).length;

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap gap-3 rounded-lg border border-gray-200 bg-gray-50 p-3">
        <input type="search" value={search} onChange={(event) => setSearch(event.target.value)} placeholder="Search…" aria-label="Search table" className={`${controlClass} min-w-60 flex-1`} />
        {filters.map((filter) => (
          <select key={filter.key} value={activeFilters[filter.key] ?? ""} onChange={(event) => setActiveFilters((current) => ({ ...current, [filter.key]: event.target.value }))} aria-label={`Filter by ${filter.label}`} className={controlClass}>
            <option value="">All {filter.label.toLowerCase()}</option>
            {(filterOptions[filter.key] ?? []).map((value) => <option key={value} value={value}>{format(value)}</option>)}
          </select>
        ))}
        {gaps && <select value={missingOnly ? "incomplete" : ""} onChange={(event) => setMissingOnly(event.target.value === "incomplete")} aria-label="Filter by parameter completeness" className={controlClass}><option value="">All rows</option><option value="incomplete">Missing parameters</option></select>}
        <div className="relative" ref={menuRef} onKeyDown={(event) => { if (event.key === "Escape" && columnsOpen) { event.preventDefault(); setColumnsOpen(false); columnsButtonRef.current?.focus(); } }}>
          <button type="button" ref={columnsButtonRef} onClick={() => setColumnsOpen((open) => !open)} aria-expanded={columnsOpen} className={controlClass}>Columns ▾</button>
          {columnsOpen && (
            <div className="absolute right-0 z-20 mt-2 max-h-96 w-60 overflow-y-auto rounded-lg border bg-white p-2 shadow-lg">
              <div className="flex items-center justify-between px-2 pb-1 text-xs"><button type="button" onClick={() => setAllColumns(true)} className="font-medium text-blue-700 hover:text-blue-900">Show all</button><button type="button" onClick={() => setAllColumns(false)} className="font-medium text-blue-700 hover:text-blue-900">Reset</button></div>
              {columnGroups.map((group) => <div key={group}>
                <p className="px-2 pt-2 text-xs font-semibold uppercase tracking-wide text-gray-400">{group}</p>
                {columns.filter((column) => (column.group ?? "Columns") === group).map((column) => (
                  <label key={column.key} className="flex cursor-pointer items-center gap-2 rounded px-2 py-1.5 text-sm hover:bg-gray-50">
                    <input type="checkbox" checked={visible.includes(column.key)} disabled={column.required} onChange={() => toggleColumn(column)} /> {column.label}
                  </label>
                ))}
              </div>)}
            </div>
          )}
        </div>
      </div>
      {selectedRows.length > 0 && bulkActions && (
        <div className="flex flex-wrap items-center gap-3 rounded-lg border border-blue-200 bg-blue-50 p-3">
          <span className="text-sm font-semibold text-blue-900">{selectedRows.length} selected</span>
          {bulkActions(selectedRows, () => setSelectedIds(new Set()))}
          <button type="button" onClick={() => setSelectedIds(new Set())} className="ml-auto text-sm text-blue-700 hover:text-blue-900">Clear selection</button>
        </div>
      )}
      <div className="flex justify-between text-sm text-gray-500"><span>Showing {displayed.length} of {rows.length}{incompleteCount > 0 && <span className="ml-2 text-amber-700">· {incompleteCount} missing parameters</span>}</span><span>Click a heading to sort · Drag column edges or use ←/→ to resize · <button type="button" onClick={resetWidths} className="text-blue-700 hover:text-blue-900">Reset widths</button></span></div>
      <div className="max-h-[70vh] overflow-auto rounded-lg border border-gray-200">
        <table className="table-fixed text-sm" style={{ width: shownColumns.reduce((total, column) => total + (widths[column.key] ?? 160), 48) }}>
          <colgroup><col style={{ width: 48 }} />{shownColumns.map((column) => <col key={column.key} style={{ width: widths[column.key] ?? 160 }} />)}</colgroup>
          <thead className="sticky top-0 z-10 border-b bg-gray-50 shadow-sm"><tr>
            <th className="px-4 py-3"><input type="checkbox" aria-label="Select all filtered rows" checked={allDisplayedSelected} disabled={!selectableRows.length} onChange={() => setSelectedIds((current) => { const next = new Set(current); if (allDisplayedSelected) selectableRows.forEach((row) => next.delete(row.id)); else selectableRows.forEach((row) => next.add(row.id)); return next; })} /></th>
            {shownColumns.map((column) => <th key={column.key} title={column.label} className="group relative overflow-hidden whitespace-nowrap px-4 py-3 text-left font-medium text-gray-600"><button onClick={() => { if (sortKey === column.key) setSortDesc((value) => !value); else { setSortKey(column.key); setSortDesc(false); } }} className="flex w-full min-w-0 items-center text-left"><span className="truncate">{column.label}</span><span className="shrink-0 whitespace-pre">{sortKey === column.key ? (sortDesc ? " ↓" : " ↑") : ""}</span></button><button type="button" role="separator" aria-orientation="vertical" aria-valuenow={Math.round(widths[column.key] ?? 160)} aria-valuemin={MIN_COLUMN_WIDTH} aria-valuemax={MAX_COLUMN_WIDTH} aria-label={`Resize ${column.label} column`} onKeyDown={(event) => resizeWithKeyboard(event, column.key, event.currentTarget.parentElement?.getBoundingClientRect().width ?? 160)} onPointerDown={(event) => startResize(event, column.key, event.currentTarget.parentElement?.getBoundingClientRect().width ?? 160)} className="absolute inset-y-0 right-0 w-2 cursor-col-resize touch-none border-r border-transparent hover:border-blue-500 focus:border-blue-500" /></th>)}
          </tr></thead>
          <tbody className="divide-y bg-white">{displayed.map((row) => <tr key={row.id} className="hover:bg-gray-50">
            <td className="px-4 py-3"><input type="checkbox" aria-label={`Select ${format(columns[0].value(row))}`} checked={selectedIds.has(row.id)} disabled={!selectable(row)} onChange={() => setSelectedIds((current) => { const next = new Set(current); if (next.has(row.id)) next.delete(row.id); else next.add(row.id); return next; })} /></td>
            {shownColumns.map((column, index) => <td key={column.key} title={format(column.value(row))} className="overflow-hidden text-ellipsis whitespace-nowrap px-4 py-3 capitalize text-gray-600">{column.key === "name" && !column.render ? <a href={editHref(row)} className="font-medium normal-case text-blue-700 hover:text-blue-900 hover:underline">{format(column.value(row))}</a> : column.render ? column.render(row) : format(column.value(row))}{index === 0 && (rowGaps.get(row.id)?.length ?? 0) > 0 && <span title={`Missing: ${rowGaps.get(row.id)!.join(", ")}`} className="ml-2 inline-flex rounded-full bg-amber-100 px-1.5 text-xs font-medium normal-case text-amber-800">{rowGaps.get(row.id)!.length} missing</span>}</td>)}
          </tr>)}</tbody>
        </table>
        {!displayed.length && <p className="p-10 text-center text-gray-500">{emptyText}</p>}
      </div>
    </div>
  );
}
