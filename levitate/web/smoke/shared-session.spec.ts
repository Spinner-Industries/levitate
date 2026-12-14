import { expect, test } from "@playwright/test";
import mockAPI from "./mock-api.json";

const PUBLIC_POST_ID = mockAPI.publicPostId;
const PRIVATE_POST_ID = mockAPI.privatePostId;
const external = Boolean(process.env.PLAYWRIGHT_BASE_URL);

// ADR 060, #2566: the share-card page. Locally the API is smoke/mock-api.mjs;
// on staging the same ids are the persona posts the staging seed keeps, Pat
// Pro's with public cards on and Bea Basic's with them off.

test("/w/<id> shows the summary of a post with public cards on", async ({ page }) => {
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));

  const response = await page.goto(`/w/${PUBLIC_POST_ID}`);

  expect(response?.status()).toBe(200);
  await expect(page.getByRole("heading", { name: "Pat Pro trained with Levitate" })).toBeVisible();
  await expect(page.getByTestId("session-workout")).toHaveText("Free Form");
  await expect(page.getByTestId("session-duration")).toHaveText("45 min");
  await expect(page.getByTestId("session-volume")).toHaveText("2,250 lb");
  // Pat Pro's staging post was trained alone; the local mock's has partners (ADR 063).
  if (external) {
    await expect(page.getByTestId("session-trained-with")).toHaveCount(0);
  } else {
    await expect(page.getByTestId("session-trained-with")).toHaveText("Trained with Fran Free and Bea Basic");
  }
  await expect(page.getByRole("link", { name: "Open in Levitate" })).toHaveAttribute("href", `/w/${PUBLIC_POST_ID}`);
  await expect(page.locator('meta[name="robots"]')).toHaveAttribute("content", /noindex/);
  expect(errors).toEqual([]);
});

test("/w/<id> shows only the download block when public cards are off", async ({ page }) => {
  const response = await page.goto(`/w/${PRIVATE_POST_ID}`);

  expect(response?.status()).toBe(200);
  await expect(page.getByRole("heading", { name: "Train with Levitate" })).toBeVisible();
  await expect(page.getByTestId("session-summary")).toHaveCount(0);
  await expect(page.getByText("Pat Pro")).toHaveCount(0);
  await expect(page.getByText("Bea Basic")).toHaveCount(0);
  await expect(page.getByRole("link", { name: "Open in Levitate" })).toHaveAttribute("href", `/w/${PRIVATE_POST_ID}`);
  await expect(page.locator('meta[name="robots"]')).toHaveAttribute("content", /noindex/);
});

test("/w/<id> is a 404 for something that cannot be a post id", async ({ page }) => {
  const response = await page.goto("/w/not-a-post");
  expect(response?.status()).toBe(404);
});
