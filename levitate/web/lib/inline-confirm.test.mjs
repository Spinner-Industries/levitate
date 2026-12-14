import assert from "node:assert/strict";
import { readdirSync, readFileSync, statSync } from "node:fs";
import test from "node:test";
import { selectionKey } from "./inline-confirm.mjs";

const appRoot = new URL("../app/", import.meta.url);
const adminRoot = new URL("admin/", appRoot);
const read = (path) => readFileSync(new URL(path, adminRoot), "utf8");

function sources(dir) {
  return readdirSync(dir).flatMap((name) => {
    const path = new URL(name, dir);
    if (statSync(path).isDirectory()) return sources(new URL(`${name}/`, dir));
    return name.endsWith(".tsx") || name.endsWith(".ts") ? [[path.pathname, readFileSync(path, "utf8")]] : [];
  });
}

// window.confirm returns false without asking where native dialogs are
// suppressed, so the action silently never runs (#1609, #1610).
test("no page gates an action on window.confirm", () => {
  for (const [path, source] of sources(appRoot)) {
    assert.doesNotMatch(source, /\bconfirm\(/, `${path} still calls confirm()`);
  }
});

test("the shared inline confirm renders an alertdialog with confirm and cancel", () => {
  const component = read("inline-confirm.tsx");
  assert.match(component, /export function useInlineConfirm/);
  assert.match(component, /export function InlineConfirm/);
  assert.match(component, /role="alertdialog"/);
  assert.match(component, />Cancel</);
  assert.match(component, /setPending\(null\)/);
});

test("every destructive admin action asks through the shared inline confirm", () => {
  const pages = [
    "workouts/page.tsx",
    "exercises/page.tsx",
    "review/page.tsx",
    "data/catalog-type-page.tsx",
    "data/[list]/page.tsx",
    "data/gyms/page.tsx",
    "progressions/page.tsx",
    "progressions/[id]/page.tsx",
    "science/[id]/page.tsx",
    "media/page.tsx",
    "suggestions-list.tsx",
  ];
  for (const page of pages) {
    const source = read(page);
    assert.match(source, /from "@\/app\/admin\/inline-confirm"/, `${page} does not import the shared inline confirm`);
    assert.match(source, /useInlineConfirm\(\)/, `${page} does not use the hook`);
    assert.match(source, /\.ask\(/, `${page} never asks`);
    assert.match(source, /<InlineConfirm /, `${page} never renders the prompt`);
  }
});

test("a selection key names exactly the selected rows, in any order", () => {
  assert.equal(selectionKey(["b", "a"]), selectionKey(["a", "b"]));
  assert.notEqual(selectionKey(["a", "b"]), selectionKey(["a"]));
  assert.notEqual(selectionKey(["a"]), "a", "a batch key must not collide with a per-row id");
});

// ask() captures the rows when Delete is clicked, so the prompt must vanish when
// the selection changes; otherwise Confirm acts on rows the admin has unticked.
// Each bulk prompt is keyed by selectionKey and rendered under the live
// selection's key, inside the bulk bar so clearing the selection removes it.
test("bulk confirms are tied to the live selection", () => {
  const bulkPages = [
    "workouts/page.tsx",
    "review/page.tsx",
    "progressions/page.tsx",
    "suggestions-list.tsx",
  ];
  for (const page of bulkPages) {
    const source = read(page);
    const bar = source.indexOf("bulkActions={(selected, clear) =>");
    assert.ok(bar >= 0, `${page} has no bulk bar`);
    const prompt = source.indexOf("<InlineConfirm state={confirmAction} id={selectionKey(selected.map((row) => row.id))} />");
    assert.ok(prompt > bar, `${page} must render its bulk prompt inside bulkActions, keyed by the live selection`);
    assert.doesNotMatch(source, /<InlineConfirm state=\{confirmAction\} \/>/, `${page} renders an unkeyed prompt that outlives the selection`);
    for (const [, args] of source.matchAll(/confirmAction\.ask\(([^\n]*)/g)) {
      assert.match(args, /selectionKey\(selected\.map\(/, `${page} asks without keying the prompt to its rows`);
    }
  }

  const exercises = read("exercises/page.tsx");
  assert.match(exercises, /applyLifecycle\(selected, action\), selectionKey\(selected\.map\(/);
  assert.match(exercises, /<InlineConfirm state=\{confirmAction\} id=\{selectionKey\(selectedFiltered\.map\(/);

  const media = read("media/page.tsx");
  assert.match(media, /function confirmRemove\(batch: Media\[\], id = selectionKey\(batch\.map\(key\)\)\)/);
  assert.match(media, /<InlineConfirm state=\{confirmAction\} id=\{selectionKey\(targets\.map\(key\)\)\} \/>/);
});
