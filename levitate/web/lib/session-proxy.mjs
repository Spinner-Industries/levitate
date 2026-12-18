// The session proxy's answer headers (app/session-api): what of the API's
// answer reaches the browser.

const REDIRECTS = new Set([301, 302, 303, 307, 308]);

/**
 * The headers to answer with, given the API's status and headers: never
 * cached, never sniffed, the API's content type and disposition, and, for a
 * redirect (a connect flow sending the browser on to the provider), its
 * Location, which the proxy passes on rather than follows.
 */
export function proxyResponseHeaders(status, upstream) {
  const headers = new Headers();
  headers.set("Cache-Control", "private, no-store");
  headers.set("X-Content-Type-Options", "nosniff");
  for (const name of ["content-type", "content-disposition"]) {
    const value = upstream.get(name);
    if (value) headers.set(name, value);
  }
  const location = upstream.get("location");
  if (REDIRECTS.has(status) && location) headers.set("Location", location);
  return headers;
}
