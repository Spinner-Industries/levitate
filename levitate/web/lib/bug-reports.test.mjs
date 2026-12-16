import assert from "node:assert/strict";
import test from "node:test";
import {
  age, BUG_REPORT_KINDS, bugReportsQuery, firstLine, issueURL, logRow, lokiExploreURL, lokiNamespace, parseIssue,
} from "./bug-reports.mjs";

const GRAFANA = "https://grafana.example";
const ISSUES = "https://github.com/example/levitate/issues";

test("builds the list query, leaving out empty filters", () => {
  assert.equal(bugReportsQuery(), "limit=50");
  assert.equal(bugReportsQuery({ status: "new", q: "  timer ", limit: 25, offset: 50 }), "status=new&q=timer&limit=25&offset=50");
  assert.equal(bugReportsQuery({ status: "new", kind: "idea" }), "status=new&kind=idea&limit=50");
});

test("lists the kinds the API accepts, bug first", () => {
  assert.deepEqual(BUG_REPORT_KINDS, ["bug", "idea"]);
});

test("takes the first line of a description and cuts it", () => {
  assert.equal(firstLine("The timer froze.\nThen it crashed."), "The timer froze.");
  assert.equal(firstLine("  padded  "), "padded");
  assert.equal(firstLine("x".repeat(100), 10), `${"x".repeat(9)}…`);
  assert.equal(firstLine(null), "");
});

test("formats the age of a report", () => {
  const now = Date.parse("2026-10-20T12:00:00Z");
  assert.equal(age("2026-10-20T11:59:40Z", now), "just now");
  assert.equal(age("2026-10-20T11:15:00Z", now), "45m");
  assert.equal(age("2026-10-20T02:00:00Z", now), "10h");
  assert.equal(age("2026-10-17T12:00:00Z", now), "3d");
});

test("maps the environment to its namespace", () => {
  assert.equal(lokiNamespace("staging"), "levitate-staging");
  assert.equal(lokiNamespace("production"), "levitate");
  assert.equal(lokiNamespace(""), "levitate");
});

test("links a request ID to Grafana Explore around the entry's time", () => {
  const url = new URL(lokiExploreURL("3f2504e0-4f89", "staging", "2026-10-20T12:00:00Z", GRAFANA));
  assert.equal(url.origin, "https://grafana.example");
  assert.equal(url.pathname, "/explore");
  const panes = JSON.parse(url.searchParams.get("panes"));
  const query = panes.a.queries[0];
  assert.equal(query.datasource.uid, "loki");
  assert.equal(query.expr, '{k8s_namespace_name="levitate-staging"} |~ `request_id=3f2504e0-4f89( |$)`');
  const center = Date.parse("2026-10-20T12:00:00Z");
  assert.equal(Number(panes.a.range.from), center - 5 * 60 * 1000);
  assert.equal(Number(panes.a.range.to), center + 5 * 60 * 1000);
});

test("escapes regex characters in a request ID", () => {
  const url = new URL(lokiExploreURL("a.b+c", "production", "2026-10-20T12:00:00Z", GRAFANA));
  const expr = JSON.parse(url.searchParams.get("panes")).a.queries[0].expr;
  assert.equal(expr, '{k8s_namespace_name="levitate"} |~ `request_id=a\\.b\\+c( |$)`');
});

test("links an issue number to GitHub", () => {
  assert.equal(issueURL(1850, ISSUES), "https://github.com/example/levitate/issues/1850");
  assert.equal(issueURL(null, ISSUES), null);
  assert.equal(issueURL(0, ISSUES), null);
});

test("links nothing when the deployment configures no Grafana or issues URL", () => {
  assert.equal(issueURL(1850, ""), null);
  assert.equal(lokiExploreURL("3f2504e0-4f89", "staging", "2026-10-20T12:00:00Z", ""), null);
});

test("parses the issue field", () => {
  assert.deepEqual(parseIssue(""), { issue: null });
  assert.deepEqual(parseIssue(" 1850 "), { issue: 1850 });
  assert.deepEqual(parseIssue("#1850"), { issue: 1850 });
  assert.deepEqual(parseIssue("https://github.com/example/levitate/issues/1850#issuecomment-1"), { issue: 1850 });
  assert.ok(parseIssue("abc").error);
  assert.ok(parseIssue("0").error);
});

test("turns each log entry kind into a table row", () => {
  const at = "2026-10-20T12:00:00Z";
  assert.deepEqual(logRow({ at, kind: "screen", screen: "Home" }), { at, kind: "screen", summary: "Opened Home", requestId: null });
  assert.deepEqual(
    logRow({ at, kind: "request", method: "GET", path: "/workouts/:id", status: 500, request_id: "req-1", duration_ms: 120 }),
    { at, kind: "request", summary: "GET /workouts/:id · 500 · 120 ms", requestId: "req-1" },
  );
  assert.equal(logRow({ at, kind: "request", method: "POST", path: "/workout-logs", error: "url_error_-1009" }).summary,
    "POST /workout-logs · url_error_-1009");
  assert.equal(logRow({ at, kind: "decode", method: "GET", path: "/home", error: "keyNotFound Home", request_id: "r" }).requestId, "r");
  assert.equal(logRow({ at, kind: "sync", operation: "workout_log.save", error: "http_503" }).summary, "workout_log.save · http_503");
  assert.equal(logRow({ at, kind: "future", x: 1 }).kind, "future");
});

test("a crafted log entry renders as strings, not objects", () => {
  const crafted = { x: 1 };
  for (const kind of ["screen", "request", "decode", "sync", crafted]) {
    const row = logRow({ at: crafted, kind, screen: crafted, method: crafted, path: crafted, status: crafted,
      error: crafted, operation: crafted, duration_ms: crafted, request_id: crafted });
    assert.equal(row.requestId, null);
    for (const field of ["at", "kind", "summary"]) assert.equal(typeof row[field], "string", `${field} of ${row.kind}`);
  }
  for (const entry of [null, 7, "text", []]) assert.equal(typeof logRow(entry).summary, "string");
});
