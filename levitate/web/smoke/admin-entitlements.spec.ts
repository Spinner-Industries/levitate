import { expect, test, type Route } from "@playwright/test";

// The admin Entitlements panel (#2544) against a stubbed API that applies
// PUT and DELETE the way the Go handlers do: admin rows are upserted or
// removed, purchase rows are left alone, and every change is audited.
// Staging runs (PLAYWRIGHT_BASE_URL) can't be stubbed, so they skip it.
test.skip(Boolean(process.env.PLAYWRIGHT_BASE_URL), "needs the stubbed API");

type Row = { id: string; user_id: string; axis: string; tier: string; expires_at: string | null; source: string; created_at: string; updated_at: string };

const RANK: Record<string, number> = { plus: 1, limited: 1, full: 2 };

test("set and remove a tier, with no level control, as admin", async ({ page }) => {
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));

  let version = 0;
  const row = (axis: string, tier: string, source: string, expires_at: string | null = null): Row => ({
    id: `${axis}-${source}`, user_id: "u1", axis, tier, expires_at, source,
    created_at: "2026-11-01T00:00:00Z", updated_at: `2026-11-12T00:00:${String(version++).padStart(2, "0")}Z`,
  });
  let rows: Row[] = [row("features", "plus", "purchase")];
  const actions: Record<string, unknown>[] = [];
  const calls: string[] = [];

  const detail = () => {
    const effective: Row[] = [];
    for (const r of rows) {
      const i = effective.findIndex((e) => e.axis === r.axis);
      if (i < 0) effective.push(r);
      else if ((RANK[r.tier] ?? Number(r.tier)) > (RANK[effective[i].tier] ?? Number(effective[i].tier))) effective[i] = r;
    }
    return {
      id: "u1", name: "Grantee", email: "grantee@example.com", role: "user", sign_in_method: "password",
      created_at: "2026-10-01T00:00:00Z", terms_accepted_at: null, suspended_at: null, suspension_reason: null,
      is_self: false, actions: [...actions].reverse(), effective_entitlements: effective, entitlement_rows: rows,
    };
  };
  const audit = (axis: string, before: Row | undefined, after: { tier: string; expires_at: string | null } | null) => actions.push({
    id: `a${actions.length}`, actor_id: "admin", actor_email: "admin@example.com", action: "entitlement",
    details: { axis, before: before ? { tier: before.tier, expires_at: before.expires_at } : null, after },
    created_at: "2026-11-12T00:00:00Z",
  });
  const json = (route: Route, body: unknown) => route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify(body) });

  await page.route("**/session-api/**", async (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname.replace("/session-api", "");
    calls.push(`${request.method()} ${path}`);
    if (path === "/admin/users/u1") return json(route, detail());
    if (path === "/admin/users/u1/entitlements" && request.method() === "PUT") {
      for (const grant of request.postDataJSON() as { axis: string; tier: string; expires_at?: string }[]) {
        const before = rows.find((r) => r.axis === grant.axis && r.source === "admin");
        rows = [...rows.filter((r) => r !== before), row(grant.axis, grant.tier, "admin", grant.expires_at ?? null)];
        audit(grant.axis, before, { tier: grant.tier, expires_at: grant.expires_at ?? null });
      }
      return json(route, detail());
    }
    const removal = path.match(/^\/admin\/users\/u1\/entitlements\/(\w+)$/);
    if (removal && request.method() === "DELETE") {
      const before = rows.find((r) => r.axis === removal[1] && r.source === "admin");
      rows = rows.filter((r) => r !== before);
      if (before) audit(removal[1], before, null);
      return json(route, detail());
    }
    return json(route, []);
  });

  await page.goto("/admin/users/u1");

  // No level to read or set (ADR 069); the per-axis rows show directly.
  await expect(page.getByRole("region", { name: "Entitlements" })).toBeVisible();
  await expect(page.getByRole("group", { name: "Level" })).toHaveCount(0);
  await expect(page.getByLabel("Choose level")).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Set level" })).toHaveCount(0);
  const features = page.getByRole("group", { name: "Features entitlement" });
  await expect(features.getByTestId("effective-features")).toHaveText("plus · purchase");
  await expect(features.getByRole("button", { name: "Remove" })).toBeDisabled();
  await expect(page.getByTestId("effective-ai")).toHaveText("None");

  const ai = page.getByRole("group", { name: "AI entitlement" });
  await ai.getByLabel("AI tier").selectOption("full");
  await ai.getByLabel("AI expiry").fill("2099-01-31");
  await ai.getByRole("button", { name: "Save" }).click();
  await expect(page.getByTestId("effective-ai")).toContainText("full · admin · until");
  await expect(page.getByText("AI entitlement set to full until 2099-01-31 (was none)")).toBeVisible();

  await ai.getByRole("button", { name: "Remove" }).click();
  await expect(page.getByTestId("effective-ai")).toHaveText("None");
  expect(calls).toContain("DELETE /admin/users/u1/entitlements/ai");

  expect(errors).toEqual([]);
});

test("the users list has no level column", async ({ page }) => {
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));
  await page.route("**/session-api/**", (route) => {
    const path = new URL(route.request().url()).pathname.replace("/session-api", "");
    const body = path === "/admin/users" ? {
      users: [{
        id: "u1", name: "Grantee", email: "grantee@example.com", role: "user", sign_in_method: "password",
        created_at: "2026-10-01T00:00:00Z", terms_accepted_at: null, suspended_at: null, suspension_reason: null,
        effective_entitlements: [{ axis: "features", tier: "plus", source: "purchase", expires_at: null }], level: "plus",
      }],
      total: 1,
    } : [];
    return route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify(body) });
  });

  await page.goto("/admin/users");
  await expect(page.getByRole("link", { name: "Grantee" })).toBeVisible();
  await expect(page.getByRole("columnheader", { name: "Role" })).toBeVisible();
  await expect(page.getByRole("columnheader", { name: "Level" })).toHaveCount(0);
  await expect(page.getByRole("cell", { name: "Plus", exact: true })).toHaveCount(0);
  expect(errors).toEqual([]);
});
