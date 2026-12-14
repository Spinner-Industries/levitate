"use client";

import { Fragment, use, useEffect, useMemo, useState } from "react";
import { notFound } from "next/navigation";
import { InlineConfirm, useInlineConfirm } from "@/app/admin/inline-confirm";
import { api, ReferenceItem, ReferenceListKey } from "@/lib/api";
import { BODY_REGIONS, deleteBlockedReason, filterReferenceItems, nameLocked, plural, REFERENCE_LISTS, referenceInput } from "@/lib/reference-lists.mjs";

type Meta = (typeof REFERENCE_LISTS)[ReferenceListKey];
type Draft = { name: string; label: string; sort_order: string; is_active: boolean; body_region: string };

const inputClass = "w-full rounded border border-gray-300 px-2 py-1 text-sm focus:border-blue-500 focus:outline-none focus:ring-2 focus:ring-blue-500 disabled:bg-gray-100 disabled:text-gray-500";

function toDraft(item?: ReferenceItem): Draft {
	return { name: item?.name ?? "", label: item?.label ?? "", sort_order: item?.sort_order == null ? "" : String(item.sort_order), is_active: item?.is_active ?? true, body_region: item?.body_region ?? "" };
}

function RegionSelect({ value, onChange, className }: { value: string; onChange: (value: string) => void; className: string }) {
	return <select value={value} onChange={(event) => onChange(event.target.value)} className={className}>
		<option value="">Choose a region</option>
		{BODY_REGIONS.map((region) => <option key={region} value={region}>{region}</option>)}
	</select>;
}

function message(reason: unknown, fallback: string) {
	return reason instanceof Error ? reason.message : fallback;
}

