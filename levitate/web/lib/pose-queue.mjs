// The pose review queue (#2256, ADR 055): catalog movements and families with
// their pose, grouped by movement pattern, each linking to the editor.

export const POSES_HREF = "/admin/poses";
export const POSE_QUEUE_PAGE = 200;

/** Groups in the API's order (pattern, then its movement, then families). */
export function groupByPattern(entries) {
  const groups = [];
  const byId = new Map();
  for (const entry of entries) {
    const id = entry.movement_id ?? null;
    let group = byId.get(id);
    if (!group) {
      group = { id, name: entry.movement_name ?? "No movement", entries: [] };
      byId.set(id, group);
      groups.push(group);
    }
    group.entries.push(entry);
  }
  return groups;
}

/** Each pattern once, by name, for the filter. */
export function patternOptions(entries) {
  const options = new Map();
  for (const entry of entries) {
    if (entry.movement_id && !options.has(entry.movement_id)) options.set(entry.movement_id, { id: entry.movement_id, name: entry.movement_name ?? entry.movement_id });
  }
  return [...options.values()].sort((a, b) => a.name.localeCompare(b.name));
}

/**
 * A movement is the pattern; a family inherits it, overrides it with its own
 * pose, or has no pose: no figure, or no verdict yet (#3259).
 */
export function poseFlag(entry) {
  if (entry.kind === "movement") return "pattern";
  if (entry.inherits) return "inherits";
  return entry.pose ? "overrides" : "no pose";
}

const STATUS_LABELS = { generated: "Needs review", reviewed: "Reviewed", none: "No figure" };

/**
 * A status as the queue and editor show it: generated is "Needs review"
 * (#3259), none (#3134) is "No figure".
 */
export function poseStatusLabel(status) {
  return STATUS_LABELS[status] ?? status;
}

/** Reviewed and no-figure entries are done; generated ones wait for review. */
export function isPoseDone(entry) {
  return entry.pose_status !== "generated";
}

export function poseEditorHref(entry) {
  return `${POSES_HREF}/${entry.kind}/${entry.id}`;
}

/**
 * One page of GET /admin/poses; status "all" filters on none.
 * @param {{ status?: string, pattern?: string, offset: number }} query
 */
export function poseQueueQuery({ status, pattern, offset }) {
  const params = new URLSearchParams();
  if (status && status !== "all") params.set("status", status);
  if (pattern) params.set("pattern", pattern);
  params.set("limit", String(POSE_QUEUE_PAGE));
  params.set("offset", String(offset));
  return params.toString();
}
