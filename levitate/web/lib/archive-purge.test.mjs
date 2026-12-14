import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { purgeBlockedMessage } from "./archive-purge.mjs";

const page = readFileSync(new URL("../app/admin/archive/page.tsx", import.meta.url), "utf8");
const layout = readFileSync(new URL("../app/admin/admin-nav.tsx", import.meta.url), "utf8");
const apiClient = readFileSync(new URL("./api.ts", import.meta.url), "utf8");

test("a missing audit row is reported as bookkeeping, not a leftover snapshot", () => {
  const message = purgeBlockedMessage({
    catalog_deletions: 1,
    exercises: 0,
    workout_exercises: 0,
  });
  assert.match(message, /no audit row/);
  assert.doesNotMatch(message, /still appears/);
});

test("leftover snapshots name every offending table and its count", () => {
  const message = purgeBlockedMessage({
    catalog_deletions: 0,
    exercises: 2,
    workout_exercises: 0,
    workout_exercise_alternatives: 3,
  });
  assert.match(message, /exercises: 2/);
  assert.match(message, /workout exercise alternatives: 3/);
  assert.doesNotMatch(message, /workout exercises: 0/);
});

test("zero counts and an absent body still explain why the purge stopped", () => {
  for (const counts of [undefined, {}, { exercises: 0 }]) {
    assert.match(purgeBlockedMessage(counts), /did not fully resolve/);
  }
});

test("the audit-row check wins over other offenders so the cause is unambiguous", () => {
  const message = purgeBlockedMessage({ catalog_deletions: 1, exercises: 4 });
  assert.match(message, /no audit row/);
});

test("purge is reachable from its own page, not from the catalog lists", () => {
  assert.match(layout, /\/admin\/archive/);
  for (const name of ["exercises", "review", "workouts"]) {
    const list = readFileSync(new URL(`../app/admin/${name}/page.tsx`, import.meta.url), "utf8");
    assert.doesNotMatch(list, /purgeArchive/);
  }
});

test("purging requires a typed count and reports partial success", () => {
  assert.match(page, /confirmation === String\(targets\.length\)/);
  assert.match(page, /of \$\{targets\.length\} archived rows purged/);
  assert.match(page, /cannot be restored/);
});

test("a blocked row fails on its own without stopping the batch", () => {
  assert.match(page, /setFailures\(\(previous\) => \(\{/);
  assert.match(page, /catch \(reason\)/);
});

test("the client surfaces a purge conflict rather than a bare failure", () => {
  assert.match(apiClient, /purgeBlockedMessage\(body\?\.offending_counts\)/);
  assert.match(apiClient, /res\.status === 404/);
});
