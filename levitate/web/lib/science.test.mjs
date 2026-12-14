import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import {
  DRAFT_POLL_MS,
  FEED_QUERIES,
  STUDY_TYPES,
  draftBadge,
  draftConflictId,
  draftPending,
  draftRequest,
  draftResult,
  feedLoadError,
  studyActionError,
  waitForDraft,
  formChanged,
  publishProblems,
  studyForm,
  studyInput,
} from "./science.mjs";

const study = {
  id: "s1",
  doi: "10.1519/jsc.0000000000004900",
  pmid: "39400002",
  title: "Proximity to failure and hypertrophy",
  authors: ["Robinson ZP", "Pelland JC"],
  journal: "J Strength Cond Res",
  published_on: "2024-09-01",
  article_url: "https://doi.org/10.1519/jsc.0000000000004900",
  open_access_url: null,
  study_type: "rct",
  population: "24 trained men",
  sample_size: 24,
  duration_weeks: 8,
  takeaway: "Training closer to failure built slightly more muscle.",
  details: "Two groups…",
  limitations: "Small sample.",
  status: "draft",
  ai_drafted: true,
  tags: ["hypertrophy"],
};

test("a complete form has no publish problems", () => {
  assert.deepEqual(publishProblems(studyForm(study)), []);
});

test("publish problems mirror the API's publish requirements, in order", () => {
  const form = { ...studyForm(study), takeaway: "  ", details: "", study_type: "", tags: [] };
  assert.deepEqual(publishProblems(form), [
    "Add a takeaway.",
    "Add the details.",
    "Choose a study type.",
    "Choose at least one tag.",
  ]);
});

test("a form round-trips to the PUT body with numbers and nulls restored", () => {
  const input = studyInput(studyForm(study));
  assert.equal(input.sample_size, 24);
  assert.equal(input.duration_weeks, 8);
  assert.deepEqual(input.authors, ["Robinson ZP", "Pelland JC"]);
  assert.equal(input.open_access_url, null);
  assert.equal("ai_drafted" in input, false);
  assert.equal("status" in input, false);

  const edited = studyInput({ ...studyForm(study), sample_size: "", duration_weeks: "2.5", authors: "A\n\n B ", study_type: "", doi: " " });
  assert.equal(edited.sample_size, null);
  assert.equal(edited.duration_weeks, 2.5);
  assert.deepEqual(edited.authors, ["A", "B"]);
  assert.equal(edited.study_type, null);
  assert.equal(edited.doi, null);
});

test("formChanged notices edits", () => {
  const form = studyForm(study);
  assert.equal(formChanged(form, study), false);
  assert.equal(formChanged({ ...form, takeaway: "Edited." }, study), true);
  assert.equal(formChanged({ ...form, tags: ["hypertrophy", "strength"] }, study), true);
});

test("a pasted identifier becomes a draft request", () => {
  assert.deepEqual(draftRequest("39400002"), { pmid: "39400002" });
  assert.deepEqual(draftRequest(" PMID: 39400002 "), { pmid: "39400002" });
  assert.deepEqual(draftRequest("https://pubmed.ncbi.nlm.nih.gov/39400002/"), { pmid: "39400002" });
  assert.deepEqual(draftRequest("10.1519/JSC.0000000000004900"), { doi: "10.1519/JSC.0000000000004900" });
  assert.deepEqual(draftRequest("https://doi.org/10.1519/x"), { doi: "https://doi.org/10.1519/x" });
  assert.equal(draftRequest("   "), null);
  // Feed papers carry both; the PMID is the cheaper lookup.
  assert.deepEqual(draftRequest({ pmid: "1", doi: "10.1234/x" }), { pmid: "1" });
  assert.deepEqual(draftRequest({ doi: "10.1234/x" }), { doi: "10.1234/x" });
});

test("a 409 from the draft endpoint yields the existing study's ID", () => {
  assert.equal(draftConflictId('{"error":"study_exists","study_id":"abc"}'), "abc");
  assert.equal(draftConflictId("a study with this DOI or PMID already exists"), null);
});

test("study types match the API's enum and feed queries start with all topics", () => {
  assert.deepEqual(STUDY_TYPES.map((t) => t.value), [
    "meta_analysis", "systematic_review", "rct", "cohort", "cross_sectional", "case_series", "narrative_review", "other",
  ]);
  assert.equal(FEED_QUERIES[0].value, "");
  assert.ok(FEED_QUERIES.length > 3);
});

