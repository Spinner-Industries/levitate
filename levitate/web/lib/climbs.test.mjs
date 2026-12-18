import assert from "node:assert/strict";
import test from "node:test";

import { climbLine, climbStyle, climbsSummary, durationRequest, gradeRank, hardestSent, isSent, routeLink } from "./climbs.mjs";

const climb = (over) => ({
  route_name: "Route",
  grade: "5.10a",
  route_type: "sport",
  style: "lead",
  lead_style: "redpoint",
  pitches: 1,
  external_url: "https://www.mountainproject.com/route/1/route",
  ...over,
});

test("gradeRank orders YDS by number, letter and sign, and V grades apart", () => {
  const yds = ["5.6", "5.9", "5.9+", "5.10a", "5.10-", "5.10b", "5.10", "5.10c", "5.10+", "5.10d", "5.11a", "5.12a PG13"];
  for (let i = 1; i < yds.length; i++) {
    assert.ok(gradeRank(yds[i]).rank > gradeRank(yds[i - 1]).rank, `${yds[i]} > ${yds[i - 1]}`);
  }
  assert.equal(gradeRank("5.10a").scale, "yds");
  const v = ["VB", "V0", "V0+", "V3", "V3-4", "V4", "V10"];
  for (let i = 1; i < v.length; i++) {
    assert.ok(gradeRank(v[i]).rank > gradeRank(v[i - 1]).rank, `${v[i]} > ${v[i - 1]}`);
  }
  assert.equal(gradeRank("V4").scale, "v");
  assert.equal(gradeRank("WI4"), null);
  assert.equal(gradeRank(null), null);
});

test("isSent leaves out attempts, falls and ticks without a style", () => {
  assert.equal(isSent(climb({})), true);
  assert.equal(isSent(climb({ style: "send", lead_style: null })), true);
  assert.equal(isSent(climb({ style: "follow", lead_style: null })), true);
  assert.equal(isSent(climb({ style: "lead", lead_style: null })), true);
  assert.equal(isSent(climb({ lead_style: "fell_hung" })), false);
  assert.equal(isSent(climb({ style: "attempt", lead_style: null })), false);
  assert.equal(isSent(climb({ style: null, lead_style: null })), false);
});

test("hardestSent is the hardest route and the hardest boulder sent, as written", () => {
  const climbs = [
    climb({ grade: "5.11a" }),
    climb({ grade: "5.12a", lead_style: "fell_hung" }),
    climb({ grade: "5.10d" }),
    climb({ grade: "V4", route_type: "boulder", style: "send", lead_style: "flash" }),
    climb({ grade: "V6", route_type: "boulder", style: "attempt", lead_style: null }),
  ];
  assert.equal(hardestSent(climbs), "5.11a, V4");
  assert.equal(hardestSent([climb({ grade: "V2", route_type: "boulder", style: "send" })]), "V2");
  assert.equal(hardestSent([climb({ style: "attempt", lead_style: null })]), null);
  assert.equal(hardestSent([]), null);
  assert.equal(hardestSent(undefined), null);
});

test("climbStyle words the style and lead style", () => {
  assert.equal(climbStyle(climb({})), "Lead, redpoint");
  assert.equal(climbStyle(climb({ style: "send", lead_style: "flash" })), "Send, flash");
  assert.equal(climbStyle(climb({ style: "top_rope", lead_style: null })), "Top rope");
  assert.equal(climbStyle(climb({ style: "lead", lead_style: "fell_hung" })), "Lead, fell/hung");
  assert.equal(climbStyle(climb({ style: null, lead_style: null })), "");
});

test("climbLine joins grade, style and pitches a route has", () => {
  assert.equal(climbLine(climb({ grade: "5.8", route_type: "trad", lead_style: "onsight", pitches: 9 })), "5.8 · Lead, onsight · 9 pitches");
  assert.equal(climbLine(climb({ grade: "5.10a", pitches: 1 })), "5.10a · Lead, redpoint · 1 pitch");
  assert.equal(climbLine(climb({ grade: "V4", route_type: "boulder", style: "send", lead_style: "flash" })), "V4 · Send, flash");
  assert.equal(climbLine(climb({ grade: null, style: null, lead_style: null, pitches: 1 })), "1 pitch");
});

test("climbsSummary counts the climbs and names the hardest sent", () => {
  assert.equal(climbsSummary([climb({ grade: "5.11a" }), climb({ grade: "V4", route_type: "boulder", style: "send" })]), "2 climbs · hardest 5.11a, V4");
  assert.equal(climbsSummary([climb({ style: "attempt", lead_style: null })]), "1 climb");
  assert.equal(climbsSummary([]), "");
});

test("climbsSummary leaves a fell/hung lead out of the hardest, as on Sat 10 Oct of the Mountain Project fixture", () => {
  const day = [
    climb({ route_name: "Potato Chip", grade: "V4", route_type: "boulder", style: "send", lead_style: "flash" }),
    climb({ route_name: "Potato Chip", grade: "V4", route_type: "boulder", style: "send", lead_style: null }),
    climb({ route_name: "Sunny and Steep", grade: "5.12a", lead_style: "fell_hung" }),
    climb({ route_name: "Yaak Crack", grade: "5.11c", route_type: "trad", style: "top_rope", lead_style: null }),
  ];
  assert.equal(climbsSummary(day), "4 climbs · hardest 5.11c, V4");
});

test("routeLink keeps only http(s) links", () => {
  assert.equal(routeLink(climb({})), "https://www.mountainproject.com/route/1/route");
  assert.equal(routeLink(climb({ external_url: "javascript:alert(1)" })), null);
  assert.equal(routeLink(climb({ external_url: null })), null);
});

test("durationRequest PATCHes only the duration, in seconds", () => {
  assert.deepEqual(durationRequest({ id: "a1" }, "150"), {
    ok: true,
    req: { method: "PATCH", path: "/activities/a1", body: { duration_seconds: 9000 } },
  });
  assert.deepEqual(durationRequest({ id: "a1" }, " "), { ok: false, error: "Enter the minutes you climbed." });
  assert.deepEqual(durationRequest({ id: "a1" }, "1.5"), { ok: false, error: "Minutes must be a whole number, 0 or more." });
});
