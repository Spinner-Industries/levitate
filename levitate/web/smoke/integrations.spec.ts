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

test("Google Calendar connects with Google's button, and its card explains both ways", async ({ page }) => {
  test.skip(Boolean(process.env.PLAYWRIGHT_BASE_URL), "needs the stubbed API");
  const consent = "http://127.0.0.1:3000/google-consent-stub";
  await page.route("**/session-api/integrations/google-calendar/connect", (route) =>
    route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ url: consent }) }));
  await page.route(consent, (route) => route.fulfill({ status: 200, contentType: "text/html", body: "<h1>Google consent</h1>" }));
  await open(page, () => [{ ...google, available: true }]);

  const card = page.getByRole("region", { name: "Google Calendar" });
  await expect(card.getByText("Not connected")).toBeVisible();
  await expect(card.getByText(/deleting the event unschedules it/)).toBeVisible();
  const connect = card.getByRole("button", { name: "Connect Google Calendar" });
  await expect(connect).toHaveText("Continue with Google");
  await connect.click();
  await expect(page).toHaveURL(consent);
});

test("a connected Google Calendar names the account and the Levitate calendar, and Disconnect asks about the calendar", async ({ page }) => {
  test.skip(Boolean(process.env.PLAYWRIGHT_BASE_URL), "needs the stubbed API");
  let connected = true;
  const deletes: string[] = [];
  await page.route("**/session-api/integrations/google_calendar**", async (route) => {
    const url = new URL(route.request().url());
    deletes.push(`${route.request().method()} ${url.pathname}${url.search}`);
    connected = false;
    await route.fulfill({ status: 204 });
  });
  const on = { ...google, available: true, connected: true, status: "connected", account_name: "athlete@example.com", last_sync_at: "2026-12-17T08:05:00Z" };
  await open(page, () => [connected ? on : { ...google, available: true }]);

  const card = page.getByRole("region", { name: "Google Calendar" });
  await expect(card.getByText("Connected as athlete@example.com")).toBeVisible();
  await expect(card.getByText(/calendar named Levitate/)).toBeVisible();
  await expect(card.getByText(/^Last synced 17 Dec 2026/)).toBeVisible();
  await card.getByRole("button", { name: "Disconnect…" }).click();
  const ask = card.getByRole("group", { name: "Disconnect Google Calendar?" });
  await expect(ask.getByText(/Also delete the Levitate calendar/)).toBeVisible();
  await ask.getByRole("button", { name: "Disconnect and delete the calendar" }).click();
  await expect.poll(() => deletes).toEqual(["DELETE /session-api/integrations/google_calendar?delete_calendar=true"]);
  await expect(page.getByRole("status")).toHaveText("Disconnected Google Calendar and deleted the Levitate calendar.");
});

test("Google's redirect page finishes the connect when signed in", async ({ page }) => {
  test.skip(Boolean(process.env.PLAYWRIGHT_BASE_URL), "needs the stubbed API");
  const callbacks: string[] = [];
  await page.context().addCookies([{ name: "levitate_session", value: "stub-token", url: "http://127.0.0.1:3000" }]);
  await page.route("**/session-api/integrations/google-calendar/callback**", (route) => {
    callbacks.push(new URL(route.request().url()).search);
    return route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ ...google, available: true, connected: true, status: "connected" }) });
  });
  await page.route("**/session-api/integrations", (route) =>
    route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify([{ ...google, available: true, connected: true, status: "connected" }]) }));
  await page.goto("/settings/integrations/google-calendar/callback?state=s.sig&code=4%2F0abc&scope=email");
  await expect(page).toHaveURL(/\/settings\/integrations\?connected=google_calendar$/);
  expect(callbacks).toEqual(["?code=4%2F0abc&state=s.sig"]);
  await expect(page.getByRole("status")).toHaveText("Google Calendar connected.");
});

test("Google's redirect page says why a connect failed", async ({ page }) => {
  test.skip(Boolean(process.env.PLAYWRIGHT_BASE_URL), "needs the stubbed API");
  await page.context().addCookies([{ name: "levitate_session", value: "stub-token", url: "http://127.0.0.1:3000" }]);
  await page.route("**/session-api/integrations/google-calendar/callback**", (route) =>
    route.fulfill({ status: 400, contentType: "text/plain", body: "Google Calendar access was not granted" }));
  await page.goto("/settings/integrations/google-calendar/callback?state=s.sig&error=access_denied");
  await expect(page.getByRole("alert")).toHaveText("Google Calendar access was not granted");
  await expect(page.getByRole("link", { name: "Back to Integrations" })).toBeVisible();
});
