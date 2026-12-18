// Weekly training targets on the week planner: how a target's range and
// status read, which totals row a target belongs to, checking what the user
// types, the requests that set or clear a target, and the summary of misses.
// Targets come from GET /week-plan's targets, each with actual and status.

import { AREA_LABELS } from "./week-plan-totals.mjs";

/** "2-3 sessions / week", "3+ sessions / week", "up to 12 sets / week", "4 sets / week". */
export function rangeText(target) {
  const { min_per_week: min, max_per_week: max, unit } = target;
  const count = (n) => (n === 1 ? unit.replace(/s$/, "") : unit);
  if (min != null && max != null) return min === max ? `${min} ${count(min)} / week` : `${min}-${max} ${unit} / week`;
  if (min != null) return `${min}+ ${count(min)} / week`;
  return `up to ${max} ${count(max)} / week`;
}

/** A status as an icon with words, never colour alone. */
export function statusLabel(status) {
  if (status === "met") return { icon: "✓", text: "Met" };
  if (status === "over") return { icon: "▲", text: "Over" };
  return { icon: "▼", text: "Under" };
}

/**
 * The subject a target on this row would name, or null for a row that takes
 * none: a movement or family row of the Movements tab (not an exercise with
 * no movement), a body area (not "other", which the API takes no target
 * on), or a muscle group.
 *
 * @returns {Record<string, string> | null}
 */
export function rowSubject(tab, row) {
  if (tab === "movements") {
    const [kind, id] = row.key.split(/:(.*)/s);
    if (kind === "movement") return { kind: "movement", movement_id: id };
    if (kind === "family") return { kind: "family", family_id: id };
    return null;
  }
  if (tab === "body_areas") return row.area === "other" ? null : { kind: "body_area", body_area: row.area };
  if (tab === "muscle_groups") return { kind: "muscle_group", muscle_group: row.muscle_group };
  return null;
}

const SUBJECT_FIELD = { movement: "movement_id", family: "family_id", body_area: "body_area", muscle_group: "muscle_group" };

function sameSubject(target, subject) {
  const field = SUBJECT_FIELD[subject.kind];
  return target.kind === subject.kind && target[field] === subject[field];
}

/** The targets on subject, one per unit at most. */
export function targetsForSubject(targets, subject) {
  return targets.filter((t) => sameSubject(t, subject));
}

/**
 * The min, max and unit the user typed, as numbers: { ok: true, min, max,
 * unit } or { ok: false, error }. Blank is no bound; one bound is needed.
 */
export function parseTargetInput({ min, max, unit }) {
  const parse = (raw) => {
    const s = String(raw ?? "").trim();
    if (s === "") return null;
    return /^\d+$/.test(s) ? Number(s) : NaN;
  };
  const lo = parse(min);
  const hi = parse(max);
  if (unit !== "sessions" && unit !== "sets") return { ok: false, error: "Choose sessions or sets." };
  if (Number.isNaN(lo) || Number.isNaN(hi)) return { ok: false, error: "Use whole numbers of 0 or more." };
  if (lo === null && hi === null) return { ok: false, error: "Set a minimum, a maximum or both." };
  if (lo !== null && hi !== null && lo > hi) return { ok: false, error: "The minimum cannot be more than the maximum." };
  return { ok: true, min: lo, max: hi, unit };
}

/**
 * The request that saves a target on subject: a POST for a new one, a PUT
 * for existing, or a DELETE when value is null (clear).
 */
export function targetRequest(existing, subject, value) {
  if (value === null) return { method: "DELETE", path: `/weekly-training-targets/${existing.id}` };
  const body = { ...subject, unit: value.unit, min_per_week: value.min, max_per_week: value.max };
  if (existing) return { method: "PUT", path: `/weekly-training-targets/${existing.id}`, body: { ...body, notes: existing.notes ?? null } };
  return { method: "POST", path: "/weekly-training-targets", body };
}

/** A tab's targets whose subject has no row in this week's totals: still listed, as under. */
export function absentTargets(tab, totals, targets) {
  if (tab === "movements") {
    const keys = new Set(totals.by_movement.map((r) => r.key));
    return targets.filter((t) => (t.kind === "movement" && !keys.has(`movement:${t.movement_id}`)) || (t.kind === "family" && !keys.has(`family:${t.family_id}`)));
  }
  if (tab === "body_areas") {
    const areas = new Set(totals.by_body_area.map((r) => r.area));
    return targets.filter((t) => t.kind === "body_area" && !areas.has(t.body_area));
  }
  if (tab === "muscle_groups") {
    const groups = new Set(totals.by_muscle_group.map((r) => r.muscle_group));
    return targets.filter((t) => t.kind === "muscle_group" && !groups.has(t.muscle_group));
  }
  return [];
}

/** A target's subject for people: the area's label for a body area, else its name. */
export function subjectLabel(target) {
  return target.kind === "body_area" ? (AREA_LABELS[target.body_area] ?? target.body_area) : target.subject_name;
}

/** "5 of 7 targets met" (empty with no targets) and each miss in words. */
export function targetSummary(targets) {
  if (targets.length === 0) return { text: "", misses: [] };
  const met = targets.filter((t) => t.status === "met").length;
  return {
    text: `${met} of ${targets.length} targets met`,
    misses: targets
      .filter((t) => t.status !== "met")
      .map((t) => `${subjectLabel(t)}: ${t.actual} of ${rangeText(t)} (${t.status})`),
  };
}
