"use client";

import { useEffect, useState } from "react";
import { InlineConfirm, selectionKey, useInlineConfirm } from "@/app/admin/inline-confirm";
import { sourceURL } from "@/lib/external-links.mjs";

type Media = {
  entity_type: string; entity_id: string; name: string; kind: string;
  url: string | null; fingerprint: string;
  status: "owner_created" | "unverified";
  reviewed_by: string | null; reviewed_at: string | null;
};
const key = (item: Media) => `${item.entity_type}/${item.entity_id}/${item.kind}`;
const endpoint = (item: Media) => `/session-api/admin/media/${key(item)}`;

// The API reports unreviewed media as "unverified" — both are hidden, so the
// projection collapses them. Only reviewed_at distinguishes a deliberate
// "unverified" decision from media nobody has looked at yet, which is what
// decides whether a button reads as the active choice.
const isReviewed = (item: Media) => item.reviewed_at !== null;
const activeChoice = (item: Media): Media["status"] | null =>
  isReviewed(item) ? item.status : null;

// Green marks the decision currently in force; an unreviewed item has neither.
const choiceClass = (item: Media, choice: Media["status"]) =>
  activeChoice(item) === choice
    ? "rounded bg-green-800 px-3 py-2 text-white disabled:opacity-40"
    : "rounded border px-3 py-2 disabled:opacity-40";
