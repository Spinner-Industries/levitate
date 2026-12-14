import assert from "node:assert/strict";
import test from "node:test";
import { readJsonBody } from "./request-body.mjs";

function streamed(text) {
  // A stream has no Content-Length, so only the read itself can cap it.
  const bytes = new TextEncoder().encode(text);
  const body = new ReadableStream({
    start(controller) {
      for (let i = 0; i < bytes.length; i += 16) controller.enqueue(bytes.slice(i, i + 16));
      controller.close();
    },
  });
  return new Request("http://localhost/api/auth/apple", { method: "POST", body, duplex: "half" });
}

test("a body within the cap is parsed", async () => {
  const req = new Request("http://localhost/", { method: "POST", body: '{"id_token":"t"}' });
  assert.deepEqual(await readJsonBody(req, 64), { ok: true, value: { id_token: "t" } });
});

test("a declared Content-Length over the cap is refused unread", async () => {
  const req = new Request("http://localhost/", {
    method: "POST",
    body: "{}",
    headers: { "content-length": String(65) },
  });
  assert.deepEqual(await readJsonBody(req, 64), { ok: false, status: 413 });
  assert.equal(req.bodyUsed, false);
});

test("an undeclared body is refused once it passes the cap", async () => {
  const req = streamed(`{"id_token":"${"x".repeat(100)}"}`);
  assert.deepEqual(await readJsonBody(req, 64), { ok: false, status: 413 });
});

test("an undeclared body within the cap is parsed", async () => {
  assert.deepEqual(await readJsonBody(streamed('{"a":1}'), 64), { ok: true, value: { a: 1 } });
});

test("malformed JSON is a 400", async () => {
  const req = new Request("http://localhost/", { method: "POST", body: "{" });
  assert.deepEqual(await readJsonBody(req, 64), { ok: false, status: 400 });
});
