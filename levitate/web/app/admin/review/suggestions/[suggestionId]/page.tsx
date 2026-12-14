"use client";

import { use, useEffect, useState } from "react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { api, CatalogSuggestion, GoMovement } from "@/lib/api";
import { familyRelink, isFamilyRelink } from "@/lib/family-relink.mjs";
import { aliasSuggestion } from "@/lib/exercise-aliases.mjs";
import { ADVISORY_HELP, approveLabel, diffStats, nextPendingSuggestion, reviewedMessage, splitDiff, SUGGESTIONS_HREF, suggestionFields, unifiedDiff } from "@/lib/catalog-suggestions.mjs";

type CatalogEntity = Record<string, unknown>;
type DiffView = "split" | "unified";
type Segment = { text: string; changed: boolean };
type LineType = "equal" | "remove" | "add";
type Cell = { num: number; text: string; type: LineType; segments?: Segment[] } | null;
type UnifiedLine = { text: string; type: LineType; segments?: Segment[]; oldNum: number | null; newNum: number | null };
type FieldChange = { field: string; before: unknown; after: unknown };

const VIEW_STORAGE_KEY = "levitate_admin_suggestion_diff_view";

const LINE_BG: Record<LineType, string> = { equal: "", remove: "bg-red-50", add: "bg-green-50" };
const NUM_BG: Record<LineType, string> = { equal: "bg-white text-gray-400", remove: "bg-red-100 text-red-800/60", add: "bg-green-100 text-green-800/60" };
const WORD_BG: Record<LineType, string> = { equal: "", remove: "rounded-sm bg-red-200", add: "rounded-sm bg-green-200" };
const MARKER: Record<LineType, string> = { equal: " ", remove: "−", add: "+" };

async function loadEntity(entityType: CatalogSuggestion["entity_type"], id: string | null): Promise<CatalogEntity | null> {
	if (!id) return null;
	if (entityType === "movement") return api.getAdminMovement(id) as unknown as CatalogEntity;
	if (entityType === "exercise") return api.getAdminExercise(id) as unknown as CatalogEntity;
	if (entityType === "family") {
		const family = (await api.listExerciseFamilies()).find((f) => f.id === id);
		return (family ?? null) as unknown as CatalogEntity | null;
	}
	return api.getAdminWorkout(id) as unknown as CatalogEntity;
}

function entityName(entity: CatalogEntity | null | undefined, fallbackId: string | null) {
	const name = entity?.name ?? entity?.title;
	if (typeof name === "string" && name) return name;
	return fallbackId ? fallbackId.slice(0, 8) : "new row";
}

function label(field: string) {
	return field.replaceAll("_", " ");
}

function LineText({ text, type, segments }: { text: string; type: LineType; segments?: Segment[] }) {
	if (!segments) return <>{text || " "}</>;
	return <>{segments.map((segment, index) => <span key={index} className={segment.changed ? WORD_BG[type] : undefined}>{segment.text}</span>)}</>;
}

function SplitCells({ cell, divider = false }: { cell: Cell; divider?: boolean }) {
	const edge = divider ? "border-r" : "";
	if (!cell) return <><td className="select-none border-r bg-gray-50" /><td className={`bg-gray-50 ${edge}`} /></>;
	return <>
		<td className={`select-none border-r px-2 text-right align-top ${NUM_BG[cell.type]}`}>{cell.num}</td>
		<td className={`whitespace-pre-wrap break-words px-2 align-top ${LINE_BG[cell.type]} ${edge}`}><span className="mr-2 select-none text-gray-400">{MARKER[cell.type]}</span><LineText {...cell} /></td>
	</>;
}

