import assert from "node:assert/strict";
import test from "node:test";

import { appStoreURL, normalizeTogetherCode } from "./together.mjs";

test("normalizeTogetherCode upper-cases a code and drops spaces and dashes", () => {
  assert.equal(normalizeTogetherCode("abc123"), "ABC123");
  assert.equal(normalizeTogetherCode("ABC-123"), "ABC123");
  assert.equal(normalizeTogetherCode("abc%20123"), "ABC123");
});

test("normalizeTogetherCode rejects anything that is not six letters or digits", () => {
  for (const raw of ["", "ABC12", "ABC1234", "ABC12!", "%E0%A4%A", undefined]) {
    assert.equal(normalizeTogetherCode(raw), null, String(raw));
  }
});

test("appStoreURL is the configured listing, or null when unset", () => {
  assert.equal(appStoreURL({ APP_STORE_URL: " https://apps.example/app/1 " }), "https://apps.example/app/1");
  for (const value of [undefined, "", "  "]) {
    assert.equal(appStoreURL({ APP_STORE_URL: value }), null, String(value));
  }
});
