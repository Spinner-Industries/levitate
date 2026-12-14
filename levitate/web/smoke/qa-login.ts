import { expect, type Page } from "@playwright/test";

/**
 * Signs `page` in as the staging QA user through /qa-login and waits until the
 * app has a session — for any smoke test that needs an authenticated page. (The
 * QA agent sets the same session cookie directly; see agents/qa-agent.)
 *
 * The secret defaults to QA_LOGIN_SECRET. It is typed into a password field and
 * never placed in a URL, so it stays out of traces' navigation history.
 */
export async function qaLogin(page: Page, secret = process.env.QA_LOGIN_SECRET ?? ""): Promise<void> {
  if (!secret) throw new Error("qaLogin: QA_LOGIN_SECRET is not set");
  await page.goto("/qa-login");
  await page.getByLabel("QA secret").fill(secret);
  await page.getByRole("button", { name: "Sign in" }).click();
  await page.waitForURL((url) => url.pathname === "/");
  const cookies = await page.context().cookies();
  expect(cookies.some((c) => c.name === "levitate_session" && c.value !== "")).toBe(true);
}
