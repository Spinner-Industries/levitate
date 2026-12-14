import { expect, test } from "@playwright/test";

const external = Boolean(process.env.PLAYWRIGHT_BASE_URL);

// ADR 060, #2560: the universal-link file and the invite landing page.

// The app IDs come from the deployment's APPLE_APP_IDS (#3373); the local run
// sets placeholders in playwright.config.ts.
test("apple-app-site-association is JSON listing the configured app IDs", async ({ request }) => {
  const response = await request.get("/.well-known/apple-app-site-association", { maxRedirects: 0 });

  expect(response.status()).toBe(200);
  expect(response.headers()["content-type"]).toContain("application/json");
  const aasa = JSON.parse(await response.text());
  const details = aasa.applinks.details;
  const appIDs = details.flatMap((d: { appIDs: string[] }) => d.appIDs);
  if (external) {
    expect(appIDs.length).toBeGreaterThan(0);
  } else {
    expect(appIDs).toEqual(["ABCDE12345.example.App", "ABCDE12345.example.App.staging"]);
  }
  expect(details.flatMap((d: { components: { "/": string }[] }) => d.components.map((c) => c["/"]))).toEqual(
    expect.arrayContaining(["/i/*", "/w/*", "/t/*"]),
  );
});

test("/i/<code> renders the invite with its code", async ({ page }) => {
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));

  const response = await page.goto("/i/abcd2345");

  expect(response?.status()).toBe(200);
  await expect(page.getByRole("heading", { name: "You've been invited" })).toBeVisible();
  await expect(page.getByTestId("invite-code")).toHaveText("ABCD2345");
  await expect(page.getByRole("button", { name: "Copy" })).toBeVisible();
  await expect(page.getByRole("link", { name: "Open it" })).toHaveAttribute("href", "/i/ABCD2345");
  // The App Store link comes from the API's app-config, which only the live
  // run has.
  if (external) {
    await expect(page.getByRole("link", { name: "Download on the App Store" })).toHaveAttribute(
      "href",
      /^https:\/\/apps\.apple\.com\//,
    );
  }
  await expect(page.locator('meta[name="robots"]')).toHaveAttribute("content", /noindex/);
  expect(errors).toEqual([]);
});

test("/i/<code> is a 404 for something that cannot be a code", async ({ page }) => {
  const response = await page.goto("/i/not-a-code");
  expect(response?.status()).toBe(404);
});
