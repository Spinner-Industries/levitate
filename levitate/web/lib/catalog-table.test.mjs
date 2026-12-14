import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";

const table = readFileSync(
  new URL("../app/admin/catalog-table.tsx", import.meta.url),
  "utf8",
);

test("CatalogTable groups columns and offers show-all and reset controls", () => {
  assert.match(table, /group\?: string/);
  assert.match(table, />Show all</);
  assert.match(table, />Reset</);
  assert.match(table, /column\.group/);
});

test("CatalogTable exposes missing-parameter badges and filtering", () => {
  assert.match(table, /gaps\?: \(row: T\) => string\[\]/);
  assert.match(table, /Missing parameters/);
  assert.match(table, /missing parameters/);
  assert.match(table, /Missing:.*join/);
});

test("CatalogTable headers clip long labels instead of drawing over the next column", () => {
  const header = table.match(/shownColumns\.map\(\(column\) => <th[\s\S]*?<\/th>\)/)?.[0] ?? "";
  assert.match(header, /<th[^>]*className="[^"]*\boverflow-hidden\b/);
  assert.match(header, /title=\{column\.label\}/);
  assert.match(header, /<span className="[^"]*\btruncate\b[^"]*">\{column\.label\}<\/span>/);
  assert.match(header, /<span className="[^"]*\bshrink-0\b[^"]*">\{sortKey === column\.key/);
  assert.match(header, /aria-label=\{`Resize \$\{column\.label\} column`\}/);
});

test("column resize handles work from the keyboard, not only by dragging", () => {
  const exercisesPage = readFileSync(
    new URL("../app/admin/exercises/page.tsx", import.meta.url),
    "utf8",
  );
  const hook = readFileSync(
    new URL("../app/admin/use-column-widths.ts", import.meta.url),
    "utf8",
  );
  assert.match(hook, /export const MIN_COLUMN_WIDTH/);
  assert.match(hook, /export const MAX_COLUMN_WIDTH/);
  assert.match(hook, /function resizeWithKeyboard\(/);
  assert.match(hook, /ArrowRight: startWidth \+ step/);
  assert.match(hook, /ArrowLeft: startWidth - step/);
  assert.match(hook, /localStorage\.setItem\(widthKey/);
  assert.match(hook, /return \{ widths, startResize, resizeWithKeyboard, resetWidths \}/);
  for (const source of [table, exercisesPage]) {
    const handle = source.match(/<button type="button" role="separator"[^\n]*?aria-label=\{`Resize \$\{column\.label\} column`\}[^\n]*?\/>/)?.[0] ?? "";
    assert.match(handle, /aria-orientation="vertical"/);
    assert.match(handle, /aria-valuenow=/);
    assert.match(handle, /aria-valuemin=\{MIN_COLUMN_WIDTH\}/);
    assert.match(handle, /aria-valuemax=\{MAX_COLUMN_WIDTH\}/);
    assert.match(handle, /onKeyDown=\{\(event\) => resizeWithKeyboard\(event, column\.key/);
    assert.match(handle, /onPointerDown=/);
    assert.match(source, /Drag column edges or use ←\/→ to resize/);
  }
});

test("a keyboard resize step changes the drawn column width by exactly the step", () => {
  const exercisesPage = readFileSync(
    new URL("../app/admin/exercises/page.tsx", import.meta.url),
    "utf8",
  );
  const hook = readFileSync(
    new URL("../app/admin/use-column-widths.ts", import.meta.url),
    "utf8",
  );
  assert.match(hook, /const KEYBOARD_STEP = 16;/);
  for (const source of [table, exercisesPage]) {
    const tag = source.match(/<table className="[^"]*" style=\{\{ width: shownColumns\.reduce\(/)?.[0] ?? "";
    assert.match(tag, /\btable-fixed\b/);
    assert.doesNotMatch(tag, /\bmin-w-full\b/, "a stretched fixed table scales every column, so a 16 px step draws as 15 or 17");
  }
});

test("the Columns menu reports its state and closes on Escape, returning focus to its button", () => {
  const exercisesPage = readFileSync(
    new URL("../app/admin/exercises/page.tsx", import.meta.url),
    "utf8",
  );
  for (const source of [table, exercisesPage]) {
    const menu = source.match(/<div className="relative" ref=\{\w+\} onKeyDown=[\s\S]*?<button[^\n]*/)?.[0] ?? "";
    assert.match(menu, /event\.key === "Escape"/);
    assert.match(menu, /setColumnsOpen\(false\)/);
    assert.match(menu, /columnsButtonRef\.current\?\.focus\(\)/);
    assert.match(menu, /ref=\{columnsButtonRef\}/);
    assert.match(menu, /aria-expanded=\{columnsOpen\}/);
  }
});

test("resizable tables draw columns at their stored widths, not stretched to the container", () => {
  const exercisesPage = readFileSync(
    new URL("../app/admin/exercises/page.tsx", import.meta.url),
    "utf8",
  );
  for (const source of [table, exercisesPage]) {
    const tag = source.match(/<table className="[^"]*\btable-fixed\b[^"]*"/)?.[0] ?? "";
    assert.ok(tag, "expected a table-fixed table");
    assert.doesNotMatch(tag, /\bmin-w-full\b/);
  }
});
