// Moving and copying exercises and whole groups on the week planner: the
// move endpoints' requests from a drop, their inverses for undo, and the
// optimistic change to the week-plan data. A move is
//   { kind: "exercise", sourceWorkoutId, exerciseId, targetWorkoutId, sectionId, groupId, position, copy, tempId? }
//   { kind: "group",    sourceWorkoutId, groupId,    targetWorkoutId, sectionId,          position, copy, tempId? }
// (kind defaults to "exercise"). position is 1-based among the target
// section's top-level items, or among the target group's members when an
// exercise joins a group (groupId), counted once the moved item has left
// them; 0 puts it last. That is how POST .../exercises/{id}/move and
// .../supersets/{id}/move read it.

import { dayLabel, sectionItems } from "./week-plan.mjs";

function itemsOf(workout, sectionId) {
  return sectionItems(workout).find((s) => s.section.id === sectionId)?.items ?? [];
}

function itemId(item) {
  return item.kind === "exercise" ? item.exercise.id : `group:${item.group.id}`;
}

function membersOf(workout, groupId) {
  for (const { items } of sectionItems(workout)) {
    const group = items.find((i) => i.kind === "group" && i.group.id === groupId);
    if (group) return group.members;
  }
  return [];
}

function at(position, count) {
  return position <= 0 || position > count ? count : position - 1;
}

/**
 * The position a drop asks for: before beforeId (an exercise id, or
 * "group:<id>" for a group), or last when it is null, counting the section's
 * top-level items without draggedId.
 */
export function dropPosition(workout, sectionId, beforeId, draggedId) {
  if (beforeId === null) return 0;
  const items = itemsOf(workout, sectionId).filter((i) => itemId(i) !== draggedId);
  const index = items.findIndex((i) => itemId(i) === beforeId);
  return index < 0 ? 0 : index + 1;
}

/** The position in group groupId a drop before member beforeId asks for, counting its members without draggedId. */
export function memberPosition(workout, groupId, beforeId, draggedId) {
  if (beforeId === null) return 0;
  const members = membersOf(workout, groupId).filter((m) => m.id !== draggedId);
  const index = members.findIndex((m) => m.id === beforeId);
  return index < 0 ? 0 : index + 1;
}

/** The move endpoints' body; a group move sends no superset_id. */
export function moveRequest({ kind, targetWorkoutId, sectionId, groupId, position, copy }) {
  return {
    target_workout_id: targetWorkoutId,
    section_id: sectionId,
    superset_id: kind === "group" ? null : (groupId ?? null),
    position,
    copy,
  };
}

/** Where a standalone exercise sits: its section and 1-based position; null when it is not one. */
export function positionOf(workout, exerciseId) {
  for (const { section, items } of sectionItems(workout)) {
    const index = items.findIndex((i) => i.kind === "exercise" && i.exercise.id === exerciseId);
    if (index >= 0) return { sectionId: section.id, position: index + 1 };
  }
  return null;
}

/** Where any exercise sits: its section, its group (null when standalone) and its 1-based position there. */
export function locationOf(workout, exerciseId) {
  for (const { section, items } of sectionItems(workout)) {
    for (const [index, item] of items.entries()) {
      if (item.kind === "exercise" && item.exercise.id === exerciseId) return { sectionId: section.id, groupId: null, position: index + 1 };
      if (item.kind === "group") {
        const m = item.members.findIndex((e) => e.id === exerciseId);
        if (m >= 0) return { sectionId: section.id, groupId: item.group.id, position: m + 1 };
      }
    }
  }
  return null;
}

/** Where a group sits: its section and 1-based position among the top-level items. */
export function groupLocationOf(workout, groupId) {
  for (const { section, items } of sectionItems(workout)) {
    const index = items.findIndex((i) => i.kind === "group" && i.group.id === groupId);
    if (index >= 0) return { sectionId: section.id, position: index + 1 };
  }
  return null;
}

/**
 * The call that undoes move: a move back to from (locationOf or
 * groupLocationOf before it), or deleting the copy resultId. A copied group
 * is deleted before its members, copiedMemberIds, so no group rule stands in
 * the way.
 *
 * @returns {{ kind: "delete", workoutId: string, exerciseId: string }
 *   | { kind: "move", workoutId: string, exerciseId: string, body: ReturnType<typeof moveRequest> }
 *   | { kind: "delete-group", workoutId: string, groupId: string, exerciseIds: string[] }
 *   | { kind: "move-group", workoutId: string, groupId: string, body: ReturnType<typeof moveRequest> }}
 */
