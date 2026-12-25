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
  await card.getByRole("group", { name: "Disconnect Strava?" }).getByRole("button", { name: "Disconnect, keep activities" }).click();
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
    route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify([{ ...google, available: true, connected: true, status: "connected", account_name: "athlete@example.com" }]) }));
  await page.goto("/settings/integrations/google-calendar/callback?state=s.sig&code=4%2F0abc&scope=email");
  // Back on Integrations with the connect flows' result marker, which the page words and drops.
  await expect(page.getByRole("status")).toHaveText("Connected Google Calendar as athlete@example.com.");
  await expect(page).toHaveURL(/\/settings\/integrations$/);
  expect(callbacks).toEqual(["?code=4%2F0abc&state=s.sig"]);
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

const wahoo = {
  provider: "wahoo", name: "Wahoo", available: true, connected: false, status: null, account_name: null,
  last_sync_at: null, last_error: null, importing: false, imported_count: 0,
};

test("Wahoo's card: Connect goes to the API's connect, and back the page says who was connected", async ({ page }) => {
  test.skip(Boolean(process.env.PLAYWRIGHT_BASE_URL), "needs the stubbed API");
  await open(page, () => [wahoo]);
  const card = page.getByRole("region", { name: "Wahoo" });
  await expect(card.getByText("Not connected")).toBeVisible();
  await expect(card.getByRole("link", { name: "Connect Wahoo" })).toHaveAttribute("href", "/session-api/integrations/wahoo/connect");
  await expect(card.getByRole("button", { name: "Disconnect…" })).toHaveCount(0);

  await open(page, () => [{ ...wahoo, connected: true, status: "connected", account_name: "Indoor Rider", last_sync_at: "2026-12-17T08:05:00Z" }],
    "?provider=wahoo&result=connected");
  await expect(page.getByRole("status")).toHaveText("Connected Wahoo as Indoor Rider.");
  await expect(card.getByText("Connected as Indoor Rider")).toBeVisible();
  await expect(card.getByText(/^Last synced 17 Dec 2026/)).toBeVisible();
  await expect(card.getByRole("link", { name: /Connect Wahoo/ })).toHaveCount(0);
});

test("Wahoo's card when its access stopped working says why and offers Reconnect", async ({ page }) => {
  test.skip(Boolean(process.env.PLAYWRIGHT_BASE_URL), "needs the stubbed API");
  await open(page, () => [{
    ...wahoo, connected: true, status: "needs_reconnect", account_name: "Indoor Rider", last_sync_at: "2026-12-17T08:05:00Z",
    last_error: "Wahoo no longer accepts Levitate's access. Connect Wahoo again.",
  }]);
  const card = page.getByRole("region", { name: "Wahoo" });
  await expect(card.getByText("Needs reconnecting")).toBeVisible();
  await expect(card.getByText("Wahoo no longer accepts Levitate's access. Connect Wahoo again.")).toBeVisible();
  await expect(card.getByRole("link", { name: "Reconnect Wahoo" })).toHaveAttribute("href", "/session-api/integrations/wahoo/connect");
  await expect(card.getByRole("button", { name: "Disconnect…" })).toBeVisible();
});

test("Wahoo's first import counts up on its card", async ({ page }) => {
  test.skip(Boolean(process.env.PLAYWRIGHT_BASE_URL), "needs the stubbed API");
  await open(page, () => [{ ...wahoo, connected: true, status: "connected", account_name: "Indoor Rider", importing: true, imported_count: 2 }]);
  await expect(page.getByRole("region", { name: "Wahoo" }).getByText("Importing your last 90 days from Wahoo… 2 activities so far.")).toBeVisible();
});

test("disconnecting Wahoo can also delete the activities imported from it", async ({ page }) => {
  test.skip(Boolean(process.env.PLAYWRIGHT_BASE_URL), "needs the stubbed API");
  let connected = true;
  const deletes: string[] = [];
  await page.route("**/session-api/integrations/wahoo**", async (route) => {
    const url = new URL(route.request().url());
    deletes.push(`${route.request().method()} ${url.pathname}${url.search}`);
    connected = false;
    await route.fulfill({ status: 204 });
  });
  await open(page, () => [connected ? { ...wahoo, connected: true, status: "connected", account_name: "Indoor Rider" } : wahoo]);

  const card = page.getByRole("region", { name: "Wahoo" });
  await card.getByRole("button", { name: "Disconnect…" }).click();
  const ask = card.getByRole("group", { name: "Disconnect Wahoo?" });
  await expect(ask.getByText(/Keep the activities already imported from Wahoo, or delete them too\?/)).toBeVisible();
  await expect(ask.getByRole("button", { name: "Disconnect, keep activities" })).toBeVisible();
  await ask.getByRole("button", { name: "Disconnect and delete imported activities" }).click();
  await expect.poll(() => deletes).toEqual(["DELETE /session-api/integrations/wahoo?delete_activities=true"]);
  await expect(page.getByRole("status")).toHaveText("Disconnected Wahoo and deleted the activities it imported.");
  await expect(card.getByText("Not connected")).toBeVisible();
});

