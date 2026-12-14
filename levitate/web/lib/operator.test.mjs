import assert from "node:assert/strict";
import test from "node:test";
import { operatorDetails } from "./operator.mjs";

test("names the configured operator and support address", () => {
  assert.deepEqual(operatorDetails({ OPERATOR_NAME: " Jane Doe ", SUPPORT_EMAIL: " help@example.com " }), {
    name: "Jane Doe",
    supportEmail: "help@example.com",
  });
});

test("falls back to a placeholder name and no address when unset", () => {
  for (const value of [undefined, "", "  "]) {
    const details = operatorDetails({ OPERATOR_NAME: value, SUPPORT_EMAIL: value });
    assert.match(details.name, /not configured/, String(value));
    assert.equal(details.supportEmail, null, String(value));
  }
});
