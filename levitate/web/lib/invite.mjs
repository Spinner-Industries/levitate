// Invite codes (ADR 060): eight characters from an alphabet without 0, O, 1
// and I, matching db.ValidInviteCode in the API.
const INVITE_CODE = /^[A-HJ-NP-Z2-9]{8}$/;

/** The code as the API stores it, or null when it cannot be one. */
export function normalizeInviteCode(raw) {
  let code;
  try {
    code = decodeURIComponent(raw ?? "").trim().toUpperCase();
  } catch {
    return null;
  }
  return INVITE_CODE.test(code) ? code : null;
}
