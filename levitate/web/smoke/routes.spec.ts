import { expect, test } from "@playwright/test";

const external = Boolean(process.env.PLAYWRIGHT_BASE_URL);

const routes = ["/", "/exercises", "/science", "/admin/exercises", "/admin/users", "/admin/bug-reports", "/settings/integrations"];

// Against a live base URL the run is signed out, so these routes' session-api
// calls 401 by design; each must render its sign-in state rather than an error.
const signedOut: Record<string, string> = {
  "/exercises": "Sign in to browse catalog exercises.",
  "/science": "Sign in to browse the Science library.",
  "/admin/exercises": "Sign in to manage exercises.",
  "/admin/users": "Sign in to manage users.",
  "/admin/bug-reports": "Sign in to review bug reports.",
};

// Chromium logs every 4xx resource as a console error; a signed-out 401 is expected.
const unauthorized = /^Failed to load resource: the server responded with a status of 401\b/;

// Most list endpoints return a bare array; the admin user list, the bug-report
// queue and the Science library are paged.
function mockBody(url: string): string {
  if (new URL(url).pathname === "/session-api/admin/users") return '{"users":[],"total":0}';
  if (new URL(url).pathname === "/session-api/admin/bug-reports") return '{"bug_reports":[],"total":0}';
  if (new URL(url).pathname === "/session-api/studies") return '{"studies":[],"next_cursor":null}';
  return "[]";
}

for (const route of routes) {
  test(`${route} loads without browser errors`, async ({ page }) => {
    const errors: string[] = [];
    page.on("pageerror", (error) => errors.push(`page: ${error.message}`));
    page.on("console", (message) => {
      if (message.type() !== "error") return;
      if (external && unauthorized.test(message.text())) return;
      errors.push(`console: ${message.text()}`);
    });
    page.on("response", (response) => {
      if (response.status() >= 500) errors.push(`response: ${response.status()} ${response.url()}`);
    });

    if (!external) {
      await page.route("**/session-api/**", (request) =>
        request.fulfill({ status: 200, contentType: "application/json", body: mockBody(request.request().url()) }),
      );
    }

    const response = await page.goto(route, { waitUntil: "networkidle" });

    expect(response?.status()).toBe(200);
    if (external && signedOut[route]) await expect(page.getByText(signedOut[route])).toBeVisible();
    expect(errors).toEqual([]);
  });
}

// Next.js prefetches every <Link> in view. When a prefetch comes back 404, the
// router's `!res.ok` branch drops the response without reading or cancelling
// its body, so Chromium never finishes the request and "/" never reaches
// networkidle. A dead link on "/" therefore hangs the test above.
test("/ links only to routes that exist", async ({ page }) => {
  await page.goto("/", { waitUntil: "load" });
  const hrefs = await page.locator('a[href^="/"]').evaluateAll((links) => links.map((link) => link.getAttribute("href")));

  expect(hrefs.length).toBeGreaterThan(0);
  for (const href of new Set(hrefs)) {
    const response = await page.request.get(href!);
    expect(response.status(), href!).toBeLessThan(400);
  }
});
