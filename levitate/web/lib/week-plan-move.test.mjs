import assert from "node:assert/strict";
import test from "node:test";

import {
  applyMove,
  canDrop,
  choiceLocked,
  dropHint,
  dropToMove,
  groupLocationOf,
  locationOf,
  dropPosition,
  inverseMove,
  isNoOp,
  moveRequest,
  positionOf,
} from "./week-plan-move.mjs";
import { sectionItems } from "./week-plan.mjs";

const ex = (id, sectionId, sortOrder, extra = {}) => ({
  id, exercise_name: id, movement_name: "", section: sectionId, section_id: sectionId, sort_order: sortOrder,
  superset_id: null, is_optional: false, sets: [{ id: `${id}-s` }], ...extra,
});

function workout(id, exercises, supersets = []) {
  return {
    id, name: id,
    sections: [{ id: `${id}-main`, name: "Main", sort_order: 1, is_optional: false }, { id: `${id}-cool`, name: "Cooldown", sort_order: 2, is_optional: false }],
    supersets, exercises,
  };
}

function plan() {
  return {
    week_start: "2026-12-14",
    orphans: [],
    warnings: [],
    totals: {},
    entries: [
      {
        workout_id: "A", editable: true, archived: false, days: [{ date: "2026-12-14", scheduled_workout_id: "sa" }],
        workout: workout("A", [ex("a1", "A-main", 0), ex("a2", "A-main", 1), ex("a3", "A-main", 2)]),
      },
      {
        workout_id: "B", editable: true, archived: false,
        days: [{ date: "2026-12-14", scheduled_workout_id: "sb1" }, { date: "2026-12-17", scheduled_workout_id: "sb2" }],
        workout: workout("B", [ex("b1", "B-main", 0), ex("m1", "B-main", 1, { superset_id: "g" }), ex("m2", "B-main", 2, { superset_id: "g" }), ex("b2", "B-main", 3)],
          [{ id: "g", name: "Pair", section: "B-main", section_id: "B-main", sort_order: 0, rounds: 3, group_kind: "superset", is_optional: false }]),
      },
      {
        workout_id: "T", editable: false, archived: false, days: [{ date: "2026-12-16", scheduled_workout_id: "st" }],
        workout: workout("T", [ex("t1", "T-main", 0)]),
      },
    ],
  };
}

const ids = (p, workoutId, sectionId) => {
  const w = p.entries.find((e) => e.workout_id === workoutId).workout;
  const s = sectionItems(w).find((x) => x.section.id === sectionId);
  return s ? s.items.map((i) => (i.kind === "exercise" ? i.exercise.id : `[${i.members.map((m) => m.id).join(",")}]`)) : [];
};

test("dropPosition counts top-level items without the dragged one", () => {
  const p = plan();
  const a = p.entries[0].workout;
  const b = p.entries[1].workout;
  assert.equal(dropPosition(b, "B-main", "b1", "a1"), 1);
  assert.equal(dropPosition(b, "B-main", "b2", "a1"), 3); // b1, group, then before b2
  assert.equal(dropPosition(b, "B-main", null, "a1"), 0); // end of section
  assert.equal(dropPosition(a, "A-main", "a3", "a1"), 2); // a1 leaves first: a2, then before a3
  assert.equal(dropPosition(a, "A-main", "a1", "a3"), 1);
});

test("moveRequest is the move endpoint's body", () => {
  assert.deepEqual(moveRequest({ targetWorkoutId: "B", sectionId: "B-main", position: 2, copy: true }), {
    target_workout_id: "B", section_id: "B-main", superset_id: null, position: 2, copy: true,
  });
});

test("positionOf is an exercise's place among its section's top-level items", () => {
  const b = plan().entries[1].workout;
  assert.deepEqual(positionOf(b, "b2"), { sectionId: "B-main", position: 3 });
  assert.deepEqual(positionOf(b, "b1"), { sectionId: "B-main", position: 1 });
  assert.equal(positionOf(b, "nope"), null);
});

