import assert from "node:assert/strict";
import test from "node:test";

import { progressionsLoadError } from "./admin-progressions.mjs";

test("a signed-out progressions load asks the admin to sign in", () => {
  assert.deepEqual(progressionsLoadError(new Error("GET /admin/progressions → 401")), { message: "Sign in to manage progressions.", signIn: true });
});

test("a non-admin progressions load says an admin account is required", () => {
  assert.deepEqual(progressionsLoadError(new Error("GET /admin/progressions → 403")), { message: "An admin account is required.", signIn: false });
});

test("other progressions load failures show a readable message, not the raw request", () => {
  assert.deepEqual(progressionsLoadError(new Error("GET /admin/progressions → 500")), { message: "Failed to load progressions.", signIn: false });
  assert.deepEqual(progressionsLoadError(new TypeError("Failed to fetch")), { message: "Failed to load progressions.", signIn: false });
});
