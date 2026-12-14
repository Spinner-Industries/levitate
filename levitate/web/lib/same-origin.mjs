/**
 * Compare against the browser-facing origin, not Next's internal request.url.
 * The reverse proxy preserves Host and overwrites X-Forwarded-Proto on TLS termination.
 * Do not trust X-Forwarded-Host: browsers cannot choose Host, but can attempt to
 * supply arbitrary forwarding headers. Local development has no forwarded proto.
 * @param {Request} request
 */
export function isSameOrigin(request) {
  try {
    const origin = request.headers.get("origin");
    const host = request.headers.get("host");
    const protocol = request.headers.get("x-forwarded-proto") ?? new URL(request.url).protocol.slice(0, -1);
    if (!origin || !host || !["http", "https"].includes(protocol)) return false;
    const expected = new URL(`${protocol}://${host}`);
    return new URL(origin).origin === expected.origin && origin === new URL(origin).origin;
  } catch {
    return false;
  }
}
