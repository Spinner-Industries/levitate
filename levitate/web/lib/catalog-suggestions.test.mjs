import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";

import {
  ADVISORY_HELP,
  adviceText,
  approveLabel,
  diffFields,
  diffStats,
  diffWords,
  approvableSuggestions,
  bulkApproveMessage,
  bulkConfirmMessage,
  bulkFailures,
  bulkMessage,
  DEFAULT_SUGGESTION_STATUS,
  judgmentSuggestions,
  nextPendingSuggestion,
  pendingCounts,
  reviewedMessage,
  splitDiff,
  suggestionFields,
  suggestionSearchText,
  suggestionTitle,
  SUGGESTIONS_HREF,
  unifiedDiff,
  valueLines,
} from "./catalog-suggestions.mjs";

test("bulk approve takes every pending suggestion and confirms the judgment ones", () => {
  const rows = [
    { id: "1", confidence: "mechanical", status: "pending" },
    { id: "2", confidence: "judgment", status: "pending" },
    { id: "3", confidence: "mechanical", status: "approved" },
  ];
  assert.deepEqual(approvableSuggestions(rows).map((row) => row.id), ["1", "2"]);
  assert.deepEqual(judgmentSuggestions(rows).map((row) => row.id), ["2"]);
});

test("bulk bar asks inline: approve only for judgment calls, reject always", () => {
  const mechanical = { id: "1", status: "pending", confidence: "mechanical" };
  const judgment = { id: "2", status: "pending", confidence: "judgment" };
  assert.equal(bulkConfirmMessage("approve", [mechanical]), "");
  assert.match(bulkConfirmMessage("approve", [mechanical, judgment]), /^Approve 2 suggestions\? 1 is a judgment call/);
  assert.match(bulkConfirmMessage("approve", [judgment, { ...judgment, id: "3" }]), /2 are judgment calls/);
  assert.equal(bulkConfirmMessage("reject", [mechanical]), "Reject 1 suggestion?");
  assert.equal(bulkConfirmMessage("reject", [mechanical, judgment]), "Reject 2 suggestions?");
});

test("modify diffs compare current and proposed fields while merge shows resulting fields", () => {
  assert.deepEqual(diffFields("modify", { name: "Old", notes: "same" }, { name: "New", notes: "same" }), [
    { field: "name", current: "Old", proposed: "New" },
  ]);
  assert.deepEqual(diffFields("merge", { name: "Ignored" }, { name: "Resolved", notes: null }), [
    { field: "name", proposed: "Resolved" },
    { field: "notes", proposed: null },
  ]);
});

test("suggestion lists live under each entity heading and the detail page renders a diff", () => {
  const list = readFileSync(new URL("../app/admin/suggestions-list.tsx", import.meta.url), "utf8");
  const detail = readFileSync(new URL("../app/admin/review/suggestions/[suggestionId]/page.tsx", import.meta.url), "utf8");
  const nav = readFileSync(new URL("../app/admin/admin-nav.tsx", import.meta.url), "utf8");
  assert.match(list, /<CatalogTable/);
  assert.match(list, /entity_type: entityType/);
  assert.match(list, /operation/);
  assert.match(list, /confidence/);
  assert.match(list, /Bulk approve/);
  for (const [entityType, href] of Object.entries(SUGGESTIONS_HREF)) {
    const page = readFileSync(new URL(`../app${href}/page.tsx`, import.meta.url), "utf8");
    assert.match(page, new RegExp(`<SuggestionsList entityType="${entityType}"`));
    assert.match(nav, new RegExp(`suggestions: "${entityType}"`));
  }
  assert.match(detail, /splitDiff/);
  assert.match(detail, /unifiedDiff/);
  assert.match(detail, /Flip winner/);
  assert.match(detail, /Reject suggestion/);
});

