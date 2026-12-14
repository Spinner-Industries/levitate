"use client";

import { useEffect, useMemo, useState } from "react";
import CatalogTypePage, { CatalogTypeConfig, formNumber, formText } from "@/app/admin/data/catalog-type-page";
import { InlineConfirm, useInlineConfirm } from "@/app/admin/inline-confirm";
import { api, GoBandType, GoEquipment, GoGym, GoMachineType, GymInput, GymInventoryInput, GymInventoryItem } from "@/lib/api";
import { goGymDeleteBlockedReason, goGymDescription, goGymMergeConfirmation, inventoryItemLabel, toggleInventoryID } from "@/lib/reference-lists.mjs";

function location(row: GoGym) {
	return [row.city, row.region, row.country].filter(Boolean).join(", ") || "—";
}

function MergeAction({ row, refresh, busy }: { row: GoGym; refresh: () => Promise<void>; busy: boolean }) {
	const [open, setOpen] = useState(false);
	const [gyms, setGyms] = useState<GoGym[]>([]);
	const [query, setQuery] = useState("");
	const [target, setTarget] = useState<GoGym | null>(null);
	const [error, setError] = useState("");
	const confirmAction = useInlineConfirm();
	const candidates = useMemo(() => gyms.filter((gym) => gym.id !== row.id && `${gym.name} ${location(gym)}`.toLowerCase().includes(query.toLowerCase())), [gyms, query, row.id]);
	const start = async () => { setOpen(true); setTarget(null); confirmAction.cancel(); setQuery(""); setError(""); try { setGyms(await api.listAdminGyms()); } catch (reason) { setError(reason instanceof Error ? reason.message : "Could not load gyms."); } };
	const merge = async (into: GoGym) => {
		try { await api.mergeAdminGym(row.id, into.id); setOpen(false); await refresh(); } catch (reason) { setError(reason instanceof Error ? reason.message : "Merge failed."); }
	};
	return <>
		<button type="button" disabled={busy} onClick={() => void start()} className="rounded border px-2 py-1 text-xs">Merge</button>
		{open && <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 p-4" role="dialog" aria-modal="true" aria-label={`Merge ${row.name}`}>
			<div className="w-full max-w-xl space-y-3 rounded-lg bg-white p-5 text-left shadow-xl">
				<h2 className="text-lg font-semibold">Merge {row.name}</h2>
				<p className="text-sm text-gray-600">Choose the gym that should survive. Members and workout logs move to it.</p>
				<input autoFocus value={query} onChange={(event) => { setQuery(event.target.value); setTarget(null); confirmAction.cancel(); }} placeholder="Search other gyms" className="w-full rounded border px-3 py-2 text-sm" />
				<div className="max-h-56 overflow-y-auto rounded border">
					{candidates.map((gym) => <button type="button" key={gym.id} onClick={() => { setTarget(gym); confirmAction.cancel(); }} className={`block w-full border-b px-3 py-2 text-left text-sm last:border-0 ${target?.id === gym.id ? "bg-blue-50" : "hover:bg-gray-50"}`}>
						<span className="font-medium">{gym.name}</span> <span className="text-gray-500">{location(gym)} · {gym.member_count} members · {gym.workout_log_count} logs</span>
					</button>)}
					{!candidates.length && <p className="px-3 py-5 text-center text-sm text-gray-500">No other gyms match.</p>}
				</div>
				{target && <p className="rounded bg-amber-50 p-3 text-sm text-amber-900">{goGymMergeConfirmation(row, target)}</p>}
				{error && <p className="text-sm text-red-600">{error}</p>}
				<InlineConfirm state={confirmAction} />
				{!confirmAction.pending && <div className="flex justify-end gap-2"><button type="button" onClick={() => setOpen(false)} className="rounded border px-3 py-1.5 text-sm">Cancel</button><button type="button" disabled={!target} onClick={() => target && confirmAction.ask("This cannot be undone.", "Merge and delete duplicate", () => merge(target))} className="rounded bg-red-700 px-3 py-1.5 text-sm font-medium text-white disabled:opacity-50">Merge and delete duplicate</button></div>}
			</div>
		</div>}
	</>;
}

