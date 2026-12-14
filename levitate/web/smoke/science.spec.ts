import { expect, test, type Route } from "@playwright/test";

// The admin Science flow (epic #1630) against a stubbed API: feed → draft
// with AI → edit → publish, and the draft queue's states (ADR 046). Staging
// runs (PLAYWRIGHT_BASE_URL) can't be stubbed and would call PubMed and queue
// real drafts, so they skip it.
test.skip(Boolean(process.env.PLAYWRIGHT_BASE_URL), "needs the stubbed API");

const TAGS = ["hypertrophy", "strength", "training_volume", "proximity_to_failure", "protein"];
const NEW_PAPER = {
  pmid: "39400002",
  doi: "10.1519/jsc.0000000000004900",
  title: "Proximity to failure and hypertrophy in trained men",
  authors: ["Robinson ZP"],
  journal: "J Strength Cond Res",
  published_on: "2024-09-01",
  publication_types: ["Randomized Controlled Trial"],
  article_url: "https://doi.org/10.1519/jsc.0000000000004900",
  open_access: true,
  open_access_url: "https://oa.example/paper",
  already_imported: false,
};
const IMPORTED_PAPER = { ...NEW_PAPER, pmid: "39400001", doi: "10.1007/s1", title: "Weekly volume dose-response", open_access: false, already_imported: true };

test("feed → draft → edit → publish", async ({ page }) => {
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));

  // The drafter left tags empty, so publish starts disabled.
  let study = {
    id: "s1", doi: NEW_PAPER.doi, pmid: NEW_PAPER.pmid, title: NEW_PAPER.title, authors: NEW_PAPER.authors,
    journal: NEW_PAPER.journal, published_on: NEW_PAPER.published_on, article_url: NEW_PAPER.article_url,
    open_access_url: NEW_PAPER.open_access_url, study_type: "rct", population: "24 resistance-trained men, 18–30",
    sample_size: 24, duration_weeks: 8, takeaway: "Lifting close to failure built a bit more muscle.",
    details: "Two groups trained four days a week for eight weeks.", limitations: "Small sample of trained men.",
    status: "draft", ai_drafted: true, reviewed_by: null as string | null, published_at: null as string | null,
    created_at: "2026-10-16T00:00:00Z", updated_at: "2026-10-16T00:00:00Z", tags: [] as string[],
    draft_state: null as string | null, draft_error: null as string | null,
  };
  const calls: string[] = [];
  const json = (route: Route, body: unknown, status = 200) => route.fulfill({ status, contentType: "application/json", body: JSON.stringify(body) });

  await page.route("**/session-api/**", async (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname.replace("/session-api", "");
    calls.push(`${request.method()} ${path}`);
    if (path === "/admin/science/feed") return json(route, { papers: [NEW_PAPER, IMPORTED_PAPER], next_cursor: null });
    if (path === "/admin/studies/draft") {
      expect(request.postDataJSON()).toEqual({ pmid: NEW_PAPER.pmid });
      return json(route, study, 202);
    }
    if (path === "/studies/tags") return json(route, TAGS);
    if (path === "/admin/studies/s1" && request.method() === "GET") return json(route, study);
    if (path === "/admin/studies/s1" && request.method() === "PUT") {
      study = { ...study, ...request.postDataJSON() };
      return json(route, study);
    }
    if (path === "/admin/studies/s1/publish") {
      expect(study.tags.length).toBeGreaterThan(0);
      study = { ...study, status: "published", reviewed_by: "admin", published_at: "2026-10-16T01:00:00Z" };
      return json(route, study);
    }
    if (path === "/admin/studies/s1/archive") {
      study = { ...study, status: "archived" };
      return json(route, study);
    }
    return json(route, []);
  });

  await page.goto("/admin/science");
  const newRow = page.getByRole("listitem").filter({ hasText: NEW_PAPER.title });
  await expect(newRow).toContainText("Open access");
  await expect(page.getByRole("listitem").filter({ hasText: IMPORTED_PAPER.title })).toContainText("Already imported");

  await newRow.getByRole("button", { name: "Draft with AI" }).click();
  await expect(page).toHaveURL(/\/admin\/science\/s1$/);
  await expect(page.getByText("AI drafted, needs review.")).toBeVisible();
  await expect(page.getByRole("link", { name: "Original paper ↗" })).toHaveAttribute("href", NEW_PAPER.article_url);

  const publish = page.getByRole("button", { name: /publish$/i }).first();
  await expect(publish).toBeDisabled();
  await expect(page.getByLabel("Why publish is disabled")).toContainText("Choose at least one tag.");

  await page.getByLabel("hypertrophy").check();
  await page.getByLabel("proximity to failure").check();
  await page.getByLabel(/^Takeaway/).fill("Training close to failure built slightly more muscle in trained men.");
  await expect(page.getByTestId("preview-card")).toContainText("Training close to failure built slightly more muscle in trained men.");
  await expect(page.getByLabel("Why publish is disabled")).toHaveCount(0);
  await page.getByLabel(/^Details/).fill("**Key result** held up\n\n- first point\n- second point");
  const detail = page.getByTestId("preview-detail");
  await expect(detail.locator("strong")).toHaveText("Key result");
  await expect(detail.getByRole("listitem")).toHaveText(["first point", "second point"]);
  await expect(detail).not.toContainText("**");

  await page.getByRole("button", { name: "Save and publish" }).click();
  await expect(page.getByRole("status")).toContainText("Published");
  expect(study.tags).toEqual(["hypertrophy", "proximity_to_failure"]);
  expect(study.takeaway).toBe("Training close to failure built slightly more muscle in trained men.");
  await expect(page.getByText("AI drafted, needs review.")).toHaveCount(0);

  await page.getByRole("button", { name: "Unpublish" }).click();
  const confirm = page.getByRole("alertdialog", { name: "Confirm action" });
  await expect(confirm).toContainText("Users will stop seeing it");
  await confirm.getByRole("button", { name: "Unpublish" }).click();
  await expect(page.getByRole("status")).toContainText("Unpublished");

  expect(calls).toEqual(expect.arrayContaining([
    "POST /admin/studies/draft", "PUT /admin/studies/s1", "POST /admin/studies/s1/publish", "POST /admin/studies/s1/archive",
  ]));
  expect(calls.indexOf("PUT /admin/studies/s1")).toBeLessThan(calls.indexOf("POST /admin/studies/s1/publish"));
  expect(errors).toEqual([]);
});

