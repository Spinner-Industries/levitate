import assert from "node:assert/strict";
import test from "node:test";

import {
  absentTargets,
  parseTargetInput,
  rangeText,
  rowSubject,
  statusLabel,
  targetRequest,
  targetSummary,
  targetsForSubject,
} from "./week-plan-targets.mjs";

const target = (fields) => ({
  id: "t1", kind: "movement", movement_id: "m1", family_id: null, body_area: null, muscle_group: null,
  unit: "sessions", min_per_week: 2, max_per_week: 3, notes: null, subject_name: "Step-down",
  actual: 1, actual_with_optional: 1, status: "under", ...fields,
});

test("rangeText reads a target's range with its unit", () => {
  assert.equal(rangeText(target({})), "2-3 sessions / week");
  assert.equal(rangeText(target({ max_per_week: null, min_per_week: 3 })), "3+ sessions / week");
  assert.equal(rangeText(target({ min_per_week: null, max_per_week: 12, unit: "sets" })), "up to 12 sets / week");
  assert.equal(rangeText(target({ min_per_week: 4, max_per_week: 4, unit: "sets" })), "4 sets / week");
  assert.equal(rangeText(target({ min_per_week: 1, max_per_week: 1 })), "1 session / week");
});

test("statusLabel pairs an icon with words", () => {
  assert.deepEqual(statusLabel("under"), { icon: "▼", text: "Under" });
  assert.deepEqual(statusLabel("met"), { icon: "✓", text: "Met" });
  assert.deepEqual(statusLabel("over"), { icon: "▲", text: "Over" });
});

test("rowSubject says what a totals row's target is about", () => {
  assert.deepEqual(rowSubject("movements", { key: "movement:m1" }), { kind: "movement", movement_id: "m1" });
  assert.deepEqual(rowSubject("movements", { key: "family:f1" }), { kind: "family", family_id: "f1" });
  assert.equal(rowSubject("movements", { key: "name:plank" }), null, "an exercise with no movement takes no target");
  assert.deepEqual(rowSubject("body_areas", { area: "legs" }), { kind: "body_area", body_area: "legs" });
  assert.equal(rowSubject("body_areas", { area: "other" }), null, "other, for work that fits no area, takes no target");
  assert.deepEqual(rowSubject("muscle_groups", { muscle_group: "Thighs" }), { kind: "muscle_group", muscle_group: "Thighs" });
  assert.equal(rowSubject("exercises", { key: "exercise:x" }), null);
});

test("targetsForSubject finds a row's targets, one per unit", () => {
  const targets = [target({}), target({ id: "t2", unit: "sets" }), target({ id: "t3", movement_id: "m2" }), target({ id: "t4", kind: "body_area", movement_id: null, body_area: "legs" })];
  assert.deepEqual(targetsForSubject(targets, { kind: "movement", movement_id: "m1" }).map((t) => t.id), ["t1", "t2"]);
  assert.deepEqual(targetsForSubject(targets, { kind: "body_area", body_area: "legs" }).map((t) => t.id), ["t4"]);
});

test("parseTargetInput checks the numbers before they are sent", () => {
  assert.deepEqual(parseTargetInput({ min: "2", max: "3", unit: "sessions" }), { ok: true, min: 2, max: 3, unit: "sessions" });
  assert.deepEqual(parseTargetInput({ min: "3", max: "", unit: "sets" }), { ok: true, min: 3, max: null, unit: "sets" });
  assert.deepEqual(parseTargetInput({ min: " ", max: "12", unit: "sets" }), { ok: true, min: null, max: 12, unit: "sets" });
  for (const [input, error] of [
    [{ min: "", max: "", unit: "sessions" }, "Set a minimum, a maximum or both."],
    [{ min: "4", max: "3", unit: "sessions" }, "The minimum cannot be more than the maximum."],
    [{ min: "-1", max: "", unit: "sessions" }, "Use whole numbers of 0 or more."],
    [{ min: "2.5", max: "", unit: "sessions" }, "Use whole numbers of 0 or more."],
    [{ min: "two", max: "", unit: "sessions" }, "Use whole numbers of 0 or more."],
    [{ min: "2", max: "", unit: "minutes" }, "Choose sessions or sets."],
  ]) {
    assert.deepEqual(parseTargetInput(input), { ok: false, error }, JSON.stringify(input));
  }
});

test("targetRequest creates, updates or clears a target", () => {
  const subject = { kind: "family", family_id: "f1" };
  assert.deepEqual(targetRequest(null, subject, { min: 2, max: null, unit: "sets" }), {
    method: "POST", path: "/weekly-training-targets",
    body: { kind: "family", family_id: "f1", unit: "sets", min_per_week: 2, max_per_week: null },
  });
  assert.deepEqual(targetRequest(target({ id: "t9" }), subject, { min: 2, max: 3, unit: "sets" }).path, "/weekly-training-targets/t9");
  assert.equal(targetRequest(target({ id: "t9" }), subject, { min: 2, max: 3, unit: "sets" }).method, "PUT");
  assert.deepEqual(targetRequest(target({ id: "t9" }), subject, null), { method: "DELETE", path: "/weekly-training-targets/t9" });
});

test("absentTargets lists a tab's targets whose subject is not in the week", () => {
  const totals = { by_movement: [{ key: "movement:m1" }, { key: "family:f1" }], by_body_area: [{ area: "legs" }], by_muscle_group: [] };
  const targets = [
    target({}),
    target({ id: "t2", movement_id: "m9", subject_name: "Pull-up" }),
    target({ id: "t3", kind: "family", movement_id: null, family_id: "f1" }),
    target({ id: "t4", kind: "body_area", movement_id: null, body_area: "ankle" }),
    target({ id: "t5", kind: "muscle_group", movement_id: null, muscle_group: "Calves" }),
  ];
  assert.deepEqual(absentTargets("movements", totals, targets).map((t) => t.id), ["t2"]);
  assert.deepEqual(absentTargets("body_areas", totals, targets).map((t) => t.id), ["t4"]);
  assert.deepEqual(absentTargets("muscle_groups", totals, targets).map((t) => t.id), ["t5"]);
  assert.deepEqual(absentTargets("exercises", totals, targets), []);
});

test("targetSummary counts the met targets and words the misses", () => {
  const summary = targetSummary([
    target({}),
    target({ id: "t2", status: "met", actual: 3 }),
    target({ id: "t3", status: "over", actual: 5, kind: "body_area", body_area: "legs", subject_name: "legs", min_per_week: 2, max_per_week: 4 }),
  ]);
  assert.equal(summary.text, "1 of 3 targets met");
  assert.deepEqual(summary.misses, [
    "Step-down: 1 of 2-3 sessions / week (under)",
    "Legs: 5 of 2-4 sessions / week (over)",
  ]);
  assert.equal(targetSummary([]).text, "");
});
