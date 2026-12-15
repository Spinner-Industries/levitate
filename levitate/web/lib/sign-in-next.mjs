// Where sign-in sends a visitor afterwards: back to the page that asked them
// to sign in, as long as it is a path on this site.

/** next when it is a path on this site, else "/". */
export function safeNextPath(raw) {
  if (typeof raw !== "string" || !raw.startsWith("/")) return "/";
  if (raw.startsWith("//") || raw.includes("\\") || /[\u0000-\u001f]/.test(raw) || /%0[0-9a-f]|%1[0-9a-f]/i.test(raw)) return "/";
  return raw;
}

/** The sign-in page, coming back to path afterwards. */
export function signInHref(path) {
  return `/sign-in?next=${encodeURIComponent(path)}`;
}
