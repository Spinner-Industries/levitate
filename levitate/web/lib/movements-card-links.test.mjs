import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";

// #3444: every card on /movements is a link to a detail page; none is drawn
// greyed out and unclickable.

const page = readFileSync(new URL("../app/movements/page.tsx", import.meta.url), "utf8");

test("every movement card links to its detail page", () => {
  assert.match(page, /href=\{`\/movements\/\$\{movement\.slug \?\? movement\.id\}`\}/);
  assert.doesNotMatch(page, /pointer-events-none/);
  assert.doesNotMatch(page, /opacity-60/);
});
