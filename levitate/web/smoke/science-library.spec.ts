import { expect, test, type Page } from "@playwright/test";

// The public Science library (epic #1630) against a stubbed API. Staging runs
// (PLAYWRIGHT_BASE_URL) have no stub and no guaranteed published studies.
test.skip(Boolean(process.env.PLAYWRIGHT_BASE_URL), "needs the stubbed API");

const TAGS = ["hypertrophy", "strength", "protein", "older_adults"];
const base = {
  authors: ["Robinson ZP", "Pelland JC", "Zourdos MC", "Helms ER"], status: "published", ai_drafted: true,
  reviewed_by: "admin", published_at: "2026-10-01T00:00:00Z", created_at: "2026-10-01T00:00:00Z", updated_at: "2026-10-01T00:00:00Z",
  pmid: null, open_access_url: null, limitations: "Small sample of trained men; eight weeks.",
  // Never part of the API, but a leak must not render either.
  abstract: "ABSTRACT TEXT MUST NOT RENDER",
};
const STUDIES = [
  {
    ...base, id: "s-failure", doi: "10.1519/jsc.1", title: "Proximity to failure and hypertrophy in trained men",
    journal: "J Strength Cond Res", published_on: "2024-09-01", article_url: "https://doi.org/10.1519/jsc.1",
    open_access_url: "https://oa.example/failure", study_type: "rct", population: "24 resistance-trained men, 18–30",
    sample_size: 24, duration_weeks: 8, takeaway: "Training closer to failure built slightly more muscle.",
    details: "Two groups trained **four days** a week.\n\n- Group A stopped at 0–1 reps in reserve\n- Group B stopped at 4–5", tags: ["hypertrophy", "strength"],
  },
  {
    ...base, id: "s-protein", doi: "10.3390/nu2", title: "Protein distribution in older adults",
    journal: "Nutrients", published_on: "2024-06-01", article_url: "https://doi.org/10.3390/nu2", study_type: "cohort",
    population: "1,200 adults over 65", sample_size: 1200, duration_weeks: null,
    takeaway: "Older adults who spread protein across meals tended to keep more muscle.", details: "An observational study.", tags: ["protein", "older_adults"],
  },
];

async function stubAPI(page: Page) {
  await page.route("**/session-api/**", (route) => {
    const url = new URL(route.request().url());
    const path = url.pathname.replace("/session-api", "");
    const json = (body: unknown, status = 200) => route.fulfill({ status, contentType: "application/json", body: JSON.stringify(body) });
    if (path === "/studies/tags") return json(TAGS);
    if (path === "/studies") {
      const q = (url.searchParams.get("q") ?? "").toLowerCase();
      const tag = url.searchParams.get("tag") ?? "";
      const studies = STUDIES.filter((s) => (!tag || s.tags.includes(tag)) && (!q || `${s.title} ${s.takeaway} ${s.details}`.toLowerCase().includes(q)));
      return json({ studies, next_cursor: null });
    }
    const study = STUDIES.find((s) => path === `/studies/${s.id}`);
    return study ? json(study) : route.fulfill({ status: 404, body: "not found" });
  });
}

