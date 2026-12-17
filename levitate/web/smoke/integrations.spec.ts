import { expect, test, type Page } from "@playwright/test";

// The Integrations page (/settings/integrations). Signed out it sends the
// visitor to sign in and back; signed in, against a stubbed
// GET /integrations, each provider's card says its state, Strava's Connect
// goes to the API's connect flow and the page reports how it went, the first
// import counts up, and Disconnect asks first.

test("signed out, /settings/integrations sends the visitor to sign in and back", async ({ page }) => {
  await page.goto("/settings/integrations");
  await expect(page).toHaveURL(/\/sign-in\?next=%2Fsettings%2Fintegrations$/);
});

const strava = {
  provider: "strava", name: "Strava", available: true, connected: true, status: "needs_reconnect",
  account_name: "Weekend Rider", last_sync_at: "2026-12-17T08:05:00Z", last_error: "Strava refused the refresh token; connect again.",
  importing: false, imported_count: 0,
};
const google = {
  provider: "google_calendar", name: "Google Calendar", available: false, connected: false, status: null,
  account_name: null, last_sync_at: null, last_error: null, importing: false, imported_count: 0,
};
const stravaNotConnected = { ...strava, connected: false, status: null, account_name: null, last_sync_at: null, last_error: null };

async function open(page: Page, providers: () => unknown[], query = "") {
  await page.context().addCookies([{ name: "levitate_session", value: "stub-token", url: "http://127.0.0.1:3000" }]);
  await page.route("**/session-api/integrations", (route) =>
    route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify(providers()) }));
  await page.goto(`/settings/integrations${query}`);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Integrations");
}

test("each provider's card says its state", async ({ page }) => {
  test.skip(Boolean(process.env.PLAYWRIGHT_BASE_URL), "needs the stubbed API");
  await open(page, () => [strava, google, { ...strava, provider: "other", name: "Other", status: "connected", account_name: null, last_sync_at: null }]);

  const card = page.getByRole("region", { name: "Strava" });
  await expect(card.getByText("Needs reconnecting")).toBeVisible();
  await expect(card.getByText("Strava refused the refresh token; connect again.")).toBeVisible();
  await expect(card.getByText(/^Last synced 17 Dec 2026/)).toBeVisible();
  await expect(card.getByRole("link", { name: "Connect with Strava" })).toBeVisible();
  await expect(page.getByRole("region", { name: "Google Calendar" }).getByText("Not set up here")).toBeVisible();
  await expect(page.getByRole("region", { name: "Google Calendar" }).getByRole("button")).toHaveCount(0);
  await expect(page.getByRole("region", { name: "Other" }).getByText("Never synced")).toBeVisible();
});

test("an available provider without a connect flow offers a disabled Connect", async ({ page }) => {
  test.skip(Boolean(process.env.PLAYWRIGHT_BASE_URL), "needs the stubbed API");
  await open(page, () => [{ ...google, available: true }]);
  const card = page.getByRole("region", { name: "Google Calendar" });
  await expect(card.getByText("Not connected")).toBeVisible();
  await expect(card.getByRole("button", { name: "Connect" })).toBeDisabled();
});

test("Strava's Connect goes to the API's connect, with private activities when asked", async ({ page }) => {
  test.skip(Boolean(process.env.PLAYWRIGHT_BASE_URL), "needs the stubbed API");
  await open(page, () => [stravaNotConnected, google]);
  const card = page.getByRole("region", { name: "Strava" });
  await expect(card.getByText("Not connected")).toBeVisible();
  const connect = card.getByRole("link", { name: "Connect with Strava" });
  await expect(connect).toHaveAttribute("href", "/session-api/integrations/strava/connect");
  await card.getByLabel("Include activities I keep private on Strava").check();
  await expect(connect).toHaveAttribute("href", "/session-api/integrations/strava/connect?include_private=true");
  await expect(card.getByRole("img", { name: "Powered by Strava" })).toBeVisible();
});

test("back from Strava, the page says who was connected", async ({ page }) => {
  test.skip(Boolean(process.env.PLAYWRIGHT_BASE_URL), "needs the stubbed API");
  await open(page, () => [{ ...strava, status: "connected", last_error: null }, google], "?provider=strava&result=connected");
  await expect(page.getByRole("status")).toHaveText("Connected Strava as Weekend Rider.");
  await expect(page).toHaveURL(/\/settings\/integrations$/);
});

test("back from Strava without consent, the page says why nothing connected", async ({ page }) => {
  test.skip(Boolean(process.env.PLAYWRIGHT_BASE_URL), "needs the stubbed API");
  await open(page, () => [stravaNotConnected, google], "?provider=strava&result=denied");
  await expect(page.getByRole("status")).toHaveText("Strava was not connected: you did not allow Levitate access.");
  await expect(page.getByRole("region", { name: "Strava" }).getByText("Not connected")).toBeVisible();
});

test("while the first import runs the card counts it", async ({ page }) => {
  test.skip(Boolean(process.env.PLAYWRIGHT_BASE_URL), "needs the stubbed API");
  let reads = 0;
  await open(page, () => {
    reads += 1;
    return reads === 1
      ? [{ ...strava, status: "connected", last_error: null, last_sync_at: null, importing: true, imported_count: 3 }, google]
      : [{ ...strava, status: "connected", last_error: null, importing: false, imported_count: 7 }, google];
  });
  const card = page.getByRole("region", { name: "Strava" });
  await expect(card.getByText("Importing your last 90 days from Strava… 3 activities so far.")).toBeVisible();
  await expect(card.getByText(/^Importing/)).toHaveCount(0, { timeout: 10_000 });
  await expect(card.getByText(/^Last synced 17 Dec 2026/)).toBeVisible();
});

test("Disconnect asks first, then removes the connection", async ({ page }) => {
  test.skip(Boolean(process.env.PLAYWRIGHT_BASE_URL), "needs the stubbed API");
  let connected = true;
  const deletes: string[] = [];
  await page.route("**/session-api/integrations/*", async (route) => {
    deletes.push(`${route.request().method()} ${new URL(route.request().url()).pathname}`);
    connected = false;
    await route.fulfill({ status: 204 });
  });
  await open(page, () => [connected ? { ...strava, status: "connected" } : { ...strava, connected: false, status: null, account_name: null }]);

  const card = page.getByRole("region", { name: "Strava" });
  await expect(card.getByText("Connected as Weekend Rider")).toBeVisible();
  await card.getByRole("button", { name: "Disconnect…" }).click();
  await card.getByRole("group", { name: "Disconnect Strava?" }).getByRole("button", { name: "Cancel" }).click();
  expect(deletes).toEqual([]);

  await card.getByRole("button", { name: "Disconnect…" }).click();
  await card.getByRole("group", { name: "Disconnect Strava?" }).getByRole("button", { name: "Disconnect" }).click();
  await expect.poll(() => deletes).toEqual(["DELETE /session-api/integrations/strava"]);
  await expect(page.getByRole("status")).toHaveText("Disconnected Strava.");
  await expect(card.getByText("Not connected")).toBeVisible();
});
