import assert from "node:assert/strict";
import { readdirSync, readFileSync, statSync } from "node:fs";
import test from "node:test";

const appRoot = new URL("../app/", import.meta.url);

function sources(dir) {
  return readdirSync(dir).flatMap((name) => {
    const path = new URL(name, dir);
    if (statSync(path).isDirectory()) return sources(new URL(`${name}/`, dir));
    return name.endsWith(".tsx") || name.endsWith(".ts") ? [[path.pathname, readFileSync(path, "utf8")]] : [];
  });
}

// Removing the outline and only darkening a 1 px border from gray-300 to
// gray-500 is ~2.9:1, under WCAG 1.4.11's 3:1, so keyboard focus is
// near-invisible (#2988). A control that drops the outline must draw a ring.
test("no control removes the focus outline without a focus ring", () => {
  const offenders = [];
  for (const [path, source] of sources(appRoot)) {
    for (const [classes] of source.matchAll(/"[^"\n]*outline-none[^"\n]*"/g)) {
      if (!/\bfocus(-visible)?:ring-2\b/.test(classes)) offenders.push(`${path}: ${classes}`);
    }
  }
  assert.deepEqual(offenders, []);
});

test("the exercises search box and type select draw a mid-tone focus ring", () => {
  const page = readFileSync(new URL("exercises/page.tsx", appRoot), "utf8");
  const rings = page.match(/focus:ring-2 focus:ring-gray-500/g) ?? [];
  assert.equal(rings.length, 2);
});
