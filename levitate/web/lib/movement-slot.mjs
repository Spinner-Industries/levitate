// Movement slots (ADR 039): a workout entry that names only a movement, shown
// as "Any <movement>"; the trainee picks the exercise at workout time. Sets
// and reps are shared, and the target weight is set per equipment type, per
// set. Formatting for the admin's read-only workout view.

export function isMovementSlot(exercise) {
  return exercise?.slot_kind === "movement";
}

export function slotTitle(exercise) {
  return `Any ${exercise.movement_name || exercise.exercise_name}`;
}

/**
 * Body-area slots (ADR 041) name one or more muscle groups; the trainee picks
 * a movement and exercise that trains them, e.g. "Any Hamstrings + Hips / Glutes".
 */
export function isBodyAreaSlot(exercise) {
  return exercise?.slot_kind === "body_area";
}

export function bodyAreaSlotTitle(exercise) {
  return exercise.muscle_groups?.length ? `Any ${exercise.muscle_groups.join(" + ")}` : slotTitle(exercise);
}

/** "cable_pulley" → "Cable Pulley". */
export function equipmentLabel(equipment) {
  return equipment.replace(/_/g, " ").replace(/\b\w/g, (c) => c.toUpperCase());
}

function formatWeight(weight, unit) {
  return `${Number.isInteger(weight) ? weight : Number(weight.toFixed(2))} ${unit}`;
}

/**
 * One row per equipment type with a load on any set, in label order, giving
 * that equipment's weight for each set ("—" where none was prescribed).
 */
export function slotLoadRows(sets) {
  const ordered = [...(sets ?? [])].sort((a, b) => a.set_index - b.set_index);
  const equipment = new Set();
  for (const set of ordered) for (const load of set.loads ?? []) equipment.add(load.equipment_type);
  return [...equipment]
    .sort((a, b) => equipmentLabel(a).localeCompare(equipmentLabel(b)))
    .map((type) => ({
      equipment: type,
      label: equipmentLabel(type),
      weights: ordered.map((set) => {
        const load = (set.loads ?? []).find((l) => l.equipment_type === type);
        return load ? formatWeight(load.target_weight, load.target_weight_unit) : "—";
      }),
    }));
}

/** The default exercise's name, or null when the slot has none. */
export function slotDefaultName(exercise) {
  if (!exercise.default_exercise_id) return null;
  return (
    exercise.default_exercise_name ??
    exercise.options?.find((o) => o.exercise_id === exercise.default_exercise_id)?.name ??
    exercise.default_exercise_id
  );
}

/** Names of the exercises the author hid, falling back to their ids. */
export function slotHiddenNames(exercise) {
  if (exercise.excluded_exercises?.length) return exercise.excluded_exercises.map((e) => e.name);
  return exercise.excluded_exercise_ids ?? [];
}
