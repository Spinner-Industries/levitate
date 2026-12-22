import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";

import { applicableExerciseFields, EXERCISE_LATERALITIES, exerciseLoadError, exerciseUpdateBody, lateralityLabel, lateralityName } from "./admin-exercise-form.mjs";

test("switching from set to timer hides reps and shows duration", () => {
  const setFields = applicableExerciseFields("set", "weight");
  assert.equal(setFields.suggestedReps, true);
  assert.equal(setFields.suggestedDuration, false);

  const timerFields = applicableExerciseFields("timer", "weight");
  assert.equal(timerFields.suggestedReps, false);
  assert.equal(timerFields.suggestedDuration, true);
});

test("resistance-specific fields expose only their matching picker", () => {
  assert.equal(applicableExerciseFields("set", "weight").weightType, true);
  assert.equal(applicableExerciseFields("set", "band").bandType, true);
  assert.equal(applicableExerciseFields("timer", "machine").machineType, true);
  assert.equal(applicableExerciseFields("set", "bodyweight").equipment, true);
  assert.equal(applicableExerciseFields("distance", "band").bandType, false);
});

test("full update payload persists PUT-only fields and clears inapplicable values", () => {
  const body = exerciseUpdateBody({
    name: "Run",
    movementId: "movement-id",
    movementName: "Running",
    exerciseType: "distance",
    suggestedSets: "3",
    suggestedReps: "12",
    resistanceType: "weight",
    weightType: "barbell",
    bandTypeId: "band-id",
    machineTypeId: "machine-id",
    equipmentId: "equipment-id",
    laterality: "unilateral",
    suggestedDuration: "60",
    suggestedDistance: "5.5",
    distanceUnit: "km",
    notes: "Steady pace",
    catalogStatus: "pending",
    updatedAt: "2026-11-25T08:21:02.123456Z",
  });

  assert.equal(body.expected_updated_at, "2026-11-25T08:21:02.123456Z");

  assert.equal(body.suggested_sets, 3);
  assert.equal(body.suggested_reps, null);
  assert.equal(body.suggested_distance, 5.5);
  assert.equal(body.distance_unit, "km");
  assert.equal(body.resistance_type, null);
  assert.equal(body.weight_type, null);
  assert.equal(body.laterality, "unilateral");
  assert.equal("is_bilateral" in body, false);
});

test("an exercise definition offers only bilateral and unilateral", () => {
  assert.deepEqual(EXERCISE_LATERALITIES, ["bilateral", "unilateral"]);
});

test("laterality badge labels name the pinned side", () => {
  assert.equal(lateralityLabel("bilateral", true), "both sides");
  assert.equal(lateralityLabel("unilateral", false), "each side separately");
  assert.equal(lateralityLabel("left", false), "left only");
  assert.equal(lateralityLabel("right", false), "right only");
});

test("laterality badge falls back to is_bilateral when the API omits laterality", () => {
  assert.equal(lateralityLabel(undefined, true), "both sides");
  assert.equal(lateralityLabel(undefined, false), "each side separately");
});

test("a laterality option shows the app's words, not the stored value", () => {
  assert.equal(lateralityName("bilateral"), "Both sides");
  assert.equal(lateralityName("unilateral"), "Each side separately");
  assert.equal(lateralityName("left"), "Left side only");
  assert.equal(lateralityName("right"), "Right side only");
});

test("no laterality a person reads says bilateral or unilateral", () => {
  for (const value of ["bilateral", "unilateral", "left", "right", undefined]) {
    for (const flag of [true, false]) {
      assert.doesNotMatch(lateralityLabel(value, flag), /lateral/i);
    }
    if (value) assert.doesNotMatch(lateralityName(value), /lateral/i);
  }
});

test("exercise API client sends full updates with PUT", () => {
  const api = readFileSync(new URL("./api.ts", import.meta.url), "utf8");
  assert.match(api, /putAdminExercise\s*\(/);
  assert.match(api, /method:\s*"PUT"/);
});

test("a signed-out exercise load asks the admin to sign in", () => {
  assert.deepEqual(exerciseLoadError(new Error("GET /admin/exercises/68fc7eeb-7cda-4f8b-b548-3b689375bf8c → 401")), { message: "Sign in to edit this exercise.", signIn: true });
});

test("a non-admin exercise load says an admin account is required", () => {
  assert.deepEqual(exerciseLoadError(new Error("GET /admin/band-types → 403")), { message: "An admin account is required.", signIn: false });
});

test("other exercise load failures keep the generic message, even with 401 in the id", () => {
  assert.deepEqual(exerciseLoadError(new Error("GET /admin/exercises/4010-abcd → 500")), { message: "Failed to load exercise.", signIn: false });
  assert.deepEqual(exerciseLoadError(new TypeError("Failed to fetch")), { message: "Failed to load exercise.", signIn: false });
});
