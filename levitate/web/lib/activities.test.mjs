import assert from "node:assert/strict";
import test from "node:test";

import {
  activitiesOn,
  activityForm,
  activityLine,
  activityRequest,
  defaultActivityDate,
  deleteActivityRequest,
  doneOutsideLines,
  formatDistance,
  outsideSessions,
  sourceLabel,
  sourceLink,
  sportLabel,
} from "./activities.mjs";

const sports = [{ name: "cycling", label: "Cycling" }, { name: "climbing", label: "Climbing" }];

test("sportLabel reads the sports list, else words the name", () => {
  assert.equal(sportLabel("cycling", sports), "Cycling");
  assert.equal(sportLabel("martial_arts", []), "Martial arts");
});

test("formatDistance in metres below a kilometre, else kilometres", () => {
  assert.equal(formatDistance(800), "800 m");
  assert.equal(formatDistance(25000), "25 km");
  assert.equal(formatDistance(12540), "12.5 km");
  assert.equal(formatDistance(null), "");
});

test("activityLine joins sport, name, duration and distance it has", () => {
  const ride = { sport: "cycling", name: "Morning ride", duration_seconds: 3600, distance_meters: 25000 };
  assert.equal(activityLine(ride, sports), "Cycling · Morning ride · 1 h · 25 km");
  assert.equal(activityLine({ sport: "climbing", name: "Crag", duration_seconds: null, distance_meters: null }, sports), "Climbing · Crag");
});

test("activitiesOn keeps a day's activities in order", () => {
  const list = [{ id: "a", local_date: "2026-12-14" }, { id: "b", local_date: "2026-12-15" }, { id: "c", local_date: "2026-12-14" }];
  assert.deepEqual(activitiesOn(list, "2026-12-14").map((a) => a.id), ["a", "c"]);
  assert.deepEqual(activitiesOn(undefined, "2026-12-14"), []);
});

test("defaultActivityDate is today inside the week, else its Monday", () => {
  assert.equal(defaultActivityDate("2026-12-14", "2026-12-17"), "2026-12-17");
  assert.equal(defaultActivityDate("2026-12-14", "2026-12-21"), "2026-12-14");
  assert.equal(defaultActivityDate("2026-12-14", "2026-12-13"), "2026-12-14");
});

test("a new activity is a manual POST with its date, minutes and kilometres converted", () => {
  const result = activityRequest({ sport: "cycling", name: " Ride ", date: "2026-12-17", minutes: "60", km: "25.5", notes: "" });
  assert.equal(result.ok, true);
  assert.deepEqual(result.req, {
    method: "POST",
    path: "/activities",
    body: {
      sport: "cycling",
      name: "Ride",
      started_at: "2026-12-17T12:00:00Z",
      local_date: "2026-12-17",
      duration_seconds: 3600,
      distance_meters: 25500,
      notes: null,
    },
  });
  const bare = activityRequest({ sport: "climbing", name: "Crag", date: "2026-12-19", minutes: "", km: "", notes: "Sent it" });
  assert.equal(bare.req.body.duration_seconds, null);
  assert.equal(bare.req.body.distance_meters, null);
  assert.equal(bare.req.body.notes, "Sent it");
});

test("an edit PATCHes only what PATCH takes", () => {
  const result = activityRequest({ sport: "running", name: "Run", date: "2026-12-17", minutes: "45", km: "9", notes: "" }, { id: "a1" });
  assert.deepEqual(result.req, {
    method: "PATCH",
    path: "/activities/a1",
    body: { sport: "running", name: "Run", duration_seconds: 2700, notes: "" },
  });
  const noDuration = activityRequest({ sport: "running", name: "Run", date: "2026-12-17", minutes: "", km: "", notes: "x" }, { id: "a1" });
  assert.equal("duration_seconds" in noDuration.req.body, false);
});

test("an edit leaves out notes that never loaded, so the saved ones are kept", () => {
  const form = { sport: "cycling", name: "Ride", date: "2026-12-17", minutes: "60", km: "", notes: "" };
  const result = activityRequest(form, { id: "a1" }, { notesKnown: false });
  assert.deepEqual(result.req.body, { sport: "cycling", name: "Ride", duration_seconds: 3600 });
  assert.equal("notes" in result.req.body, false);
  const typed = activityRequest({ ...form, notes: "" }, { id: "a1" }, { notesKnown: true });
  assert.equal(typed.req.body.notes, "", "notes the user cleared on purpose are sent");
});