const QUEUED_STUDY = {
  id: "s2", doi: NEW_PAPER.doi, pmid: NEW_PAPER.pmid, title: NEW_PAPER.title, authors: NEW_PAPER.authors,
  journal: NEW_PAPER.journal, published_on: NEW_PAPER.published_on, article_url: NEW_PAPER.article_url,
  open_access_url: NEW_PAPER.open_access_url, study_type: null as string | null, population: "", sample_size: null,
  duration_weeks: null, takeaway: "", details: "", limitations: "", status: "draft", ai_drafted: false,
  reviewed_by: null, published_at: null, created_at: "2026-10-20T00:00:00Z", updated_at: "2026-10-20T00:00:00Z",
  tags: [] as string[], draft_state: "queued" as string | null, draft_error: null as string | null,
};
const DRAFTED = {
  study_type: "rct", population: "24 resistance-trained men, 18–30", takeaway: "Lifting close to failure built a bit more muscle.",
  details: "Two groups trained four days a week.", limitations: "Small sample.", tags: ["hypertrophy"], ai_drafted: true,
};

test("a queued draft shows Drafting…, locks the fields and fills in when the agent is done", async ({ page }) => {
  await page.clock.install();
  let study = { ...QUEUED_STUDY };
  let gets = 0;
  const json = (route: Route, body: unknown, status = 200) => route.fulfill({ status, contentType: "application/json", body: JSON.stringify(body) });
  await page.route("**/session-api/**", async (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname.replace("/session-api", "");
    if (path === "/studies/tags") return json(route, TAGS);
    if (path === "/admin/studies/s2" && request.method() === "GET") {
      // The worker claims it on the second poll and submits on the third.
      gets++;
      if (gets === 2) study = { ...study, draft_state: "drafting" };
      if (gets === 3) study = { ...study, ...DRAFTED, draft_state: null };
      return json(route, study);
    }
    return json(route, []);
  });

  await page.goto("/admin/science/s2");
  const banner = page.getByRole("note").filter({ hasText: "Drafting…" });
  await expect(banner).toContainText("Queued for Claude");
  await expect(page.getByLabel(/^Takeaway/)).toBeDisabled();
  await expect(page.getByRole("button", { name: /publish$/i }).first()).toBeDisabled();
  await expect(page.getByRole("button", { name: "Redraft with AI" })).toHaveCount(0);

  await page.clock.fastForward(5000);
  await expect(banner).toContainText("Claude is drafting the summary now.");
  await expect(page.getByLabel(/^Takeaway/)).toBeDisabled();

  await page.clock.fastForward(5000);
  await expect(banner).toHaveCount(0);
  await expect(page.getByLabel(/^Takeaway/)).toBeEnabled();
  await expect(page.getByLabel(/^Takeaway/)).toHaveValue(DRAFTED.takeaway);
  await expect(page.getByText("AI drafted, needs review.")).toBeVisible();
  await expect(page.getByRole("button", { name: /publish$/i }).first()).toBeEnabled();
  expect(gets).toBe(3);

  // Polling stops once the draft is in.
  await page.clock.fastForward(15000);
  expect(gets).toBe(3);
});

