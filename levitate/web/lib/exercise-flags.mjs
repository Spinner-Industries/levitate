// Helpers for the admin exercise Flags queue. Users flag a catalog exercise
// with a category (and a note for "other"); admins resolve every open flag on
// an exercise at once, so the queue groups them by exercise.

import { exerciseDisplayName } from "./exercise-naming.mjs";

export const EXERCISE_FLAGS_HREF = "/admin/exercises/flags";

/** Mirrors db.ExerciseFlagCategories, in the API's order. */
export const EXERCISE_FLAG_CATEGORIES = [
  { value: "wrong_video", label: "Wrong video" },
  { value: "wrong_muscles", label: "Wrong muscles" },
  { value: "wrong_name", label: "Wrong name" },
  { value: "wrong_equipment", label: "Wrong equipment" },
  { value: "duplicate", label: "Duplicate" },
  { value: "other", label: "Other" },
];

export function categoryLabel(category) {
  return EXERCISE_FLAG_CATEGORIES.find((c) => c.value === category)?.label ?? category ?? "";
}

/**
 * Open exercise flags grouped by exercise, most-flagged first and then most
 * recently flagged. With `category`, only exercises that were reported for it
 * are kept — with all their flags, since resolving closes every one.
 */
export function groupExerciseFlags(flags, category = "") {
  const groups = new Map();
  for (const flag of flags) {
    let group = groups.get(flag.item_id);
    if (!group) {
      group = {
        exerciseId: flag.item_id,
        name: exerciseDisplayName(flag.item_name ?? "", flag.resistance_type, flag.weight_type),
        movementName: flag.movement_name ?? "",
        flags: [],
      };
      groups.set(flag.item_id, group);
    }
    group.flags.push(flag);
  }
  const out = [];
  for (const group of groups.values()) {
    group.flags.sort((a, b) => b.created_at.localeCompare(a.created_at));
    const categories = [];
    for (const flag of group.flags) if (flag.category && !categories.includes(flag.category)) categories.push(flag.category);
    if (category && !categories.includes(category)) continue;
    out.push({ ...group, count: group.flags.length, categories, latest: group.flags[0].created_at });
  }
  return out.sort((a, b) => b.count - a.count || b.latest.localeCompare(a.latest));
}

/** The flags left once one exercise's flags are resolved. */
export function withoutExercise(flags, exerciseId) {
  return flags.filter((flag) => flag.item_id !== exerciseId);
}

/** How many exercises have open flags, for the admin sidebar badge. */
export function flaggedExerciseCount(flags) {
  return new Set(flags.map((flag) => flag.item_id)).size;
}
