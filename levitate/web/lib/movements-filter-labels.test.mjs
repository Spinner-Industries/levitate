import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";

const page = readFileSync(new URL("../app/movements/page.tsx", import.meta.url), "utf8");

// A placeholder is not a label, and an unlabelled select is named only by its
// selected option ("All categories"), so screen readers can't tell what each
// filter filters (#2990, WCAG 4.1.2 / 3.3.2).
test("the movements search box and filter selects have accessible names", () => {
  const controls = page.match(/<(input|select)\b[\s\S]*?className=/g) ?? [];
  assert.equal(controls.length, 3);
  const labels = controls.map((tag) => tag.match(/aria-label="([^"]+)"/)?.[1]);
  assert.deepEqual(labels, ["Search movements", "Category", "Muscle"]);
});
