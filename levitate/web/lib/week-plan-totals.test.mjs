import assert from "node:assert/strict";
import test from "node:test";

import {
  AREA_LABELS,
  areaGroups,
  areaMovements,
  countText,
  daysText,
  duplicateExerciseIds,
  rowForExercise,
  rowId,
  tabRows,
  totalsText,
  warningTargets,
} from "./week-plan-totals.mjs";

const row = (fields) => ({
  sessions: 2, days: ["2026-12-14", "2026-12-17"], sets: 6, sessions_with_optional: 2, sets_with_optional: 6, exercise_ids: [],
  ...fields,
});

const totals = {
  by_exercise: [
    row({ key: "exercise:sq", name: "Back Squat", area: "legs", choice: false, exercise_ids: ["a1", "b1"] }),
    row({ key: "name:curl", name: "Curl", area: "pull", choice: false, sessions: 0, days: [], sets: 0, sessions_with_optional: 1, sets_with_optional: 3, exercise_ids: ["a2"] }),
    row({ key: "name:row", name: "Row", area: "pull", choice: false, exercise_ids: ["a3"] }),
    row({ key: "name:row", name: "Row", area: "pull", choice: true, sessions: 1, days: ["2026-12-14"], sets: 3, sessions_with_optional: 1, sets_with_optional: 3, exercise_ids: ["c1"] }),
  ],
  by_movement: [
    row({ key: "movement:squat", kind: "movement", name: "Squat", area: "legs", choice: false, exercise_ids: ["a1", "b1"] }),
    row({ key: "family:calf", kind: "family", name: "Calf Raise", area: "ankle", choice: false, sessions: 3, exercise_ids: ["a4", "b4"] }),
  ],
  by_muscle_group: [row({ muscle_group: "Thighs", exercise_ids: ["a1", "b1"] })],
  by_body_area: [
    row({ area: "legs", movements: ["movement:squat"], exercise_ids: ["a1", "b1"] }),
    row({ area: "ankle", movements: ["family:calf"], sessions: 3, exercise_ids: ["a4", "b4"] }),
  ],
};

test("areaGroups buckets rows by the API's areas, in its order", () => {
  const groups = areaGroups(totals.by_exercise);
  assert.deepEqual(groups.map((g) => g.area), ["legs", "pull"]);
  assert.equal(groups[0].label, AREA_LABELS.legs);
  assert.deepEqual(groups[1].rows.map((r) => r.name), ["Curl", "Row", "Row"]);
  assert.equal(AREA_LABELS.push_shoulder, "Push / shoulder");
});

test("countText shows optional work as a second number, or folds it in", () => {
  const curl = totals.by_exercise[1];
  assert.deepEqual(countText(curl, "sessions", false), { main: "0", extra: "+1 optional" });
  assert.deepEqual(countText(curl, "sets", false), { main: "0", extra: "+3 optional" });
  assert.deepEqual(countText(curl, "sessions", true), { main: "1", extra: null });
  assert.deepEqual(countText(totals.by_exercise[0], "sets", false), { main: "6", extra: null });
});

test("daysText names the days", () => {
  assert.equal(daysText(["2026-12-14", "2026-12-17"]), "Mon, Thu");
  assert.equal(daysText([]), "—");
});

test("rowId tells a choice row from the same exercise outside a choice", () => {
  assert.notEqual(rowId(totals.by_exercise[2]), rowId(totals.by_exercise[3]));
  assert.equal(rowId(totals.by_muscle_group[0]), "Thighs");
  assert.equal(rowId(totals.by_body_area[0]), "legs");
});

test("rowForExercise finds the row a column exercise belongs to", () => {
  assert.equal(rowForExercise(totals.by_exercise, "b1"), rowId(totals.by_exercise[0]));
  assert.equal(rowForExercise(totals.by_exercise, "c1"), rowId(totals.by_exercise[3]));
  assert.equal(rowForExercise(totals.by_movement, "a4"), "family:calf|false");
  assert.equal(rowForExercise(totals.by_exercise, "nope"), null);
});

test("areaMovements opens a body area into its movement rows", () => {
  assert.deepEqual(areaMovements(totals.by_body_area[1], totals.by_movement).map((r) => r.name), ["Calf Raise"]);
});

test("duplicateExerciseIds collects the exercises of duplicate warnings only", () => {
  const warnings = [
    { kind: "duplicate_exercise_in_workout", message: "", workout_ids: ["w"], exercise_ids: ["x1", "x2"], days: [] },
    { kind: "muscle_group_consecutive_days", message: "", workout_ids: ["w"], exercise_ids: ["y1"], days: [] },
  ];
  assert.deepEqual([...duplicateExerciseIds(warnings)].sort(), ["x1", "x2"]);
});

test("warningTargets names the workouts and days a warning points at", () => {
  const entries = [
    { workout_id: "w1", workout: { name: "Legs" } },
    { workout_id: "w2", workout: { name: "Push" } },
  ];
  const t = warningTargets({ kind: "same_workout_consecutive_days", message: "", workout_ids: ["w1", "gone"], exercise_ids: [], days: ["2026-12-14", "2026-12-15"] }, entries);
  assert.deepEqual(t.workouts, [{ id: "w1", name: "Legs" }]);
  assert.deepEqual(t.days, [{ date: "2026-12-14", label: "Mon 14" }, { date: "2026-12-15", label: "Tue 15" }]);
});

test("totalsText is a tab-separated table of the tab", () => {
  const text = totalsText("exercises", totals, false);
  const lines = text.split("\n");
  assert.equal(lines[0], "Area\tExercise\tTimes per week\tDays\tWeekly sets");
  assert.equal(lines[1], "Legs\tBack Squat\t2\tMon, Thu\t6");
  assert.equal(lines[2], "Pull\tCurl\t0 +1 optional\t—\t0 +3 optional");
  assert.equal(lines[4], "Pull\tRow (choice)\t1\tMon\t3");
  assert.equal(totalsText("muscle_groups", totals, true).split("\n")[1], "Thighs\t2\tMon, Thu\t6");
  assert.equal(totalsText("body_areas", totals, false).split("\n")[0], "Body area\tDays trained\tDays\tWeekly sets");
  assert.equal(totalsText("movements", totals, false).split("\n")[2], "Ankle\tCalf Raise (all variants)\t3\tMon, Thu\t6");
  assert.ok(!text.includes("\t\t"));
});

test("tabRows picks each tab's rows, and a selected exercise finds its row in any tab", () => {
  assert.equal(tabRows("exercises", totals), totals.by_exercise);
  assert.equal(tabRows("movements", totals), totals.by_movement);
  assert.equal(rowForExercise(tabRows("body_areas", totals), "b4"), "ankle");
  assert.equal(rowForExercise(tabRows("muscle_groups", totals), "a1"), "Thighs");
});
