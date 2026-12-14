"use client";

import { useCallback, useEffect, useState } from "react";
import { api, ArchiveRow, CatalogDeleteEntity } from "@/lib/api";

// Purge lives on its own page rather than on the catalog lists on purpose.
// A permanent delete is recoverable from the archive; a purge is not, so the
// two actions stay on separate screens and an ordinary delete pass can never
// turn into a purge by a mis-click.

const TABS: { entity: CatalogDeleteEntity; label: string; detail: string }[] = [
  { entity: "exercises", label: "Exercises", detail: "Type" },
  { entity: "movements", label: "Movements", detail: "Category" },
  { entity: "workouts", label: "Workouts", detail: "Type" },
];

const PAGE_SIZE = 200;

export default function AdminArchivePage() {
  const [entity, setEntity] = useState<CatalogDeleteEntity>("exercises");
  const [rows, setRows] = useState<ArchiveRow[]>([]);
  const [selected, setSelected] = useState<Set<string>>(new Set());
  const [search, setSearch] = useState("");
  const [query, setQuery] = useState("");
  const [complete, setComplete] = useState(true);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");
  const [failures, setFailures] = useState<Record<string, string>>({});
  const [confirming, setConfirming] = useState(false);
  const [confirmation, setConfirmation] = useState("");

  // Search hits the API so it can reach past the loaded page, so debounce it
  // rather than firing a request per keystroke.
  useEffect(() => {
    const timer = setTimeout(() => setQuery(search.trim()), 300);
    return () => clearTimeout(timer);
  }, [search]);

  const load = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      const page = await api.listArchive(entity, { q: query, limit: PAGE_SIZE });
      setRows(page);
      setComplete(page.length < PAGE_SIZE);
      setSelected(new Set());
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "Could not load the archive.");
    } finally {
      setLoading(false);
    }
  }, [entity, query]);

  useEffect(() => {
    void load();
  }, [load]);

  async function loadMore() {
    setBusy(true);
    setError("");
    try {
      const page = await api.listArchive(entity, { q: query, limit: PAGE_SIZE, offset: rows.length });
      setRows((previous) => [...previous, ...page]);
      setComplete(page.length < PAGE_SIZE);
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "Could not load more archived rows.");
    } finally {
      setBusy(false);
    }
  }

  const targets = rows.filter((row) => selected.has(row.id));
  const detailLabel = TABS.find((tab) => tab.entity === entity)?.detail ?? "Detail";
  const canPurge = confirmation === String(targets.length);

  function toggle(id: string, checked: boolean) {
    setSelected((previous) => {
      const next = new Set(previous);
      if (checked) next.add(id);
      else next.delete(id);
      return next;
    });
  }

  // Per-row execution with a failure map, matching remove() in media/page.tsx:
  // one blocked movement must not stop the rest of the batch.
  async function purge() {
    if (targets.length === 0 || !canPurge) return;
    setBusy(true);
    setMessage("");
    setFailures({});
    let purged = 0;
    for (const row of targets) {
      try {
        await api.purgeArchive(entity, row.id);
        setRows((previous) => previous.filter((candidate) => candidate.id !== row.id));
        setSelected((previous) => {
          const next = new Set(previous);
          next.delete(row.id);
          return next;
        });
        purged++;
      } catch (reason) {
        setFailures((previous) => ({
          ...previous,
          [row.id]: reason instanceof Error ? reason.message : "Could not purge.",
        }));
      }
    }
    setMessage(`${purged} of ${targets.length} archived rows purged.`);
    setConfirming(false);
    setConfirmation("");
    setBusy(false);
  }

  return (
    <section className="space-y-5">
      <h1 className="text-2xl font-semibold">Deletion archive</h1>
      <p className="max-w-3xl text-sm text-gray-600">
        Every permanent delete keeps a copy of the row here. Purging destroys that copy — it is
        the only action in the catalog that cannot be undone, and the one that actually removes
        trademarked content from the database. The content-free audit record of the deletion
        survives a purge.
      </p>

      <div className="flex flex-wrap gap-3">
        <div role="tablist" aria-label="Archived entity" className="flex gap-1">
          {TABS.map((tab) => (
            <button
              key={tab.entity}
              role="tab"
              aria-selected={entity === tab.entity}
              disabled={busy}
              onClick={() => {
                setEntity(tab.entity);
                setSelected(new Set());
                setMessage("");
                setFailures({});
              }}
              className={`rounded px-3 py-2 text-sm ${entity === tab.entity ? "bg-gray-900 text-white" : "border"}`}
            >
              {tab.label}
            </button>
          ))}
        </div>
        <input
          aria-label="Search archived rows"
          placeholder="Search name"
          className="rounded border p-2"
          value={search}
          onChange={(event) => setSearch(event.target.value)}
        />
        <button className="rounded border px-3" disabled={busy || loading} onClick={() => void load()}>
          Refresh
        </button>
      </div>

      {loading && <p role="status">Loading archive…</p>}
      {error && (
        <p role="alert" className="text-red-700">
          {error}
        </p>
      )}
      {message && <p role="status">{message}</p>}

      {!loading && !error && (
        <>
          <div className="flex flex-wrap items-center gap-3 text-sm">
            <label>
              <input
                type="checkbox"
                disabled={busy || rows.length === 0}
                checked={rows.length > 0 && targets.length === rows.length}
                onChange={(event) => setSelected(new Set(event.target.checked ? rows.map((row) => row.id) : []))}
              />{" "}
              Select all shown ({rows.length})
            </label>
            <button
              disabled={busy || targets.length === 0}
              onClick={() => {
                setConfirmation("");
                setConfirming(true);
              }}
              className="rounded border border-red-700 px-3 py-2 text-red-700 disabled:opacity-40"
            >
              Purge selected ({targets.length})
            </button>
          </div>

          {rows.length === 0 && <p>Nothing archived here.</p>}

          {!complete && (
            <p className="text-sm text-gray-600">
              Showing the first {rows.length}. Search by name, or load more before selecting all.{" "}
              <button disabled={busy} onClick={() => void loadMore()} className="underline disabled:opacity-40">
                Load more
              </button>
            </p>
          )}

          {rows.length > 0 && (
            <div className="overflow-x-auto">
              <table className="w-full text-sm">
                <thead>
                  <tr className="border-b text-left">
                    <th scope="col" className="p-2" />
                    <th scope="col" className="p-2">Name</th>
                    <th scope="col" className="p-2">{detailLabel}</th>
                    <th scope="col" className="p-2">Status</th>
                    <th scope="col" className="p-2">Deleted</th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((row) => (
                    <tr key={row.id} className="border-b align-top">
                      <td className="p-2">
                        <input
                          type="checkbox"
                          aria-label={`Select ${row.name}`}
                          disabled={busy}
                          checked={selected.has(row.id)}
                          onChange={(event) => toggle(row.id, event.target.checked)}
                        />
                      </td>
                      <td className="p-2">
                        {row.name}
                        {failures[row.id] && (
                          <p role="alert" className="text-xs text-red-700">
                            {failures[row.id]}
                          </p>
                        )}
                      </td>
                      <td className="p-2">{row.detail}</td>
                      <td className="p-2">{row.catalog_status}</td>
                      <td className="p-2">{new Date(row.deleted_at).toLocaleString()}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </>
      )}

      {confirming && (
        <div
          role="dialog"
          aria-modal="true"
          aria-label="Confirm purge"
          className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 p-4"
        >
          <div className="w-full max-w-lg space-y-4 rounded bg-white p-5 shadow-xl">
            <h2 className="text-lg font-semibold">Purge {targets.length} archived rows</h2>
            <p className="text-sm">
              This destroys the last stored copy of {targets.length === 1 ? "this row" : "these rows"}.
              They cannot be restored afterwards.
            </p>
            <ul className="max-h-40 overflow-auto text-sm text-gray-600">
              {targets.slice(0, 20).map((row) => (
                <li key={row.id}>{row.name}</li>
              ))}
              {targets.length > 20 && <li>…and {targets.length - 20} more</li>}
            </ul>
            <label className="block text-sm">
              Type <strong>{targets.length}</strong> to confirm.
              <input
                value={confirmation}
                onChange={(event) => setConfirmation(event.target.value)}
                className="mt-1 block w-full rounded border p-2"
              />
            </label>
            <div className="flex justify-end gap-2">
              <button disabled={busy} onClick={() => setConfirming(false)} className="rounded border px-3 py-2">
                Cancel
              </button>
              <button
                disabled={busy || !canPurge}
                onClick={() => void purge()}
                className="rounded bg-red-700 px-3 py-2 text-white disabled:opacity-40"
              >
                {busy ? "Purging…" : `Purge ${targets.length}`}
              </button>
            </div>
          </div>
        </div>
      )}
    </section>
  );
}
