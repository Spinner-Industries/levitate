import assert from "node:assert/strict";
import test from "node:test";

import {
  addDayRequest,
  archiveOutcome,
  archiveRequest,
  assignQueueRequest,
  blockerLabel,
  freeDays,
  moveDayRequest,
  optionalRequest,
  removeDayRequest,
  removeExerciseRequest,
  searchWorkouts,
  startTimeRequest,
  unarchiveRequest,
} from "./week-plan-edits.mjs";

test("optionalRequest flips the flag and sends nothing else", () => {
  const exercise = { id: "e1", is_optional: false, notes: "keep", sets: [{ id: "s" }], alternatives: [{}], video_url: null };
  const req = optionalRequest("w1", exercise);
  assert.deepEqual(req, { method: "PATCH", path: "/my-workouts/w1/exercises/e1", body: { is_optional: true } });
  assert.deepEqual(Object.keys(req.body), ["is_optional"], "no field the PUT would overwrite rides along");
  assert.equal(optionalRequest("w1", { ...exercise, is_optional: true }).body.is_optional, false);
});

test("removeExerciseRequest deletes the row", () => {
  assert.deepEqual(removeExerciseRequest("w1", "e1"), { method: "DELETE", path: "/my-workouts/w1/exercises/e1" });
});

test("day requests add, remove and move a scheduled day, keeping its notes", () => {
  assert.deepEqual(addDayRequest("w1", "2026-12-16"), { method: "POST", path: "/scheduled-workouts", body: { workout_id: "w1", date: "2026-12-16" } });
  const day = { date: "2026-12-14", scheduled_workout_id: "s1", notes: "Gym opens late" };
  assert.deepEqual(removeDayRequest(day), { method: "DELETE", path: "/scheduled-workouts/s1" });
  assert.deepEqual(moveDayRequest(day, "2026-12-17"), { method: "PUT", path: "/scheduled-workouts/s1", body: { date: "2026-12-17", notes: "Gym opens late" } });
  assert.equal(moveDayRequest({ ...day, notes: undefined }, "2026-12-17").body.notes, null);
  assert.deepEqual(assignQueueRequest("q1", "2026-12-18"), { method: "POST", path: "/queued-workouts/q1/assign", body: { date: "2026-12-18" } });
});

test("startTimeRequest sets or clears a day's time, keeping its day and notes", () => {
  const day = { date: "2026-12-14", scheduled_workout_id: "s1", notes: "Gym opens late", start_time: null };
  assert.deepEqual(startTimeRequest(day, "07:30"), {
    method: "PUT",
    path: "/scheduled-workouts/s1",
    body: { date: "2026-12-14", start_time: "07:30", notes: "Gym opens late" },
  });
  assert.equal(startTimeRequest({ ...day, start_time: "07:30" }, "").body.start_time, null);
  assert.equal(startTimeRequest(day, null).body.start_time, null);
  assert.ok("start_time" in startTimeRequest(day, "").body, "clearing sends null, not nothing");
});

test("archive requests", () => {
  assert.deepEqual(archiveRequest("w1", false), { method: "POST", path: "/my-workouts/w1/archive" });
  assert.deepEqual(archiveRequest("w1", true), { method: "POST", path: "/my-workouts/w1/archive?unschedule=true" });
  assert.deepEqual(unarchiveRequest("w1"), { method: "POST", path: "/my-workouts/w1/unarchive" });
});

test("archiveOutcome reads success, a blocked archive and other errors", () => {
  assert.deepEqual(archiveOutcome(200, ""), { kind: "archived" });
  const blocked = archiveOutcome(409, JSON.stringify({
    error: "This workout is still planned.",
    blockers: [
      { kind: "scheduled", id: "s1", date: "2026-12-22" },
      { kind: "queued", id: "q1", week_start: "2026-12-20" },
      { kind: "recurring", id: "r1" },
    ],
  }));
  assert.equal(blocked.kind, "blocked");
  assert.equal(blocked.message, "This workout is still planned.");
  assert.deepEqual(blocked.blockers.map(blockerLabel), [
    "Scheduled on Tue 22 Dec",
    "In This Week for the week of 20 Dec",
    "Repeats every week",
  ]);
  assert.deepEqual(archiveOutcome(409, "This workout has changed"), { kind: "error", message: "This workout has changed" });
  assert.deepEqual(archiveOutcome(404, "not found"), { kind: "error", message: "not found" });
});

test("freeDays lists the days of the week a workout is not on yet", () => {
  const entry = { days: [{ date: "2026-12-14" }, { date: "2026-12-17" }] };
  assert.deepEqual(freeDays(entry, "2026-12-14"), ["2026-12-15", "2026-12-16", "2026-12-18", "2026-12-19", "2026-12-20"]);
});

test("searchWorkouts matches any part of the name, ignoring case", () => {
  const workouts = [{ id: "1", name: "Gym A" }, { id: "2", name: "Home legs" }, { id: "3", name: "gym B" }];
  assert.deepEqual(searchWorkouts(workouts, "gym").map((w) => w.id), ["1", "3"]);
  assert.deepEqual(searchWorkouts(workouts, "  ").map((w) => w.id), ["1", "2", "3"]);
});