type InventoryOption = { id: string; label: string };

function InventoryMultiSelect({ label, options, selected, onChange }: { label: string; options: InventoryOption[]; selected: string[]; onChange: (ids: string[]) => void }) {
	return <fieldset className="rounded border bg-white p-3">
		<legend className="px-1 text-sm font-semibold">{label}</legend>
		<div className="max-h-44 space-y-1 overflow-y-auto">
			{options.map((option) => <label key={option.id} className="flex items-center gap-2 text-sm"><input type="checkbox" checked={selected.includes(option.id)} onChange={() => onChange(toggleInventoryID(selected, option.id))} />{option.label}</label>)}
			{options.length === 0 && <p className="text-xs text-gray-500">No catalog entries.</p>}
		</div>
	</fieldset>;
}

function InventoryEditor({ gym }: { gym: GoGym }) {
	const [machines, setMachines] = useState<InventoryOption[]>([]);
	const [bands, setBands] = useState<InventoryOption[]>([]);
	const [equipment, setEquipment] = useState<InventoryOption[]>([]);
	const [selected, setSelected] = useState<GymInventoryInput>({ machine_types: [], band_types: [], equipment: [] });
	const [loading, setLoading] = useState(true);
	const [busy, setBusy] = useState(false);
	const [error, setError] = useState("");
	const [saved, setSaved] = useState(false);

	useEffect(() => {
		Promise.all([api.listAdminMachineTypes(), api.listAdminBandTypes(), api.listEquipment(), api.getGymInventory(gym.id)])
			.then(([machineRows, bandRows, equipmentRows, inventory]) => {
				setMachines(machineRows.map((item: GoMachineType) => ({ id: item.id, label: inventoryItemLabel("machine_type", item) })));
				setBands(bandRows.map((item: GoBandType) => ({ id: item.id, label: inventoryItemLabel("band_type", item) })));
				setEquipment(equipmentRows.map((item: GoEquipment) => ({ id: item.id, label: inventoryItemLabel("equipment", item) })));
				setSelected({ machine_types: inventory.machine_types.filter((item) => item.status === "approved").map((item) => item.item_id), band_types: inventory.band_types.filter((item) => item.status === "approved").map((item) => item.item_id), equipment: inventory.equipment.filter((item) => item.status === "approved").map((item) => item.item_id) });
			})
			.catch((reason) => setError(reason instanceof Error ? reason.message : "Could not load inventory."))
			.finally(() => setLoading(false));
	}, [gym.id]);

	const save = async () => {
		setBusy(true); setError(""); setSaved(false);
		try { await api.replaceGymInventory(gym.id, selected); setSaved(true); } catch (reason) { setError(reason instanceof Error ? reason.message : "Could not save inventory."); } finally { setBusy(false); }
	};

	return <section className="space-y-3 border-t pt-3">
		<div><h3 className="font-semibold">Inventory</h3><p className="text-xs text-gray-500">Choose the machines, bands, and equipment available at this gym.</p></div>
		{loading ? <div className="h-24 animate-pulse rounded bg-gray-100" /> : <div className="grid gap-3 md:grid-cols-3">
			<InventoryMultiSelect label="Machines" options={machines} selected={selected.machine_types} onChange={(ids) => { setSaved(false); setSelected({ ...selected, machine_types: ids }); }} />
			<InventoryMultiSelect label="Bands" options={bands} selected={selected.band_types} onChange={(ids) => { setSaved(false); setSelected({ ...selected, band_types: ids }); }} />
			<InventoryMultiSelect label="Equipment" options={equipment} selected={selected.equipment} onChange={(ids) => { setSaved(false); setSelected({ ...selected, equipment: ids }); }} />
		</div>}
		<div className="flex items-center gap-3"><button type="button" disabled={busy || loading} onClick={() => void save()} className="rounded bg-blue-700 px-3 py-1 text-xs font-medium text-white disabled:opacity-50">{busy ? "Saving…" : "Save inventory"}</button>{saved && <span role="status" className="text-xs text-green-700">Inventory saved.</span>}</div>
		{error && <p role="alert" className="text-xs text-red-600">{error}</p>}
	</section>;
}

