import assert from "node:assert/strict";
import test from "node:test";
import { bugReportLinks } from "./bug-report-links.mjs";

const env = { GRAFANA_URL: " https://grafana.example ", GITHUB_ISSUES_URL: "https://github.com/example/levitate/issues" };

test("gives an admin the configured Grafana and issues URLs", () => {
  assert.deepEqual(bugReportLinks(true, env), {
    grafanaURL: "https://grafana.example",
    issuesURL: "https://github.com/example/levitate/issues",
  });
});

test("gives anyone else no URLs", () => {
  assert.deepEqual(bugReportLinks(false, env), { grafanaURL: "", issuesURL: "" });
});

test("gives an admin no URLs when the deployment configures none", () => {
  assert.deepEqual(bugReportLinks(true, {}), { grafanaURL: "", issuesURL: "" });
});
