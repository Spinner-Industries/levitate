"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { api, BugReport } from "@/lib/api";
import { age, BUG_REPORT_KINDS, BUG_REPORT_STATUSES, bugReportsQuery, firstLine } from "@/lib/bug-reports.mjs";
import { BugReportKindBadge, BugReportStatusBadge } from "@/app/admin/bug-reports/status-badge";

const PAGE_SIZE = 50;

export default function AdminBugReportsPage() {
  const [rows, setRows] = useState<BugReport[]>([]);
  const [total, setTotal] = useState(0);
  const [status, setStatus] = useState("new");
  const [kind, setKind] = useState("");
  const [search, setSearch] = useState("");
  const [query, setQuery] = useState("");
  const [offset, setOffset] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  // Search hits the API, so debounce it rather than firing a request per keystroke.
  useEffect(() => {
    const timer = setTimeout(() => {
      setQuery(search.trim());
      setOffset(0);
    }, 300);
    return () => clearTimeout(timer);
  }, [search]);

  useEffect(() => {
    setLoading(true);
    setError("");
    api.listBugReports(bugReportsQuery({ status, kind, q: query, limit: PAGE_SIZE, offset }))
      .then((page) => {
        setRows(page.bug_reports);
        setTotal(page.total);
      })
      .catch((reason) => setError(!(reason instanceof Error) ? "Failed to load bug reports." : reason.message.includes("401") ? "Sign in to review bug reports." : reason.message.includes("403") ? "An admin account is required." : reason.message))
      .finally(() => setLoading(false));
  }, [status, kind, query, offset]);

  const last = Math.min(offset + rows.length, total);
  return <div className="space-y-5">
    <div>
      <h1 className="text-3xl font-bold">Bug reports</h1>
      <p className="mt-1 text-sm text-gray-500">Reports sent from the app&apos;s bug button, newest first. New ones are triaged automatically; open a report to see its screenshot and log or to triage it by hand.</p>
    </div>
    <div className="flex flex-wrap gap-3">
      <select
        aria-label="Status"
        className="rounded border p-2 text-sm"
        value={status}
        onChange={(event) => {
          setStatus(event.target.value);
          setOffset(0);
        }}
      >
        <option value="">All statuses</option>
        {BUG_REPORT_STATUSES.map((value) => <option key={value} value={value}>{value}</option>)}
      </select>
      <select
        aria-label="Kind"
        className="rounded border p-2 text-sm"
        value={kind}
        onChange={(event) => {
          setKind(event.target.value);
          setOffset(0);
        }}
      >
        <option value="">All kinds</option>
        {BUG_REPORT_KINDS.map((value) => <option key={value} value={value}>{value}</option>)}
      </select>
      <input
        aria-label="Search bug reports"
        placeholder="Search description, screen, version or build"
        className="w-full max-w-md rounded border p-2 text-sm"
        value={search}
        onChange={(event) => setSearch(event.target.value)}
      />
    </div>
    {error && <p role="alert" className="text-red-600">{error}</p>}
    {loading && rows.length === 0 ? <div className="h-40 animate-pulse rounded-lg bg-gray-100" /> : !error && <>
      {rows.length === 0 ? <p className="text-sm text-gray-500">No bug reports match.</p> : <div className="overflow-x-auto rounded-lg border">
        <table className={`w-full text-sm ${loading ? "opacity-60" : ""}`}>
          <thead className="bg-gray-50">
            <tr className="border-b text-left">
              <th scope="col" className="p-2">Report</th>
              <th scope="col" className="p-2">Kind</th>
              <th scope="col" className="p-2">Status</th>
              <th scope="col" className="p-2">Screen</th>
              <th scope="col" className="p-2">Version</th>
              <th scope="col" className="p-2">Age</th>
            </tr>
          </thead>
          <tbody>
            {rows.map((row) => <tr key={row.id} className="border-b last:border-0 hover:bg-gray-50">
              <td className="p-2"><Link href={`/admin/bug-reports/${row.id}`} className="text-blue-700 hover:underline">{firstLine(row.description)}</Link></td>
              <td className="p-2"><BugReportKindBadge kind={row.kind} /></td>
              <td className="p-2"><BugReportStatusBadge status={row.status} /></td>
              <td className="p-2 text-gray-700">{row.screen || "—"}</td>
              <td className="p-2 text-gray-700">{row.app_version ? `${row.app_version} (${row.build})` : "—"}</td>
              <td className="p-2 text-gray-500" title={new Date(row.created_at).toLocaleString()}>{age(row.created_at)}</td>
            </tr>)}
          </tbody>
        </table>
      </div>}
      <div className="flex items-center gap-3 text-sm text-gray-600">
        <span>{total === 0 ? "0 reports" : `${offset + 1}–${last} of ${total}`}</span>
        <button type="button" disabled={loading || offset === 0} onClick={() => setOffset(Math.max(0, offset - PAGE_SIZE))} className="h-9 rounded border px-3 disabled:opacity-40">Previous</button>
        <button type="button" disabled={loading || last >= total} onClick={() => setOffset(offset + PAGE_SIZE)} className="h-9 rounded border px-3 disabled:opacity-40">Next</button>
      </div>
    </>}
  </div>;
}
