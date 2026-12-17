import { expect, test, type Page } from "@playwright/test";

// The Integrations page (/settings/integrations). Signed out it sends the
// visitor to sign in and back; signed in, against a stubbed
// GET /integrations, each provider's card says its state, and Disconnect
// asks first.

test("signed out, /settings/integrations sends the visitor to sign in and back", async ({ page }) => {
  await page.goto("/settings/integrations");
  await expect(page).toHaveURL(/\/sign-in\?next=%2Fsettings%2Fintegrations$/);
});

const strava = {
  provider: "strava", name: "Strava", available: true, connected: true, status: "needs_reconnect",
  account_name: "Weekend Rider", last_sync_at: "2026-12-17T08:05:00Z", last_error: "Strava refused the refresh token; connect again.",
};
const google = {
  provider: "google_calendar", name: "Google Calendar", available: false, connected: false, status: null,
  account_name: null, last_sync_at: null, last_error: null,
};

async function open(page: Page, providers: () => unknown[]) {
  await page.context().addCookies([{ name: "levitate_session", value: "stub-token", url: "http://127.0.0.1:3000" }]);
  await page.route("**/session-api/integrations", (route) =>
    route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify(providers()) }));
  await page.goto("/settings/integrations");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Integrations");
}

test("each provider's card says its state", async ({ page }) => {
  test.skip(Boolean(process.env.PLAYWRIGHT_BASE_URL), "needs the stubbed API");
  await open(page, () => [strava, google, { ...strava, provider: "other", name: "Other", status: "connected", account_name: null, last_sync_at: null }]);

  const card = page.getByRole("region", { name: "Strava" });
  await expect(card.getByText("Needs reconnecting")).toBeVisible();
  await expect(card.getByText("Strava refused the refresh token; connect again.")).toBeVisible();
  await expect(card.getByText(/^Last synced 17 Dec 2026/)).toBeVisible();
  await expect(card.getByRole("button", { name: "Reconnect" })).toBeDisabled();
  await expect(page.getByRole("region", { name: "Google Calendar" }).getByText("Not available here")).toBeVisible();
  await expect(page.getByRole("region", { name: "Google Calendar" }).getByRole("button")).toHaveCount(0);
  await expect(page.getByRole("region", { name: "Other" }).getByText("Never synced")).toBeVisible();
});

test("an available provider not connected offers a disabled Connect", async ({ page }) => {
  test.skip(Boolean(process.env.PLAYWRIGHT_BASE_URL), "needs the stubbed API");
  await open(page, () => [{ ...google, provider: "strava", name: "Strava", available: true }]);
  const card = page.getByRole("region", { name: "Strava" });
  await expect(card.getByText("Not connected")).toBeVisible();
  await expect(card.getByRole("button", { name: "Connect" })).toBeDisabled();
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
