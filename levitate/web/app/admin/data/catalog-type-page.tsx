"use client";

import { Fragment, ReactNode, useEffect, useMemo, useState } from "react";
import { InlineConfirm, useInlineConfirm } from "@/app/admin/inline-confirm";
import { api, CatalogSubmissions } from "@/lib/api";
import { nullableNumber, nullableText, upsertByID } from "@/lib/reference-lists.mjs";

/** One editable field of a band or machine type. */
export type CatalogField<T> = {
	key: keyof T & string;
	label: string;
	type?: "text" | "number" | "color";
	required?: boolean;
	placeholder?: string;
};

type Row = { id: string; catalog_status: string; created_at?: string; catalog_note?: string | null };

export type CatalogTypeConfig<T extends Row, Input> = {
	title: string;
	description: string;
	noun: string;
	fields: CatalogField<T>[];
	/** Columns shown in the catalog table; the fields are editable in place. */
	columns: Array<{ label: string; render: (row: T) => ReactNode }>;
	submissions: (value: CatalogSubmissions) => T[] | null;
	describe: (row: T) => string;
	/** Builds the request from the form; fields not in the form keep the row's value. */
	toInput: (form: Record<string, string>, current?: T) => Input;
	list: () => Promise<T[]>;
	create: (input: Input) => Promise<T>;
	update: (id: string, input: Input) => Promise<T>;
	remove: (id: string) => Promise<unknown>;
	removeBlockedReason?: (row: T) => string;
	extraActions?: (row: T, refresh: () => Promise<void>, busy: boolean) => ReactNode;
	editExtra?: (row: T) => ReactNode;
	approve: (id: string) => Promise<T>;
	reject: (id: string, note: string) => Promise<T>;
};

const inputClass = "w-full rounded border border-gray-300 px-2 py-1 text-sm focus:border-blue-500 focus:outline-none focus:ring-2 focus:ring-blue-500";

export function formText(form: Record<string, string>, key: string) {
	return nullableText(form[key]);
}

export function formNumber(form: Record<string, string>, key: string) {
	return nullableNumber(form[key]) as number | null;
}

function toForm<T>(fields: CatalogField<T>[], row?: T): Record<string, string> {
	return Object.fromEntries(fields.map((field) => {
		const value = row?.[field.key];
		return [field.key, value == null ? "" : String(value)];
	}));
}

function message(reason: unknown) {
	return reason instanceof Error ? reason.message : "Request failed.";
}

