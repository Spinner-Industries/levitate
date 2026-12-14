import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";

import { bodyAreaSlotTitle, isBodyAreaSlot } from "./movement-slot.mjs";
import { familyRelink, familyRelinkText, isFamilyRelink } from "./family-relink.mjs";
import { pendingCounts, SUGGESTIONS_HREF } from "./catalog-suggestions.mjs";

// ADR 041 Task 8: the admin workout view renders body-area slots read-only,
// and the suggestion queue shows family relinks with from/to movement names.

const workoutPage = readFileSync(new URL("../app/admin/workouts/[id]/page.tsx", import.meta.url), "utf8");
const list = readFileSync(new URL("../app/admin/suggestions-list.tsx", import.meta.url), "utf8");
const detail = readFileSync(new URL("../app/admin/review/suggestions/[suggestionId]/page.tsx", import.meta.url), "utf8");
const nav = readFileSync(new URL("../app/admin/admin-nav.tsx", import.meta.url), "utf8");
const api = readFileSync(new URL("./api.ts", import.meta.url), "utf8");

const bodyArea = {
  id: "slot-1",
  slot_kind: "body_area",
  muscle_groups: ["Hamstrings", "Hips / Glutes"],
  movement_name: "Hamstrings + Hips / Glutes",
  exercise_name: "Hamstrings + Hips / Glutes",
  excluded_exercise_ids: ["ex-machine"],
  excluded_exercises: [{ exercise_id: "ex-machine", name: "Leg Curl Machine", equipment_type: "machine" }],
};

test("a body-area slot is titled after its groups", () => {
  assert.equal(isBodyAreaSlot(bodyArea), true);
  assert.equal(isBodyAreaSlot({ slot_kind: "movement" }), false);
  assert.equal(isBodyAreaSlot({}), false);
  assert.equal(bodyAreaSlotTitle(bodyArea), "Any Hamstrings + Hips / Glutes");
  assert.equal(bodyAreaSlotTitle({ ...bodyArea, muscle_groups: null }), "Any Hamstrings + Hips / Glutes",
    "an older payload falls back to the name the server stores");
});

test("the workout view renders body-area slots read-only with their hidden exercises", () => {
  assert.match(workoutPage, /isBodyAreaSlot\(exercise\)/);
  assert.match(workoutPage, /bodyAreaSlotTitle\(exercise\)/);
  assert.match(workoutPage, /slotHiddenNames\(exercise\)/);
  assert.match(api, /slot_kind\?: "exercise" \| "movement" \| "family" \| "body_area"/);
  assert.match(api, /muscle_groups\?: string\[\] \| null/);
});

const families = [
  { id: "f-rdl", name: "Romanian Deadlift", movement_id: "m-rdl", movement_name: "Romanian Deadlift" },
];
const movements = [
  { id: "m-rdl", name: "Romanian Deadlift" },
  { id: "p-hinge", name: "Hip Hinge" },
];
const relinkRow = {
  id: "s1",
  entity_type: "family",
  operation: "modify",
  entity_id: "f-rdl",
  payload: { movement_id: "p-hinge" },
  status: "pending",
};

test("a family relink names the family and its from and to movements", () => {
  assert.equal(isFamilyRelink(relinkRow), true);
  assert.equal(isFamilyRelink({ ...relinkRow, entity_type: "exercise" }), false);
  assert.equal(isFamilyRelink({ ...relinkRow, payload: { notes: "x" } }), false);
  assert.deepEqual(familyRelink(relinkRow, families, movements), {
    familyName: "Romanian Deadlift",
    fromMovement: "Romanian Deadlift",
    toMovement: "Hip Hinge",
  });
  assert.equal(familyRelinkText(familyRelink(relinkRow, families, movements)), "Romanian Deadlift → Hip Hinge");
});

test("a relink whose family or movement isn't loaded falls back to short ids", () => {
  const relink = familyRelink({ ...relinkRow, entity_id: "abcdef1234", payload: { movement_id: "9876543210" } }, [], []);
  assert.deepEqual(relink, { familyName: "abcdef12", fromMovement: "", toMovement: "98765432" });
  assert.equal(familyRelink({ ...relinkRow, operation: "advise", payload: {} }, families, movements), null);
});

test("family suggestions have their own queue, counted in the sidebar", () => {
  assert.equal(SUGGESTIONS_HREF.family, "/admin/exercises/family-suggestions");
  assert.deepEqual(pendingCounts([relinkRow, { ...relinkRow, status: "approved" }]),
    { movement: 0, exercise: 0, workout: 0, family: 1 });
  const page = readFileSync(new URL("../app/admin/exercises/family-suggestions/page.tsx", import.meta.url), "utf8");
  assert.match(page, /entityType="family"/);
  assert.match(nav, /suggestions: "family"/);
  assert.match(api, /entity_type: "movement" \| "exercise" \| "workout" \| "family"/);
});

test("the queue and the detail page show the relink and offer approve and reject", () => {
  assert.match(list, /familyRelink\(/);
  assert.match(list, /From movement/);
  assert.match(list, /To movement/);
  assert.match(detail, /familyRelink\(/);
  assert.match(detail, /approve\(\)/);
  assert.match(detail, /reject\(\)/);
});