test("applyMove moves a row at once, without touching the plan it was given", () => {
  const before = plan();
  const snapshot = structuredClone(before);
  const after = applyMove(before, { sourceWorkoutId: "A", exerciseId: "a2", targetWorkoutId: "B", sectionId: "B-main", position: 2, copy: false });
  assert.deepEqual(before, snapshot, "the original plan is the rollback, so it must not change");
  assert.deepEqual(ids(after, "A", "A-main"), ["a1", "a3"]);
  assert.deepEqual(ids(after, "B", "B-main"), ["b1", "a2", "[m1,m2]", "b2"]);
  const moved = after.entries[1].workout.exercises.find((e) => e.id === "a2");
  assert.equal(moved.section_id, "B-main");
  assert.equal(moved.sets.length, 1);
  assert.equal(after.entries[2], before.entries[2], "untouched entries are reused");
});

test("applyMove copies, keeps the source, and gives the copy the temporary id", () => {
  const after = applyMove(plan(), { sourceWorkoutId: "T", exerciseId: "t1", targetWorkoutId: "A", sectionId: "A-cool", position: 0, copy: true, tempId: "tmp" });
  assert.deepEqual(ids(after, "T", "T-main"), ["t1"]);
  assert.deepEqual(ids(after, "A", "A-cool"), ["tmp"]);
});

test("applyMove reorders within a section and moves between sections", () => {
  const reordered = applyMove(plan(), { sourceWorkoutId: "A", exerciseId: "a1", targetWorkoutId: "A", sectionId: "A-main", position: 0, copy: false });
  assert.deepEqual(ids(reordered, "A", "A-main"), ["a2", "a3", "a1"]);
  const across = applyMove(plan(), { sourceWorkoutId: "A", exerciseId: "a3", targetWorkoutId: "A", sectionId: "A-cool", position: 1, copy: false });
  assert.deepEqual(ids(across, "A", "A-main"), ["a1", "a2"]);
  assert.deepEqual(ids(across, "A", "A-cool"), ["a3"]);
});

test("inverseMove undoes a move by moving back, and a copy by deleting it", () => {
  const p = plan();
  const move = { sourceWorkoutId: "A", exerciseId: "a2", targetWorkoutId: "B", sectionId: "B-main", position: 2, copy: false };
  const from = positionOf(p.entries[0].workout, "a2");
  assert.deepEqual(inverseMove(move, from, "a2"), {
    kind: "move", workoutId: "B", exerciseId: "a2",
    body: { target_workout_id: "A", section_id: "A-main", superset_id: null, position: 2, copy: false },
  });
  assert.deepEqual(inverseMove({ ...move, copy: true }, from, "new-id"), { kind: "delete", workoutId: "B", exerciseId: "new-id" });
});

test("canDrop refuses read-only and archived workouts", () => {
  const p = plan();
  assert.equal(canDrop(p.entries[0]), true);
  assert.equal(canDrop(p.entries[2]), false);
  assert.equal(canDrop({ ...p.entries[0], archived: true }), false);
});

test("dropHint says move or copy, and which days a multi-day workout covers", () => {
  const p = plan();
  assert.equal(dropHint(p.entries[0], false), "Move to A");
  assert.equal(dropHint(p.entries[1], true), "Copy to B: applies to Mon and Thu");
});

test("isNoOp spots a drop back onto the exercise's own place", () => {
  const p = plan();
  const at = (exerciseId, sectionId, position, extra = {}) => ({ sourceWorkoutId: "A", exerciseId, targetWorkoutId: "A", sectionId, position, copy: false, ...extra });
  assert.equal(isNoOp(p, at("a2", "A-main", 2)), true);
  assert.equal(isNoOp(p, at("a3", "A-main", 0)), true); // already last
  assert.equal(isNoOp(p, at("a3", "A-main", 9)), true);
  assert.equal(isNoOp(p, at("a2", "A-main", 1)), false);
  assert.equal(isNoOp(p, at("a2", "A-cool", 0)), false);
  assert.equal(isNoOp(p, at("a2", "A-main", 2, { copy: true })), false);
  assert.equal(isNoOp(p, { ...at("a2", "B-main", 1), targetWorkoutId: "B" }), false);
});

