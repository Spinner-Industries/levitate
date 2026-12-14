import assert from "node:assert/strict";
import test from "node:test";
import { qaLoginEnabled } from "./qa-login.mjs";

test("QA login is served on staging", () => {
  assert.equal(qaLoginEnabled({ APP_ENV: "staging" }), true);
});
test("QA login is off in production, development, and when APP_ENV is unset", () => {
  for (const APP_ENV of ["production", "development", "", undefined, "Staging"]) {
    assert.equal(qaLoginEnabled({ APP_ENV }), false, String(APP_ENV));
  }
});
