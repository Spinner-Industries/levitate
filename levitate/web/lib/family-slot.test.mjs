import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";

import {
  familyDefaultLabel,
  familyHiddenLabels,
  familySlotTitle,
  familyVersionRows,
  isFamilySlot,
  variantBody,
  variantConflictId,
} from "./family-slot.mjs";
import { slotLoadRows } from "./movement-slot.mjs";

// ADR 040 Task 5: the admin workout view renders a family slot read-only, and
// the exercise admin shows the family and adds an approved equipment version.

const workoutPage = readFileSync(new URL("../app/admin/workouts/[id]/page.tsx", import.meta.url), "utf8");
const exercisePage = readFileSync(new URL("../app/admin/exercises/[id]/page.tsx", import.meta.url), "utf8");
const familySection = readFileSync(new URL("../app/admin/exercises/[id]/family-section.tsx", import.meta.url), "utf8");
const api = readFileSync(new URL("./api.ts", import.meta.url), "utf8");

const slot = {
  id: "slot-1",
  movement_name: "Hip Hinge",
  exercise_name: "Deadlift",
  slot_kind: "family",
  family_id: "family-deadlift",
  default_exercise_id: "ex-dumbbell",
  default_exercise_name: "Deadlift",
  excluded_exercise_ids: ["ex-kettlebell"],
  excluded_exercises: [{ exercise_id: "ex-kettlebell", name: "Deadlift", equipment_type: "kettlebell" }],
  options: [
    { exercise_id: "ex-barbell", name: "Deadlift", equipment_type: "barbell" },
    { exercise_id: "ex-dumbbell", name: "Deadlift", equipment_type: "dumbbell" },
  ],
  sets: [
    { set_index: 0, set_type: "working", reps_lo: 5, reps_hi: 5,
      loads: [
        { equipment_type: "barbell", target_weight: 225, target_weight_unit: "lb" },
        { equipment_type: "dumbbell", target_weight: 32.5, target_weight_unit: "kg" },
      ] },
  ],
};

test("a family slot is titled after its exercise", () => {
  assert.equal(isFamilySlot(slot), true);
  assert.equal(isFamilySlot({ slot_kind: "movement" }), false);
  assert.equal(isFamilySlot({}), false);
  assert.equal(familySlotTitle(slot), "Deadlift — any equipment");
});

test("its loads, hidden versions and default are shown by equipment", () => {
  assert.deepEqual(slotLoadRows(slot.sets).map((r) => [r.label, r.weights]), [
    ["Barbell", ["225 lb"]],
    ["Dumbbell", ["32.5 kg"]],
  ]);
  assert.deepEqual(familyHiddenLabels(slot), ["Kettlebell"]);
  assert.deepEqual(familyHiddenLabels({ ...slot, excluded_exercises: [{ exercise_id: "x", name: "Deadlift" }] }), ["Deadlift"],
    "an older server sends no equipment");
  assert.deepEqual(familyHiddenLabels({ ...slot, excluded_exercises: undefined }), ["ex-kettlebell"]);
  assert.deepEqual(familyHiddenLabels({ ...slot, excluded_exercises: [], excluded_exercise_ids: [] }), []);
  assert.equal(familyDefaultLabel(slot), "Dumbbell");
  assert.equal(familyDefaultLabel({ ...slot, options: [] }), "Deadlift", "falls back to the default's name");
  assert.equal(familyDefaultLabel({ ...slot, default_exercise_id: null }), null);
});

test("the workout view renders family slots with their loads, hidden equipment and default", () => {
  assert.match(workoutPage, /isFamilySlot\(exercise\)/);
  assert.match(workoutPage, /familySlotTitle\(exercise\)/);
  assert.match(workoutPage, /familyHiddenLabels\(exercise\)/);
  assert.match(workoutPage, /familyDefaultLabel\(exercise\)/);
  assert.match(workoutPage, /isMovementSlot\(exercise\) \|\| isFamily/, "family slots get the slot details too");
  for (const label of ["Hidden equipment: ", "Trainee picks the equipment"]) {
    assert.ok(workoutPage.includes(label), `page is missing ${label}`);
  }
  assert.match(api, /slot_kind\?: "exercise" \| "movement" \| "family"/);
});