test("the review queue opens on pending suggestions only", () => {
  assert.equal(DEFAULT_SUGGESTION_STATUS, "pending");
  const list = readFileSync(new URL("../app/admin/suggestions-list.tsx", import.meta.url), "utf8");
  assert.match(list, /key: "status".*defaultValue: DEFAULT_SUGGESTION_STATUS/);
  // Every status is loaded so the filter can still show approved and rejected.
  assert.doesNotMatch(list, /listCatalogSuggestions\(\{[^}]*status/);
});

test("every pending suggestion is selectable and can be bulk rejected", () => {
  const list = readFileSync(new URL("../app/admin/suggestions-list.tsx", import.meta.url), "utf8");
  assert.match(list, /selectable=\{\(row\) => row\.status === "pending"\}/);
  assert.match(list, /Bulk reject/);
  assert.match(list, /api\.rejectCatalogSuggestion\(/);
});

test("pendingCounts tallies pending suggestions per entity type", () => {
  assert.deepEqual(pendingCounts([
    { entity_type: "movement", status: "pending" },
    { entity_type: "movement", status: "approved" },
    { entity_type: "workout", status: "pending" },
  ]), { movement: 1, exercise: 0, workout: 1, family: 0 });
});

test("suggestionFields pairs before and after values per operation", () => {
  const row = { id: "m1", name: "Squat", notes: "old", updated_at: "x" };
  assert.deepEqual(suggestionFields("modify", row, { notes: "new", name: "Squat" }), [
    { field: "notes", before: "old", after: "new" },
  ]);
  assert.deepEqual(suggestionFields("add", null, { name: "Lunge" }), [
    { field: "name", before: undefined, after: "Lunge" },
  ]);
  assert.deepEqual(suggestionFields("merge", row, { name: "Squat", notes: "merged" }), [
    { field: "name", before: "Squat", after: "Squat" },
    { field: "notes", before: "old", after: "merged" },
  ]);
  assert.deepEqual(suggestionFields("delete", row, { reason: "dupe" }), [
    { field: "name", before: "Squat", after: undefined },
    { field: "notes", before: "old", after: undefined },
  ]);
  assert.deepEqual(suggestionFields("approve", row, null).map((change) => change.after), ["Squat", "old"]);
});

test("valueLines renders empty values as no lines and objects as pretty JSON", () => {
  assert.deepEqual(valueLines(null), []);
  assert.deepEqual(valueLines(""), []);
  assert.deepEqual(valueLines("a\nb"), ["a", "b"]);
  assert.deepEqual(valueLines(["x", "y"]), ["x", "y"]);
  assert.deepEqual(valueLines([{ reps: 5 }]), ["[", "  {", '    "reps": 5', "  }", "]"]);
});

test("splitDiff pairs changed lines side by side with word highlights", () => {
  const rows = splitDiff(["Brace core", "Drive through heels", "Stand tall"], ["Brace core", "Drive through midfoot", "Stand tall", "Exhale"]);
  assert.deepEqual(rows.map(({ left, right }) => [left?.type ?? null, right?.type ?? null]), [
    ["equal", "equal"],
    ["remove", "add"],
    ["equal", "equal"],
    [null, "add"],
  ]);
  const changed = rows.find((row) => row.left?.type === "remove");
  assert.deepEqual(changed.left.segments.filter((segment) => segment.changed).map((segment) => segment.text), ["heels"]);
  assert.deepEqual(changed.right.segments.filter((segment) => segment.changed).map((segment) => segment.text), ["midfoot"]);
  assert.deepEqual(diffStats(["Brace core", "Drive through heels", "Stand tall"], ["Brace core", "Drive through midfoot", "Stand tall", "Exhale"]), { additions: 2, deletions: 1 });
});

test("splitDiff shows an added value only on the right and a deleted one only on the left", () => {
  assert.deepEqual(splitDiff(null, "New").map(({ left, right }) => [left, right?.type]), [[null, "add"]]);
  assert.deepEqual(splitDiff("Old", undefined).map(({ left, right }) => [left?.type, right]), [["remove", null]]);
  assert.deepEqual(splitDiff(null, null), []);
});

test("unifiedDiff lists a changed run's removals before its additions", () => {
  const lines = unifiedDiff("a\nb\nc\nd", "a\nB\nC\nd");
  assert.deepEqual(lines.map((line) => [line.type, line.text, line.oldNum, line.newNum]), [
    ["equal", "a", 1, 1],
    ["remove", "b", 2, null],
    ["remove", "c", 3, null],
    ["add", "B", null, 2],
    ["add", "C", null, 3],
    ["equal", "d", 4, 4],
  ]);
});

test("diffWords marks only the differing tokens", () => {
  assert.deepEqual(diffWords("keep elbows in", "keep elbows tucked"), {
    left: [{ text: "keep elbows ", changed: false }, { text: "in", changed: true }],
    right: [{ text: "keep elbows ", changed: false }, { text: "tucked", changed: true }],
  });
});

test("CatalogTable supports restricting row selection", () => {
  const table = readFileSync(new URL("../app/admin/catalog-table.tsx", import.meta.url), "utf8");
  assert.match(table, /selectable\?: \(row: T\) => boolean/);
  assert.match(table, /disabled={!selectable\(row\)}/);
});

test("the queue shows a suggestion's summary, falling back to operation and id when it has none", () => {
  assert.equal(
    suggestionTitle({ operation: "delete", entity_id: "3c25a007-0000", summary: "Delete workout 'Persist PL3x W2D5 — Rest'" }),
    "Delete workout 'Persist PL3x W2D5 — Rest'",
  );
  assert.equal(suggestionTitle({ operation: "merge", entity_id: "3c25a007-1111-2222", summary: null }), "merge 3c25a007");
  assert.equal(suggestionTitle({ operation: "add", entity_id: null }), "add new");
});

test("queue search covers the summary so suggestions can be found by name", () => {
  const text = suggestionSearchText({ operation: "merge", summary: "Merge exercise 'Rows' into 'Row'", rationale: "Identical names" });
  assert.match(text, /Rows/);
  assert.match(text, /Identical names/);
  assert.match(text, /merge/);
  assert.doesNotMatch(suggestionSearchText({ operation: "delete", summary: null, rationale: "x" }), /null/);
});

test("the list and detail page render the summary", () => {
  const list = readFileSync(new URL("../app/admin/suggestions-list.tsx", import.meta.url), "utf8");
  const detail = readFileSync(new URL("../app/admin/review/suggestions/[suggestionId]/page.tsx", import.meta.url), "utf8");
  assert.match(list, /suggestionTitle\(row\)/);
  assert.match(list, /suggestionSearchText/);
  assert.match(detail, /suggestion\.summary/);
});

test("bulk approve names each failed suggestion and why", () => {
  const list = readFileSync(new URL("../app/admin/suggestions-list.tsx", import.meta.url), "utf8");
  assert.equal(bulkApproveMessage(3, []), "Approved 3 suggestions.");
  assert.equal(
    bulkApproveMessage(1, [
      { row: { operation: "modify", entity_id: "4372d623-5821", summary: "Remap Frog Stretch" }, reason: "movement 4c323461 no longer exists" },
      { row: { operation: "modify", entity_id: "030b78f6-9ad2", summary: null }, reason: "modify suggestion has no changes" },
    ]),
    "Approved 1 suggestion. 2 failed and stay in the list:",
  );
  assert.deepEqual(
    bulkFailures([
      { row: { id: "s-1", operation: "modify", entity_id: "4372d623-5821", summary: "Remap Frog Stretch" }, reason: 'Movement "Lunge (Forward)" is in the trash' },
      { row: { id: "s-2", operation: "modify", entity_id: "030b78f6-9ad2", summary: null }, reason: "modify suggestion has no changes" },
    ]),
    [
      { id: "s-1", title: "Remap Frog Stretch", reason: 'Movement "Lunge (Forward)" is in the trash' },
      { id: "s-2", title: "modify 030b78f6", reason: "modify suggestion has no changes" },
    ],
  );
  assert.equal(bulkMessage("Rejected", 2, []), "Rejected 2 suggestions.");
  assert.match(list, /role="alert" aria-label="Suggestions that failed"/);
  assert.match(list, /if \(!failures\.length\) clear\(\)/, "failed suggestions stay selected");
});

test("advise suggestions show field, current and proposed, and are acknowledged", () => {
  const payload = { field: "notes", current: "Old cue", proposed: "Brace before the pull" };
  assert.deepEqual(suggestionFields("advise", { notes: "ignored", name: "Row" }, payload), [
    { field: "notes", before: "Old cue", after: "Brace before the pull" },
  ]);
  assert.deepEqual(suggestionFields("advise", null, { field: "sets/reps", current: null, proposed: "3x8" }), [
    { field: "sets/reps", before: null, after: "3x8" },
  ]);
  assert.equal(adviceText({ operation: "advise", payload }), "notes: Old cue → Brace before the pull");
  assert.equal(adviceText({ operation: "advise", payload: { field: "cues", current: null, proposed: "Slow" } }), "cues: (none) → Slow");
  assert.equal(adviceText({ operation: "modify", payload: { name: "x" } }), "");
  assert.match(suggestionSearchText({ operation: "advise", rationale: "r", payload }), /Brace before the pull/);
  assert.equal(approveLabel("advise"), "Acknowledge");
  assert.equal(approveLabel("modify"), "Approve suggestion");
  assert.match(ADVISORY_HELP, /^Advisory: make this change in the editor/);
});

test("the list and detail page label advise approval Acknowledge and show the advisory help", () => {
  const list = readFileSync(new URL("../app/admin/suggestions-list.tsx", import.meta.url), "utf8");
  const detail = readFileSync(new URL("../app/admin/review/suggestions/[suggestionId]/page.tsx", import.meta.url), "utf8");
  const api = readFileSync(new URL("./api.ts", import.meta.url), "utf8");
  assert.match(list, /adviceText\(row\)/);
  assert.match(detail, /approveLabel\(operation\)/);
  assert.match(detail, /ADVISORY_HELP/);
  assert.match(api, /"advise"/);
  assert.match(api, /approveCatalogSuggestion\(id: string, winnerId\?: string, note\?: string\)/);
});

test("reviewing a suggestion moves on to the next pending one in the queue", () => {
  const row = (id, status = "pending") => ({ id, status });
  const queue = [row("a"), row("b"), row("c")];
  // Carries on down the queue from the reviewed suggestion.
  assert.equal(nextPendingSuggestion(queue, "b", [row("a"), row("c")]), "c");
  // Wraps to the top for ones skipped earlier.
  assert.equal(nextPendingSuggestion(queue, "c", [row("a"), row("b")]), "a");
  // Skips anything reviewed since the page loaded.
  assert.equal(nextPendingSuggestion(queue, "a", [row("c")]), "c");
  // Never offers the one just reviewed, even if the re-read still lists it.
  assert.equal(nextPendingSuggestion(queue, "a", [row("a"), row("b")]), "b");
  // A suggestion filed after the page loaded is still reached.
  assert.equal(nextPendingSuggestion(queue, "c", [row("new")]), "new");
  // With the load-time queue unreadable, the first pending one is next.
  assert.equal(nextPendingSuggestion([], "b", [row("a"), row("c")]), "a");
  // Nothing left.
  assert.equal(nextPendingSuggestion(queue, "b", []), null);
  assert.equal(nextPendingSuggestion(queue, "b", [row("a", "approved")]), null);
});

test("the next suggestion's page says what happened to the previous one", () => {
  assert.match(reviewedMessage("approved"), /Previous suggestion approved/);
  assert.match(reviewedMessage("acknowledged"), /acknowledged/);
  assert.match(reviewedMessage("rejected"), /rejected/);
  assert.equal(reviewedMessage(null), "");
  assert.equal(reviewedMessage("<script>"), "");
});