test("the Science pages confirm inline and gate publish on the requirements", () => {
  const editor = readFileSync(new URL("../app/admin/science/[id]/page.tsx", import.meta.url), "utf8");
  assert.match(editor, /useInlineConfirm\(\)/);
  assert.match(editor, /<InlineConfirm /);
  assert.match(editor, /publishProblems\(/);
  assert.match(editor, /disabled=\{[^}]*problems\.length/);
  const nav = readFileSync(new URL("../app/admin/admin-nav.tsx", import.meta.url), "utf8");
  assert.match(nav, /href: "\/admin\/science"/);
});

test("only queued and drafting studies are pending", () => {
  assert.equal(draftPending({ ...study, draft_state: "queued" }), true);
  assert.equal(draftPending({ ...study, draft_state: "drafting" }), true);
  assert.equal(draftPending({ ...study, draft_state: "failed" }), false);
  assert.equal(draftPending({ ...study, draft_state: null }), false);
  assert.equal(draftPending(study), false);
});

test("the list badges queued, drafting and failed rows only", () => {
  assert.equal(draftBadge({ ...study, draft_state: "queued" })?.label, "queued");
  assert.equal(draftBadge({ ...study, draft_state: "drafting" })?.label, "drafting");
  assert.equal(draftBadge({ ...study, draft_state: "failed" })?.label, "draft failed");
  assert.equal(draftBadge({ ...study, draft_state: null }), null);
});

test("a 202 from draft is the queued study; a 409 is the existing one", () => {
  const queued = { ...study, draft_state: "queued" };
  assert.deepEqual(draftResult(202, JSON.stringify(queued)), { status: "created", study: queued });
  assert.deepEqual(draftResult(201, JSON.stringify(study)), { status: "created", study });
  assert.deepEqual(draftResult(409, JSON.stringify({ error: "study_exists", study_id: "s9" })), { status: "exists", studyId: "s9" });
  assert.throws(() => draftResult(502, "PubMed request failed: HTTP 500\n"), /^Error: PubMed request failed: HTTP 500$/);
  assert.throws(() => draftResult(500, ""), /500/);
});

test("a 409 while drafting reads as still drafting; other errors keep the server's text", () => {
  assert.equal(studyActionError(409, "the study is still being drafted\n", "PUT"), "This study is still being drafted.");
  assert.equal(studyActionError(409, "a study with this DOI or PMID already exists\n", "PUT"), "a study with this DOI or PMID already exists");
  assert.equal(studyActionError(422, "study is not publishable: takeaway is required", "POST"), "study is not publishable: takeaway is required");
  assert.equal(studyActionError(500, "", "POST"), "POST failed (500)");
});

test("waitForDraft polls every 5 s until the draft state clears", async () => {
  const states = ["queued", "drafting", "drafting", null];
  const seen = [];
  const sleeps = [];
  const done = await waitForDraft(async () => ({ ...study, draft_state: states.shift() }), {
    sleep: async (ms) => { sleeps.push(ms); },
    onPoll: (polled) => seen.push(polled.draft_state),
  });
  assert.equal(done.draft_state, null);
  assert.deepEqual(seen, ["queued", "drafting", "drafting", null]);
  assert.deepEqual(sleeps, [DRAFT_POLL_MS, DRAFT_POLL_MS, DRAFT_POLL_MS, DRAFT_POLL_MS]);
  assert.equal(DRAFT_POLL_MS, 5000);
});

test("waitForDraft returns a failed draft, which is no longer pending", async () => {
  const states = ["drafting", "failed"];
  const done = await waitForDraft(async () => ({ ...study, draft_state: states.shift(), draft_error: "gave up after 3 attempts" }), {
    sleep: async () => {},
  });
  assert.equal(done.draft_state, "failed");
});

test("waitForDraft stops without loading once cancelled", async () => {
  let loads = 0;
  let cancelled = false;
  const done = await waitForDraft(async () => { loads++; cancelled = true; return { ...study, draft_state: "queued" }; }, {
    sleep: async () => {},
    cancelled: () => cancelled,
  });
  assert.equal(done, null);
  assert.equal(loads, 1);
});

test("a signed-out feed load asks the admin to sign in instead of showing the proxy's JSON", () => {
  const error = Object.assign(new Error('{"error":"sign in required"}'), { status: 401 });
  assert.deepEqual(feedLoadError(error), { message: "Sign in to see recent papers.", signIn: true });
});

test("other feed load failures keep the server's text", () => {
  assert.deepEqual(feedLoadError(Object.assign(new Error("PubMed request failed: HTTP 500"), { status: 502 })), { message: "PubMed request failed: HTTP 500", signIn: false });
  assert.deepEqual(feedLoadError(new TypeError("Failed to fetch")), { message: "Failed to fetch", signIn: false });
  assert.deepEqual(feedLoadError("nope"), { message: "Failed to load papers.", signIn: false });
});
