import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";

// A source added on an exercise page must be listed on the next load, so the
// page's movement fetch skips the shared 60-second cache.

const api = readFileSync(new URL("./api.ts", import.meta.url), "utf8");

const method = (name) => {
  const start = api.indexOf(`  ${name}(`);
  assert.ok(start !== -1, `${name} exists`);
  return api.slice(start, api.indexOf("\n  },", start));
};

test("the exercise page's movement fetch is never cached", () => {
  const fetchMovement = method("getMovementBySlug");
  assert.match(fetchMovement, /cache: "no-store"/);
  assert.doesNotMatch(fetchMovement, /revalidate/);
});

test("get skips the revalidate window when asked not to store", () => {
  const helper = api.slice(api.indexOf("async function get<T>("), api.indexOf("async function post<T>("));
  assert.match(helper, /cache\?: "no-store"/);
  assert.match(helper, /opts\?\.cache \? \{ cache: opts\.cache \} : \{ next: \{ revalidate: 60 \} \}/);
});

test("other public reads keep the 60-second cache", () => {
  assert.doesNotMatch(method("listPublicMovements"), /no-store/);
  assert.doesNotMatch(method("getAppConfig"), /no-store/);
});
