import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { categoryLabel, EXERCISE_FLAG_CATEGORIES, flaggedExerciseCount, groupExerciseFlags, withoutExercise } from "./exercise-flags.mjs";

const flag = (id, itemId, category, createdAt, extra = {}) => ({
  id, item_type: "exercise", item_id: itemId, flagged_by: "u", category, reason: "", status: "open", created_at: createdAt, updated_at: createdAt,
  item_name: "Row", movement_name: "Row", resistance_type: "weight", weight_type: "dumbbell", open_flag_count: 1, ...extra,
});

test("categories match the API's db.ExerciseFlagCategories", () => {
  const go = readFileSync(new URL("../../api/internal/db/catalog_flags.go", import.meta.url), "utf8");
  const block = go.slice(go.indexOf("var ExerciseFlagCategories"), go.indexOf("}", go.indexOf("var ExerciseFlagCategories")));
  assert.deepEqual([...block.matchAll(/"(\w+)"/g)].map((m) => m[1]), EXERCISE_FLAG_CATEGORIES.map((c) => c.value));
});

test("labels a category, falling back to the raw value", () => {
  assert.equal(categoryLabel("wrong_video"), "Wrong video");
  assert.equal(categoryLabel("mystery"), "mystery");
  assert.equal(categoryLabel(null), "");
});

test("groups flags by exercise, most-flagged first, then most recent", () => {
  const groups = groupExerciseFlags([
    flag("1", "a", "wrong_video", "2026-10-01T00:00:00Z"),
    flag("2", "b", "wrong_name", "2026-10-03T00:00:00Z", { item_name: "Squat", resistance_type: "bodyweight", weight_type: null, movement_name: "Squat" }),
    flag("3", "a", "wrong_muscles", "2026-10-02T00:00:00Z", { reason: "lats, not chest" }),
    flag("4", "c", "duplicate", "2026-10-04T00:00:00Z", { item_name: "Curl" }),
    flag("5", "a", "wrong_video", "2026-10-05T00:00:00Z"),
  ]);
  assert.deepEqual(groups.map((g) => g.exerciseId), ["a", "c", "b"]);
  const [a] = groups;
  assert.equal(a.name, "Row (Dumbbell)");
  assert.equal(a.movementName, "Row");
  assert.equal(a.count, 3);
  assert.deepEqual(a.categories, ["wrong_video", "wrong_muscles"]);
  assert.deepEqual(a.flags.map((f) => f.id), ["5", "3", "1"]);
  assert.equal(groups[2].name, "Squat");
});

test("a category filter keeps whole groups that reported it", () => {
  const flags = [
    flag("1", "a", "wrong_video", "2026-10-01T00:00:00Z"),
    flag("2", "a", "wrong_name", "2026-10-02T00:00:00Z"),
    flag("3", "b", "wrong_name", "2026-10-03T00:00:00Z"),
    flag("4", "c", "other", "2026-10-04T00:00:00Z", { reason: "x" }),
  ];
  const groups = groupExerciseFlags(flags, "wrong_name");
  assert.deepEqual(groups.map((g) => g.exerciseId), ["a", "b"]);
  // Resolving closes every open flag, so the group still shows them all.
  assert.equal(groups[0].count, 2);
  assert.deepEqual(groupExerciseFlags(flags, "").map((g) => g.exerciseId), ["a", "c", "b"]);
  assert.deepEqual(groupExerciseFlags([], "wrong_video"), []);
});

test("removes a resolved exercise's flags and counts flagged exercises", () => {
  const flags = [flag("1", "a", "wrong_video", "2026-10-01T00:00:00Z"), flag("2", "a", "duplicate", "2026-10-02T00:00:00Z"), flag("3", "b", "duplicate", "2026-10-03T00:00:00Z")];
  assert.equal(flaggedExerciseCount(flags), 2);
  const rest = withoutExercise(flags, "a");
  assert.deepEqual(rest.map((f) => f.id), ["3"]);
  assert.equal(flaggedExerciseCount(rest), 1);
  assert.equal(flaggedExerciseCount([]), 0);
});
