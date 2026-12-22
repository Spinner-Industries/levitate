export function applicableExerciseFields(exerciseType, resistanceType) {
  const hasResistance = exerciseType === "set" || exerciseType === "timer";
  return {
    suggestedReps: exerciseType === "set",
    suggestedDuration: exerciseType === "timer",
    suggestedDistance: exerciseType === "distance",
    distanceUnit: exerciseType === "distance",
    resistanceType: hasResistance,
    weightType: hasResistance && resistanceType === "weight",
    bandType: hasResistance && resistanceType === "band",
    machineType: hasResistance && resistanceType === "machine",
    equipment: hasResistance && resistanceType === "bodyweight",
  };
}

// An exercise definition is either; only a workout exercise pins a side.
export const EXERCISE_LATERALITIES = ["bilateral", "unilateral"];

// What a person reads for a laterality. The stored values stay `bilateral` and
// `unilateral`; a screen shows the words the iOS app uses for them.
const LATERALITY_NAMES = { bilateral: "Both sides", unilateral: "Each side separately", left: "Left side only", right: "Right side only" };

/** The name a select option shows for a laterality value. */
export function lateralityName(laterality) {
  return LATERALITY_NAMES[laterality] ?? laterality;
}

const LATERALITY_LABELS = { bilateral: "both sides", unilateral: "each side separately", left: "left only", right: "right only" };

/** The badge label for a laterality, falling back to is_bilateral from an older API. */
export function lateralityLabel(laterality, isBilateral) {
  return LATERALITY_LABELS[laterality] ?? (isBilateral ? LATERALITY_LABELS.bilateral : LATERALITY_LABELS.unilateral);
}

const integerOrNull = (value) => value === "" ? null : Number.parseInt(value, 10);
const numberOrNull = (value) => value === "" ? null : Number(value);
const stringOrNull = (value) => value || null;

export function exerciseUpdateBody(form) {
  const fields = applicableExerciseFields(form.exerciseType, form.resistanceType);
  return {
    name: form.name,
    movement_id: stringOrNull(form.movementId),
    movement_name: form.movementName,
    exercise_type: form.exerciseType,
    suggested_sets: integerOrNull(form.suggestedSets),
    suggested_reps: fields.suggestedReps ? integerOrNull(form.suggestedReps) : null,
    resistance_type: fields.resistanceType ? stringOrNull(form.resistanceType) : null,
    weight_type: fields.weightType ? stringOrNull(form.weightType) : null,
    band_type_id: fields.bandType ? stringOrNull(form.bandTypeId) : null,
    machine_type_id: fields.machineType ? stringOrNull(form.machineTypeId) : null,
    equipment_id: fields.equipment ? stringOrNull(form.equipmentId) : null,
    laterality: form.laterality,
    suggested_duration: fields.suggestedDuration ? integerOrNull(form.suggestedDuration) : null,
    suggested_distance: fields.suggestedDistance ? numberOrNull(form.suggestedDistance) : null,
    distance_unit: fields.distanceUnit ? stringOrNull(form.distanceUnit) : null,
    notes: stringOrNull(form.notes),
    catalog_status: form.catalogStatus,
    // The server refuses the save as stale if another tab has saved since this form loaded.
    expected_updated_at: stringOrNull(form.updatedAt),
  };
}

// The api client's errors end in "→ <status>"; match the suffix so a 401 inside an exercise id doesn't count.
export function exerciseLoadError(error) {
  const message = error instanceof Error ? error.message : "";
  if (/→ 401$/.test(message)) return { message: "Sign in to edit this exercise.", signIn: true };
  if (/→ 403$/.test(message)) return { message: "An admin account is required.", signIn: false };
  return { message: "Failed to load exercise.", signIn: false };
}