test("activityRequest refuses what the API would", () => {
  const base = { sport: "cycling", name: "Ride", date: "2026-12-17", minutes: "60", km: "", notes: "" };
  for (const [change, error] of [
    [{ sport: "" }, "Choose a sport."],
    [{ name: "  " }, "Give it a name."],
    [{ date: "" }, "Choose a date."],
    [{ minutes: "-5" }, "Minutes must be a whole number, 0 or more."],
    [{ minutes: "1.5" }, "Minutes must be a whole number, 0 or more."],
    [{ km: "far" }, "Distance must be a number of kilometres, 0 or more."],
  ]) {
    assert.deepEqual(activityRequest({ ...base, ...change }), { ok: false, error }, JSON.stringify(change));
  }
});

test("activityForm fills the form from an activity", () => {
  assert.deepEqual(
    activityForm({ id: "a", sport: "cycling", name: "Ride", local_date: "2026-12-17", duration_seconds: 5400, distance_meters: 30000, notes: null }),
    { sport: "cycling", name: "Ride", date: "2026-12-17", minutes: "90", km: "30", notes: "" },
  );
  assert.deepEqual(activityForm(null, "2026-12-14"), { sport: "", name: "", date: "2026-12-14", minutes: "", km: "", notes: "" });
});

test("deleteActivityRequest", () => {
  assert.deepEqual(deleteActivityRequest({ id: "a1" }), { method: "DELETE", path: "/activities/a1" });
});

test("doneOutsideLines words the week by sport, and is empty without activities", () => {
  const done = {
    sessions: 3,
    duration_sec: 5400,
    by_sport: [
      { sport: "climbing", sessions: 1, duration_sec: 0, distance_meters: 0 },
      { sport: "cycling", sessions: 2, duration_sec: 5400, distance_meters: 40000 },
    ],
    by_body_area: [],
  };
  assert.deepEqual(doneOutsideLines(done, sports), {
    total: "3 sessions · 1 h 30 min",
    rows: [
      { sport: "climbing", label: "Climbing", text: "1 session" },
      { sport: "cycling", label: "Cycling", text: "2 sessions · 1 h 30 min · 40 km" },
    ],
  });
  assert.deepEqual(doneOutsideLines({ sessions: 0, duration_sec: 0, by_sport: [], by_body_area: [] }, sports), { total: null, rows: [] });
  assert.deepEqual(doneOutsideLines(undefined, sports), { total: null, rows: [] });
});

test("outsideSessions reads an area's sessions done outside a workout", () => {
  const done = { by_body_area: [{ area: "cardio", sessions: 2, duration_sec: 0 }] };
  assert.equal(outsideSessions(done, "cardio"), 2);
  assert.equal(outsideSessions(done, "legs"), 0);
  assert.equal(outsideSessions(undefined, "legs"), 0);
});

test("sourceLink is View on Strava for an imported activity with a web page", () => {
  const imported = { source: "strava", external_url: "https://www.strava.com/activities/901" };
  assert.deepEqual(sourceLink(imported), { href: "https://www.strava.com/activities/901", text: "View on Strava" });
  assert.equal(sourceLink({ source: "manual", external_url: null }), null);
  assert.equal(sourceLink({ source: "strava", external_url: null }), null);
  assert.equal(sourceLink({ source: "strava" }), null);
  assert.equal(sourceLink({ source: "strava", external_url: "javascript:alert(1)" }), null);
  assert.equal(sourceLink({ source: "strava", external_url: "not a url" }), null);
  assert.deepEqual(sourceLink({ source: "mountain_project", external_url: "https://www.mountainproject.com/x" }), {
    href: "https://www.mountainproject.com/x",
    text: "View on Mountain Project",
  });
});

test("sourceLabel names where an imported activity without a web page came from", () => {
  assert.equal(sourceLabel({ source: "apple_health", external_url: null }), "Apple Health");
  assert.equal(sourceLabel({ source: "wahoo", external_url: null }), "Wahoo");
  assert.equal(sourceLink({ source: "wahoo", external_url: null }), null);
  // One that links back says so in its link instead.
  assert.equal(sourceLabel({ source: "strava", external_url: "https://www.strava.com/activities/901" }), null);
  assert.equal(sourceLabel({ source: "manual", external_url: null }), null);
  assert.equal(sourceLabel({ source: "something_new", external_url: null }), null);
});
