// The api client's errors end in "→ <status>"; match the suffix so a 401 inside an id doesn't count.
export function progressionsLoadError(error) {
  const message = error instanceof Error ? error.message : "";
  if (/→ 401$/.test(message)) return { message: "Sign in to manage progressions.", signIn: true };
  if (/→ 403$/.test(message)) return { message: "An admin account is required.", signIn: false };
  return { message: "Failed to load progressions.", signIn: false };
}
