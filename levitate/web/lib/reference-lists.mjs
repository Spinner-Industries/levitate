// Admin "Catalog data" pages: the lookup lists behind the catalog.
//
// The five simple lists share one page, driven by this metadata. The flags must
// match db.ReferenceLists in levitate/api/internal/db/reference_lists.go.
export const REFERENCE_LISTS = {
  equipment: {
    title: "Equipment",
    description: "Optional equipment a bodyweight exercise can use (TRX, rings, pull-up bar).",
    usageNoun: "exercise",
    hasLabel: false, hasSortOrder: true, hasActive: true, referencedByName: false, hasBodyRegion: false,
  },
  muscles: {
    title: "Muscles",
    description: "Muscles a movement can target as primary or secondary. Renaming one updates every linked movement.",
    usageNoun: "movement link",
    hasLabel: false, hasSortOrder: false, hasActive: false, referencedByName: false, hasBodyRegion: true,
  },
  sports: {
    title: "Sports",
    description: "Sports a workout can be tagged with.",
    usageNoun: "workout",
    hasLabel: true, hasSortOrder: true, hasActive: true, referencedByName: false, hasBodyRegion: false,
  },
  "resistance-types": {
    title: "Resistance types",
    description: "How an exercise is loaded. The app has built-in behavior keyed on each name (weight, band, machine, bodyweight), so a new type gets no special handling; relabel or reorder instead.",
    usageNoun: "exercise",
    hasLabel: true, hasSortOrder: true, hasActive: true, referencedByName: true, hasBodyRegion: false,
  },
  "weight-types": {
    title: "Weight types",
    description: "The kind of free weight an exercise uses (barbell, dumbbell, kettlebell).",
    usageNoun: "exercise",
    hasLabel: true, hasSortOrder: true, hasActive: true, referencedByName: true, hasBodyRegion: false,
  },
};

// MuscleMap's regions, the Muscle case names the muscles.body_region CHECK
// allows (catalog rule M7). Every muscle is drawn as one of these.
export const BODY_REGIONS = [
  "abs", "adductors", "ankles", "biceps", "calves", "chest", "deltoids", "feet",
  "forearm", "frontDeltoid", "gluteal", "hamstring", "hands", "head", "hipFlexors",
  "innerQuad", "knees", "lowerAbs", "lowerBack", "lowerChest", "lowerTrapezius",
  "neck", "obliques", "outerQuad", "quadriceps", "rearDeltoid", "rhomboids",
  "rotatorCuff", "serratus", "tibialis", "trapezius", "triceps", "upperAbs",
  "upperBack", "upperChest", "upperTrapezius",
];

// Sidebar order for the Catalog data section. Bands and machines have their own
// pages because they carry more fields and user submissions.
export const CATALOG_DATA_LINKS = [
  { href: "/admin/data/equipment", label: "Equipment" },
  { href: "/admin/data/machines", label: "Machines", submissions: "machine_types" },
  { href: "/admin/data/bands", label: "Bands", submissions: "band_types" },
	{ href: "/admin/data/gyms", label: "Gyms", submissions: "gyms" },
  { href: "/admin/data/muscles", label: "Muscles" },
  { href: "/admin/data/sports", label: "Sports" },
  { href: "/admin/data/resistance-types", label: "Resistance types" },
  { href: "/admin/data/weight-types", label: "Weight types" },
];

export function plural(count, noun) {
  return `${count} ${noun}${count === 1 ? "" : "s"}`;
}

/** Other rows store this entry's name, so renaming it would orphan them. */
export function nameLocked(meta, item) {
  return meta.referencedByName && item.usage_count > 0;
}

/** Why an entry cannot be deleted, or "" when it can. */
export function deleteBlockedReason(meta, item) {
  if (item.usage_count === 0) return "";
  const alternative = meta.hasActive ? " Deactivate it instead." : "";
  return `Used by ${plural(item.usage_count, meta.usageNoun)}.${alternative}`;
}

/** Case-insensitive match on name or label. */
export function filterReferenceItems(items, query) {
  const needle = query.trim().toLowerCase();
  if (!needle) return items;
  return items.filter((item) => `${item.name} ${item.label ?? ""}`.toLowerCase().includes(needle));
}

/** The request body for a create/update, carrying only the fields the list has. */
export function referenceInput(meta, draft) {
  const input = { name: draft.name.trim() };
  if (meta.hasLabel && draft.label?.trim()) input.label = draft.label.trim();
  if (meta.hasSortOrder && draft.sort_order !== "" && draft.sort_order != null && Number.isFinite(Number(draft.sort_order))) input.sort_order = Number(draft.sort_order);
  if (meta.hasActive && typeof draft.is_active === "boolean") input.is_active = draft.is_active;
  if (meta.hasBodyRegion && draft.body_region) input.body_region = draft.body_region;
  return input;
}

/** Pending band and machine submissions, for the sidebar badges. */
export function submissionCounts(submissions) {
  return {
    band_types: (submissions?.band_types ?? []).length,
    machine_types: (submissions?.machine_types ?? []).length,
		gyms: (submissions?.gyms ?? []).length + (submissions?.gym_inventory ?? 0),
  };
}

export function inventoryItemLabel(kind, item) {
	if (kind === "machine_type") return [item.brand, item.name].filter(Boolean).join(" ");
	if (kind === "band_type") return `${item.company} ${item.color} (${item.resistance_level})`;
	return item.name;
}

export function toggleInventoryID(ids, id) {
	return ids.includes(id) ? ids.filter((value) => value !== id) : [...ids, id];
}

/** Replaces the row with the same id in place, or appends it when it isn't listed yet. */
export function upsertByID(rows, row) {
	return rows.some((item) => item.id === row.id) ? rows.map((item) => item.id === row.id ? row : item) : [...rows, row];
}

export function goGymDescription(gym) {
	const place = [gym.city, gym.region, gym.country].filter(Boolean).join(", ");
	return place ? `${gym.name} ${place}` : gym.name;
}

export function goGymDeleteBlockedReason(gym) {
	if (gym.member_count === 0 && gym.workout_log_count === 0) return "";
	return `Merge this gym instead; it has ${plural(gym.member_count, "member")} and ${plural(gym.workout_log_count, "workout log")}.`;
}

export function goGymMergeConfirmation(from, into) {
	return `Move ${plural(from.member_count, "member")} and ${plural(from.workout_log_count, "workout log")} from ${from.name} into ${into.name}, then delete ${from.name}`;
}

/** Empty strings become null and numeric fields become numbers, for band/machine forms. */
export function nullableText(value) {
  const trimmed = (value ?? "").trim();
  return trimmed ? trimmed : null;
}

export function nullableNumber(value) {
  const trimmed = String(value ?? "").trim();
  if (!trimmed) return null;
  const number = Number(trimmed);
  return Number.isFinite(number) ? number : null;
}
