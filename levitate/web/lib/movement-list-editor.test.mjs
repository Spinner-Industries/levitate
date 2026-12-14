import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";

const editor = readFileSync(
  new URL(
    "../app/admin/review/[revisionId]/movement-list-editor.tsx",
    import.meta.url,
  ),
  "utf8",
);
const page = readFileSync(
  new URL("../app/admin/review/[revisionId]/page.tsx", import.meta.url),
  "utf8",
);

test("list editor supports adding, removing, and reordering rows", () => {
  assert.match(editor, /Add/);
  assert.match(editor, /Remove/);
  assert.match(editor, /Move up/);
  assert.match(editor, /Move down/);
  assert.match(editor, /onChange/);
});

test("movement form uses row editors for movement array fields and a primary toggle for muscle links", () => {
  for (const label of ["Instructions", "Secondary muscles"]) {
    assert.match(page, new RegExp(`label=\\"${label}\\"`));
  }
  assert.doesNotMatch(page, /label="Equipment"/);
  assert.match(page, />Muscle links</);
  assert.match(page, /Primary/);
  assert.match(page, /putAdminMovement/);
});
