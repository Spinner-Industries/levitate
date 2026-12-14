import { expect, test } from "@playwright/test";

// ADR 063, #2674: the together-session join page. It makes no API call, so
// the same assertions hold locally and on staging.

test("/t/<code> renders the code and both links, with no API call", async ({ page }) => {
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));
  const apiCalls: string[] = [];
  page.on("request", (request) => {
    if (/\/(session-api|levitate\/v1)\//.test(new URL(request.url()).pathname)) apiCalls.push(request.url());
  });

  const response = await page.goto("/t/abc123");

  expect(response?.status()).toBe(200);
  await expect(page.getByRole("heading", { name: "Work out together" })).toBeVisible();
  await expect(page.getByTestId("together-code")).toHaveText("ABC123");
  await expect(page.getByRole("link", { name: "Open in Levitate" })).toHaveAttribute("href", "/t/ABC123");
  await expect(page.getByRole("link", { name: "Download on the App Store" })).toHaveAttribute(
    "href",
    /^https:\/\/apps\.apple\.com\//,
  );
  await expect(page.locator('meta[name="robots"]')).toHaveAttribute("content", /noindex/);
  expect(apiCalls).toEqual([]);
  expect(errors).toEqual([]);
});

test("/t/<code> is a 404 for something that cannot be a code", async ({ page }) => {
  const response = await page.goto("/t/not-a-code");
  expect(response?.status()).toBe(404);
});