const appleHealth = {
  provider: "apple_health", kind: "device", name: "Apple Health", available: true, connected: false, status: null,
  account_name: null, last_sync_at: null, last_error: null, importing: false, imported_count: 0,
};

test("Apple Health, never synced, says to set it up in the iPhone app", async ({ page }) => {
  test.skip(Boolean(process.env.PLAYWRIGHT_BASE_URL), "needs the stubbed API");
  await open(page, () => [strava, google, appleHealth]);
  const card = page.getByRole("region", { name: "Apple Health" });
  await expect(card.locator("[data-integration-state]")).toHaveText("Set up in the Levitate iPhone app");
  await expect(card.getByText(/open Profile → Settings → Integrations and connect Apple Health/)).toBeVisible();
  await expect(card.getByText(/synced/)).toHaveCount(0);
  await expect(card.getByRole("button")).toHaveCount(0);
  await expect(card.getByRole("link")).toHaveCount(0);
});

test("Apple Health, synced from the app, shows when and disconnects, asking about its activities", async ({ page }) => {
  test.skip(Boolean(process.env.PLAYWRIGHT_BASE_URL), "needs the stubbed API");
  let connected = true;
  const deletes: string[] = [];
  await page.route("**/session-api/integrations/apple_health**", async (route) => {
    const url = new URL(route.request().url());
    deletes.push(`${route.request().method()} ${url.pathname}${url.search}`);
    connected = false;
    await route.fulfill({ status: 204 });
  });
  const synced = { ...appleHealth, connected: true, status: "connected", last_sync_at: "2026-12-17T08:05:00Z", imported_count: 4 };
  await open(page, () => [connected ? synced : appleHealth]);

  const card = page.getByRole("region", { name: "Apple Health" });
  await expect(card.locator("[data-integration-state]")).toHaveText("Connected");
  await expect(card.getByText(/^Last synced 17 Dec 2026/)).toBeVisible();
  await expect(card.getByText(/connect Apple Health/)).toHaveCount(0);

  // Disconnecting: it asks first, and Cancel sends nothing.
  await card.getByRole("button", { name: "Disconnect…" }).click();
  const ask = card.getByRole("group", { name: "Disconnect Apple Health?" });
  await expect(ask.getByText(/Also delete the activities it imported\?/)).toBeVisible();
  await expect(ask.getByRole("button", { name: "Disconnect, keep the activities" })).toBeVisible();
  await ask.getByRole("button", { name: "Cancel" }).click();
  expect(deletes).toEqual([]);

  await card.getByRole("button", { name: "Disconnect…" }).click();
  await card.getByRole("group", { name: "Disconnect Apple Health?" }).getByRole("button", { name: "Disconnect and delete the activities" }).click();
  await expect.poll(() => deletes).toEqual(["DELETE /session-api/integrations/apple_health?delete_activities=true"]);
  await expect(page.getByRole("status")).toHaveText("Disconnected Apple Health and deleted the activities it imported.");
  await expect(card.locator("[data-integration-state]")).toHaveText("Set up in the Levitate iPhone app");
});

const tickPreview = {
  dry_run: true, from: "2026-10-04", to: "2026-10-11", days_created: 2, days_updated: 0, days_unchanged: 0, climbs_added: 3,
  days: [
    { activity_id: null, external_id: "2026-10-04|Colorado", name: "Climbing: Flatirons", local_date: "2026-10-04", created: true, climbs: [{ row: 4, route_name: "The Maiden" }] },
    { activity_id: null, external_id: "2026-10-10|Nevada", name: "Climbing: Red Rock", local_date: "2026-10-10", created: true, climbs: [{ row: 2, route_name: "Potato Chip" }, { row: 3, route_name: "Sunny and Steep" }] },
  ],
  skipped: [{ row: 5, reason: 'date "10/32/2026" is not a date (YYYY-MM-DD)' }],
};
const tickCSV = { name: "ticks.csv", mimeType: "text/csv", buffer: Buffer.from("Date,Route,Rating\n2026-10-10,Potato Chip,V4\n") };

