import assert from "node:assert/strict";
import test from "node:test";

import {
  applyMove,
  canDrop,
  dropHint,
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
