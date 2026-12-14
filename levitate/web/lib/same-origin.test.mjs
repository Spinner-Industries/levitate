import assert from "node:assert/strict";
import test from "node:test";
import { isSameOrigin } from "./same-origin.mjs";

const behindIngress = (headers = {}) => new Request("http://localhost:3000/session-api/admin/media/movement/id/photo", {
  method: "PUT",
  headers: { host: "staging.levitate.example", "x-forwarded-proto": "https", origin: "https://staging.levitate.example", ...headers },
});

test("accepts the HTTPS browser origin behind the internal HTTP server", () => {
  assert.equal(isSameOrigin(behindIngress()), true);
});
test("rejects foreign origins even with a forged forwarded host", () => {
  assert.equal(isSameOrigin(behindIngress({ origin: "https://example.com", "x-forwarded-host": "example.com" })), false);
});
test("rejects missing, opaque, malformed, path-bearing, or different-port origins", () => {
  for (const origin of ["", "null", "invalid", "https://staging.levitate.example/path", "https://staging.levitate.example:1234"]) {
    assert.equal(isSameOrigin(behindIngress({ origin })), false, origin);
  }
});
test("does not allow an HTTP origin to write to the HTTPS site", () => {
  assert.equal(isSameOrigin(behindIngress({ origin: "http://staging.levitate.example" })), false);
});
test("supports local development without forwarded headers", () => {
  const request = new Request("http://localhost:3000/session-api/admin/media", { headers: { host: "localhost:3000", origin: "http://localhost:3000" } });
  assert.equal(isSameOrigin(request), true);
});
