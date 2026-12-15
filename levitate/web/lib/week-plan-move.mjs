// Moving and copying a standalone exercise on the week planner: the move
// endpoint's request from a drop, its inverse for undo, and the optimistic
// change to the week-plan data. A move is
//   { sourceWorkoutId, exerciseId, targetWorkoutId, sectionId, position, copy, tempId? }
// with position 1-based among the target section's top-level items once the
// moved exercise has left them (0 puts it last), as POST
// /my-workouts/{id}/exercises/{exerciseId}/move reads it.

import { dayLabel, sectionItems } from "./week-plan.mjs";

function itemsOf(workout, sectionId) {
  return sectionItems(workout).find((s) => s.section.id === sectionId)?.items ?? [];
}

function itemId(item) {
  return item.kind === "exercise" ? item.exercise.id : `group:${item.group.id}`;
}

/**
 * The position a drop asks for: before the exercise beforeId, or last when
 * it is null, counting the section's top-level items without draggedId.
 */
export function dropPosition(workout, sectionId, beforeId, draggedId) {
  if (beforeId === null) return 0;
  const items = itemsOf(workout, sectionId).filter((i) => itemId(i) !== draggedId);
  const at = items.findIndex((i) => itemId(i) === beforeId);
  return at < 0 ? 0 : at + 1;
}

/** The move endpoint's body. */
export function moveRequest({ targetWorkoutId, sectionId, position, copy }) {
  return { target_workout_id: targetWorkoutId, section_id: sectionId, superset_id: null, position, copy };
}

/** Where a standalone exercise sits: its section and 1-based position; null when it is not one. */
export function positionOf(workout, exerciseId) {
  for (const { section, items } of sectionItems(workout)) {
    const at = items.findIndex((i) => i.kind === "exercise" && i.exercise.id === exerciseId);
    if (at >= 0) return { sectionId: section.id, position: at + 1 };
  }
  return null;
}

/**
 * The call that undoes move: a move back to from (positionOf before it), or
 * deleting the copy resultId.
 *
 * @returns {{ kind: "delete", workoutId: string, exerciseId: string }
 *   | { kind: "move", workoutId: string, exerciseId: string, body: ReturnType<typeof moveRequest> }}
 */
export function inverseMove(move, from, resultId) {
  if (move.copy) return { kind: "delete", workoutId: move.targetWorkoutId, exerciseId: resultId };
  return {
    kind: "move",
    workoutId: move.targetWorkoutId,
    exerciseId: move.exerciseId,
    body: moveRequest({ targetWorkoutId: move.sourceWorkoutId, sectionId: from.sectionId, position: from.position, copy: false }),
  };
}

/** Lays the section's items out densely, in order, as the server does after a move. */
function renumber(workout, items) {
  const order = new Map();
  let n = 0;
  for (const item of items) {
    if (item.kind === "exercise") order.set(item.exercise.id, n++);
    else for (const m of item.members) order.set(m.id, n++);
  }
  return {
    ...workout,
    exercises: workout.exercises.map((e) => (order.has(e.id) ? { ...e, sort_order: order.get(e.id) } : e)),
  };
}

/**
 * The plan with move applied, for showing it before the server answers. The
 * given plan is left as it was, so keeping it is the rollback.
 */
export function applyMove(plan, move) {
  const source = plan.entries.find((e) => e.workout_id === move.sourceWorkoutId);
  const exercise = source?.workout.exercises.find((e) => e.id === move.exerciseId);
  const targetEntry = plan.entries.find((e) => e.workout_id === move.targetWorkoutId);
  if (!exercise || !targetEntry) return plan;
  const section = targetEntry.workout.sections.find((s) => s.id === move.sectionId);
  const placed = {
    ...exercise,
    id: move.copy ? move.tempId : exercise.id,
    workout_id: move.targetWorkoutId,
    section_id: move.sectionId,
    section: section ? section.name.toLowerCase() : exercise.section,
    superset_id: null,
    sort_order: Number.MAX_SAFE_INTEGER,
  };

  const entries = plan.entries.map((entry) => {
    let workout = entry.workout;
    if (entry.workout_id === move.sourceWorkoutId && !move.copy) {
      workout = { ...workout, exercises: workout.exercises.filter((e) => e.id !== move.exerciseId) };
    }
    if (entry.workout_id === move.targetWorkoutId) {
      const items = itemsOf(workout, move.sectionId);
      const at = move.position <= 0 || move.position > items.length ? items.length : move.position - 1;
      items.splice(at, 0, { kind: "exercise", exercise: placed });
      workout = renumber({ ...workout, exercises: [...workout.exercises, placed] }, items);
    }
    return workout === entry.workout ? entry : { ...entry, workout };
  });
  return { ...plan, entries };
}

/** Whether a column takes drops: only the caller's own, unarchived workouts do. */
export function canDrop(entry) {
  return entry.editable && !entry.archived;
}

/** "Move to Gym A", or "Copy to Gym A: applies to Mon and Thu" for a workout on several days. */
export function dropHint(entry, copy) {
  const hint = `${copy ? "Copy" : "Move"} to ${entry.workout.name}`;
  if (entry.days.length < 2) return hint;
  const days = entry.days.map((d) => dayLabel(d.date));
  return `${hint}: applies to ${days.slice(0, -1).join(", ")} and ${days.at(-1)}`;
}

/** Whether move would leave the exercise where it is: a move to its own spot. */
export function isNoOp(plan, move) {
  if (move.copy || move.sourceWorkoutId !== move.targetWorkoutId) return false;
  const workout = plan.entries.find((e) => e.workout_id === move.sourceWorkoutId)?.workout;
  const from = workout && positionOf(workout, move.exerciseId);
  if (!from || from.sectionId !== move.sectionId) return false;
  const others = itemsOf(workout, move.sectionId).length - 1;
  const to = move.position <= 0 || move.position > others ? others + 1 : move.position;
  return to === from.position;
}
