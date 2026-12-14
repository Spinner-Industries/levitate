"use client";

import { useEffect, useMemo, useState } from "react";
import Link from "next/link";
import CatalogTable, { CatalogColumn, CatalogFilter } from "@/app/admin/catalog-table";
import { InlineConfirm, selectionKey, useInlineConfirm } from "@/app/admin/inline-confirm";
import { api, CatalogSuggestion, GoExerciseFamily, GoMovement } from "@/lib/api";
import { familyRelink } from "@/lib/family-relink.mjs";
import { aliasSuggestion } from "@/lib/exercise-aliases.mjs";
import { adviceText, approvableSuggestions, bulkApproveMessage, bulkConfirmMessage, bulkFailures, bulkMessage, suggestionSearchText, suggestionTitle, DEFAULT_SUGGESTION_STATUS } from "@/lib/catalog-suggestions.mjs";

const COLUMNS: CatalogColumn<CatalogSuggestion>[] = [
	{ key: "name", label: "Suggestion", group: "Identity", required: true, value: (row) => suggestionTitle(row) },
	{ key: "operation", label: "Operation", group: "Decision", value: (row) => row.operation },
	{ key: "confidence", label: "Confidence", group: "Decision", value: (row) => row.confidence },
	{ key: "rationale", label: "Rationale", group: "Decision", value: (row) => row.rationale },
	{ key: "advice", label: "Advice (field: current → proposed)", group: "Decision", value: (row) => adviceText(row) },
	{ key: "status", label: "Status", group: "Decision", value: (row) => row.status },
	{ key: "related_entity_id", label: "Merge loser", group: "Identity", value: (row) => row.related_entity_id },
	{ key: "created_at", label: "Created", group: "Audit", value: (row) => new Date(row.created_at).getTime(), render: (row) => new Date(row.created_at).toLocaleString() },
];

const FILTERS: CatalogFilter<CatalogSuggestion>[] = [
	{ key: "status", label: "Statuses", value: (row) => row.status, defaultValue: DEFAULT_SUGGESTION_STATUS },
	{ key: "operation", label: "Operations", value: (row) => row.operation },
	{ key: "confidence", label: "Confidence", value: (row) => row.confidence },
];