test("a failed draft shows its error, stays editable and retries", async ({ page }) => {
  let study = { ...QUEUED_STUDY, draft_state: "failed" as string | null, draft_error: "gave up after 3 attempts" as string | null };
  const calls: string[] = [];
  const json = (route: Route, body: unknown, status = 200) => route.fulfill({ status, contentType: "application/json", body: JSON.stringify(body) });
  await page.route("**/session-api/**", async (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname.replace("/session-api", "");
    calls.push(`${request.method()} ${path}`);
    if (path === "/studies/tags") return json(route, TAGS);
    if (path === "/admin/studies/s2" && request.method() === "GET") return json(route, study);
    if (path === "/admin/studies/s2/publish") return route.fulfill({ status: 409, body: "the study is still being drafted\n" });
    if (path === "/admin/studies/s2/redraft") {
      study = { ...study, draft_state: "queued", draft_error: null };
      return json(route, study, 202);
    }
    return json(route, []);
  });

  await page.goto("/admin/science/s2");
  const failure = page.getByRole("note").filter({ hasText: "Drafting failed" });
  await expect(failure).toContainText("gave up after 3 attempts");
  await expect(page.getByRole("button", { name: "Redraft with AI" })).toHaveCount(0);
  await expect(page.getByLabel(/^Takeaway/)).toBeEnabled();

  // Written by hand, it can be published; a race with a new draft reads plainly.
  await page.getByLabel(/^Takeaway/).fill("Hand-written takeaway.");
  await page.getByLabel(/^Details/).fill("Hand-written details.");
  await page.getByLabel(/^Study type/).selectOption("rct");
  await page.getByLabel("hypertrophy").check();
  await page.getByRole("button", { name: "Save and publish" }).click();
  await expect(page.getByRole("alert")).toContainText("This study is still being drafted.");

  await failure.getByRole("button", { name: "Retry" }).click();
  await page.getByRole("alertdialog", { name: "Confirm action" }).getByRole("button", { name: "Retry" }).click();
  await expect(page.getByRole("note").filter({ hasText: "Drafting…" })).toContainText("Queued for Claude");
  await expect(failure).toHaveCount(0);
  await expect(page.getByLabel(/^Takeaway/)).toBeDisabled();
  expect(calls).toContain("POST /admin/studies/s2/redraft");
});

test("the studies list badges queued, drafting and failed drafts", async ({ page }) => {
  const rows = [
    { ...QUEUED_STUDY, id: "q1", title: "Paper A", draft_state: "queued" },
    { ...QUEUED_STUDY, id: "q2", title: "Paper B", draft_state: "drafting" },
    { ...QUEUED_STUDY, id: "q3", title: "Paper C", draft_state: "failed", draft_error: "paper has no abstract" },
    { ...QUEUED_STUDY, ...DRAFTED, id: "q4", title: "Paper D", draft_state: null },
  ];
  await page.route("**/session-api/**", async (route) => {
    const path = new URL(route.request().url()).pathname.replace("/session-api", "");
    const body = path === "/admin/studies" ? { studies: rows, next_cursor: null } : [];
    return route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify(body) });
  });

  await page.goto("/admin/science/studies");
  await expect(page.getByRole("row").filter({ hasText: "Paper A" })).toContainText("queued");
  await expect(page.getByRole("row").filter({ hasText: "Paper B" })).toContainText("drafting");
  await expect(page.getByRole("row").filter({ hasText: "Paper C" })).toContainText("draft failed");
  const drafted = page.getByRole("row").filter({ hasText: "Paper D" });
  await expect(drafted).toContainText("draft");
  await expect(drafted).not.toContainText(/queued|drafting|draft failed/);
});
