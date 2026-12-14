import test from "node:test";
import assert from "node:assert/strict";
import { exerciseDisplayName } from "./exercise-naming.mjs";

test("weighted exercises show the implement in brackets", () => {
  assert.equal(exerciseDisplayName("Bench Press", "weight", "dumbbell"), "Bench Press (Dumbbell)");
  assert.equal(exerciseDisplayName("Row", "weight", "cable_pulley"), "Row (Cable)");
  assert.equal(exerciseDisplayName("Curl", "weight", "ez_bar"), "Curl (EZ Bar)");
  assert.equal(exerciseDisplayName("Squat", "weight", "smith_machine"), "Squat (Smith Machine)");
});

test("band, bodyweight and machine", () => {
  assert.equal(exerciseDisplayName("Hip Abduction", "band", null), "Hip Abduction (Band)");
  assert.equal(exerciseDisplayName("Push-Up", "bodyweight", null), "Push-Up");
  assert.equal(exerciseDisplayName("Leg Press", "machine", null), "Leg Press");
  assert.equal(exerciseDisplayName("Plank", null, null), "Plank");
});

test("no repeat when the name already has the implement", () => {
  assert.equal(exerciseDisplayName("Kettlebell Swing", "weight", "kettlebell"), "Kettlebell Swing");
});

test("retired resistance types still show the implement", () => {
  assert.equal(exerciseDisplayName("Row", "dumbbell", null), "Row (Dumbbell)");
  assert.equal(exerciseDisplayName("Woodchopper", "cable", null), "Woodchopper (Cable)");
});
