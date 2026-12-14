import assert from "node:assert/strict";
import test from "node:test";

import { normalizeInviteCode } from "./invite.mjs";

test("normalizeInviteCode upper-cases and trims a typed code", () => {
  assert.equal(normalizeInviteCode("abcd2345"), "ABCD2345");
  assert.equal(normalizeInviteCode("%20ABCD2345%20"), "ABCD2345");
});

test("normalizeInviteCode rejects anything that cannot be a code", () => {
  for (const raw of ["", "ABCD234", "ABCD23456", "ABCD0345", "ABCDI345", "ABCD-345", "%E0%A4%A", undefined]) {
    assert.equal(normalizeInviteCode(raw), null, String(raw));
  }
});