test("the variant body carries only the equipment the resistance type uses", () => {
  assert.deepEqual(variantBody({ resistanceType: "weight", weightType: "trap_bar", bandTypeId: "b", machineTypeId: "m", equipmentId: "e" }), {
    resistance_type: "weight", weight_type: "trap_bar", band_type_id: null, machine_type_id: null, equipment_id: null,
  });
  assert.deepEqual(variantBody({ resistanceType: "machine", weightType: "barbell", bandTypeId: "", machineTypeId: "m1", equipmentId: "" }), {
    resistance_type: "machine", weight_type: null, band_type_id: null, machine_type_id: "m1", equipment_id: null,
  });
  assert.deepEqual(variantBody({ resistanceType: "band", weightType: "", bandTypeId: "", machineTypeId: "", equipmentId: "" }), {
    resistance_type: "band", weight_type: null, band_type_id: null, machine_type_id: null, equipment_id: null,
  });
  assert.equal(variantBody({ resistanceType: "weight", weightType: "" }), null, "free weights need a weight type");
  assert.equal(variantBody({ resistanceType: "" }), null);
});

test("a 409 names the existing version", () => {
  assert.equal(variantConflictId('{"error":"variant_exists","exercise_id":"ex-1"}'), "ex-1");
  assert.equal(variantConflictId("an exercise with that name and equipment already exists"), null);
  assert.equal(variantConflictId('{"error":"x"}'), null);
});

test("the family's versions are listed by equipment with this exercise marked", () => {
  const family = {
    id: "family-deadlift", name: "Deadlift", versions: [
      { exercise_id: "ex-dumbbell", equipment_type: "dumbbell", resistance_type: "weight", is_custom: false, catalog_status: "approved" },
      { exercise_id: "ex-band", equipment_type: "", resistance_type: "band", is_custom: true, catalog_status: "private" },
      { exercise_id: "ex-barbell", equipment_type: "barbell", resistance_type: "weight", is_custom: false, catalog_status: "approved" },
    ],
  };
  assert.deepEqual(familyVersionRows(family, "ex-barbell"), [
    { id: "ex-band", label: "Band", status: "private", isCustom: true, isCurrent: false },
    { id: "ex-barbell", label: "Barbell", status: "approved", isCustom: false, isCurrent: true },
    { id: "ex-dumbbell", label: "Dumbbell", status: "approved", isCustom: false, isCurrent: false },
  ]);
  assert.deepEqual(familyVersionRows(null, "ex-1"), []);
});

test("the exercise admin shows the family and adds an approved version", () => {
  assert.match(exercisePage, /<FamilySection exercise=\{exercise\}/);
  assert.match(familySection, /api\.listExerciseFamilies\(exercise\.movement_id\)/);
  assert.match(familySection, /api\.createExerciseVariant\(exercise\.id, body\)/);
  assert.match(familySection, />\s*\{busy \? "Adding…" : "Add equipment version"\}/);
  assert.match(familySection, /result\.status === "created"/);
  assert.match(familySection, /already has that equipment/);
  assert.match(api, /\/session-api\/exercises\/\$\{id\}\/variants/);
  assert.match(api, /res\.status === 409/);
});

test("family copy says exercise and equipment, never variant, alternative or choice", () => {
  const start = familySection.indexOf("return (");
  const copy = familySection.slice(start).replace(/variant_[a-z_]+|addVersion|VARIANT_\w+|variantBody/g, "");
  assert.doesNotMatch(copy.toLowerCase(), /\bvariant|alternative|choice/);
});
