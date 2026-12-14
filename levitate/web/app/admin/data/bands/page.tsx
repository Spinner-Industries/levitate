"use client";

import CatalogTypePage, { CatalogTypeConfig, formText } from "@/app/admin/data/catalog-type-page";
import { api, BandTypeInput, GoBandType } from "@/lib/api";

const CONFIG: CatalogTypeConfig<GoBandType, BandTypeInput> = {
	title: "Bands",
	description: "Resistance bands users can pick for band exercises. Users can also submit their own; approve them here to add them to the catalog.",
	noun: "band",
	fields: [
		{ key: "company", label: "Company", required: true, placeholder: "Rogue" },
		{ key: "color", label: "Color", required: true, placeholder: "Red" },
		{ key: "resistance_level", label: "Resistance level", required: true, placeholder: "Light / 15–35 lb" },
		{ key: "swatch_hex", label: "Swatch", type: "color" },
	],
	columns: [
		{ label: "Band", render: (row) => <span className="inline-flex items-center gap-2"><span aria-hidden className="h-4 w-4 rounded-full border" style={{ backgroundColor: row.swatch_hex ?? "transparent" }} />{row.color}</span> },
		{ label: "Company", render: (row) => row.company },
		{ label: "Resistance", render: (row) => row.resistance_level },
	],
	submissions: (value) => value.band_types,
	describe: (row) => `${row.company} ${row.color} (${row.resistance_level})`,
	toInput: (form) => ({
		company: form.company.trim(),
		color: form.color.trim(),
		resistance_level: form.resistance_level.trim(),
		swatch_hex: formText(form, "swatch_hex"),
	}),
	list: () => api.listAdminBandTypes(),
	create: (input) => api.createAdminBandType(input),
	update: (id, input) => api.updateAdminBandType(id, input),
	remove: (id) => api.softDeleteAdminBandType(id),
	approve: (id) => api.approveBandType(id),
	reject: (id, note) => api.rejectBandType(id, note),
};

export default function AdminBandsPage() {
	return <CatalogTypePage config={CONFIG} />;
}
