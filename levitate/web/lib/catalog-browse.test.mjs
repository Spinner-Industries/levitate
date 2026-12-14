import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";

import { exerciseMatchesFilters, exercisePrescription } from "./catalog-browse.mjs";

const exercise = {
  name: "Goblet Squat",
  movement_name: "Squat",
  exercise_type: "set",
  suggested_sets: 3,
  suggested_reps: 10,
  suggested_duration: null,
  suggested_distance: null,
  distance_unit: null,
};

test("exerciseMatchesFilters searches exercise and movement names", () => {
  assert.equal(exerciseMatchesFilters(exercise, "goblet", ""), true);
  assert.equal(exerciseMatchesFilters(exercise, "squat", ""), true);
  assert.equal(exerciseMatchesFilters(exercise, "press", ""), false);
});

test("exerciseMatchesFilters applies the exercise type", () => {
  assert.equal(exerciseMatchesFilters(exercise, "", "set"), true);
  assert.equal(exerciseMatchesFilters(exercise, "", "timer"), false);
});

test("exercisePrescription formats set, timer, and distance suggestions", () => {
  assert.equal(exercisePrescription(exercise), "3 sets × 10 reps");
  assert.equal(exercisePrescription({ ...exercise, exercise_type: "timer", suggested_duration: 60 }), "60 sec");
  assert.equal(exercisePrescription({ ...exercise, exercise_type: "distance", suggested_distance: 5, distance_unit: "km" }), "5 km");
  assert.equal(exercisePrescription({ ...exercise, suggested_sets: null, suggested_reps: null }), "Set exercise");
});

test("the exercises page names its search box and type select", () => {
  const page = readFileSync(new URL("../app/exercises/page.tsx", import.meta.url), "utf8");
  assert.match(page, /type="search"\s+aria-label="Search exercises"/);
  assert.match(page, /<select\s+aria-label="Exercise type"/);
});
