// Helpers for the admin bug-report queue.

export const BUG_REPORT_STATUSES = ["new", "triaged", "duplicate", "dismissed"];

export const BUG_REPORT_KINDS = ["bug", "idea"];

// How far either side of a log entry's time the log query looks; the app's
// clock and the server's can disagree by a little.
const LOKI_WINDOW_MS = 5 * 60 * 1000;

/** The query string for GET /admin/bug-reports. */
export function bugReportsQuery({ status = "", kind = "", q = "", limit = 50, offset = 0 } = {}) {
  const params = new URLSearchParams();
  if (status) params.set("status", status);
  if (kind) params.set("kind", kind);
  if (q.trim()) params.set("q", q.trim());
  params.set("limit", String(limit));
  if (offset > 0) params.set("offset", String(offset));
  return params.toString();
}

/** The first line of a description, cut to `max` characters. */
export function firstLine(description, max = 80) {
  const line = (description ?? "").trim().split(/\r?\n/, 1)[0] ?? "";
  return line.length > max ? `${line.slice(0, max - 1).trimEnd()}…` : line;
}

/** "just now", "5m", "3h", "2d" — how long ago `iso` was. */
export function age(iso, now = Date.now()) {
  const minutes = Math.max(0, Math.floor((now - new Date(iso).getTime()) / 60000));
  if (minutes < 1) return "just now";
  if (minutes < 60) return `${minutes}m`;
  const hours = Math.floor(minutes / 60);
  if (hours < 48) return `${hours}h`;
  return `${Math.floor(hours / 24)}d`;
}

/** The API namespace a report's environment logs to. */
export function lokiNamespace(environment) {
  return environment === "staging" ? "levitate-staging" : "levitate";
}

/**
 * A Grafana Explore link to the API's log lines for one request ID, around
 * `at`. Request IDs are matched as the access log writes them
 * (`request_id=<id>`), so a short ID cannot match a longer one's prefix.
 */
export function lokiExploreURL(requestId, environment, at, grafanaURL) {
  if (!grafanaURL) return null;
  const time = new Date(at).getTime();
  const center = Number.isFinite(time) ? time : Date.now();
  const expr = `{k8s_namespace_name="${lokiNamespace(environment)}"} |~ \`request_id=${escapeRegex(requestId)}( |$)\``;
  const panes = {
    a: {
      datasource: "loki",
      queries: [{ refId: "A", expr, datasource: { type: "loki", uid: "loki" } }],
      range: { from: String(center - LOKI_WINDOW_MS), to: String(center + LOKI_WINDOW_MS) },
    },
  };
  return `${grafanaURL}/explore?schemaVersion=1&orgId=1&panes=${encodeURIComponent(JSON.stringify(panes))}`;
}

function escapeRegex(value) {
  return String(value).replace(/[.*+?^${}()|[\]\\`]/g, "\\$&");
}

/** The GitHub URL for an issue number, or null. */
export function issueURL(number, issuesURL) {
  return issuesURL && Number.isInteger(number) && number > 0 ? `${issuesURL}/${number}` : null;
}

/**
 * Reads the issue field: blank is no issue, a number or a pasted issue URL is
 * that issue, anything else is an error.
 */
export function parseIssue(value) {
  const text = String(value ?? "").trim();
  if (!text) return { issue: null };
  const match = text.match(/^#?(\d+)$/) ?? text.match(/\/issues\/(\d+)(?:[/?#].*)?$/);
  const number = match ? Number(match[1]) : NaN;
  if (!Number.isSafeInteger(number) || number <= 0) return { error: "Enter an issue number or its GitHub URL." };
  return { issue: number };
}

// A log is whatever JSON the user's app sent, so a field the page renders as a
// React child must be a string: an object there would throw and take the page down.
const stringOrNull = (value) => (typeof value === "string" ? value : null);

/** One row of the log table for a diagnostics entry. Every field is a string (or a null requestId). */
export function logRow(entry) {
  const at = stringOrNull(entry?.at) ?? "";
  switch (entry?.kind) {
    case "screen":
      return { at, kind: "screen", summary: `Opened ${entry.screen ?? "a screen"}`, requestId: null };
    case "request":
      return {
        at,
        kind: "request",
        summary: [`${entry.method ?? "?"} ${entry.path ?? "?"}`, entry.status ?? entry.error ?? "failed",
          entry.duration_ms != null ? `${entry.duration_ms} ms` : null].filter(Boolean).join(" · "),
        requestId: stringOrNull(entry.request_id),
      };
    case "decode":
      return { at, kind: "decode", summary: `${entry.method ?? "?"} ${entry.path ?? "?"} · ${entry.error ?? "decode failed"}`, requestId: stringOrNull(entry.request_id) };
    case "sync":
      return { at, kind: "sync", summary: `${entry.operation ?? "sync"} · ${entry.error ?? "failed"}`, requestId: null };
    default:
      return { at, kind: String(entry?.kind ?? "unknown"), summary: JSON.stringify(entry ?? null), requestId: null };
  }
}
