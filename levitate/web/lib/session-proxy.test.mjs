import assert from "node:assert/strict";
import test from "node:test";

import { proxyResponseHeaders } from "./session-proxy.mjs";

test("an answer keeps its content type and is never cached", () => {
  const headers = proxyResponseHeaders(200, new Headers({ "Content-Type": "application/json", "Set-Cookie": "x=1", Location: "https://elsewhere" }));
  assert.equal(headers.get("content-type"), "application/json");
  assert.equal(headers.get("cache-control"), "private, no-store");
  assert.equal(headers.get("x-content-type-options"), "nosniff");
  assert.equal(headers.get("set-cookie"), null);
  assert.equal(headers.get("location"), null);
});

test("a redirect passes its Location on", () => {
  const authorize = "https://www.strava.com/oauth/authorize?client_id=1&state=s";
  assert.equal(proxyResponseHeaders(302, new Headers({ Location: authorize })).get("location"), authorize);
  assert.equal(proxyResponseHeaders(302, new Headers()).get("location"), null);
});

test("a download keeps its disposition", () => {
  const headers = proxyResponseHeaders(200, new Headers({ "Content-Disposition": 'attachment; filename="history.csv"' }));
  assert.equal(headers.get("content-disposition"), 'attachment; filename="history.csv"');
});
