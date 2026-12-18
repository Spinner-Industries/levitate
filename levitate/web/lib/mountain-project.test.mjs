import assert from "node:assert/strict";
import test from "node:test";

import {
  MAX_TICK_EXPORT_BYTES,
  importOutcome,
  importPath,
  importedWeekHref,
  importSummary,
  previewDays,
  skippedLines,
  tickFileProblem,
} from "./mountain-project.mjs";

const result = (over) => ({
  dry_run: true,
  from: "2026-10-04",
  to: "2026-10-11",
  days_created: 3,
  days_updated: 0,
  days_unchanged: 0,
  climbs_added: 6,
  days: [
    { activity_id: null, external_id: "2026-10-04|Colorado", name: "Climbing: Flatirons", local_date: "2026-10-04", created: true, climbs: [{ row: 8, route_name: "The Maiden" }] },
    {
      activity_id: null, external_id: "2026-10-10|Nevada", name: "Climbing: Red Rock", local_date: "2026-10-10", created: true,
      climbs: [{ row: 3, route_name: "Potato Chip" }, { row: 4, route_name: "Potato Chip" }, { row: 5, route_name: "Sunny and Steep" }, { row: 6, route_name: "Yaak Crack" }],
    },
    { activity_id: null, external_id: "2026-10-11|Nevada", name: "Climbing: Red Rock", local_date: "2026-10-11", created: true, climbs: [{ row: 2, route_name: "Crimson Chrysalis" }] },
  ],
  skipped: [{ row: 7, reason: 'date "10/32/2026" is not a date (YYYY-MM-DD)' }],
  ...over,
});

test("importPath asks for a dry run, or the import itself", () => {
  assert.equal(importPath(true), "/activities/import/mountain-project?dry_run=true");
  assert.equal(importPath(false), "/activities/import/mountain-project");
});

test("tickFileProblem refuses an empty file or one over 2 MB before it is sent", () => {
  assert.equal(tickFileProblem({ size: 1200 }), null);
  assert.equal(tickFileProblem({ size: MAX_TICK_EXPORT_BYTES }), null);
  assert.equal(tickFileProblem({ size: MAX_TICK_EXPORT_BYTES + 1 }), "That file is over 2 MB. A tick export is far smaller; check you chose the CSV from Mountain Project.");
  assert.equal(tickFileProblem({ size: 0 }), "That file is empty.");
});

test("importSummary says what a preview would add, over which dates", () => {
  assert.equal(importSummary(result({})), "6 climbs on 3 new days, from 4 Oct 2026 to 11 Oct 2026.");
  assert.equal(
    importSummary(result({ days_created: 1, days_updated: 1, days_unchanged: 2, climbs_added: 3, to: "2026-10-18" })),
    "3 climbs: 1 new day and 1 day already imported getting new climbs, from 4 Oct 2026 to 18 Oct 2026. 2 days already imported have nothing new.",
  );
  assert.equal(importSummary(result({ dry_run: false })), "Imported 6 climbs on 3 new days, from 4 Oct 2026 to 11 Oct 2026.");
});

test("importSummary says when nothing new was added", () => {
  const same = result({ days_created: 0, days_unchanged: 3, climbs_added: 0, days: [] });
  assert.equal(importSummary(same), "Nothing new to add: all 3 days in this file are already imported.");
  assert.equal(importSummary({ ...same, dry_run: false }), "Nothing new was added: all 3 days in this file are already imported.");
  assert.equal(importSummary(result({ from: null, to: null, days_created: 0, climbs_added: 0, days: [] })), "This file has no ticks to import.");
});

test("previewDays lists each day with its climbs", () => {
  assert.deepEqual(previewDays(result({}))[1], {
    key: "2026-10-10|Nevada",
    title: "Sat 10 Oct 2026 · Climbing: Red Rock",
    note: "new day · 4 climbs",
    routes: ["Potato Chip", "Potato Chip", "Sunny and Steep", "Yaak Crack"],
  });
  assert.equal(previewDays(result({ days: [{ ...result({}).days[0], created: false }] }))[0].note, "1 new climb");
});

test("skippedLines gives each skipped row and why", () => {
  assert.deepEqual(skippedLines(result({})), ['Row 7: date "10/32/2026" is not a date (YYYY-MM-DD)']);
  assert.deepEqual(skippedLines(result({ skipped: [] })), []);
});

test("importedWeekHref opens the week of the latest day imported, else of the file's last date", () => {
  assert.equal(importedWeekHref(result({})), "/plan/week?week=2026-10-05");
  assert.equal(importedWeekHref(result({ days: [], to: "2026-10-18" })), "/plan/week?week=2026-10-12");
  assert.equal(importedWeekHref(result({ days: [], to: null })), null);
});

test("importOutcome reads the response: a result, sign-in, or the server's message", () => {
  const ok = importOutcome({ ok: true, status: 200, text: JSON.stringify(result({})) });
  assert.equal(ok.kind, "result");
  assert.equal(ok.result.climbs_added, 6);
  assert.deepEqual(importOutcome({ ok: false, status: 401, text: "" }), { kind: "signed_out" });
  assert.deepEqual(importOutcome({ ok: false, status: 400, text: "not a Mountain Project tick export: expected …" }), {
    kind: "error",
    message: "not a Mountain Project tick export: expected …",
  });
  assert.deepEqual(importOutcome({ ok: false, status: 413, text: "request body too large" }), {
    kind: "error",
    message: "That file is over 2 MB. A tick export is far smaller; check you chose the CSV from Mountain Project.",
  });
  assert.deepEqual(importOutcome({ ok: false, status: 500, text: "" }), { kind: "error", message: "The server did not accept it. Try again in a moment." });
});
