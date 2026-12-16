// The week planner's totals panel and warnings: how GET /week-plan's totals
// are grouped for display, which column exercises a row points at, and the
// tab-separated copy of a tab.

import { dayLabel } from "./week-plan.mjs";

/** The API's areas, in its order. */
export const AREA_LABELS = {
  legs: "Legs",
  ankle: "Ankle",
  pull: "Pull",
  push_shoulder: "Push / shoulder",
  core_back: "Core / back",
  cardio: "Cardio",
  stretching: "Stretching",
  other: "Other",
};

const AREAS = Object.keys(AREA_LABELS);

/** Rows grouped by their area, in the API's area order; empty areas left out. */
export function areaGroups(rows) {
  return AREAS.map((area) => ({ area, label: AREA_LABELS[area], rows: rows.filter((r) => r.area === area) })).filter(
    (g) => g.rows.length > 0,
  );
}

/**
 * A row's sessions or sets. Required only, optional work is a second,
 * lighter number ("+1 optional"); including it, one number.
 */
export function countText(row, field, includeOptional) {
  const required = field === "sessions" ? row.sessions : row.sets;
  const withOptional = field === "sessions" ? row.sessions_with_optional : row.sets_with_optional;
  if (includeOptional) return { main: String(withOptional), extra: null };
  return { main: String(required), extra: withOptional > required ? `+${withOptional - required} optional` : null };
}

/** "Mon, Thu", or a dash for no day. */
export function daysText(days) {
  return days.length === 0 ? "—" : days.map(dayLabel).join(", ");
}

/** A row's identity within its tab: an exercise or movement done as a choice is its own row. */
export function rowId(row) {
  if (row.muscle_group !== undefined) return row.muscle_group;
  if (row.key === undefined) return row.area;
  return `${row.key}|${row.choice}`;
}

/** The id of the row in rows that counts exerciseId, or null. */
export function rowForExercise(rows, exerciseId) {
  const row = rows.find((r) => r.exercise_ids.includes(exerciseId));
  return row ? rowId(row) : null;
}

/** The movement rows a body area is made of. */
export function areaMovements(area, movementRows) {
  return movementRows.filter((r) => area.movements.includes(r.key) && r.area === area.area);
}

/** The exercises duplicate_exercise_in_workout warnings name. */
export function duplicateExerciseIds(warnings) {
  return new Set(warnings.filter((w) => w.kind === "duplicate_exercise_in_workout").flatMap((w) => w.exercise_ids));
}

/** The workouts (still in the week) and days a warning points at. */
export function warningTargets(warning, entries) {
  const workouts = warning.workout_ids
    .map((id) => entries.find((e) => e.workout_id === id))
    .filter(Boolean)
    .map((e) => ({ id: e.workout_id, name: e.workout.name }));
  const days = warning.days.map((date) => ({ date, label: `${dayLabel(date)} ${Number(date.slice(8))}` }));
  return { workouts, days };
}

function cell(row, field, includeOptional) {
  const { main, extra } = countText(row, field, includeOptional);
  return extra ? `${main} ${extra}` : main;
}

function rowName(row) {
  const name = row.kind === "family" ? `${row.name} (all variants)` : row.name;
  return row.choice ? `${name} (choice)` : name;
}

/** One totals tab as a tab-separated table with a header line, to paste into a chat. */
export function totalsText(tab, totals, includeOptional) {
  const counts = (row) => [cell(row, "sessions", includeOptional), daysText(row.days), cell(row, "sets", includeOptional)];
  let lines;
  if (tab === "exercises" || tab === "movements") {
    const rows = tab === "exercises" ? totals.by_exercise : totals.by_movement;
    lines = [["Area", tab === "exercises" ? "Exercise" : "Movement", "Times per week", "Days", "Weekly sets"]];
    for (const group of areaGroups(rows)) {
      for (const row of group.rows) lines.push([group.label, rowName(row), ...counts(row)]);
    }
  } else if (tab === "body_areas") {
    lines = [["Body area", "Days trained", "Days", "Weekly sets"]];
    for (const row of totals.by_body_area) lines.push([AREA_LABELS[row.area] ?? row.area, ...counts(row)]);
  } else {
    lines = [["Muscle group", "Sessions", "Days", "Weekly sets"]];
    for (const row of totals.by_muscle_group) lines.push([row.muscle_group, ...counts(row)]);
  }
  return lines.map((cells) => cells.map((c) => String(c).replace(/[\t\n]/g, " ")).join("\t")).join("\n");
}

/** The rows a totals tab lists. */
export function tabRows(tab, totals) {
  switch (tab) {
    case "movements":
      return totals.by_movement;
    case "body_areas":
      return totals.by_body_area;
    case "muscle_groups":
      return totals.by_muscle_group;
    default:
      return totals.by_exercise;
  }
}
