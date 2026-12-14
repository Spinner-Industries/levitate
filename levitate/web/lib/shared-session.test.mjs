import assert from "node:assert/strict";
import test from "node:test";

import {
  athleteName,
  formatDuration,
  formatSessionDate,
  formatVolume,
  normalizePostId,
  trainedWithLine,
} from "./shared-session.mjs";

test("normalizePostId lower-cases a post id and rejects anything else", () => {
  assert.equal(
    normalizePostId("20600000-0000-0000-0003-00000000000A"),
    "20600000-0000-0000-0003-00000000000a",
  );
  for (const raw of ["", "not-a-post", "20600000-0000-0000-0003", "%E0%A4%A", undefined]) {
    assert.equal(normalizePostId(raw), null, String(raw));
  }
});

test("athleteName prefers the display name, then the handle", () => {
  assert.equal(athleteName({ display_name: "Pat Pro", handle: "persona_pro" }), "Pat Pro");
  assert.equal(athleteName({ display_name: null, handle: "persona_pro" }), "@persona_pro");
  assert.equal(athleteName({ display_name: null, handle: null }), "A Levitate athlete");
});

test("formatDuration reads minutes and hours, and hides an untimed session", () => {
  assert.equal(formatDuration(2700), "45 min");
  assert.equal(formatDuration(3900), "1 h 5 min");
  assert.equal(formatDuration(7200), "2 h");
  assert.equal(formatDuration(20), "1 min");
  assert.equal(formatDuration(0), null);
});

test("formatVolume rounds pounds with separators, and hides none", () => {
  assert.equal(formatVolume(2250), "2,250 lb");
  assert.equal(formatVolume(1234.6), "1,235 lb");
  assert.equal(formatVolume(0), null);
});

test("formatSessionDate names the day", () => {
  assert.equal(formatSessionDate("2026-11-15T18:30:00Z"), "Nov 15, 2026");
});

test("trainedWithLine lists the others who trained in the session", () => {
  assert.equal(trainedWithLine(["Fran Free"]), "Trained with Fran Free");
  assert.equal(trainedWithLine(["Fran Free", "Bea Basic"]), "Trained with Fran Free and Bea Basic");
  assert.equal(trainedWithLine(["Fran", "Bea", "Cody"]), "Trained with Fran, Bea and Cody");
  assert.equal(trainedWithLine([]), null);
  assert.equal(trainedWithLine(undefined), null);
});
