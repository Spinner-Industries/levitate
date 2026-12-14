// The share-card page /w/<post id> (ADR 060): the link on a session's share
// card. Post ids are UUIDs, as the API issues them.
const POST_ID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/;

/** The post id lower-cased, or null when it cannot be one. */
export function normalizePostId(raw) {
  let id;
  try {
    id = decodeURIComponent(raw ?? "").trim().toLowerCase();
  } catch {
    return null;
  }
  return POST_ID.test(id) ? id : null;
}

/** Who trained: the display name, else the handle. */
export function athleteName(post) {
  if (post.display_name) return post.display_name;
  if (post.handle) return `@${post.handle}`;
  return "A Levitate athlete";
}

/** "45 min", "1 h 5 min"; null for a session with no time recorded. */
export function formatDuration(seconds) {
  if (!seconds) return null;
  const minutes = Math.max(1, Math.round(seconds / 60));
  const h = Math.floor(minutes / 60);
  const m = minutes % 60;
  if (h === 0) return `${m} min`;
  return m === 0 ? `${h} h` : `${h} h ${m} min`;
}

/** "2,250 lb"; null for a session with no weight moved. */
export function formatVolume(lb) {
  if (!lb) return null;
  return `${Math.round(lb).toLocaleString("en-US")} lb`;
}

/** "Nov 15, 2026". */
export function formatSessionDate(iso) {
  return new Date(iso).toLocaleDateString("en-US", {
    month: "short",
    day: "numeric",
    year: "numeric",
    timeZone: "UTC",
  });
}

/** "Trained with Fran", "… Fran and Bea", "… Fran, Bea and Cody"; null for none. */
export function trainedWithLine(names) {
  const list = (names ?? []).filter(Boolean);
  if (list.length === 0) return null;
  if (list.length === 1) return `Trained with ${list[0]}`;
  return `Trained with ${list.slice(0, -1).join(", ")} and ${list[list.length - 1]}`;
}