function FieldInputs<T>({ fields, form, onChange }: { fields: CatalogField<T>[]; form: Record<string, string>; onChange: (form: Record<string, string>) => void }) {
	return <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
		{fields.map((field) => <label key={field.key} className="text-xs font-medium text-gray-600">
			{field.label}{field.required && <span className="text-red-600"> *</span>}
			{field.type === "color" ? <span className="mt-1 flex gap-2">
				<input type="color" aria-label={`${field.label} picker`} value={/^#[0-9a-f]{6}$/i.test(form[field.key]) ? form[field.key] : "#cccccc"} onChange={(event) => onChange({ ...form, [field.key]: event.target.value })} className="h-8 w-10 rounded border" />
				<input value={form[field.key]} onChange={(event) => onChange({ ...form, [field.key]: event.target.value })} placeholder={field.placeholder ?? "#rrggbb"} className={inputClass} />
			</span> : <input type={field.type === "number" ? "number" : "text"} step="any" value={form[field.key]} onChange={(event) => onChange({ ...form, [field.key]: event.target.value })} placeholder={field.placeholder} className={`${inputClass} mt-1`} />}
		</label>)}
	</div>;
}

export default function CatalogTypePage<T extends Row, Input>({ config }: { config: CatalogTypeConfig<T, Input> }) {
	const [rows, setRows] = useState<T[]>([]);
	const [pending, setPending] = useState<T[]>([]);
	const [loading, setLoading] = useState(true);
	const [error, setError] = useState("");
	const [notice, setNotice] = useState("");
	const [busy, setBusy] = useState(false);
	const [query, setQuery] = useState("");
	const [adding, setAdding] = useState<Record<string, string> | null>(null);
	const [editingId, setEditingId] = useState<string | null>(null);
	const [editing, setEditing] = useState<Record<string, string>>({});
	const [rejectNotes, setRejectNotes] = useState<Record<string, string>>({});
	const confirmAction = useInlineConfirm();
	const refresh = async () => { const catalog = await config.list(); setRows(catalog ?? []); };

	useEffect(() => {
		Promise.all([config.list(), api.listCatalogSubmissions().then((value) => config.submissions(value) ?? []).catch(() => [] as T[])])
			.then(([catalog, submitted]) => { setRows(catalog ?? []); setPending(submitted); })
			.catch((reason) => setError(message(reason)))
			.finally(() => setLoading(false));
	}, [config]);

	const visible = useMemo(() => {
		const needle = query.trim().toLowerCase();
		return needle ? rows.filter((row) => config.describe(row).toLowerCase().includes(needle)) : rows;
	}, [rows, query, config]);

	const missing = (form: Record<string, string>) => config.fields.some((field) => field.required && !form[field.key]?.trim());

	async function run(action: () => Promise<void>) {
		setBusy(true); setError(""); setNotice("");
		try { await action(); } catch (reason) { setError(message(reason)); } finally { setBusy(false); }
	}

	const add = (form: Record<string, string>) => run(async () => {
		const created = await config.create(config.toInput(form));
		setRows((current) => [...current, created]);
		setAdding(null);
		setNotice(`Added ${config.describe(created)}.`);
	});

	const save = (row: T) => run(async () => {
		const updated = await config.update(row.id, config.toInput(editing, row));
		setRows((current) => current.map((item) => item.id === row.id ? updated : item));
		setEditingId(null);
	});

	const confirmRemove = (row: T) => confirmAction.ask(`Remove ${config.describe(row)} from the catalog? Exercises that use it keep it; users just can't pick it any more.`, "Remove", () => removeFromCatalog(row), row.id);

	const removeFromCatalog = (row: T) => run(async () => {
		await config.remove(row.id);
		setRows((current) => current.filter((item) => item.id !== row.id));
		setNotice(`Removed ${config.describe(row)} from the catalog.`);
	});

	const approve = (row: T) => run(async () => {
		const approved = await config.approve(row.id);
		setPending((current) => current.filter((item) => item.id !== row.id));
		setRows((current) => upsertByID(current, approved));
		setNotice(`Approved ${config.describe(row)}; it's now in the catalog.`);
	});

	const reject = (row: T) => run(async () => {
		await config.reject(row.id, (rejectNotes[row.id] ?? "").trim());
		setPending((current) => current.filter((item) => item.id !== row.id));
		setNotice(`Rejected ${config.describe(row)}.`);
	});

	return <div className="space-y-6">
		<div className="flex flex-wrap items-start gap-3">
			<div className="flex-1">
				<h1 className="text-3xl font-bold">{config.title}</h1>
				<p className="mt-1 max-w-3xl text-sm text-gray-500">{config.description}</p>
			</div>
			{!adding && <button type="button" onClick={() => setAdding(toForm(config.fields))} className="rounded bg-blue-700 px-3 py-2 text-sm font-medium text-white">Add {config.noun}</button>}
		</div>

		{notice && <p role="status" className="text-sm text-green-700">{notice}</p>}
		{error && <p role="alert" className="text-sm text-red-600">{error}</p>}

		{adding && <form onSubmit={(event) => { event.preventDefault(); if (!missing(adding)) void add(adding); }} className="space-y-3 rounded-md border bg-gray-50 p-4">
			<h2 className="font-semibold">New {config.noun}</h2>
			<FieldInputs fields={config.fields} form={adding} onChange={setAdding} />
			<div className="flex gap-2">
				<button type="submit" disabled={busy || missing(adding)} className="rounded bg-blue-700 px-3 py-1.5 text-sm font-medium text-white disabled:opacity-50">Add to catalog</button>
				<button type="button" onClick={() => setAdding(null)} className="rounded border px-3 py-1.5 text-sm">Cancel</button>
			</div>
		</form>}

		{pending.length > 0 && <section className="space-y-2">
			<h2 className="text-lg font-semibold">Submitted by users <span className="ml-1 rounded-full bg-amber-100 px-2 text-sm text-amber-800">{pending.length}</span></h2>
			<p className="text-sm text-gray-500">Approving adds the {config.noun} to the public catalog. Rejecting sends the note back to the user.</p>
			<ul className="divide-y rounded-md border border-amber-200 bg-amber-50">
				{pending.map((row) => <li key={row.id} className="flex flex-wrap items-center gap-3 px-3 py-2 text-sm">
					<span className="font-medium">{config.describe(row)}</span>
					{row.created_at && <span className="text-xs text-gray-500">submitted {new Date(row.created_at).toLocaleDateString()}</span>}
					<span className="ml-auto flex flex-wrap items-center gap-2">
						<input value={rejectNotes[row.id] ?? ""} onChange={(event) => setRejectNotes({ ...rejectNotes, [row.id]: event.target.value })} placeholder="Rejection note (optional)" className={`${inputClass} w-56 bg-white`} />
						<button type="button" disabled={busy} onClick={() => void reject(row)} className="rounded border border-red-700 bg-white px-2 py-1 text-xs font-medium text-red-700 disabled:opacity-50">Reject</button>
						<button type="button" disabled={busy} onClick={() => void approve(row)} className="rounded bg-green-700 px-2 py-1 text-xs font-medium text-white disabled:opacity-50">Approve</button>
					</span>
				</li>)}
			</ul>
		</section>}

		<section className="space-y-3">
			<div className="flex flex-wrap items-center gap-3">
				<h2 className="text-lg font-semibold">Catalog</h2>
				<input value={query} onChange={(event) => setQuery(event.target.value)} placeholder={`Search ${config.title.toLowerCase()}`} className={`${inputClass} max-w-xs`} />
				<span className="text-sm text-gray-500">{visible.length} of {rows.length}</span>
			</div>
			{loading ? <div className="h-40 animate-pulse rounded-lg bg-gray-100" /> : <div className="overflow-x-auto rounded-md border">
				<table className="w-full text-sm">
					<thead className="bg-gray-50 text-left text-xs uppercase tracking-wide text-gray-500">
						<tr>{config.columns.map((column) => <th key={column.label} className="px-3 py-2 font-medium">{column.label}</th>)}<th className="w-56 px-3 py-2" /></tr>
					</thead>
					<tbody className="divide-y">
						{visible.length === 0 && <tr><td colSpan={config.columns.length + 1} className="px-3 py-6 text-center text-gray-500">{rows.length ? "Nothing matches that search." : `No ${config.title.toLowerCase()} yet.`}</td></tr>}
						{visible.map((row) => editingId === row.id ? <tr key={row.id} className="bg-blue-50/40">
							<td colSpan={config.columns.length + 1} className="space-y-3 px-3 py-3">
								<FieldInputs fields={config.fields} form={editing} onChange={setEditing} />
								{config.editExtra?.(row)}
								<div className="flex gap-2">
									<button type="button" disabled={busy || missing(editing)} onClick={() => void save(row)} className="rounded bg-blue-700 px-3 py-1 text-xs font-medium text-white disabled:opacity-50">Save</button>
									<button type="button" onClick={() => setEditingId(null)} className="rounded border bg-white px-3 py-1 text-xs">Cancel</button>
								</div>
							</td>
						</tr> : <Fragment key={row.id}><tr>
							{config.columns.map((column) => <td key={column.label} className="px-3 py-2">{column.render(row)}</td>)}
							<td className="px-3 py-2 text-right"><span className="inline-flex gap-2">
								<button type="button" disabled={busy} onClick={() => { setEditingId(row.id); setEditing(toForm(config.fields, row)); }} className="rounded border px-2 py-1 text-xs">Edit</button>
								{config.extraActions?.(row, refresh, busy)}
								<button type="button" title={config.removeBlockedReason?.(row) || undefined} disabled={busy || !!config.removeBlockedReason?.(row)} onClick={() => confirmRemove(row)} className="rounded border border-red-300 px-2 py-1 text-xs text-red-700 disabled:cursor-not-allowed disabled:opacity-50">Remove from catalog</button>
							</span></td>
						</tr>{confirmAction.pending?.id === row.id && <tr><td colSpan={config.columns.length + 1} className="px-3 py-2"><InlineConfirm state={confirmAction} id={row.id} /></td></tr>}</Fragment>)}
					</tbody>
				</table>
			</div>}
		</section>
	</div>;
}