export default function MediaReviewPage() {
  const [items, setItems] = useState<Media[]>([]);
  const [selected, setSelected] = useState<Set<string>>(new Set());
  const [filter, setFilter] = useState("unverified");
  const [search, setSearch] = useState("");
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");
  const [failures, setFailures] = useState<Record<string, string>>({});
  const confirmAction = useInlineConfirm();

  async function load() {
    setLoading(true); setError(""); setSelected(new Set());
    try {
      const all: Media[] = [];
      while (true) {
        const response = await fetch(`/session-api/admin/media?offset=${all.length}`, { cache: "no-store" });
        if (!response.ok) throw new Error(response.status === 401 ? "Sign in to review media." : response.status === 403 ? "An admin account is required." : "Could not load media. Try refreshing.");
        const page: Media[] = await response.json(); all.push(...page);
        if (page.length < 200) break;
      }
      setItems(all);
    } catch (e) { setError(e instanceof Error ? e.message : "Could not load media."); }
    finally { setLoading(false); }
  }
  useEffect(() => { void load(); }, []);

  const visible = items.filter(item => (filter === "all" || item.status === filter) && `${item.name} ${item.url ?? ""} ${item.kind}`.toLowerCase().includes(search.toLowerCase()));
  const targets = visible.filter(item => selected.has(key(item)));
  async function review(batch: Media[], status: Media["status"]) {
    setBusy(true); setMessage(""); setFailures({});
    let saved = 0;
    for (const item of batch) {
      try {
        const response = await fetch(endpoint(item), { method: "PUT", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ fingerprint: item.fingerprint, status }) });
        if (!response.ok) throw new Error(response.status === 409 ? "Content changed. Refresh and review again." : "Could not save. Try again.");
        setItems(previous => previous.map(row => key(row) === key(item) ? { ...row, status, reviewed_at: new Date().toISOString() } : row));
        setSelected(previous => { const next = new Set(previous); next.delete(key(item)); return next; });
        saved++;
      } catch (e) { setFailures(previous => ({ ...previous, [key(item)]: e instanceof Error ? e.message : "Could not save." })); }
    }
    setMessage(`${saved} of ${batch.length} decisions saved.`); setBusy(false);
  }

  // Deleting clears the media from the movement, exercise, or machine that
  // carries it. The API archives the original first, so this is recoverable —
  // but not from this page, hence the explicit confirmation. `id` places the
  // prompt on the item's card for a single delete; a batch is keyed by its
  // selection, so ticking or unticking a card hides the toolbar prompt.
  function confirmRemove(batch: Media[], id = selectionKey(batch.map(key))) {
    if (batch.length === 0) return;
    confirmAction.ask(
      `Delete ${batch.length} item${batch.length === 1 ? "" : "s"}?\n\n` +
        "This removes the photo or link from the catalog. A copy is archived, so it can be restored from the database if needed.",
      "Delete",
      () => remove(batch),
      id,
    );
  }

  async function remove(batch: Media[]) {
    setBusy(true); setMessage(""); setFailures({});
    let removed = 0;
    for (const item of batch) {
      try {
        const response = await fetch(`${endpoint(item)}?fingerprint=${item.fingerprint}`, { method: "DELETE" });
        if (!response.ok) throw new Error(response.status === 409 ? "Content changed. Refresh and review again." : "Could not delete. Try again.");
        setItems(previous => previous.filter(row => key(row) !== key(item)));
        setSelected(previous => { const next = new Set(previous); next.delete(key(item)); return next; });
        removed++;
      } catch (e) { setFailures(previous => ({ ...previous, [key(item)]: e instanceof Error ? e.message : "Could not delete." })); }
    }
    setMessage(`${removed} of ${batch.length} items deleted.`); setBusy(false);
  }

  return <section className="space-y-5">
    <h1 className="text-2xl font-semibold">Media review</h1>
    <p className="text-sm text-gray-600">Mark only media you created. Unverified media is hidden in Levitate. Your decision applies to this photo or URL; replacements need a new review. You can change a decision at any time.</p>
    <div className="flex flex-wrap gap-3">
      <input aria-label="Search media" placeholder="Search name or source" className="rounded border p-2" value={search} onChange={e => { setSearch(e.target.value); setSelected(new Set()); confirmAction.cancel(); }} />
      <select aria-label="Review status" className="rounded border p-2" value={filter} onChange={e => { setFilter(e.target.value); setSelected(new Set()); confirmAction.cancel(); }}>
        <option value="unverified">Unverified — hidden</option><option value="owner_created">I created this — verified</option><option value="all">All media</option>
      </select>
      <button className="rounded border px-3" disabled={busy || loading} onClick={() => void load()}>Refresh</button>
    </div>
    {loading && <p role="status">Loading media…</p>}
    {error && <p role="alert" className="text-red-700">{error} <a className="underline" href="/sign-in">Sign in</a></p>}
    {message && <p role="status">{message}</p>}
    {!loading && !error && <>
      <div className="flex flex-wrap items-center gap-3 text-sm">
        <label><input type="checkbox" disabled={busy || visible.length === 0} checked={visible.length > 0 && targets.length === visible.length} onChange={e => setSelected(new Set(e.target.checked ? visible.map(key) : []))} /> Select all shown ({visible.length})</label>
        <button disabled={busy || targets.length === 0} className="rounded bg-green-800 px-3 py-2 text-white disabled:opacity-40" onClick={() => void review(targets, "owner_created")}>I created selected ({targets.length})</button>
        <button disabled={busy || targets.length === 0} className="rounded border px-3 py-2 disabled:opacity-40" onClick={() => void review(targets, "unverified")}>Mark selected unverified — hidden</button>
        <button disabled={busy || targets.length === 0} className="rounded border border-red-700 px-3 py-2 text-red-700 disabled:opacity-40" onClick={() => confirmRemove(targets)}>Delete selected ({targets.length})</button>
      </div>
      <InlineConfirm state={confirmAction} id={selectionKey(targets.map(key))} />
      {visible.length === 0 && <p>No media matches this filter.</p>}
      <div className="grid gap-4 lg:grid-cols-2 xl:grid-cols-3">
        {visible.map(item => <article key={key(item)} className="space-y-3 rounded-lg border p-4">
          <label className="flex items-start gap-2 font-medium"><input type="checkbox" disabled={busy} checked={selected.has(key(item))} onChange={e => setSelected(previous => { const next = new Set(previous); if (e.target.checked) next.add(key(item)); else next.delete(key(item)); return next; })} />{item.name}</label>
          <p className="text-xs text-gray-500">{item.entity_type.replaceAll("_", " ")} · {item.kind}</p>
          {item.kind === "photo" ? <>
            {/* Raw media is available only through the authenticated admin proxy. */}
            {/* eslint-disable-next-line @next/next/no-img-element */}
            <img className="h-48 w-full rounded bg-gray-50 object-contain" src={`${endpoint(item)}/preview?fingerprint=${item.fingerprint}`} alt={`Review ${item.name}`} loading="lazy" />
            <p className="text-xs text-gray-500">If the preview does not load, leave this media unverified.</p>
          </> : <>
            <p className="break-all text-sm">{item.url}</p>
            {sourceURL(item.url) && <a className="text-sm text-blue-700 underline" href={sourceURL(item.url)!} target="_blank" rel="noopener noreferrer" referrerPolicy="no-referrer">Open source to review ↗</a>}
            <p className="text-xs text-gray-500">External content opens only when you choose the link.</p>
          </>}
          <p className="text-sm font-medium">{!isReviewed(item) ? "Not reviewed — hidden" : item.status === "owner_created" ? "Verified — I created this" : "Unverified — hidden"}</p>
          {item.reviewed_at && <p className="text-xs text-gray-500">Reviewed {new Date(item.reviewed_at).toLocaleString()}</p>}
          {failures[key(item)] && <p role="alert" className="text-sm text-red-700">{failures[key(item)]}</p>}
          <div className="flex flex-wrap gap-2 text-sm">
            <button disabled={busy} aria-pressed={activeChoice(item) === "owner_created"} className={choiceClass(item, "owner_created")} onClick={() => void review([item], "owner_created")}>I created this</button>
            <button disabled={busy} aria-pressed={activeChoice(item) === "unverified"} className={choiceClass(item, "unverified")} onClick={() => void review([item], "unverified")}>Unverified — hidden</button>
            <button disabled={busy} className="rounded border border-red-700 px-3 py-2 text-red-700 disabled:opacity-40" onClick={() => confirmRemove([item], key(item))}>Delete</button>
          </div>
          <InlineConfirm state={confirmAction} id={key(item)} />
        </article>)}
      </div>
    </>}
  </section>;
}
