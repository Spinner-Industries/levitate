import { expect, test } from "@playwright/test";
import { qaLogin } from "./qa-login";

const external = Boolean(process.env.PLAYWRIGHT_BASE_URL);

// The local smoke server runs the production config (no APP_ENV), so this is
// the "not served in production" check. Staging serves the page, so skip there.
test("QA login is not served without APP_ENV=staging", async ({ page, request }) => {
  test.skip(external, "runs against the local production-config build only");
  expect((await page.goto("/qa-login"))?.status()).toBe(404);
  const post = await request.post("/api/auth/qa", { data: { secret: "anything" } });
  expect(post.status()).toBe(404);
});

test("qaLogin reaches an authenticated page on staging", async ({ page }) => {
  test.skip(!external || !process.env.QA_LOGIN_SECRET, "needs staging and QA_LOGIN_SECRET");
  await qaLogin(page);
  const profile = await page.request.get("/session-api/user-profile");
  expect(profile.status()).toBe(200);
  expect(((await profile.json()) as { email?: string }).email).toBe("qa-agent@levitate.internal");
});