function FieldDiff({ change, view, beforeLabel, afterLabel }: { change: FieldChange; view: DiffView; beforeLabel: string; afterLabel: string }) {
	const [open, setOpen] = useState(true);
	const { additions, deletions } = diffStats(change.before, change.after);
	const rows = splitDiff(change.before, change.after) as Array<{ left: Cell; right: Cell }>;
	const lines = unifiedDiff(change.before, change.after) as UnifiedLine[];
	const total = additions + deletions;
	const greenBlocks = total ? Math.round((additions / total) * 5) : 0;
	const blocks = Array.from({ length: 5 }, (_, index) => total === 0 ? "bg-gray-300" : index < greenBlocks ? "bg-green-600" : "bg-red-600");

	return <div className="overflow-hidden rounded-md border">
		<button type="button" onClick={() => setOpen((value) => !value)} aria-expanded={open} className="flex w-full items-center gap-3 border-b bg-gray-50 px-3 py-2 text-left text-sm">
			<span className="w-3 text-gray-500">{open ? "▾" : "▸"}</span>
			<span className="font-mono font-semibold text-gray-800">{change.field}</span>
			<span className="ml-auto flex items-center gap-2 font-mono text-xs">
				{additions > 0 && <span className="text-green-700">+{additions}</span>}
				{deletions > 0 && <span className="text-red-700">−{deletions}</span>}
				{total === 0 && <span className="text-gray-500">unchanged</span>}
				<span className="flex gap-px">{blocks.map((color, index) => <span key={index} className={`h-2 w-2 ${color}`} />)}</span>
			</span>
		</button>
		{open && <div className="overflow-x-auto">
			{rows.length === 0 ? <p className="px-3 py-2 text-sm text-gray-500">Empty on both sides.</p> : view === "split" ? <table className="w-full table-fixed border-collapse font-mono text-xs leading-5">
				<colgroup><col className="w-10" /><col /><col className="w-10" /><col /></colgroup>
				<thead><tr className="border-b text-left font-sans text-[11px] uppercase tracking-wide text-gray-500"><th colSpan={2} className="border-r px-2 py-1 font-medium">{beforeLabel}</th><th colSpan={2} className="px-2 py-1 font-medium">{afterLabel}</th></tr></thead>
				<tbody>{rows.map((row, index) => <tr key={index}><SplitCells cell={row.left} divider /><SplitCells cell={row.right} /></tr>)}</tbody>
			</table> : <table className="w-full border-collapse font-mono text-xs leading-5">
				<tbody>{lines.map((line, index) => <tr key={index}>
					<td className={`w-10 select-none px-2 text-right align-top ${NUM_BG[line.type]}`}>{line.oldNum ?? ""}</td>
					<td className={`w-10 select-none border-r px-2 text-right align-top ${NUM_BG[line.type]}`}>{line.newNum ?? ""}</td>
					<td className={`whitespace-pre-wrap break-words px-2 align-top ${LINE_BG[line.type]}`}><span className="mr-2 select-none text-gray-400">{MARKER[line.type]}</span><LineText {...line} /></td>
				</tr>)}</tbody>
			</table>}
		</div>}
	</div>;
}

// Keyed by suggestion, so moving on to the next one starts from clean state.
export default function CatalogSuggestionDetailPage({ params }: { params: Promise<{ suggestionId: string }> }) {
	const { suggestionId } = use(params);
	return <SuggestionDetail key={suggestionId} suggestionId={suggestionId} />;
}

