// Science library admin (epic #1630): the logic behind /admin/science.

/** The feed's query selector; "" runs every configured PubMed search. */
export const FEED_QUERIES = [
  { label: "All topics", value: "" },
  { label: "Resistance training", value: '"resistance training"[tiab]' },
  { label: "Strength training", value: '"strength training"[tiab]' },
  { label: "Hypertrophy", value: "hypertrophy[tiab] AND (muscle[tiab] OR skeletal[tiab])" },
  { label: "Protein", value: '"protein supplementation"[tiab] AND (muscle[tiab] OR exercise[tiab])' },
  { label: "Volume & frequency", value: '"training volume"[tiab] OR "training frequency"[tiab]' },
  { label: "Proximity to failure", value: '"proximity to failure"[tiab] OR "repetitions in reserve"[tiab]' },
  { label: "Rest intervals", value: '"rest interval"[tiab] AND exercise[tiab]' },
];

/** db.StudyTypes, with labels. */
export const STUDY_TYPES = [
  { value: "meta_analysis", label: "Meta-analysis" },
  { value: "systematic_review", label: "Systematic review" },
  { value: "rct", label: "Randomised controlled trial" },
  { value: "cohort", label: "Cohort study" },
  { value: "cross_sectional", label: "Cross-sectional study" },
  { value: "case_series", label: "Case series" },
  { value: "narrative_review", label: "Narrative review" },
  { value: "other", label: "Other" },
];

export function studyTypeLabel(value) {
  return STUDY_TYPES.find((type) => type.value === value)?.label ?? "";
}

/** The editor's form state: every editable field, numbers as text. */
export function studyForm(study) {
  return {
    doi: study.doi ?? "",
    pmid: study.pmid ?? "",
    title: study.title,
    authors: study.authors.join("\n"),
    journal: study.journal,
    published_on: study.published_on,
    article_url: study.article_url,
    open_access_url: study.open_access_url ?? "",
    study_type: study.study_type ?? "",
    population: study.population,
    sample_size: study.sample_size == null ? "" : String(study.sample_size),
    duration_weeks: study.duration_weeks == null ? "" : String(study.duration_weeks),
    takeaway: study.takeaway,
    details: study.details,
    limitations: study.limitations,
    tags: [...study.tags],
  };
}

const orNull = (value) => (value.trim() === "" ? null : value.trim());
const numberOrNull = (value) => (value.trim() === "" ? null : Number(value));

/** The PUT /admin/studies/{id} body for a form. */
export function studyInput(form) {
  return {
    doi: orNull(form.doi),
    pmid: orNull(form.pmid),
    title: form.title.trim(),
    authors: form.authors.split("\n").map((name) => name.trim()).filter(Boolean),
    journal: form.journal.trim(),
    published_on: form.published_on,
    article_url: form.article_url.trim(),
    open_access_url: orNull(form.open_access_url),
    study_type: orNull(form.study_type),
    population: form.population.trim(),
    sample_size: numberOrNull(form.sample_size),
    duration_weeks: numberOrNull(form.duration_weeks),
    takeaway: form.takeaway.trim(),
    details: form.details.trim(),
    limitations: form.limitations.trim(),
    tags: form.tags,
  };
}

export function formChanged(form, study) {
  return JSON.stringify(form) !== JSON.stringify(studyForm(study));
}

/**
 * Why a study with this form could not be published: the API's publish
 * requirements (db.publishable), as inline reasons.
 */
export function publishProblems(form) {
  const problems = [];
  if (!form.takeaway.trim()) problems.push("Add a takeaway.");
  if (!form.details.trim()) problems.push("Add the details.");
  if (!form.study_type) problems.push("Choose a study type.");
  if (!form.tags.length) problems.push("Choose at least one tag.");
  return problems;
}

const PMID = /^(?:pmid:\s*|https?:\/\/pubmed\.ncbi\.nlm\.nih\.gov\/)?(\d{1,9})\/?$/i;

/**
 * The POST /admin/studies/draft body for a pasted identifier or a feed
 * paper; null when there is nothing to send. The API validates the rest.
 */
export function draftRequest(source) {
  if (typeof source !== "string") return source.pmid ? { pmid: source.pmid } : source.doi ? { doi: source.doi } : null;
  const id = source.trim();
  if (!id) return null;
  const pmid = id.match(PMID);
  return pmid ? { pmid: pmid[1] } : { doi: id };
}

/** The existing study's ID from a 409 draft response body. */
export function draftConflictId(body) {
  try {
    return JSON.parse(body)?.study_id ?? null;
  } catch {
    return null;
  }
}

// The draft queue (ADR 046): Draft and Redraft queue the study, and the
// catalog-cleaner's science worker drafts it within about 10 minutes.

/** How often an open study is reloaded while its draft is pending. */
export const DRAFT_POLL_MS = 5000;

/** Whether the drafting agent may still write the study's draft. */
export function draftPending(study) {
  return study.draft_state === "queued" || study.draft_state === "drafting";
}

const DRAFT_BADGES = {
  queued: { label: "queued", className: "bg-blue-100 text-blue-800" },
  drafting: { label: "drafting", className: "bg-blue-100 text-blue-800" },
  failed: { label: "draft failed", className: "bg-red-100 text-red-800" },
};

/** The studies list's badge for a study's draft state; null when none is pending or failed. */
export function draftBadge(study) {
  return DRAFT_BADGES[study.draft_state] ?? null;
}

/**
 * The POST /admin/studies/draft response: the queued study (202), or the
 * study the paper already is (409). Anything else throws the server's text.
 */
export function draftResult(status, text) {
  if (status === 409) return { status: "exists", studyId: draftConflictId(text) };
  if (status < 200 || status >= 300) throw new Error(text.trim() || String(status));
  return { status: "created", study: JSON.parse(text) };
}

/**
 * The message for a failed save, publish or redraft. The API answers 409
 * while the study is queued or drafting; a duplicate DOI is also a 409, so the
 * text tells them apart.
 */
export function studyActionError(status, text, method) {
  const message = text.trim();
  if (status === 409 && message.includes("still being drafted")) return "This study is still being drafted.";
  return message || `${method} failed (${status})`;
}

/**
 * The message for a feed that failed to load. A signed-out request (401) asks
 * the admin to sign in rather than showing the proxy's JSON body.
 */
export function feedLoadError(error) {
  if (error?.status === 401) return { message: "Sign in to see recent papers.", signIn: true };
  return { message: error instanceof Error && error.message ? error.message : "Failed to load papers.", signIn: false };
}

const wait = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

/**
 * Reloads a study every DRAFT_POLL_MS until its draft is no longer pending,
 * calling onPoll with each load, and returns the last one: drafted, or
 * failed. Returns null once cancelled.
 *
 * @template {{ draft_state?: string | null }} S
 * @param {() => Promise<S>} load
 * @param {{ sleep?: (ms: number) => Promise<void>, cancelled?: () => boolean, onPoll?: (study: S) => void }} [options]
 * @returns {Promise<S | null>}
 */
export async function waitForDraft(load, { sleep = wait, cancelled = () => false, onPoll = () => {} } = {}) {
  for (;;) {
    await sleep(DRAFT_POLL_MS);
    if (cancelled()) return null;
    const study = await load();
    if (cancelled()) return null;
    onPoll(study);
    if (!draftPending(study)) return study;
  }
}
