// A day of climbing's climbs on the week planner: each route in words, the
// hardest grade sent that day, a link to the route's page, and setting the
// day's duration (an import has none) as a request through the session proxy.

import { sourceURL } from "./external-links.mjs";

const STYLES = { lead: "Lead", follow: "Follow", top_rope: "Top rope", solo: "Solo", send: "Send", attempt: "Attempt" };
const LEAD_STYLES = { onsight: "onsight", flash: "flash", redpoint: "redpoint", pinkpoint: "pinkpoint", fell_hung: "fell/hung" };
const LETTERS = { a: 1, b: 2, c: 3, d: 4 };

/**
 * Where a grade as written sits on its scale: YDS ("5.10b", "5.9+", "5.11a R")
 * or V ("V4", "V3-4", "VB"). A bare "5.10" sits between b and c, "5.10-" and
 * "5.10+" between a and b, c and d; a range sits between its ends. Null for a
 * grade on neither scale (ice, aid).
 */
export function gradeRank(grade) {
  const text = (grade ?? "").trim();
  const yds = /^5\.(\d+)\s*([a-d])?([+-])?/i.exec(text);
  if (yds) {
    const sign = yds[3] === "+" ? 1 : yds[3] === "-" ? -1 : 0;
    const within = yds[2] ? LETTERS[yds[2].toLowerCase()] + sign * 0.25 : 2.5 + sign;
    return { scale: "yds", rank: Number(yds[1]) * 10 + within };
  }
  const v = /^V(\d+|B)(?:-(\d+))?([+-])?/i.exec(text);
  if (v) {
    const base = v[1].toUpperCase() === "B" ? -1 : Number(v[1]);
    const sign = v[3] === "+" ? 0.25 : v[3] === "-" ? -0.25 : 0;
    return { scale: "v", rank: base + (v[2] ? 0.5 : 0) + sign };
  }
  return null;
}

/** Whether a climb was sent: it has a style, not an attempt, and no fall. */
export function isSent(climb) {
  return climb.style != null && climb.style !== "attempt" && climb.lead_style !== "fell_hung";
}

/** "5.11a, V4": the hardest route and the hardest boulder sent, as written; null for none. */
export function hardestSent(climbs) {
  const best = {};
  for (const climb of climbs ?? []) {
    const graded = isSent(climb) ? gradeRank(climb.grade) : null;
    if (graded && (!best[graded.scale] || graded.rank > best[graded.scale].rank)) best[graded.scale] = { rank: graded.rank, grade: climb.grade.trim() };
  }
  const grades = [best.yds?.grade, best.v?.grade].filter(Boolean);
  return grades.length ? grades.join(", ") : null;
}

/** "Lead, onsight", "Top rope", "Send, flash"; "" for no style. */
export function climbStyle(climb) {
  const style = STYLES[climb.style] ?? "";
  const lead = LEAD_STYLES[climb.lead_style] ?? "";
  if (!style) return lead ? lead.charAt(0).toUpperCase() + lead.slice(1) : "";
  return lead ? `${style}, ${lead}` : style;
}

/** "5.8 · Lead, onsight · 9 pitches", leaving out what it lacks; a boulder has no pitches. */
export function climbLine(climb) {
  const parts = [climb.grade, climbStyle(climb)];
  if (climb.route_type !== "boulder") parts.push(`${climb.pitches} ${climb.pitches === 1 ? "pitch" : "pitches"}`);
  return parts.filter(Boolean).join(" · ");
}

/** "4 climbs · hardest 5.11c, V4", for the collapsed row; "" for none. */
export function climbsSummary(climbs) {
  const n = (climbs ?? []).length;
  if (n === 0) return "";
  const hardest = hardestSent(climbs);
  const count = `${n} ${n === 1 ? "climb" : "climbs"}`;
  return hardest ? `${count} · hardest ${hardest}` : count;
}

/** The route's page, when its link is a web address. */
export function routeLink(climb) {
  return climb.external_url ? sourceURL(climb.external_url) : null;
}

/** Setting a day's duration in minutes: a PATCH of duration_seconds alone. */
export function durationRequest(activity, minutes) {
  const text = minutes.trim();
  if (!text) return { ok: false, error: "Enter the minutes you climbed." };
  if (!/^\d+$/.test(text)) return { ok: false, error: "Minutes must be a whole number, 0 or more." };
  return { ok: true, req: { method: "PATCH", path: `/activities/${activity.id}`, body: { duration_seconds: Number(text) * 60 } } };
}
