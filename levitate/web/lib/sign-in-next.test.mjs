import assert from "node:assert/strict";
import test from "node:test";

import { safeNextPath, signInHref } from "./sign-in-next.mjs";

test("safeNextPath keeps a path on this site", () => {
  assert.equal(safeNextPath("/plan/week"), "/plan/week");
  assert.equal(safeNextPath("/plan/week?week=2026-12-14"), "/plan/week?week=2026-12-14");
});

test("safeNextPath sends anything else home", () => {
  for (const raw of [undefined, "", "plan/week", "//evil.example", "/\\evil.example", "https://evil.example/x", "/%0a", ["/plan/week"]]) {
    assert.equal(safeNextPath(raw), "/", String(raw));
  }
});

test("signInHref carries the page to come back to", () => {
  assert.equal(signInHref("/plan/week?week=2026-12-14"), "/sign-in?next=%2Fplan%2Fweek%3Fweek%3D2026-12-14");
});