export function inverseMove(move, from, resultId, copiedMemberIds = []) {
  const back = (groupId) =>
    moveRequest({ kind: move.kind, targetWorkoutId: move.sourceWorkoutId, sectionId: from.sectionId, groupId, position: from.position, copy: false });
  if (move.kind === "group") {
    if (move.copy) return { kind: "delete-group", workoutId: move.targetWorkoutId, groupId: resultId, exerciseIds: copiedMemberIds };
    return { kind: "move-group", workoutId: move.targetWorkoutId, groupId: move.groupId, body: back(null) };
  }
  if (move.copy) return { kind: "delete", workoutId: move.targetWorkoutId, exerciseId: resultId };
  return { kind: "move", workoutId: move.targetWorkoutId, exerciseId: move.exerciseId, body: back(from.groupId ?? null) };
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

function sectionName(entry, sectionId, fallback) {
  const section = entry.workout.sections.find((s) => s.id === sectionId);
  return section ? section.name.toLowerCase() : fallback;
}

function applyExerciseMove(plan, move) {
  const source = plan.entries.find((e) => e.workout_id === move.sourceWorkoutId);
  const exercise = source?.workout.exercises.find((e) => e.id === move.exerciseId);
  const targetEntry = plan.entries.find((e) => e.workout_id === move.targetWorkoutId);
  if (!exercise || !targetEntry) return plan;
  const placed = {
    ...exercise,
    id: move.copy ? move.tempId : exercise.id,
    workout_id: move.targetWorkoutId,
    section_id: move.sectionId,
    section: sectionName(targetEntry, move.sectionId, exercise.section),
    superset_id: move.groupId ?? null,
    sort_order: Number.MAX_SAFE_INTEGER,
  };

  const entries = plan.entries.map((entry) => {
    let workout = entry.workout;
    if (entry.workout_id === move.sourceWorkoutId && !move.copy) {
      workout = { ...workout, exercises: workout.exercises.filter((e) => e.id !== move.exerciseId) };
    }
    if (entry.workout_id === move.targetWorkoutId) {
      const items = itemsOf(workout, move.sectionId);
      if (move.groupId) {
        const index = items.findIndex((i) => i.kind === "group" && i.group.id === move.groupId);
        if (index < 0) return entry;
        const members = [...items[index].members];
        members.splice(at(move.position, members.length), 0, placed);
        items[index] = { ...items[index], members };
      } else {
        items.splice(at(move.position, items.length), 0, { kind: "exercise", exercise: placed });
      }
      workout = renumber({ ...workout, exercises: [...workout.exercises, placed] }, items);
    }
    return workout === entry.workout ? entry : { ...entry, workout };
  });
  return { ...plan, entries };
}

function applyGroupMove(plan, move) {
  const source = plan.entries.find((e) => e.workout_id === move.sourceWorkoutId);
  const group = source?.workout.supersets.find((g) => g.id === move.groupId);
  const targetEntry = plan.entries.find((e) => e.workout_id === move.targetWorkoutId);
  if (!group || !targetEntry) return plan;
  const members = membersOf(source.workout, move.groupId);
  const section = sectionName(targetEntry, move.sectionId, group.section);
  const placedGroup = { ...group, id: move.copy ? move.tempId : group.id, workout_id: move.targetWorkoutId, section_id: move.sectionId, section };
  const placedMembers = members.map((m, i) => ({
    ...m,
    id: move.copy ? `${move.tempId}-${i}` : m.id,
    workout_id: move.targetWorkoutId,
    section_id: move.sectionId,
    section,
    superset_id: placedGroup.id,
  }));
  const memberIds = new Set(members.map((m) => m.id));

  const entries = plan.entries.map((entry) => {
    let workout = entry.workout;
    if (entry.workout_id === move.sourceWorkoutId && !move.copy) {
      workout = {
        ...workout,
        supersets: workout.supersets.filter((g) => g.id !== move.groupId),
        exercises: workout.exercises.filter((e) => !memberIds.has(e.id)),
      };
    }
    if (entry.workout_id === move.targetWorkoutId) {
      const items = itemsOf(workout, move.sectionId);
      items.splice(at(move.position, items.length), 0, { kind: "group", group: placedGroup, members: placedMembers });
      workout = renumber(
        { ...workout, supersets: [...workout.supersets, placedGroup], exercises: [...workout.exercises, ...placedMembers] },
        items,
      );
    }
    return workout === entry.workout ? entry : { ...entry, workout };
  });
  return { ...plan, entries };
}

/**
 * The plan with move applied, for showing it before the server answers. The
 * given plan is left as it was, so keeping it is the rollback.
 */
export function applyMove(plan, move) {
  return move.kind === "group" ? applyGroupMove(plan, move) : applyExerciseMove(plan, move);
}

/** Whether a column takes drops: only the caller's own, unarchived workouts do. */
export function canDrop(entry) {
  return entry.editable && !entry.archived;
}

/** A choice group of two (or fewer) cannot lose a member: it would no longer be a choice. */
export function choiceLocked(group, members) {
  return group.group_kind === "choice" && members.length <= 2;
}

/**
 * "Move to Gym A", "Copy to Gym A, into Pair", with ": applies to Mon and
 * Thu" for a workout on several days.
 */
export function dropHint(entry, copy, groupName) {
  let hint = `${copy ? "Copy" : "Move"} to ${entry.workout.name}`;
  if (groupName) hint += `, into ${groupName}`;
  if (entry.days.length < 2) return hint;
  const days = entry.days.map((d) => dayLabel(d.date));
  return `${hint}: applies to ${days.slice(0, -1).join(", ")} and ${days.at(-1)}`;
}

/** Whether move would leave the exercise or group where it is. */
export function isNoOp(plan, move) {
  if (move.copy || move.sourceWorkoutId !== move.targetWorkoutId) return false;
  const workout = plan.entries.find((e) => e.workout_id === move.sourceWorkoutId)?.workout;
  if (!workout) return false;
  let from;
  let count;
  if (move.kind === "group") {
    from = groupLocationOf(workout, move.groupId);
    if (!from || from.sectionId !== move.sectionId) return false;
    count = itemsOf(workout, move.sectionId).length - 1;
  } else {
    from = locationOf(workout, move.exerciseId);
    if (!from || from.sectionId !== move.sectionId || from.groupId !== (move.groupId ?? null)) return false;
    count = (from.groupId ? membersOf(workout, from.groupId) : itemsOf(workout, move.sectionId)).length - 1;
  }
  return at(move.position, count) + 1 === from.position;
}

/**
 * @typedef {{ sourceWorkoutId: string, targetWorkoutId: string, sectionId: string, position: number, copy: boolean, tempId: string }} MoveBase
 * @typedef {MoveBase & { kind: "exercise", exerciseId: string, groupId: string | null }} ExerciseMove
 * @typedef {MoveBase & { kind: "group", groupId: string }} GroupMove
 */

/**
 * The move a drop asks for, or null for none: a drop on a column that takes
 * no drops, on the dragged item itself, or back where it already is. drag is
 * { kind: "exercise" | "group", workoutId, id }; drop is
 * { workoutId, sectionId, beforeId, groupId } (groupId set for a place inside
 * a group). A group cannot go inside a group: dropped on one, it goes before
 * it.
 *
 * @returns {ExerciseMove | GroupMove | null}
 */
export function dropToMove(plan, drag, drop, copy) {
  const target = plan.entries.find((e) => e.workout_id === drop.workoutId);
  if (!target || !canDrop(target)) return null;
  const base = { sourceWorkoutId: drag.workoutId, targetWorkoutId: drop.workoutId, sectionId: drop.sectionId, copy, tempId: `pending-${drag.id}` };
  /** @type {ExerciseMove | GroupMove} */
  let move;
  if (drag.kind === "group") {
    const beforeId = drop.groupId ? `group:${drop.groupId}` : drop.beforeId;
    if (beforeId === `group:${drag.id}`) return null;
    move = {
      ...base,
      kind: "group",
      groupId: drag.id,
      position: dropPosition(target.workout, drop.sectionId, beforeId, copy ? "" : `group:${drag.id}`),
    };
  } else {
    if (drop.beforeId === drag.id) return null;
    const dragged = copy ? "" : drag.id;
    move = {
      ...base,
      kind: "exercise",
      exerciseId: drag.id,
      groupId: drop.groupId ?? null,
      position: drop.groupId
        ? memberPosition(target.workout, drop.groupId, drop.beforeId, dragged)
        : dropPosition(target.workout, drop.sectionId, drop.beforeId, dragged),
    };
  }
  return isNoOp(plan, move) ? null : move;
}
