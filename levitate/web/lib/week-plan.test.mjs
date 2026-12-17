import assert from "node:assert/strict";
import test from "node:test";

import {
  addDays,
  dayLabel,
  dayStrip,
  formatDuration,
  groupLabel,
  mondayOf,
  multiDayLine,
  prescription,
  sectionItems,
  setShape,
  weekParam,
  weekRangeLabel,
} from "./week-plan.mjs";

test("mondayOf snaps any day to its Monday", () => {
  assert.equal(mondayOf("2026-12-14"), "2026-12-14");
  assert.equal(mondayOf("2026-12-17"), "2026-12-14");
  assert.equal(mondayOf("2026-12-20"), "2026-12-14"); // Sunday ends the week
  assert.equal(mondayOf("2027-01-01"), "2026-12-28");
  assert.equal(mondayOf(new Date(Date.UTC(2026, 11, 15, 23, 59))), "2026-12-14");
});

test("weekParam reads ?week as a Monday, or null", () => {
  assert.equal(weekParam("2026-12-14"), "2026-12-14");
  assert.equal(weekParam("2026-12-16"), "2026-12-14");
  for (const raw of [undefined, "", "next", "2026-13-01", "2026-02-30", ["2026-12-14"]]) {
    assert.equal(weekParam(raw), null, String(raw));
  }
});

test("addDays crosses months and years", () => {
  assert.equal(addDays("2026-12-28", 7), "2027-01-04");
  assert.equal(addDays("2026-12-14", -7), "2026-12-07");
});

test("day labels and the week range", () => {
  assert.equal(dayLabel("2026-12-14"), "Mon");
  assert.equal(dayLabel("2026-12-20"), "Sun");
  assert.equal(weekRangeLabel("2026-12-14"), "14 – 20 Dec 2026");
  assert.equal(weekRangeLabel("2026-12-28"), "28 Dec – 3 Jan 2027");
});

test("formatDuration rounds to minutes", () => {
  assert.equal(formatDuration(0), "0 min");
  assert.equal(formatDuration(29), "0 min");
  assert.equal(formatDuration(30), "1 min");
  assert.equal(formatDuration(45 * 60), "45 min");
  assert.equal(formatDuration(65 * 60), "1 h 5 min");
  assert.equal(formatDuration(120 * 60), "2 h");
});

test("multiDayLine names the days of a workout on more than one", () => {
  const day = (date) => ({ date, scheduled_workout_id: date });
  assert.equal(multiDayLine([day("2026-12-14")]), null);
  assert.equal(multiDayLine([day("2026-12-14"), day("2026-12-17")]), "On Mon and Thu: changes apply to both days.");
  assert.equal(
    multiDayLine([day("2026-12-14"), day("2026-12-16"), day("2026-12-18")]),
    "On Mon, Wed and Fri: changes apply to all 3 days.",
  );
});

test("setShape and prescription summarise sets", () => {
  assert.equal(setShape({ reps_lo: 8, reps_hi: 10, target_weight: 60, target_weight_unit: "kg" }), "8-10 @ 60 kg");
  assert.equal(setShape({ reps_lo: 5, reps_hi: 5 }), "5");
  assert.equal(setShape({ duration_sec: 30 }), "30 s");
  assert.equal(setShape({ duration_sec: 90 }), "1 min 30 s");
  assert.equal(setShape({ reps_lo: 12, weight_hint: "bodyweight" }), "12 @ bodyweight");
  assert.equal(setShape({ reps_hi: 6, target_weight: 135 }), "6 @ 135 lb");

  const ex = (fields) => ({ exercise_type: "set", laterality: "bilateral", sets: [], ...fields });
  const s = (fields) => ({ ...fields });
  assert.equal(prescription(ex({ sets: [s({ reps_lo: 8, reps_hi: 10, target_weight: 60, target_weight_unit: "kg" }), s({ reps_lo: 8, reps_hi: 10, target_weight: 60, target_weight_unit: "kg" }), s({ reps_lo: 8, reps_hi: 10, target_weight: 60, target_weight_unit: "kg" })] })), "3 x 8-10 @ 60 kg");
  assert.equal(prescription(ex({ sets: [s({ duration_sec: 30 }), s({ duration_sec: 30 }), s({ duration_sec: 30 })] })), "3 x 30 s");
  assert.equal(prescription(ex({ sets: [s({ reps_lo: 10 }), s({ reps_lo: 8 }), s({ reps_lo: 6 })] })), "10, 8, 6");
  assert.equal(prescription(ex({ suggested_sets: 3, suggested_reps: 12 })), "3 x 12");
  assert.equal(prescription(ex({ exercise_type: "timer", suggested_duration: 300 })), "5 min");
  assert.equal(prescription(ex({ exercise_type: "interval", interval: { work_duration_sec: 20, rest_duration_sec: 10, rounds: 8 } })), "8 x 20 s on / 10 s off");
  assert.equal(prescription(ex({ exercise_type: "cardio", suggested_duration: 1200, cardio: { modality: "bike" } })), "20 min · bike");
  assert.equal(prescription(ex({ exercise_type: "distance", suggested_distance: 5, distance_unit: "km" })), "5 km");
  assert.equal(prescription(ex({ laterality: "unilateral", sets: [s({ reps_lo: 10 }), s({ reps_lo: 10 })] })), "2 x 10 each side");
  assert.equal(prescription(ex({})), "");
});

