import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { removeSuccessfulRows } from "./bulk-lifecycle.mjs";

const component = readFileSync(new URL("../app/admin/bulk-permanent-delete.tsx", import.meta.url), "utf8");
const pages = ["exercises", "review", "workouts"].map((name) =>
  readFileSync(new URL(`../app/admin/${name}/page.tsx`, import.meta.url), "utf8"),
).join("\n");
const exerciseEditor = readFileSync(new URL("../app/admin/exercises/[id]/page.tsx", import.meta.url), "utf8");
const typeahead = readFileSync(new URL("../app/admin/movement-typeahead.tsx", import.meta.url), "utf8");

test("bulk delete requires a fresh preview and reports partial success", () => {
  assert.match(component, /bulkDeletePreview/);
  assert.match(component, /bulkDeleteCatalog/);
  assert.match(pages, /of.*deleted/);
  assert.match(component, /setPreview\(null\)/);
});

test("workout confirmation uses rolled-up logs and movements retain per-row resolutions", () => {
  assert.match(component, /totalLogs/);
  assert.match(component, /confirmation === String\(totalLogs\)/);
  assert.match(component, /resolutions\[row\.id\]/);
  assert.match(component, /reassign_to/);
  assert.match(component, /cascade/);
});

test("reassignment reuses the exercise editor movement typeahead and excludes each source", () => {
  assert.match(component, /<MovementTypeahead/);
  assert.match(component, /excludeId=\{row\.id\}/);
  assert.match(exerciseEditor, /<MovementTypeahead/);
  assert.match(typeahead, /movement\.id !== excludeId/);
  assert.match(typeahead, /slice\(0, 10\)/);
});

test("bulk lifecycle reconciliation distinguishes duplicate names by id", () => {
  const current = [{ id: "failed", name: "Duplicate" }, { id: "succeeded", name: "Duplicate" }];
  const remaining = removeSuccessfulRows(current, current, new Set(["failed"]));

  assert.deepEqual(remaining, [{ id: "failed", name: "Duplicate" }]);
});

test("active movements offer a one-confirm cascade delete", () => {
  assert.match(pages, /<BulkPermanentDelete entity="movements" cascade /);
  assert.match(component, /Delete \+ cascade/);
  assert.match(component, /\{ cascade: true \} as Resolution/);
  assert.match(component, /users’ own workouts/);
});
