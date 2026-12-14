"use client";

import CatalogTypePage, { CatalogTypeConfig, formNumber, formText } from "@/app/admin/data/catalog-type-page";
import { api, GoMachineType, MachineTypeInput } from "@/lib/api";

/** "View on lifefitness.com ↗": the host tells the admin where the link goes. */
function productLink(url: string | null | undefined) {
	if (!url) return <span className="text-gray-400">—</span>;
	let host = url;
	try { host = new URL(url).hostname.replace(/^www\./, ""); } catch { /* show the raw value */ }
	return <a href={url} target="_blank" rel="noopener noreferrer" className="text-blue-700 underline">{host} ↗</a>;
}

function kg(value: number | null | undefined) {
	return value == null ? "—" : `${value} kg`;
}

const CONFIG: CatalogTypeConfig<GoMachineType, MachineTypeInput> = {
	title: "Machines",
	description: "Gym machines users can pick for machine exercises. Users can also submit their own; approve them here to add them to the catalog. Machine photos are reviewed on the Media page.",
	noun: "machine",
	fields: [
		{ key: "name", label: "Name", required: true, placeholder: "Seated leg press" },
		{ key: "brand", label: "Brand", placeholder: "Life Fitness" },
		{ key: "machine_category", label: "Category", placeholder: "e.g. cardio" },
		{ key: "base_weight_kg", label: "Base weight (kg)", type: "number" },
		{ key: "weight_stack_kg", label: "Weight stack (kg)", type: "number" },
		{ key: "min_weight_kg", label: "Min weight (kg)", type: "number" },
		{ key: "max_weight_kg", label: "Max weight (kg)", type: "number" },
		{ key: "weight_increment_kg", label: "Increment (kg)", type: "number" },
		{ key: "product_url", label: "Product page (https link)", placeholder: "https://www.lifefitness.com/…" },
		{ key: "notes", label: "Notes" },
	],
	columns: [
		{ label: "Name", render: (row) => <span className="font-medium">{row.name}</span> },
		{ label: "Brand", render: (row) => row.brand ?? "—" },
		{ label: "Category", render: (row) => row.machine_category ?? "—" },
		{ label: "Range", render: (row) => row.min_weight_kg == null && row.max_weight_kg == null ? kg(row.weight_stack_kg) : `${kg(row.min_weight_kg)} – ${kg(row.max_weight_kg)}` },
		{ label: "Increment", render: (row) => kg(row.weight_increment_kg) },
		{ label: "Product page", render: (row) => productLink(row.product_url) },
	],
	submissions: (value) => value.machine_types,
	describe: (row) => row.brand ? `${row.brand} ${row.name}` : row.name,
	// The admin PUT replaces every column, so the image the form doesn't edit is
	// carried over from the row rather than cleared.
	toInput: (form, current) => ({
		name: form.name.trim(),
		brand: formText(form, "brand"),
		machine_category: formText(form, "machine_category"),
		base_weight_kg: formNumber(form, "base_weight_kg"),
		weight_stack_kg: formNumber(form, "weight_stack_kg"),
		min_weight_kg: formNumber(form, "min_weight_kg"),
		max_weight_kg: formNumber(form, "max_weight_kg"),
		weight_increment_kg: formNumber(form, "weight_increment_kg"),
		notes: formText(form, "notes"),
		product_url: (form.product_url ?? "").trim(),
		image_url: current?.image_url ?? null,
	}),
	list: () => api.listAdminMachineTypes(),
	create: (input) => api.createAdminMachineType(input),
	update: (id, input) => api.updateAdminMachineType(id, input),
	remove: (id) => api.softDeleteAdminMachineType(id),
	approve: (id) => api.approveMachineType(id),
	reject: (id, note) => api.rejectMachineType(id, note),
};

export default function AdminMachinesPage() {
	return <CatalogTypePage config={CONFIG} />;
}