/** One entity type's catalog-cleaner suggestions, shown under that type's admin heading. */
export default function SuggestionsList({ entityType }: { entityType: CatalogSuggestion["entity_type"] }) {
	const [rows, setRows] = useState<CatalogSuggestion[]>([]);
	const [loading, setLoading] = useState(true);
	const [error, setError] = useState("");
	const [message, setMessage] = useState("");
	const [failedRows, setFailedRows] = useState<{ id: string; title: string; reason: string }[]>([]);
	const [busy, setBusy] = useState<"approve" | "reject" | null>(null);
	const confirmAction = useInlineConfirm();
	// A family relink is shown by name: the family, and the movement it moves
	// from and to (ADR 041); an alias suggestion by the family and the aliases
	// it adds (ADR 068).
	const [families, setFamilies] = useState<GoExerciseFamily[]>([]);
	const [movements, setMovements] = useState<GoMovement[]>([]);

	useEffect(() => {
		api.listCatalogSuggestions({ entity_type: entityType }).then(setRows).catch((reason) => setError(reason instanceof Error ? reason.message : "Failed to load suggestions.")).finally(() => setLoading(false));
		if (entityType !== "family") return;
		api.listExerciseFamilies().then(setFamilies).catch(() => setFamilies([]));
		api.listAdminMovements({}).then(setMovements).catch(() => setMovements([]));
	}, [entityType]);

	const columns = useMemo<CatalogColumn<CatalogSuggestion>[]>(() => {
		if (entityType !== "family") return COLUMNS;
		const relink = (row: CatalogSuggestion) => familyRelink(row, families, movements);
		const aliases = (row: CatalogSuggestion) => aliasSuggestion(row, families);
		return [
			COLUMNS[0],
			{ key: "family", label: "Exercise", group: "Identity", value: (row) => relink(row)?.familyName ?? aliases(row)?.familyName ?? "" },
			{ key: "from_movement", label: "From movement", group: "Decision", value: (row) => relink(row)?.fromMovement ?? "" },
			{ key: "to_movement", label: "To movement", group: "Decision", value: (row) => relink(row)?.toMovement ?? "" },
			{ key: "aliases", label: "Proposed aliases", group: "Decision", value: (row) => aliases(row)?.aliases.join(", ") ?? "" },
			...COLUMNS.slice(1),
		];
	}, [entityType, families, movements]);

	// Bulk approve applies every selected pending suggestion. Judgment calls (a
	// merge, a delete) are applied as proposed — a merge keeps the suggested
	// winner — so they are confirmed first; open one to pick a different winner.
	async function bulkApprove(selected: CatalogSuggestion[], clear: () => void) {
		const eligible = approvableSuggestions(selected) as CatalogSuggestion[];
		setBusy("approve");
		const approved: string[] = [];
		const failures: { row: CatalogSuggestion; reason: string }[] = [];
		for (const suggestion of eligible) {
			try { await api.approveCatalogSuggestion(suggestion.id); approved.push(suggestion.id); } catch (reason) { failures.push({ row: suggestion, reason: reason instanceof Error ? reason.message : "unknown error" }); }
		}
		setRows((current) => current.map((row) => approved.includes(row.id) ? { ...row, status: "approved" } : row));
		setMessage(bulkApproveMessage(approved.length, failures));
		setFailedRows(bulkFailures(failures));
		if (!failures.length) clear();
		setBusy(null);
		reload();
	}

	// An approval can reject other suggestions server-side (a merge, a row sent
	// to the trash), so the list is read again after a bulk action.
	function reload() {
		api.listCatalogSuggestions({ entity_type: entityType }).then(setRows).catch(() => {});
	}

	async function bulkReject(selected: CatalogSuggestion[], clear: () => void) {
		setBusy("reject");
		const rejected: string[] = [];
		const failures: { row: CatalogSuggestion; reason: string }[] = [];
		for (const suggestion of selected) {
			try { await api.rejectCatalogSuggestion(suggestion.id, ""); rejected.push(suggestion.id); } catch (reason) { failures.push({ row: suggestion, reason: reason instanceof Error ? reason.message : "unknown error" }); }
		}
		setRows((current) => current.map((row) => rejected.includes(row.id) ? { ...row, status: "rejected" } : row));
		setMessage(bulkMessage("Rejected", rejected.length, failures));
		setFailedRows(bulkFailures(failures));
		if (!failures.length) clear();
		setBusy(null);
		reload();
	}

	const bulkButton = "h-9 rounded px-3 text-sm font-medium text-white disabled:opacity-50";

	return <div className="space-y-5">
		<div><h1 className="text-3xl font-bold capitalize">{entityType === "family" ? "Family suggestions" : `${entityType} suggestions`}</h1><p className="mt-1 text-sm text-gray-500">{entityType === "family" ? "Review catalog-cleaner proposals to move exercises under movement patterns, or to give them the other names people know them by, before they reach the catalog." : `Review catalog-cleaner proposals for ${entityType}s before they reach the catalog.`}</p></div>
		{message && <p role="status" className="text-sm text-gray-700">{message}</p>}
		{failedRows.length > 0 && <ul role="alert" aria-label="Suggestions that failed" className="space-y-1 rounded border border-red-200 bg-red-50 p-3 text-sm text-red-800">
			{failedRows.map((failure) => <li key={failure.id}><Link href={`/admin/review/suggestions/${failure.id}`} className="font-medium underline">{failure.title}</Link>: {failure.reason}</li>)}
		</ul>}
		{loading ? <div className="h-40 animate-pulse rounded-lg bg-gray-100" /> : error ? <p className="text-red-600">{error}</p> : <CatalogTable rows={rows} columns={columns} defaultColumns={entityType === "family" ? ["name", "family", "from_movement", "to_movement", "aliases", "rationale", "status"] : ["name", "operation", "confidence", "rationale", "advice", "status"]} filters={FILTERS} searchText={(row) => suggestionSearchText(row)} storageKey={entityType === "family" ? "levitate_admin_family_suggestion_columns" : "levitate_admin_suggestion_columns"} editHref={(row) => `/admin/review/suggestions/${row.id}`} emptyText={`No ${entityType} suggestions match these filters.`} selectable={(row) => row.status === "pending"} bulkActions={(selected, clear) => <>
			<button type="button" disabled={busy !== null || !approvableSuggestions(selected).length} onClick={() => bulkConfirmMessage("approve", selected) ? confirmAction.ask(bulkConfirmMessage("approve", selected), "Confirm approve", () => bulkApprove(selected, clear), selectionKey(selected.map((row) => row.id))) : void bulkApprove(selected, clear)} className={`${bulkButton} bg-blue-700`}>{busy === "approve" ? "Approving…" : `Bulk approve (${approvableSuggestions(selected).length})`}</button>
			<button type="button" disabled={busy !== null} onClick={() => confirmAction.ask(bulkConfirmMessage("reject", selected), "Confirm reject", () => bulkReject(selected, clear), selectionKey(selected.map((row) => row.id)))} className={`${bulkButton} bg-red-700`}>{busy === "reject" ? "Rejecting…" : "Bulk reject"}</button>
			<InlineConfirm state={confirmAction} id={selectionKey(selected.map((row) => row.id))} />
		</>} />}
	</div>;
}
