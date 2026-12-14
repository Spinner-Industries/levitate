import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";

import {
  equipmentLabel,
  isMovementSlot,
  slotDefaultName,
  slotHiddenNames,
  slotLoadRows,
  slotTitle,
} from "./movement-slot.mjs";

// ADR 039 Task 6: the admin workout view renders a movement slot read-only.

const page = readFileSync(new URL("../app/admin/workouts/[id]/page.tsx", import.meta.url), "utf8");
const api = readFileSync(new URL("./api.ts", import.meta.url), "utf8");

const slot = {
  id: "slot-1",
  movement_name: "Bench Press",
  exercise_name: "Bench Press",
  slot_kind: "movement",
  default_exercise_id: "ex-dumbbell",
  default_exercise_name: "Dumbbell Bench Press",
  excluded_exercise_ids: ["ex-machine"],
  excluded_exercises: [{ exercise_id: "ex-machine", name: "Machine Chest Press" }],
  options: [
    { exercise_id: "ex-barbell", name: "Barbell Bench Press", equipment_type: "barbell" },
    { exercise_id: "ex-dumbbell", name: "Dumbbell Bench Press", equipment_type: "dumbbell" },
  ],
  sets: [
    { set_index: 1, set_type: "working", reps_lo: 8, reps_hi: 8,
      loads: [{ equipment_type: "barbell", target_weight: 145, target_weight_unit: "lb" }] },
    { set_index: 0, set_type: "working", reps_lo: 8, reps_hi: 8,
      loads: [
        { equipment_type: "dumbbell", target_weight: 22.5, target_weight_unit: "kg" },
        { equipment_type: "barbell", target_weight: 135, target_weight_unit: "lb" },
      ] },
  ],
};

test("a slot is titled after its movement", () => {
  assert.equal(isMovementSlot(slot), true);
  assert.equal(isMovementSlot({ slot_kind: "exercise" }), false);
  assert.equal(isMovementSlot({}), false, "rows from before slots existed are plain exercises");
  assert.equal(slotTitle(slot), "Any Bench Press");
});

test("loads list each equipment's weight per set, in set order", () => {
  assert.deepEqual(slotLoadRows(slot.sets), [
    { equipment: "barbell", label: "Barbell", weights: ["135 lb", "145 lb"] },
    { equipment: "dumbbell", label: "Dumbbell", weights: ["22.5 kg", "—"] },
  ]);
  assert.deepEqual(slotLoadRows([{ set_index: 0, loads: [] }]), []);
  assert.deepEqual(slotLoadRows(undefined), []);
  assert.equal(equipmentLabel("cable_pulley"), "Cable Pulley");
});

test("hidden exercises and the default are shown by name", () => {
  assert.deepEqual(slotHiddenNames(slot), ["Machine Chest Press"]);
  assert.deepEqual(slotHiddenNames({ ...slot, excluded_exercises: [], excluded_exercise_ids: [] }), []);
  assert.equal(slotDefaultName(slot), "Dumbbell Bench Press");
  assert.equal(slotDefaultName({ ...slot, default_exercise_name: undefined }), "Dumbbell Bench Press",
    "falls back to the option's name");
  assert.equal(slotDefaultName({ ...slot, default_exercise_id: null }), null);
});

test("the workout view renders slots with their loads, hidden exercises and default", () => {
  assert.match(page, /isMovementSlot\(exercise\)/);
  assert.match(page, /slotTitle\(exercise\)/);
  assert.match(page, /<MovementSlotDetails exercise=\{exercise\} \/>/);
  for (const label of [">Loads<", "Hidden exercises: ", "Default: "]) {
    assert.ok(page.includes(label), `page is missing ${label}`);
  }
  assert.match(api, /slot_kind\?: "exercise" \| "movement"/);
  assert.match(api, /loads\?: GoWorkoutExerciseSetLoad\[\]/);
  assert.match(api, /excluded_exercises\?: GoSlotExercise\[\]/);
});

test("a choose-one group renders its slot members as slots", () => {
  // #1815: an "Any" slot may be a choice option; SupersetBlock hands every
  // member to ExerciseRow, which titles slots and shows their loads.
  const start = page.indexOf("function SupersetBlock");
  const block = page.slice(start, page.indexOf("function WorkoutStructure"));
  assert.match(block, /isChoice \? "Choose one" : "Superset"/);
  assert.match(block, /<ExerciseRow[\s\S]*exercise=\{ex\}/);
  assert.ok(!/isMovementSlot|slot_kind/.test(block), "SupersetBlock must not filter slot members out");
});

test("slot copy never calls a slot an alternative or a choice", () => {
  const start = page.indexOf("function MovementSlotDetails");
  const end = page.indexOf("function ExerciseRow");
  const details = page.slice(start, end) + page.match(/Trainee picks the exercise/)[0];
  assert.doesNotMatch(details.toLowerCase(), /alternative|choice/);
});
