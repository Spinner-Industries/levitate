// Exercise families (ADR 040): an exercise ("Deadlift") and its equipment
// versions. A family slot is shown as "<Exercise> — any equipment"; the
// trainee picks the equipment at workout time. Formatting for the admin's
// read-only workout view, and the exercise admin's "Add equipment version".

import { equipmentLabel } from "./movement-slot.mjs";

export function isFamilySlot(exercise) {
  return exercise?.slot_kind === "family";
}

export function familySlotTitle(exercise) {
  return `${exercise.exercise_name || exercise.movement_name} — any equipment`;
}

/** A version's label: its equipment, else its name (an older server). */
function versionLabel(ref) {
  return ref.equipment_type ? equipmentLabel(ref.equipment_type) : ref.name;
}

/** The hidden versions by equipment, falling back to their ids. */
export function familyHiddenLabels(exercise) {
  if (exercise.excluded_exercises?.length) return exercise.excluded_exercises.map(versionLabel);
  return exercise.excluded_exercise_ids ?? [];
}

/** The default version's equipment, or null when the slot has none. */
export function familyDefaultLabel(exercise) {
  if (!exercise.default_exercise_id) return null;
  const option = exercise.options?.find((o) => o.exercise_id === exercise.default_exercise_id);
  if (option) return versionLabel(option);
  return exercise.default_exercise_name ?? exercise.default_exercise_id;
}

/** Free-weight implements an equipment version can use (server weight types). */
export const VARIANT_WEIGHT_TYPES = ["barbell", "dumbbell", "kettlebell", "landmine", "ez_bar", "trap_bar", "cable_pulley"];
export const VARIANT_RESISTANCE_TYPES = ["weight", "machine", "band", "bodyweight"];

/**
 * The POST /exercises/{id}/variants body for the form: only the fields the
 * resistance type uses, blanks as null. Null when the form is incomplete.
 */
export function variantBody(form) {
  if (!form.resistanceType) return null;
  if (form.resistanceType === "weight" && !form.weightType) return null;
  const pick = (type, value) => (form.resistanceType === type && value ? value : null);
  return {
    resistance_type: form.resistanceType,
    weight_type: pick("weight", form.weightType),
    band_type_id: pick("band", form.bandTypeId),
    machine_type_id: pick("machine", form.machineTypeId),
    equipment_id: pick("bodyweight", form.equipmentId),
  };
}

/** The existing version's id from a 409 body, or null. */
export function variantConflictId(body) {
  try {
    return JSON.parse(body)?.exercise_id ?? null;
  } catch {
    return null;
  }
}

/**
 * The family's versions as the exercise admin lists them, by equipment, with
 * the exercise being edited marked.
 */
export function familyVersionRows(family, currentId) {
  return (family?.versions ?? [])
    .map((v) => ({
      id: v.exercise_id,
      label: v.equipment_type ? equipmentLabel(v.equipment_type) : equipmentLabel(v.resistance_type ?? "") || "No equipment",
      status: v.catalog_status,
      isCustom: v.is_custom,
      isCurrent: v.exercise_id === currentId,
    }))
    .sort((a, b) => a.label.localeCompare(b.label));
}
