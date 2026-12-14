import assert from "node:assert/strict";
import test from "node:test";
import { reputationStats } from "./contributor-reputation.mjs";

// The body GET /contributors/{id}/reputation sends (db.ContributorReputation).
const body = (extra = {}) => ({
  userId: "00000000-0000-0000-0000-0000000000a2", score: -5, acceptedEdits: 0, rejectedEdits: 1, flagsReceived: 0, ...extra,
});

test("reads the edit counts from the API's camelCase keys", () => {
  const stats = reputationStats(body());
  assert.equal(stats.acceptedEdits, 0);
  assert.equal(stats.rejectedEdits, 1);
});

test("a negative score shows its minus sign in red", () => {
  assert.deepEqual(reputationStats(body()), { score: "-5", scoreColor: "text-red-600", acceptedEdits: 0, rejectedEdits: 1 });
});

test("a positive score gets a plus sign in green, zero stays grey", () => {
  const up = reputationStats(body({ score: 10, acceptedEdits: 1, rejectedEdits: 0 }));
  assert.equal(up.score, "+10");
  assert.equal(up.scoreColor, "text-green-600");
  const zero = reputationStats(body({ score: 0, rejectedEdits: 0 }));
  assert.equal(zero.score, "0");
  assert.equal(zero.scoreColor, "text-gray-700");
});

test("missing counts render as 0, never blank", () => {
  assert.deepEqual(reputationStats({ userId: "u" }), { score: "0", scoreColor: "text-gray-700", acceptedEdits: 0, rejectedEdits: 0 });
});
