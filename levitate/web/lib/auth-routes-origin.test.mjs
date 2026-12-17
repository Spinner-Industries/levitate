import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { isSameOrigin } from "./same-origin.mjs";

// Another site must not be able to sign a browser in (or out) by
// posting to the web's auth routes, so each checks the origin before anything
// else, as /session-api does.

const read = (path) => readFileSync(new URL(path, import.meta.url), "utf8");

for (const route of ["apple", "logout", "qa"]) {
  test(`/api/auth/${route} rejects a cross-origin POST before reading the body or setting a cookie`, () => {
    const source = read(`../app/api/auth/${route}/route.ts`);
    assert.match(source, /import \{ isSameOrigin \} from "@\/lib\/same-origin\.mjs";/);
    const post = source.slice(source.indexOf("export async function POST(req: Request)"));
    const check = post.indexOf("if (!isSameOrigin(req)) {\n    return NextResponse.json({ error: \"same-origin request required\" }, { status: 403 });");
    assert.ok(check > 0, "POST checks the origin and answers 403");
    for (const later of ["req.json(", "readJsonBody(", "setSessionCookie(", "cookies.set("]) {
      const at = post.indexOf(later);
      if (at >= 0) assert.ok(check < at, `the origin check comes before ${later}`);
    }
  });
}

test("a cross-origin POST to /api/auth/apple fails the origin check", () => {
  const post = (origin) => new Request("http://localhost:3000/api/auth/apple", {
    method: "POST",
    headers: { host: "staging.levitate.example", "x-forwarded-proto": "https", ...(origin ? { origin } : {}) },
  });
  assert.equal(isSameOrigin(post("https://attacker.example")), false);
  assert.equal(isSameOrigin(post(undefined)), false);
  assert.equal(isSameOrigin(post("https://staging.levitate.example")), true);
});

test("the session proxy answers with proxyResponseHeaders and passes redirects on", () => {
  // What those headers are (disposition, nosniff, a redirect's Location) is
  // session-proxy.test.mjs.
  const proxy = read("../app/session-api/[...path]/route.ts");
  assert.match(proxy, /proxyResponseHeaders\(upstream\.status, upstream\.headers\)/);
  assert.match(proxy, /redirect: "manual"/);
});
