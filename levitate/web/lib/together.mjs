// Together sessions (ADR 063): the join link /t/<code>. The API's codes are
// six characters; the page accepts any six letters or digits, since it never
// asks the API whether a session exists.
const TOGETHER_CODE = /^[A-Z0-9]{6}$/;

/**
 * The App Store listing, from APP_STORE_URL (helm's api.appConfig.appStoreUrl),
 * read per request so the join page makes no API call and the source names no
 * listing (#3394). Unset, the page offers no App Store link.
 * @param {Record<string, string | undefined>} env
 */
export function appStoreURL(env = process.env) {
  return env.APP_STORE_URL?.trim() || null;
}

/** The code upper-cased without spaces or dashes, or null when it cannot be one. */
export function normalizeTogetherCode(raw) {
  let code;
  try {
    code = decodeURIComponent(raw ?? "").replace(/[\s-]/g, "").toUpperCase();
  } catch {
    return null;
  }
  return TOGETHER_CODE.test(code) ? code : null;
}
