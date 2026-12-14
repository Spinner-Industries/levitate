import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { EVIDENCE_LEVELS, evidenceLevel, markdownBlocks, studyGlance, tagLabel } from "./science-library.mjs";

test("every study type has an evidence level, strongest first", () => {
  for (const type of ["meta_analysis", "systematic_review", "rct", "cohort", "cross_sectional", "case_series", "narrative_review", "other"]) {
    assert.ok(evidenceLevel(type), `${type} has no evidence level`);
  }
  assert.equal(evidenceLevel("meta_analysis").rank, 1);
  assert.ok(evidenceLevel("rct").rank < evidenceLevel("cohort").rank);
  assert.ok(evidenceLevel("cohort").rank < evidenceLevel("narrative_review").rank);
  assert.equal(evidenceLevel("systematic_review").rank, evidenceLevel("meta_analysis").rank);
  assert.equal(evidenceLevel(null), null);
  assert.deepEqual(EVIDENCE_LEVELS.map((level) => level.rank), [...EVIDENCE_LEVELS.map((level) => level.rank)].sort());
});

test("the at-a-glance facts skip what was not reported", () => {
  assert.deepEqual(studyGlance({ study_type: "rct", population: "24 trained men", sample_size: 24, duration_weeks: 8 }), [
    { label: "Design", value: "Randomised controlled trial" },
    { label: "Who was studied", value: "24 trained men" },
    { label: "Participants", value: "24" },
    { label: "Duration", value: "8 weeks" },
  ]);
  assert.deepEqual(studyGlance({ study_type: "cross_sectional", population: "", sample_size: null, duration_weeks: 1 }), [
    { label: "Design", value: "Cross-sectional study" },
    { label: "Duration", value: "1 week" },
  ]);
  assert.equal(studyGlance({ study_type: "rct", population: "", sample_size: 1200, duration_weeks: 10.5 })[1].value, "1,200");
});

test("tags read as words", () => {
  assert.equal(tagLabel("proximity_to_failure"), "Proximity to failure");
  assert.equal(tagLabel("older_adults"), "Older adults");
});

test("markdown becomes paragraphs, lists and inline emphasis, never HTML", () => {
  const blocks = markdownBlocks("Groups trained **4 days** a week.\nSame session.\n\n- 3 sets\n* to *failure*\n\n<script>alert(1)</script>");
  assert.deepEqual(blocks, [
    { type: "p", spans: [{ text: "Groups trained " }, { text: "4 days", bold: true }, { text: " a week. Same session." }] },
    { type: "ul", items: [[{ text: "3 sets" }], [{ text: "to " }, { text: "failure", italic: true }]] },
    { type: "p", spans: [{ text: "<script>alert(1)</script>" }] },
  ]);
  assert.deepEqual(markdownBlocks("## Results\nBigger."), [{ type: "p", spans: [{ text: "Results", bold: true }] }, { type: "p", spans: [{ text: "Bigger." }] }]);
  assert.deepEqual(markdownBlocks(""), []);
});

test("the Science pages render no abstract and link out safely", () => {
  for (const page of ["../app/science/page.tsx", "../app/science/[id]/page.tsx"]) {
    const source = readFileSync(new URL(page, import.meta.url), "utf8");
    assert.doesNotMatch(source, /abstract/i, `${page} mentions an abstract`);
    assert.match(source, /<Disclaimer \/>/, `${page} lacks the disclaimer`);
    assert.doesNotMatch(source, /dangerouslySetInnerHTML/);
  }
  const parts = readFileSync(new URL("../app/science/science-parts.tsx", import.meta.url), "utf8");
  assert.match(parts, /Educational summaries of published research, not medical advice\./);
  assert.doesNotMatch(parts, /abstract|dangerouslySetInnerHTML/i);
  const detail = readFileSync(new URL("../app/science/[id]/page.tsx", import.meta.url), "utf8");
  for (const link of detail.matchAll(/target="_blank"[^>]*/g)) assert.match(link[0], /rel="noopener noreferrer"/);
});