// Groups: B has superset g (m1, m2) between b1 and b2; A gets a choice group h.
function planWithGroups() {
  const p = plan();
  const a = p.entries[0].workout;
  a.supersets = [{ id: "h", name: "Pick", section: "A-main", section_id: "A-main", sort_order: 0, rounds: 1, group_kind: "choice", is_optional: false }];
  a.exercises.push(ex("h1", "A-main", 3, { superset_id: "h" }), ex("h2", "A-main", 4, { superset_id: "h" }), ex("h3", "A-main", 5, { superset_id: "h" }));
  return p;
}

const drag = (kind, workoutId, id) => ({ kind, workoutId, id, name: id });
const drop = (workoutId, sectionId, beforeId, groupId = null) => ({ workoutId, sectionId, beforeId, groupId });

test("dropToMove: a standalone exercise into a group", () => {
  const p = planWithGroups();
  const move = dropToMove(p, drag("exercise", "A", "a1"), drop("B", "B-main", "m2", "g"), false);
  assert.deepEqual(
    { kind: move.kind, groupId: move.groupId, position: move.position, target: move.targetWorkoutId },
    { kind: "exercise", groupId: "g", position: 2, target: "B" },
  );
  assert.deepEqual(moveRequest(move), { target_workout_id: "B", section_id: "B-main", superset_id: "g", position: 2, copy: false });
  assert.equal(dropToMove(p, drag("exercise", "A", "a1"), drop("B", "B-main", null, "g"), false).position, 0, "a group's end adds it last");
});

test("dropToMove: a member out of its group to standalone", () => {
  const move = dropToMove(planWithGroups(), drag("exercise", "B", "m1"), drop("B", "B-main", "b2"), false);
  assert.deepEqual(moveRequest(move), { target_workout_id: "B", section_id: "B-main", superset_id: null, position: 3, copy: false });
});

test("dropToMove: a member between two groups, across workouts", () => {
  const move = dropToMove(planWithGroups(), drag("exercise", "B", "m1"), drop("A", "A-main", "h2", "h"), true);
  assert.deepEqual(moveRequest(move), { target_workout_id: "A", section_id: "A-main", superset_id: "h", position: 2, copy: true });
  const within = dropToMove(planWithGroups(), drag("exercise", "A", "h3"), drop("A", "A-main", "h1", "h"), false);
  assert.equal(within.position, 1, "reordering inside a group counts members without the dragged one");
});

test("dropToMove: a whole group, and a group dropped on another group's member goes before that group", () => {
  const p = planWithGroups();
  const move = dropToMove(p, drag("group", "B", "g"), drop("A", "A-cool", null), false);
  assert.equal(move.kind, "group");
  assert.deepEqual(moveRequest(move), { target_workout_id: "A", section_id: "A-cool", superset_id: null, position: 0, copy: false });
  const before = dropToMove(p, drag("group", "B", "g"), drop("A", "A-main", "h2", "h"), false);
  assert.equal(moveRequest(before).superset_id, null, "not into group h");
  assert.equal(before.position, 4, "before group h, after a1, a2, a3");
});

test("dropToMove refuses read-only targets, drops on itself and no-ops", () => {
  const p = planWithGroups();
  assert.equal(dropToMove(p, drag("exercise", "A", "a1"), drop("T", "T-main", "t1"), false), null);
  assert.equal(dropToMove(p, drag("exercise", "A", "a1"), drop("A", "A-main", "a1"), false), null);
  assert.equal(dropToMove(p, drag("exercise", "B", "m1"), drop("B", "B-main", "m2", "g"), false), null, "already before m2");
  assert.equal(dropToMove(p, drag("group", "B", "g"), drop("B", "B-main", "b2"), false), null, "the group is already before b2");
  assert.notEqual(dropToMove(p, drag("exercise", "B", "m1"), drop("B", "B-main", "m2", "g"), true), null, "a copy is never a no-op");
});