export default function ReferenceListPage({ params }: { params: Promise<{ list: string }> }) {
	const { list } = use(params);
	if (!(list in REFERENCE_LISTS)) notFound();
	const key = list as ReferenceListKey;
	const meta: Meta = REFERENCE_LISTS[key];

	const [items, setItems] = useState<ReferenceItem[]>([]);
	const [loading, setLoading] = useState(true);
	const [error, setError] = useState("");
	const [query, setQuery] = useState("");
	const [adding, setAdding] = useState<Draft>(toDraft());
	const [editingId, setEditingId] = useState<string | null>(null);
	const [editing, setEditing] = useState<Draft>(toDraft());
	const [busy, setBusy] = useState(false);
	const confirmAction = useInlineConfirm();

	useEffect(() => {
		api.listReferenceList(key).then(setItems).catch((reason) => setError(message(reason, "Failed to load."))).finally(() => setLoading(false));
	}, [key]);

	const visible = useMemo(() => filterReferenceItems(items, query) as ReferenceItem[], [items, query]);
	const columns = 3 + (meta.hasLabel ? 1 : 0) + (meta.hasSortOrder ? 1 : 0) + (meta.hasActive ? 1 : 0) + (meta.hasBodyRegion ? 1 : 0);

	async function run(action: () => Promise<void>) {
		setBusy(true); setError("");
		try { await action(); } catch (reason) { setError(message(reason, "Request failed.")); } finally { setBusy(false); }
	}

	function replace(item: ReferenceItem) {
		setItems((current) => current.map((row) => row.id === item.id ? item : row));
	}

	const ready = (draft: Draft) => !!draft.name.trim() && (!meta.hasBodyRegion || !!draft.body_region);

	const add = () => run(async () => {
		const created = await api.createReferenceItem(key, referenceInput(meta, adding));
		setItems((current) => [...current, created]);
		setAdding(toDraft());
	});

	const save = (id: string) => run(async () => {
		replace(await api.updateReferenceItem(key, id, referenceInput(meta, editing)));
		setEditingId(null);
	});

	const toggleActive = (item: ReferenceItem) => run(async () => {
		replace(await api.updateReferenceItem(key, item.id, referenceInput(meta, { ...toDraft(item), is_active: !item.is_active })));
	});

	const confirmRemove = (item: ReferenceItem) => confirmAction.ask(`Delete "${item.name}"? This cannot be undone.`, "Delete", () => remove(item), item.id);

	const remove = (item: ReferenceItem) => run(async () => {
		await api.deleteReferenceItem(key, item.id);
		setItems((current) => current.filter((row) => row.id !== item.id));
	});

	return <div className="space-y-5">
		<div>
			<h1 className="text-3xl font-bold">{meta.title}</h1>
			<p className="mt-1 max-w-3xl text-sm text-gray-500">{meta.description}</p>
		</div>

		<form onSubmit={(event) => { event.preventDefault(); if (ready(adding)) void add(); }} className="flex flex-wrap items-end gap-2 rounded-md border bg-gray-50 p-3">
			<label className="text-xs font-medium text-gray-600">Name<input value={adding.name} onChange={(event) => setAdding({ ...adding, name: event.target.value })} placeholder={meta.referencedByName ? "e.g. kettlebell (stored on exercises)" : "Name"} className={`${inputClass} mt-1 w-56`} /></label>
			{meta.hasLabel && <label className="text-xs font-medium text-gray-600">Label<input value={adding.label} onChange={(event) => setAdding({ ...adding, label: event.target.value })} placeholder="Shown in the app" className={`${inputClass} mt-1 w-56`} /></label>}
			{meta.hasBodyRegion && <label className="text-xs font-medium text-gray-600">Body region<RegionSelect value={adding.body_region} onChange={(body_region) => setAdding({ ...adding, body_region })} className={`${inputClass} mt-1 w-48`} /></label>}
			<button type="submit" disabled={busy || !ready(adding)} className="h-8 rounded bg-blue-700 px-3 text-sm font-medium text-white disabled:opacity-50">Add</button>
			{meta.hasSortOrder && <span className="text-xs text-gray-500">New entries go to the end of the list.</span>}
		</form>

		<div className="flex flex-wrap items-center gap-3">
			<input value={query} onChange={(event) => setQuery(event.target.value)} placeholder={`Search ${meta.title.toLowerCase()}`} className={`${inputClass} max-w-xs`} />
			<span className="text-sm text-gray-500">{visible.length} {visible.length === 1 ? "entry" : "entries"}</span>
		</div>
		{error && <p role="alert" className="text-sm text-red-600">{error}</p>}

		{loading ? <div className="h-40 animate-pulse rounded-lg bg-gray-100" /> : <div className="overflow-x-auto rounded-md border">
			<table className="w-full text-sm">
				<thead className="bg-gray-50 text-left text-xs uppercase tracking-wide text-gray-500">
					<tr>
						<th className="px-3 py-2 font-medium">Name</th>
						{meta.hasLabel && <th className="px-3 py-2 font-medium">Label</th>}
						{meta.hasBodyRegion && <th className="w-48 px-3 py-2 font-medium">Body region</th>}
						{meta.hasSortOrder && <th className="w-24 px-3 py-2 font-medium">Order</th>}
						{meta.hasActive && <th className="w-24 px-3 py-2 font-medium">Active</th>}
						<th className="w-40 px-3 py-2 font-medium">Used by</th>
						<th className="w-44 px-3 py-2" />
					</tr>
				</thead>
				<tbody className="divide-y">
					{visible.length === 0 && <tr><td colSpan={columns} className="px-3 py-6 text-center text-gray-500">{items.length ? "Nothing matches that search." : "No entries yet."}</td></tr>}
					{visible.map((item) => {
						const isEditing = editingId === item.id;
						const locked = nameLocked(meta, item);
						const blocked = deleteBlockedReason(meta, item);
						return <Fragment key={item.id}><tr className={item.is_active === false ? "bg-gray-50 text-gray-500" : undefined}>
							<td className="px-3 py-2">{isEditing ? <input value={editing.name} disabled={locked} title={locked ? `Exercises store this name, so it can't change while ${plural(item.usage_count, meta.usageNoun)} use it.` : undefined} onChange={(event) => setEditing({ ...editing, name: event.target.value })} className={inputClass} /> : <span className={meta.referencedByName ? "font-mono text-xs" : ""}>{item.name}</span>}</td>
							{meta.hasLabel && <td className="px-3 py-2">{isEditing ? <input value={editing.label} onChange={(event) => setEditing({ ...editing, label: event.target.value })} className={inputClass} /> : item.label}</td>}
							{meta.hasBodyRegion && <td className="px-3 py-2">{isEditing ? <RegionSelect value={editing.body_region} onChange={(body_region) => setEditing({ ...editing, body_region })} className={inputClass} /> : <span className="font-mono text-xs">{item.body_region}</span>}</td>}
							{meta.hasSortOrder && <td className="px-3 py-2">{isEditing ? <input type="number" value={editing.sort_order} onChange={(event) => setEditing({ ...editing, sort_order: event.target.value })} className={inputClass} /> : item.sort_order}</td>}
							{meta.hasActive && <td className="px-3 py-2"><button type="button" role="switch" aria-checked={!!item.is_active} aria-label={`${item.name} active`} disabled={busy} onClick={() => void toggleActive(item)} className={`relative h-5 w-9 rounded-full transition-colors disabled:opacity-50 ${item.is_active ? "bg-green-600" : "bg-gray-300"}`}><span className={`absolute top-0.5 h-4 w-4 rounded-full bg-white shadow transition-all ${item.is_active ? "left-[18px]" : "left-0.5"}`} /></button></td>}
							<td className="px-3 py-2 text-gray-600">{item.usage_count ? plural(item.usage_count, meta.usageNoun) : <span className="text-gray-400">Unused</span>}</td>
							<td className="px-3 py-2 text-right">
								{isEditing ? <span className="inline-flex gap-2">
									<button type="button" disabled={busy || !ready(editing)} onClick={() => void save(item.id)} className="rounded bg-blue-700 px-2 py-1 text-xs font-medium text-white disabled:opacity-50">Save</button>
									<button type="button" onClick={() => setEditingId(null)} className="rounded border px-2 py-1 text-xs">Cancel</button>
								</span> : <span className="inline-flex gap-2">
									<button type="button" disabled={busy} onClick={() => { setEditingId(item.id); setEditing(toDraft(item)); }} className="rounded border px-2 py-1 text-xs">Edit</button>
									<button type="button" disabled={busy || !!blocked} title={blocked || undefined} onClick={() => confirmRemove(item)} className="rounded border border-red-300 px-2 py-1 text-xs text-red-700 disabled:cursor-not-allowed disabled:opacity-40">Delete</button>
								</span>}
							</td>
						</tr>{confirmAction.pending?.id === item.id && <tr><td colSpan={columns} className="px-3 py-2"><InlineConfirm state={confirmAction} id={item.id} /></td></tr>}</Fragment>;
					})}
				</tbody>
			</table>
		</div>}
	</div>;
}