function SuggestionDetail({ suggestionId }: { suggestionId: string }) {
	const router = useRouter();
	const reviewed = reviewedMessage(useSearchParams().get("reviewed"));
	// The pending queue as it stood on load, to carry on from this suggestion's place in it.
	const [queue, setQueue] = useState<CatalogSuggestion[]>([]);
	const [suggestion, setSuggestion] = useState<CatalogSuggestion | null>(null);
	const [rowsById, setRowsById] = useState<Record<string, CatalogEntity | null>>({});
	const [rowsLoaded, setRowsLoaded] = useState(false);
	const [winnerId, setWinnerId] = useState("");
	const [view, setView] = useState<DiffView>("split");
	const [showUnchanged, setShowUnchanged] = useState(false);
	const [note, setNote] = useState("");
	const [busy, setBusy] = useState(false);
	const [error, setError] = useState("");
	const [done, setDone] = useState<"approved" | "rejected" | "">("");
	// A family relink's target movement, to name it (ADR 041).
	const [relinkMovement, setRelinkMovement] = useState<GoMovement | null>(null);

	useEffect(() => {
		try { if (window.localStorage.getItem(VIEW_STORAGE_KEY) === "unified") setView("unified"); } catch { /* storage unavailable */ }
	}, []);

	useEffect(() => {
		api.getCatalogSuggestion(suggestionId).then(async (value) => {
			setSuggestion(value);
			setWinnerId(value.entity_id ?? "");
			api.listCatalogSuggestions({ entity_type: value.entity_type, status: "pending" }).then(setQueue).catch(() => setQueue([]));
			if (isFamilyRelink(value)) api.getAdminMovement(String(value.payload?.movement_id)).then(setRelinkMovement).catch(() => setRelinkMovement(null));
			if (value.operation === "add") { setRowsLoaded(true); return; }
			const ids = [value.entity_id, value.operation === "merge" ? value.related_entity_id : null].filter((id): id is string => !!id);
			const loaded = await Promise.all(ids.map(async (id) => [id, await loadEntity(value.entity_type, id).catch(() => null)] as const));
			setRowsById(Object.fromEntries(loaded));
			setRowsLoaded(true);
		}).catch((reason) => setError(reason instanceof Error ? reason.message : "Failed to load suggestion."));
	}, [suggestionId]);

	function changeView(next: DiffView) {
		setView(next);
		try { window.localStorage.setItem(VIEW_STORAGE_KEY, next); } catch { /* storage unavailable */ }
	}

	// Opens the next pending suggestion of this type; with none left (or the
	// queue unreadable) the confirmation and its link back to the list show.
	async function advance(outcome: "approved" | "acknowledged" | "rejected") {
		if (!suggestion) return;
		const pendingNow = await api.listCatalogSuggestions({ entity_type: suggestion.entity_type, status: "pending" }).catch(() => []);
		const next = nextPendingSuggestion(queue, suggestion.id, pendingNow);
		if (next) router.push(`/admin/review/suggestions/${next}?reviewed=${outcome}`);
		else setDone(outcome === "rejected" ? "rejected" : "approved");
	}

	async function approve() {
		if (!suggestion) return;
		setBusy(true); setError("");
		try { await api.approveCatalogSuggestion(suggestion.id, suggestion.operation === "merge" ? winnerId : undefined, suggestion.operation === "advise" ? note.trim() || undefined : undefined); await advance(suggestion.operation === "advise" ? "acknowledged" : "approved"); }
		catch (reason) { setError(reason instanceof Error ? reason.message : "Approval failed."); }
		finally { setBusy(false); }
	}

	async function reject() {
		if (!suggestion) return;
		setBusy(true); setError("");
		try { await api.rejectCatalogSuggestion(suggestion.id, note.trim()); await advance("rejected"); }
		catch (reason) { setError(reason instanceof Error ? reason.message : "Rejection failed."); }
		finally { setBusy(false); }
	}

	if (error && !suggestion) return <p className="text-red-600">{error}</p>;
	if (!suggestion) return <div className="h-40 animate-pulse rounded-lg bg-gray-100" />;
	if (done) return <div className="space-y-4 rounded-lg border p-8 text-center"><p className="text-lg font-semibold">Suggestion {done === "approved" && suggestion.operation === "advise" ? "acknowledged" : done}.</p><p className="text-sm text-gray-500">No more pending {suggestion.entity_type} suggestions.</p><Link href={SUGGESTIONS_HREF[suggestion.entity_type]} className="text-blue-700 underline">Back to {suggestion.entity_type} suggestions</Link></div>;

	const { operation, entity_type: entityType } = suggestion;
	const isMerge = operation === "merge";
	const loserId = isMerge ? (winnerId === suggestion.entity_id ? suggestion.related_entity_id : suggestion.entity_id) : null;
	const base = operation === "add" ? null : rowsById[isMerge ? winnerId : suggestion.entity_id ?? ""] ?? null;
	const loser = loserId ? rowsById[loserId] ?? null : null;
	const canFlip = isMerge && suggestion.entity_id && suggestion.related_entity_id;
	const pending = suggestion.status === "pending";

	const fields = suggestionFields(operation, base, suggestion.payload ?? {}) as FieldChange[];
	const isChanged = (change: FieldChange) => JSON.stringify(change.before ?? null) !== JSON.stringify(change.after ?? null);
	// Approve and advise show every field they carry, changed or not.
	const showsAll = operation === "approve" || operation === "advise";
	const changed = showsAll ? fields : fields.filter(isChanged);
	const unchanged = showsAll ? [] : fields.filter((change) => !isChanged(change));
	const loserFields = (loser ? suggestionFields("delete", loser, null) : []) as FieldChange[];
	const totals = changed.reduce((sum, change) => {
		const stats = diffStats(change.before, change.after);
		return { additions: sum.additions + stats.additions, deletions: sum.deletions + stats.deletions };
	}, { additions: 0, deletions: 0 });

	const name = entityName(base ?? (suggestion.payload as CatalogEntity | null), suggestion.entity_id);
	const relink = familyRelink(suggestion, base ? [base] : [], relinkMovement ? [relinkMovement] : []);
	const aliasProposal = aliasSuggestion(suggestion, base ? [base] : []);
	const beforeLabel = operation === "add" ? "Before (does not exist)" : isMerge ? `Surviving row · ${entityName(base, winnerId)}` : "Current";
	const afterLabel = { add: "Proposed new row", modify: "Proposed", delete: "After (deleted)", merge: "After merge", approve: "After (approved)", advise: "Proposed" }[operation];
	const summary = {
		add: `Add a new ${entityType}`,
		modify: `Change ${changed.length} field${changed.length === 1 ? "" : "s"} on this ${entityType}`,
		delete: `Delete this ${entityType}`,
		merge: `Merge two ${entityType}s into one`,
		approve: `Approve this ${entityType} into the catalog; no field values change`,
		advise: `Advice on this ${entityType}'s ${fields[0]?.field || "data"}; nothing is applied automatically`,
	}[operation];

	return <div className="space-y-6">
		{reviewed && <p role="status" className="rounded-md border border-green-200 bg-green-50 px-4 py-2 text-sm text-green-900">{reviewed}</p>}
		<div>
			<Link href={SUGGESTIONS_HREF[entityType]} className="text-sm capitalize text-gray-500 hover:text-gray-800">← {entityType} suggestions</Link>
			<div className="mt-2 flex flex-wrap items-center gap-3">
				<h1 className="text-3xl font-bold"><span className="capitalize">{operation}</span> {entityType}: <span className="text-gray-700">{name}</span></h1>
				<span className={`rounded-full px-3 py-1 text-xs font-medium capitalize ${pending ? "bg-green-100 text-green-800" : suggestion.status === "approved" ? "bg-purple-100 text-purple-800" : "bg-gray-200 text-gray-700"}`}>{suggestion.status}</span>
				<span className="rounded-full bg-gray-100 px-3 py-1 text-xs capitalize text-gray-700">{suggestion.confidence}</span>
			</div>
			{suggestion.summary && <p className="mt-2 text-lg text-gray-900">{suggestion.summary}</p>}
			<p className="mt-1 text-sm text-gray-500">{summary} · suggested {new Date(suggestion.created_at).toLocaleString()}</p>
		</div>

		<section className="rounded-md border">
			<div className="border-b bg-gray-50 px-4 py-2 text-sm font-semibold text-gray-700">Why the cleaner suggests this</div>
			<p className="whitespace-pre-wrap px-4 py-3 text-sm text-gray-800">{suggestion.rationale || "No rationale given."}</p>
		</section>

		{operation === "advise" && <p className="rounded-md border border-blue-200 bg-blue-50 px-4 py-3 text-sm text-blue-900">{ADVISORY_HELP}</p>}

		{relink && <section className="rounded-md border border-indigo-200 bg-indigo-50 p-4 text-sm text-indigo-950">
			<p>Move <strong>{relink.familyName}</strong> from <strong>{relink.fromMovement || "no movement"}</strong> to <strong>{relink.toMovement}</strong>.</p>
			<p className="mt-2 text-xs text-gray-600">Approving moves every equipment version of the exercise. A movement slot that offered only this exercise becomes &ldquo;{relink.familyName} — any equipment&rdquo;; other slots follow it to {relink.toMovement}. If {relink.toMovement} already has an exercise of this name, the two are merged.</p>
		</section>}

		{aliasProposal && <section className="rounded-md border border-indigo-200 bg-indigo-50 p-4 text-sm text-indigo-950">
			<p>Add to <strong>{aliasProposal.familyName}</strong>: {aliasProposal.aliases.map((alias: string, index: number) => <span key={alias}>{index > 0 && ", "}<strong>{alias}</strong></span>)}.</p>
			<p className="mt-2 text-xs text-gray-600">{aliasProposal.existing.length ? `Already called ${aliasProposal.existing.join(", ")}; approving keeps those and adds the new ones.` : "Approving adds these names; search and the trainer importer then find the exercise by them."} A name another exercise already has is refused, and the suggestion stays pending.</p>
		</section>}

		{canFlip && <section className="rounded-md border border-amber-200 bg-amber-50 p-4 text-sm">
			<div className="flex flex-wrap items-center gap-3">
				<span>Keeping <strong>{entityName(base, winnerId)}</strong> <code className="text-xs text-gray-500">{winnerId.slice(0, 8)}</code></span>
				<span className="text-gray-400">←</span>
				<span>deleting <strong>{entityName(loser, loserId)}</strong> <code className="text-xs text-gray-500">{loserId?.slice(0, 8)}</code></span>
				<button type="button" onClick={() => setWinnerId((value) => value === suggestion.entity_id ? suggestion.related_entity_id! : suggestion.entity_id!)} className="ml-auto rounded border border-amber-500 bg-white px-3 py-1.5 font-medium">Flip winner</button>
			</div>
			<p className="mt-2 text-xs text-gray-600">The merged values on the right stay the same either way; flipping only changes which row survives, so the left side shows that row as it is now.</p>
		</section>}

		<section className="space-y-3">
			<div className="flex flex-wrap items-center gap-3 border-b pb-2">
				<h2 className="text-lg font-semibold">{operation === "delete" ? "Row to be deleted" : operation === "approve" ? "Row being approved" : operation === "advise" ? "Advice" : "Changes"}</h2>
				<span className="text-sm text-gray-500">{changed.length} field{changed.length === 1 ? "" : "s"}</span>
				{(totals.additions > 0 || totals.deletions > 0) && <span className="font-mono text-sm"><span className="text-green-700">+{totals.additions}</span> <span className="text-red-700">−{totals.deletions}</span></span>}
				<div className="ml-auto inline-flex overflow-hidden rounded-md border text-sm" role="group" aria-label="Diff layout">
					{(["split", "unified"] as const).map((option) => <button key={option} type="button" aria-pressed={view === option} onClick={() => changeView(option)} className={`px-3 py-1 capitalize ${view === option ? "bg-gray-800 text-white" : "bg-white text-gray-700 hover:bg-gray-50"}`}>{option}</button>)}
				</div>
			</div>
			{!rowsLoaded ? <div className="h-32 animate-pulse rounded-md bg-gray-100" /> : changed.length ? changed.map((change) => <FieldDiff key={change.field} change={change} view={view} beforeLabel={beforeLabel} afterLabel={afterLabel} />) : <p className="text-sm text-gray-500">{operation === "add" || operation === "modify" ? "This proposal carries no field changes." : "Could not load the current row."}</p>}
			{rowsLoaded && unchanged.length > 0 && <div className="rounded-md border border-dashed">
				<button type="button" onClick={() => setShowUnchanged((value) => !value)} aria-expanded={showUnchanged} className="w-full px-3 py-2 text-left text-sm text-gray-600 hover:bg-gray-50">{showUnchanged ? "▾" : "▸"} {unchanged.length} unchanged field{unchanged.length === 1 ? "" : "s"}: {unchanged.map((change) => label(change.field)).join(", ")}</button>
				{showUnchanged && <div className="space-y-3 border-t p-3">{unchanged.map((change) => <FieldDiff key={change.field} change={change} view={view} beforeLabel={beforeLabel} afterLabel={afterLabel} />)}</div>}
			</div>}
		</section>

		{isMerge && rowsLoaded && <section className="space-y-3">
			<div className="flex flex-wrap items-center gap-3 border-b pb-2">
				<h2 className="text-lg font-semibold">Row removed by the merge</h2>
				<span className="text-sm text-gray-500">{entityName(loser, loserId)}</span>
			</div>
			{loserFields.length ? loserFields.map((change) => <FieldDiff key={change.field} change={change} view={view} beforeLabel="Merged-away row" afterLabel="After (deleted)" />) : <p className="text-sm text-gray-500">Could not load the row being merged away.</p>}
		</section>}

		{error && <p role="alert" className="text-sm text-red-600">{error}</p>}
		{pending ? <div className="sticky bottom-0 flex flex-wrap items-center gap-3 border-t bg-white py-3">
			<button type="button" disabled={busy} onClick={() => void approve()} className="rounded bg-green-700 px-4 py-2 text-sm font-medium text-white disabled:opacity-50">{approveLabel(operation)}</button>
			<input value={note} onChange={(event) => setNote(event.target.value)} placeholder={operation === "advise" ? "Optional note (saved on acknowledge or reject)" : "Optional rejection note"} className="min-w-0 flex-1 rounded border px-3 py-2 text-sm sm:flex-none" />
			<button type="button" disabled={busy} onClick={() => void reject()} className="rounded border border-red-700 px-4 py-2 text-sm font-medium text-red-700 disabled:opacity-50">Reject suggestion</button>
		</div> : <p className="text-sm text-gray-500">This suggestion was {suggestion.status}{suggestion.reviewed_at ? ` on ${new Date(suggestion.reviewed_at).toLocaleString()}` : ""}{suggestion.review_note ? `: “${suggestion.review_note}”` : "."}</p>}
	</div>;
}
