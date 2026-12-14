import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";

const appRoot = new URL("../app/", import.meta.url);

// Tailwind's gray-400 (#9ca3af) on white is ~2.5:1, under WCAG 1.4.3's 4.5:1
// for small text (#2992). gray-500 (#6b7280) is ~4.8:1.
test("admin sidebar headings and the users list don't use gray-400 text", () => {
  const offenders = [];
  for (const file of ["admin/layout.tsx", "admin/admin-nav.tsx", "admin/users/page.tsx"]) {
    const source = readFileSync(new URL(file, appRoot), "utf8");
    for (const [match] of source.matchAll(/\btext-gray-[34]00\b/g)) offenders.push(`${file}: ${match}`);
  }
  assert.deepEqual(offenders, []);
});
