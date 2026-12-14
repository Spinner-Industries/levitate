/**
 * Reads a request's JSON body, refusing one over maxBytes (#3380): a declared
 * Content-Length over the cap is refused unread, and an undeclared one stops
 * being read at the cap. `req.json()` would buffer whatever arrives.
 * @param {Request} req
 * @param {number} maxBytes
 * @returns {Promise<{ ok: true, value: unknown } | { ok: false, status: 400 | 413 }>}
 */
export async function readJsonBody(req, maxBytes) {
  if (Number(req.headers.get("content-length")) > maxBytes) return { ok: false, status: 413 };
  if (!req.body) return { ok: false, status: 400 };

  const reader = req.body.getReader();
  const chunks = [];
  let size = 0;
  for (;;) {
    const { done, value } = await reader.read();
    if (done) break;
    size += value.byteLength;
    if (size > maxBytes) {
      await reader.cancel();
      return { ok: false, status: 413 };
    }
    chunks.push(value);
  }
  try {
    return { ok: true, value: JSON.parse(Buffer.concat(chunks).toString("utf8")) };
  } catch {
    return { ok: false, status: 400 };
  }
}
