/**
 * Whether the staging-only QA login (/qa-login, POST /api/auth/qa) is served.
 *
 * Reads APP_ENV at request time — the same signal the API uses — because one
 * image runs in both staging and production, so a build-time flag could not
 * tell them apart. Anything but "staging" (including unset) is off.
 * @param {Record<string, string | undefined>} env
 */
export function qaLoginEnabled(env = process.env) {
  return env.APP_ENV === "staging";
}