test("a group member's prescription is one round's set", () => {
  const member = { exercise_type: "set", laterality: "bilateral", superset_id: "g", sets: [{ reps_lo: 12 }] };
  assert.equal(prescription(member, { group_kind: "superset", rounds: 3 }), "12");
  const ramp = { ...member, sets: [{ reps_lo: 12 }, { reps_lo: 10 }, { reps_lo: 8 }] };
  assert.equal(prescription(ramp, { group_kind: "superset", rounds: 3 }), "12, 10, 8");
});

test("groupLabel names the kind and rounds", () => {
  assert.equal(groupLabel({ group_kind: "superset", rounds: 3, is_optional: false }), "Superset · 3 rounds");
  assert.equal(groupLabel({ group_kind: "superset", rounds: 1, is_optional: false }), "Superset · 1 round");
  assert.equal(groupLabel({ group_kind: "choice", rounds: 1, is_optional: false }), "Choose one");
});

test("sectionItems interleaves exercises and groups by position, in section order", () => {
  const workout = {
    sections: [
      { id: "main", name: "Main", sort_order: 1, is_optional: false },
      { id: "warm", name: "Warmup", sort_order: 0, is_optional: false },
      { id: "empty", name: "Cooldown", sort_order: 2, is_optional: false },
    ],
    supersets: [{ id: "g", name: "Pair", section: "main", section_id: "main", sort_order: 0, rounds: 3, group_kind: "superset" }],
    exercises: [
      { id: "c", section_id: "main", section: "main", sort_order: 3, superset_id: null },
      { id: "m2", section_id: "main", section: "main", sort_order: 2, superset_id: "g" },
      { id: "a", section_id: "main", section: "main", sort_order: 0, superset_id: null },
      { id: "m1", section_id: "main", section: "main", sort_order: 1, superset_id: "g" },
      { id: "w", section_id: null, section: "warmup", sort_order: 0, superset_id: null },
    ],
  };
  const out = sectionItems(workout);
  assert.deepEqual(out.map((s) => s.section.name), ["Warmup", "Main"]);
  assert.deepEqual(out[0].items.map((i) => i.exercise.id), ["w"]);
  const main = out[1].items;
  assert.deepEqual(main.map((i) => i.kind), ["exercise", "group", "exercise"]);
  assert.deepEqual(main[1].members.map((m) => m.id), ["m1", "m2"]);
  assert.equal(main[2].exercise.id, "c");
});

test("dayStrip lists each day's workouts and estimated time", () => {
  const entry = (id, name, days, required) => ({
    workout_id: id,
    workout: { name },
    days: days.map((date) => ({ date, scheduled_workout_id: `${id}-${date}` })),
    estimate: { required_sec: required, with_optional_sec: required + 600, unestimated: [] },
  });
  const strip = dayStrip("2026-12-14", [entry("a", "Legs", ["2026-12-14", "2026-12-17"], 3600), entry("b", "Run", ["2026-12-14"], 1800)]);
  assert.equal(strip.length, 7);
  assert.equal(strip[0].label, "Mon");
  assert.deepEqual(strip[0].workouts.map((w) => w.name), ["Legs", "Run"]);
  assert.equal(strip[0].requiredSec, 5400);
  assert.equal(strip[0].withOptionalSec, 6600);
  assert.equal(strip[3].requiredSec, 3600);
  assert.equal(strip[1].workouts.length, 0);
  assert.equal(strip[6].date, "2026-12-20");
});

test("dayStrip carries each workout's start time, timed ones after the day's untimed, earliest first", () => {
  const entry = (id, name, days) => ({
    workout_id: id,
    workout: { name },
    days,
    estimate: { required_sec: 600, with_optional_sec: 600, unestimated: [] },
  });
  const strip = dayStrip("2026-12-14", [
    entry("a", "Evening run", [{ date: "2026-12-14", scheduled_workout_id: "a1", start_time: "18:00" }]),
    entry("b", "Morning lift", [{ date: "2026-12-14", scheduled_workout_id: "b1", start_time: "07:30" }]),
    entry("c", "Stretch", [{ date: "2026-12-14", scheduled_workout_id: "c1" }]),
  ]);
  assert.deepEqual(
    strip[0].workouts.map((w) => [w.name, w.startTime]),
    [["Stretch", null], ["Morning lift", "07:30"], ["Evening run", "18:00"]],
  );
});
