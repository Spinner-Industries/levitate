import assert from "node:assert/strict";
import test from "node:test";
import { changedFields, pendingEditRows } from "./pending-revisions.mjs";

const revision = (id, createdAt, extra = {}) => ({
  id, movement_id: "m1", version: 2, status: "pending", created_at: createdAt, movement_name: "QA 2 Revision Target",
  description: "notes", current_notes: "notes", instructions: ["Stand", "Lift"], current_instructions: ["Stand", "Lift"],
  common_mistakes: "rounding", current_common_mistakes: "rounding", cues: "old cue", current_cues: "old cue",
  change_summary: "QA cue edit", submitter_name: "QA Second", ...extra,
});

test("a cues-only edit reports only Cues as changed", () => {
  assert.deepEqual(changedFields(revision("r1", "2026-11-25T08:00:00Z", { cues: "QA-1 cue" })), ["Cues"]);
});

test("ignores whitespace and treats missing values as empty", () => {
  assert.deepEqual(changedFields(revision("r1", "2026-11-25T08:00:00Z", { cues: " old cue ", instructions: ["Stand ", "Lift"] })), []);
  assert.deepEqual(changedFields(revision("r1", "2026-11-25T08:00:00Z", { description: null, current_notes: "" })), []);
  assert.deepEqual(changedFields(revision("r1", "2026-11-25T08:00:00Z", { instructions: ["Stand"], common_mistakes: "" })), ["Instructions", "Common mistakes"]);
});

test("lists pending edits oldest first with submitter, summary and link", () => {
  const rows = pendingEditRows([
    revision("newer", "2026-11-25T09:00:00Z"),
    revision("older", "2026-11-25T08:00:00Z", { cues: "QA-1 cue" }),
  ]);
  assert.deepEqual(rows.map((row) => row.id), ["older", "newer"]);
  assert.deepEqual(rows[0], { id: "older", href: "/admin/review/older", movement: "QA 2 Revision Target", submitter: "QA Second", summary: "QA cue edit", changed: ["Cues"], createdAt: "2026-11-25T08:00:00Z" });
});

test("falls back when submitter or summary is missing", () => {
  const [row] = pendingEditRows([revision("r1", "2026-11-25T08:00:00Z", { submitter_name: null, change_summary: "  " })]);
  assert.equal(row.submitter, "Unknown");
  assert.equal(row.summary, "—");
  assert.deepEqual(pendingEditRows(null), []);
});