test("locationOf and groupLocationOf say where an exercise or group sits", () => {
  const b = planWithGroups().entries[1].workout;
  assert.deepEqual(locationOf(b, "m2"), { sectionId: "B-main", groupId: "g", position: 2 });
  assert.deepEqual(locationOf(b, "b2"), { sectionId: "B-main", groupId: null, position: 3 });
  assert.deepEqual(groupLocationOf(b, "g"), { sectionId: "B-main", position: 2 });
});

test("applyMove puts an exercise into a group and a whole group into another workout", () => {
  const into = applyMove(planWithGroups(), { kind: "exercise", sourceWorkoutId: "A", exerciseId: "a1", targetWorkoutId: "B", sectionId: "B-main", groupId: "g", position: 2, copy: false });
  assert.deepEqual(ids(into, "B", "B-main"), ["b1", "[m1,a1,m2]", "b2"]);
  assert.deepEqual(ids(into, "A", "A-main"), ["a2", "a3", "[h1,h2,h3]"]);

  const before = planWithGroups();
  const snapshot = structuredClone(before);
  const group = applyMove(before, { kind: "group", sourceWorkoutId: "B", groupId: "g", targetWorkoutId: "A", sectionId: "A-main", position: 1, copy: false });
  assert.deepEqual(before, snapshot);
  assert.deepEqual(ids(group, "A", "A-main"), ["[m1,m2]", "a1", "a2", "a3", "[h1,h2,h3]"]);
  assert.deepEqual(ids(group, "B", "B-main"), ["b1", "b2"]);
  assert.equal(group.entries[0].workout.supersets.find((s) => s.id === "g").rounds, 3);

  const copied = applyMove(planWithGroups(), { kind: "group", sourceWorkoutId: "B", groupId: "g", targetWorkoutId: "A", sectionId: "A-cool", position: 0, copy: true, tempId: "tmp" });
  assert.deepEqual(ids(copied, "A", "A-cool"), ["[tmp-0,tmp-1]"]);
  assert.deepEqual(ids(copied, "B", "B-main"), ["b1", "[m1,m2]", "b2"]);
});

test("inverseMove undoes group moves and copies", () => {
  const p = planWithGroups();
  const member = { kind: "exercise", sourceWorkoutId: "B", exerciseId: "m2", targetWorkoutId: "A", sectionId: "A-main", groupId: null, position: 1, copy: false };
  assert.deepEqual(inverseMove(member, locationOf(p.entries[1].workout, "m2"), "m2").body, {
    target_workout_id: "B", section_id: "B-main", superset_id: "g", position: 2, copy: false,
  });
  const group = { kind: "group", sourceWorkoutId: "B", groupId: "g", targetWorkoutId: "A", sectionId: "A-cool", position: 0, copy: false };
  assert.deepEqual(inverseMove(group, groupLocationOf(p.entries[1].workout, "g"), "g"), {
    kind: "move-group", workoutId: "A", groupId: "g",
    body: { target_workout_id: "B", section_id: "B-main", superset_id: null, position: 2, copy: false },
  });
  assert.deepEqual(inverseMove({ ...group, copy: true }, null, "new-g", ["n1", "n2"]), {
    kind: "delete-group", workoutId: "A", groupId: "new-g", exerciseIds: ["n1", "n2"],
  });
});

test("choiceLocked: a choice group of two keeps its members", () => {
  assert.equal(choiceLocked({ group_kind: "choice" }, [{}, {}]), true);
  assert.equal(choiceLocked({ group_kind: "choice" }, [{}, {}, {}]), false);
  assert.equal(choiceLocked({ group_kind: "superset" }, [{}, {}]), false);
});

test("dropHint names the group a drop goes into", () => {
  assert.equal(dropHint(plan().entries[0], false, "Pair"), "Move to A, into Pair");
});
