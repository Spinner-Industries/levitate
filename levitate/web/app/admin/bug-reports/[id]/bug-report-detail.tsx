"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { api, BugReport, BugReportStatus } from "@/lib/api";
import { BUG_REPORT_STATUSES, issueURL, logRow, lokiExploreURL, parseIssue } from "@/lib/bug-reports.mjs";
import { BugReportKindBadge, BugReportStatusBadge } from "@/app/admin/bug-reports/status-badge";

// The links come from the server page, and only for an admin.
export default function BugReportDetail({ id, grafanaURL, issuesURL }: { id: string; grafanaURL: string; issuesURL: string }) {
  const [report, setReport] = useState<BugReport | null>(null);
  const [status, setStatus] = useState<BugReportStatus>("new");
  const [note, setNote] = useState("");
  const [issue, setIssue] = useState("");
  const [error, setError] = useState("");
  const [saved, setSaved] = useState(false);
  const [busy, setBusy] = useState(false);

  function load(detail: BugReport) {
    setReport(detail);
    setStatus(detail.status);
    setNote(detail.triage_note);
    setIssue(detail.github_issue ? String(detail.github_issue) : "");
  }

  useEffect(() => {
    // Match the status suffix only: the id in the message is a UUID, which can
    // itself contain "401".
    api.getBugReport(id).then(load).catch((reason) => setError(!(reason instanceof Error) ? "Failed to load the bug report." : reason.message.endsWith("→ 401") ? "Sign in to review bug reports." : reason.message.endsWith("→ 403") ? "An admin account is required." : reason.message.endsWith("→ 404") ? "This bug report doesn't exist, or was deleted with its account." : reason.message));
  }, [id]);

  async function save() {
    const parsed = parseIssue(issue);
    if (parsed.error) {
      setError(parsed.error);
      return;
    }
    setBusy(true);
    setError("");
    setSaved(false);
    try {
      load(await api.triageBugReport(id, { status, triage_note: note, github_issue: parsed.issue ?? null }));
      setSaved(true);
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "Could not save.");
    } finally {
      setBusy(false);
    }
  }

  if (error && !report) return <p role="alert" className="text-red-600">{error}</p>;
  if (!report) return <div className="h-40 animate-pulse rounded-lg bg-gray-100" />;

  const linkedIssue = issueURL(report.github_issue, issuesURL);
  const rows = (report.log ?? []).map(logRow);
  const unchanged = status === report.status && note.trim() === report.triage_note && issue.trim() === (report.github_issue ? String(report.github_issue) : "");
  const fields: [string, string][] = [
    ["App version", report.app_version ? `${report.app_version} (${report.build})` : "—"],
    ["iOS", report.os_version || "—"],
    ["Device", report.device_model || "—"],
    ["Environment", report.environment || "—"],
    ["Screen", report.screen || "—"],
    ["Sent", new Date(report.created_at).toLocaleString()],
    ["Triaged", report.triaged_at ? new Date(report.triaged_at).toLocaleString() : "—"],
    ["User", report.user_id],
  ];

  return <div className="max-w-5xl space-y-6">
    <Link href="/admin/bug-reports" className="text-sm text-blue-700 hover:underline">← Bug reports</Link>
    <div className="flex flex-wrap items-start gap-3">
      <div className="flex-1">
        <h1 className="text-2xl font-bold">Bug report</h1>
        <p className="mt-1 font-mono text-xs text-gray-400">{report.id}</p>
      </div>
      <BugReportKindBadge kind={report.kind} />
      <BugReportStatusBadge status={report.status} />
      {linkedIssue && <a href={linkedIssue} target="_blank" rel="noreferrer" className="text-sm text-blue-700 hover:underline">#{report.github_issue}</a>}
    </div>
    <p className="rounded border border-amber-200 bg-amber-50 p-3 text-sm text-amber-900">Private to the Levitate team. Don&apos;t copy the description or screenshot into GitHub; link this page instead.</p>

    <div className="grid gap-6 md:grid-cols-[minmax(0,1fr)_18rem]">
      <div className="space-y-6">
        <section className="rounded-lg border">
          <h2 className="border-b bg-gray-50 px-4 py-2 text-sm font-semibold">{report.kind === "idea" ? "What would you like the app to do?" : "What went wrong?"}</h2>
          <p className="whitespace-pre-wrap px-4 py-3 text-sm">{report.description}</p>
        </section>

        {report.expected && <section className="rounded-lg border">
          <h2 className="border-b bg-gray-50 px-4 py-2 text-sm font-semibold">What did you expect?</h2>
          <p className="whitespace-pre-wrap px-4 py-3 text-sm">{report.expected}</p>
        </section>}

        <section className="rounded-lg border">
          <h2 className="border-b bg-gray-50 px-4 py-2 text-sm font-semibold">Device</h2>
          <dl className="grid grid-cols-[8rem_minmax(0,1fr)] gap-x-4 gap-y-1 px-4 py-3 text-sm">
            {fields.map(([label, value]) => <div key={label} className="contents">
              <dt className="text-gray-500">{label}</dt>
              <dd className="break-all text-gray-900">{value}</dd>
            </div>)}
          </dl>
        </section>

        <section className="rounded-lg border">
          <h2 className="border-b bg-gray-50 px-4 py-2 text-sm font-semibold">Diagnostics log</h2>
          {rows.length === 0 ? <p className="px-4 py-3 text-sm text-gray-500">The app sent no log entries.</p> : <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead>
                <tr className="border-b text-left">
                  <th scope="col" className="p-2">Time</th>
                  <th scope="col" className="p-2">Kind</th>
                  <th scope="col" className="p-2">Entry</th>
                  <th scope="col" className="p-2">Request ID</th>
                </tr>
              </thead>
              <tbody>
                {rows.map((row, index) => <tr key={index} className="border-b last:border-0 align-top">
                  <td className="whitespace-nowrap p-2 text-gray-500">{row.at ? new Date(row.at).toLocaleTimeString() : "—"}</td>
                  <td className="p-2 text-gray-700">{row.kind}</td>
                  <td className="p-2 font-mono text-xs">{row.summary}</td>
                  <td className="p-2 font-mono text-xs">
                    {row.requestId ? <RequestIdLink requestId={row.requestId} href={lokiExploreURL(row.requestId, report.environment, row.at, grafanaURL)} /> : "—"}
                  </td>
                </tr>)}
              </tbody>
            </table>
          </div>}
        </section>
      </div>

      <div className="space-y-6">
        <section className="rounded-lg border">
          <h2 className="border-b bg-gray-50 px-4 py-2 text-sm font-semibold">Screenshot</h2>
          {report.has_screenshot
            ? <a href={api.bugReportScreenshotURL(report.id)} target="_blank" rel="noreferrer" className="block p-3">
              {/* eslint-disable-next-line @next/next/no-img-element -- served by the session proxy, not a static asset */}
              <img src={api.bugReportScreenshotURL(report.id)} alt="Screenshot the app attached to this report" className="mx-auto max-h-[32rem] rounded border" />
            </a>
            : <p className="px-4 py-3 text-sm text-gray-500">None. The user removed it, it was too large, or it was purged after 90 days.</p>}
        </section>

        <section className="space-y-3 rounded-lg border p-4">
          <h2 className="text-sm font-semibold">Triage</h2>
          <label className="block text-sm">
            <span className="font-medium text-gray-700">Status</span>
            <select value={status} disabled={busy} onChange={(event) => setStatus(event.target.value as BugReportStatus)} className="mt-1 block w-full rounded border p-2">
              {BUG_REPORT_STATUSES.map((value) => <option key={value} value={value}>{value}</option>)}
            </select>
          </label>
          <label className="block text-sm">
            <span className="font-medium text-gray-700">GitHub issue</span>
            <input value={issue} disabled={busy} placeholder="1850 or the issue URL" onChange={(event) => setIssue(event.target.value)} className="mt-1 block w-full rounded border p-2" />
          </label>
          <label className="block text-sm">
            <span className="font-medium text-gray-700">Note</span>
            <textarea value={note} disabled={busy} rows={4} onChange={(event) => setNote(event.target.value)} className="mt-1 block w-full rounded border p-2" />
          </label>
          {error && <p role="alert" className="text-sm text-red-600">{error}</p>}
          {saved && !error && <p role="status" className="text-sm text-green-700">Saved.</p>}
          <button type="button" disabled={busy || unchanged} onClick={() => void save()} className="h-10 w-full rounded bg-blue-700 px-3 text-sm font-medium text-white hover:bg-blue-800 disabled:opacity-50">{busy ? "Saving…" : "Save"}</button>
        </section>
      </div>
    </div>
  </div>;
}

function RequestIdLink({ requestId, href }: { requestId: string; href: string | null }) {
  if (!href) return <>{requestId}</>;
  return <a href={href} target="_blank" rel="noreferrer" className="text-blue-700 hover:underline" title="Open the API's log lines in Grafana">{requestId}</a>;
}