test("Mountain Project previews a tick export, then imports it", async ({ page }) => {
  test.skip(Boolean(process.env.PLAYWRIGHT_BASE_URL), "needs the stubbed API");
  const imports: string[] = [];
  let imported = false;
  await page.route("**/session-api/activities/import/mountain-project**", async (route) => {
    const req = route.request();
    const dryRun = new URL(req.url()).searchParams.get("dry_run") === "true";
    imports.push(`${req.method()} ${dryRun ? "dry run" : "import"} ${(req.headers()["content-type"] ?? "").split(";")[0]}`);
    const body = dryRun
      ? imported ? { ...tickPreview, days_created: 0, days_unchanged: 2, climbs_added: 0, days: [] } : tickPreview
      : imported ? { ...tickPreview, dry_run: false, days_created: 0, days_unchanged: 2, climbs_added: 0, days: [] } : { ...tickPreview, dry_run: false };
    if (!dryRun) imported = true;
    await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify(body) });
  });
  await open(page, () => [google]);

  const card = page.getByRole("region", { name: "Mountain Project" });
  await expect(card.getByText("Open Ticks and choose Export CSV.")).toBeVisible();
  await expect(card.getByText(/import a newer export whenever you like/)).toBeVisible();
  await card.getByLabel("Tick export (CSV)").setInputFiles(tickCSV);

  const preview = card.getByRole("region", { name: "Import preview" });
  await expect(preview.locator("[data-import-summary]")).toHaveText("3 climbs on 2 new days, from 4 Oct 2026 to 11 Oct 2026.");
  await expect(preview.getByText("Sat 10 Oct 2026 · Climbing: Red Rock")).toBeVisible();
  await expect(preview.getByText("Potato Chip, Sunny and Steep")).toBeVisible();
  await expect(preview.getByText('Row 5: date "10/32/2026" is not a date (YYYY-MM-DD)')).toBeVisible();
  expect(imports).toEqual(["POST dry run multipart/form-data"]);

  await preview.getByRole("button", { name: "Import" }).click();
  const done = card.getByRole("region", { name: "Import result" });
  await expect(done.locator("[data-import-summary]")).toHaveText("Imported 3 climbs on 2 new days, from 4 Oct 2026 to 11 Oct 2026.");
  await expect(done.getByRole("link", { name: "See your climbing days on the week planner" })).toHaveAttribute("href", "/plan/week?week=2026-10-05");
  expect(imports).toEqual(["POST dry run multipart/form-data", "POST import multipart/form-data"]);

  // The same file again: nothing new.
  await card.getByLabel("Tick export (CSV)").setInputFiles(tickCSV);
  await expect(card.getByRole("region", { name: "Import preview" }).locator("[data-import-summary]"))
    .toHaveText("Nothing new to add: all 2 days in this file are already imported.");
  await card.getByRole("button", { name: "Import" }).click();
  await expect(card.getByRole("region", { name: "Import result" }).locator("[data-import-summary]"))
    .toHaveText("Nothing new was added: all 2 days in this file are already imported.");
});

test("Mountain Project shows why a file is refused", async ({ page }) => {
  test.skip(Boolean(process.env.PLAYWRIGHT_BASE_URL), "needs the stubbed API");
  await page.route("**/session-api/activities/import/mountain-project**", (route) =>
    route.fulfill({ status: 400, contentType: "text/plain", body: "not a Mountain Project tick export: expected a CSV file whose header row has Date, Route and Rating columns\n" }));
  await open(page, () => [google]);

  const card = page.getByRole("region", { name: "Mountain Project" });
  await card.getByLabel("Tick export (CSV)").setInputFiles({ name: "rides.csv", mimeType: "text/csv", buffer: Buffer.from("Activity ID,Activity Date\n1,2026-10-04\n") });
  await expect(card.getByRole("alert")).toHaveText(/^not a Mountain Project tick export: expected a CSV file whose header row has Date, Route and Rating columns$/);
  await expect(card.getByRole("button", { name: "Import" })).toHaveCount(0);
});