test("list, search, tag filter and detail", async ({ page }) => {
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));
  await stubAPI(page);

  await page.goto("/science");
  await expect(page.getByText("Educational summaries of published research, not medical advice.")).toBeVisible();
  const cards = page.locator('a[href^="/science/"]');
  await expect(cards).toHaveCount(2);
  await expect(cards.first()).toContainText("Training closer to failure built slightly more muscle.");
  await expect(cards.first()).toContainText("Randomised controlled trial");
  await expect(cards.first()).toContainText("J Strength Cond Res");
  await expect(cards.first()).toContainText("Studied: 24 resistance-trained men, 18–30");

  await page.getByRole("searchbox", { name: "Search studies" }).fill("protein");
  await expect(cards).toHaveCount(1);
  await expect(cards.first()).toContainText("spread protein across meals");
  await page.getByRole("searchbox", { name: "Search studies" }).fill("");
  await expect(cards).toHaveCount(2);

  await page.getByRole("button", { name: "Hypertrophy" }).click();
  await expect(page.getByRole("button", { name: "Hypertrophy" })).toHaveAttribute("aria-pressed", "true");
  await expect(cards).toHaveCount(1);
  await page.getByRole("button", { name: "Strength" }).click();
  await page.getByRole("button", { name: "Older adults" }).click();
  await expect(cards).toHaveCount(1);
  await expect(cards.first()).toContainText("Protein distribution in older adults");
  await page.getByRole("searchbox", { name: "Search studies" }).fill("deadlift");
  await expect(page.getByText("No studies match.")).toBeVisible();
  await page.getByRole("searchbox", { name: "Search studies" }).fill("");
  await page.getByRole("button", { name: "All topics" }).click();

  await page.getByText("How strong is each kind of study?").click();
  await expect(page.getByText("Meta-analyses and systematic reviews pool many studies")).toBeVisible();

  await cards.filter({ hasText: "closer to failure" }).click();
  await expect(page).toHaveURL(/\/science\/s-failure$/);
  // The takeaway reads as the page heading, so it is the h1; the paper title is its subtitle.
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Training closer to failure built slightly more muscle.");
  await expect(page.getByText("Proximity to failure and hypertrophy in trained men")).toBeVisible();
  const headings = await page.locator("article :is(h1, h2, h3, h4, h5, h6)").evaluateAll((els) => els.map((el) => el.tagName));
  expect(headings).toEqual(["H1", "H2", "H2", "H2"]);
  const glance = page.getByRole("region", { name: "At a glance" });
  for (const fact of ["Randomised controlled trial", "24 resistance-trained men, 18–30", "24", "8 weeks"]) await expect(glance).toContainText(fact);
  await expect(page.locator("strong", { hasText: "four days" })).toBeVisible();
  await expect(page.getByRole("listitem").filter({ hasText: "Group A stopped at 0–1 reps in reserve" })).toBeVisible();
  await expect(page.getByRole("region", { name: "Limitations" })).toContainText("Small sample");
  await expect(page.getByRole("list", { name: "Topics" })).toContainText("Hypertrophy");
  await expect(page.getByText("Robinson ZP, Pelland JC, Zourdos MC et al.")).toBeVisible();
  await expect(page.getByText("Educational summaries of published research, not medical advice.")).toBeVisible();

  for (const [name, href] of [["Read the paper ↗", "https://doi.org/10.1519/jsc.1"], ["Read free version ↗", "https://oa.example/failure"]]) {
    const link = page.getByRole("link", { name });
    await expect(link).toHaveAttribute("href", href);
    await expect(link).toHaveAttribute("target", "_blank");
    await expect(link).toHaveAttribute("rel", "noopener noreferrer");
  }

  await page.goto("/science/s-protein");
  await expect(page.getByRole("link", { name: "Read free version ↗" })).toHaveCount(0);
  await expect(page.getByRole("region", { name: "At a glance" })).not.toContainText("Duration");

  await page.goto("/science/s-unpublished");
  await expect(page.getByText("This study isn't available.")).toBeVisible();

  for (const path of ["/science", "/science/s-failure"]) {
    await page.goto(path);
    await expect(page.getByText("Educational summaries")).toBeVisible();
    await expect(page.locator("body")).not.toContainText("ABSTRACT TEXT MUST NOT RENDER");
  }
  expect(errors).toEqual([]);
});

test("fits a phone screen", async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 812 });
  await stubAPI(page);
  for (const path of ["/science", "/science/s-failure"]) {
    await page.goto(path);
    await expect(page.getByText("Educational summaries")).toBeVisible();
    const overflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
    expect(overflow, `${path} scrolls sideways at phone width`).toBeLessThanOrEqual(0);
  }
});

test("shows an empty state before anything is published", async ({ page }) => {
  await page.route("**/session-api/**", (route) => {
    const path = new URL(route.request().url()).pathname;
    return route.fulfill({ contentType: "application/json", body: path.endsWith("/tags") ? JSON.stringify(TAGS) : '{"studies":[],"next_cursor":null}' });
  });
  await page.goto("/science");
  await expect(page.getByText("No studies have been published yet.")).toBeVisible();
});