function SuggestedInventory() {
	const [items, setItems] = useState<GymInventoryItem[]>([]);
	const [loading, setLoading] = useState(true);
	const [busy, setBusy] = useState<string | null>(null);
	const [error, setError] = useState("");
	useEffect(() => { api.listPendingGymInventory().then(setItems).catch((reason) => setError(reason instanceof Error ? reason.message : "Could not load suggestions.")).finally(() => setLoading(false)); }, []);
	const review = async (item: GymInventoryItem, approve: boolean) => {
		setBusy(item.id); setError("");
		try { if (approve) await api.approveGymInventory(item.id); else await api.rejectGymInventory(item.id); setItems((current) => current.filter((row) => row.id !== item.id)); window.dispatchEvent(new Event("catalog-submissions-changed")); } catch (reason) { setError(reason instanceof Error ? reason.message : "Review failed."); } finally { setBusy(null); }
	};
	return <section className="space-y-2">
		<h2 className="text-lg font-semibold">Suggested by members {items.length > 0 && <span className="ml-1 rounded-full bg-amber-100 px-2 text-sm text-amber-800">{items.length}</span>}</h2>
		<p className="text-sm text-gray-500">Review equipment members say is available at their gym.</p>
		{error && <p role="alert" className="text-sm text-red-600">{error}</p>}
		{loading ? <div className="h-20 animate-pulse rounded bg-gray-100" /> : items.length === 0 ? <p className="rounded border px-3 py-4 text-sm text-gray-500">No pending inventory suggestions.</p> : <ul className="divide-y rounded border border-amber-200 bg-amber-50">
			{items.map((item) => <li key={item.id} className="flex flex-wrap items-center gap-3 px-3 py-2 text-sm"><span><strong>{item.gym_name}</strong> · {item.name}</span><span className="text-xs text-gray-500">suggested by {item.submitted_by_name || item.submitted_by || "unknown member"}</span><span className="ml-auto flex gap-2"><button type="button" disabled={busy === item.id} onClick={() => void review(item, false)} className="rounded border border-red-700 bg-white px-2 py-1 text-xs text-red-700 disabled:opacity-50">Reject</button><button type="button" disabled={busy === item.id} onClick={() => void review(item, true)} className="rounded bg-green-700 px-2 py-1 text-xs text-white disabled:opacity-50">Approve</button></span></li>)}
		</ul>}
	</section>;
}

const CONFIG: CatalogTypeConfig<GoGym, GymInput> = {
	title: "Gyms", description: "Shared gym catalog, user submissions, membership counts, and workout-log references.", noun: "gym",
	fields: [
		{ key: "name", label: "Name", required: true }, { key: "address", label: "Address" }, { key: "city", label: "City" },
		{ key: "region", label: "Region" }, { key: "country", label: "Country" }, { key: "latitude", label: "Latitude", type: "number" },
		{ key: "longitude", label: "Longitude", type: "number" }, { key: "website", label: "Website" },
	],
	columns: [
		{ label: "Name", render: (row) => <span className="font-medium">{row.name}</span> }, { label: "Location", render: location },
		{ label: "Members", render: (row) => row.member_count }, { label: "Workout logs", render: (row) => row.workout_log_count },
	],
	submissions: (value) => value.gyms, describe: goGymDescription,
	toInput: (form) => ({ name: form.name.trim(), address: formText(form, "address"), city: formText(form, "city"), region: formText(form, "region"), country: formText(form, "country"), latitude: formNumber(form, "latitude"), longitude: formNumber(form, "longitude"), website: formText(form, "website") }),
	list: api.listAdminGyms, create: api.createAdminGym, update: api.updateAdminGym,
	remove: async (id) => { await api.deleteAdminGym(id); }, approve: api.approveGym, reject: api.rejectGym,
	removeBlockedReason: goGymDeleteBlockedReason,
	extraActions: (row, refresh, busy) => <MergeAction row={row} refresh={refresh} busy={busy} />,
	editExtra: (row) => <InventoryEditor gym={row} />,
};

export default function AdminGymsPage() { return <div className="space-y-6"><SuggestedInventory /><CatalogTypePage config={CONFIG} /></div>; }
