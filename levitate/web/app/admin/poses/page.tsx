"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { PoseIcon } from "@/app/pose-figure";
import { api, AdminPoseEntry } from "@/lib/api";
import { groupByPattern, isPoseDone, patternOptions, poseEditorHref, poseFlag, poseQueueQuery, poseStatusLabel } from "@/lib/pose-queue.mjs";

type Status = "generated" | "reviewed" | "none" | "all";

const FLAG_BADGE: Record<string, string> = {
  pattern: "bg-gray-100 text-gray-700",
  inherits: "bg-sky-50 text-sky-800",
  overrides: "bg-violet-50 text-violet-800",
  "no pose": "bg-amber-50 text-amber-800",
};

/** Every page of the queue for a status; the pattern filter is applied in the page. */
async function loadQueue(status: Status): Promise<AdminPoseEntry[]> {
  const entries: AdminPoseEntry[] = [];
  for (;;) {
    const page = await api.listAdminPoses(poseQueueQuery({ status, offset: entries.length }));
    entries.push(...page.poses);
    if (page.poses.length === 0 || entries.length >= page.total) return entries;
  }
}

export default function AdminPosesPage() {
  const [status, setStatus] = useState<Status>("generated");
  const [pattern, setPattern] = useState("");
  const [entries, setEntries] = useState<AdminPoseEntry[] | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    setEntries(null);
    setError("");
    loadQueue(status).then(setEntries).catch((reason) => setError(reason instanceof Error ? reason.message : "Failed to load poses."));
  }, [status]);

  const shown = entries?.filter((entry) => !pattern || entry.movement_id === pattern) ?? [];
  const groups = groupByPattern(shown);
  return <div className="max-w-4xl space-y-6">
    <div>
      <h1 className="text-3xl font-bold">Poses</h1>
      <p className="mt-1 text-sm text-gray-500">Exercise figures (ADR 055). Poses and families without a verdict wait under Needs review until someone, in the editor, saves a pose as reviewed, uses the movement&apos;s figure for a family, or marks it as having no figure.</p>
    </div>
    <div className="flex flex-wrap items-center gap-3 text-sm">
      <label className="flex items-center gap-2">Status
        <select value={status} onChange={(event) => setStatus(event.target.value as Status)} className="h-9 rounded border px-2">
          <option value="generated">Needs review</option>
          <option value="reviewed">Reviewed</option>
          <option value="none">No figure</option>
          <option value="all">All</option>
        </select>
      </label>
      <label className="flex items-center gap-2">Pattern
        <select value={pattern} onChange={(event) => setPattern(event.target.value)} className="h-9 rounded border px-2">
          <option value="">All patterns</option>
          {patternOptions(entries ?? []).map((option: { id: string; name: string }) => <option key={option.id} value={option.id}>{option.name}</option>)}
        </select>
      </label>
      {entries && <span className="text-gray-500">{shown.length} pose{shown.length === 1 ? "" : "s"}</span>}
    </div>
    {error && <p role="alert" className="text-sm text-red-600">{error}</p>}
    {!entries && !error && <div className="h-40 animate-pulse rounded-lg bg-gray-100" />}
    {entries && shown.length === 0 && <p className="text-sm text-gray-500">{status === "generated" ? "Nothing needs review." : "No poses match."}</p>}
    {groups.map((group) => <section key={group.id ?? "none"} className="rounded-lg border">
      <h2 className="border-b bg-gray-50 px-4 py-2 text-sm font-semibold">{group.name} <span className="font-normal text-gray-500">· {group.entries.length}</span></h2>
      <ul className="divide-y">{group.entries.map((entry: AdminPoseEntry) => {
        const pose = entry.resolved_pose;
        const flag = poseFlag(entry);
        return <li key={`${entry.kind}-${entry.id}`}>
          <Link href={poseEditorHref(entry)} className="flex items-center gap-3 px-4 py-2 text-sm hover:bg-gray-50">
            {pose ? <PoseIcon pose={pose} size={40} className="shrink-0 text-gray-900" /> : <span className="h-10 w-10 shrink-0 rounded bg-gray-100" aria-label="No pose" />}
            <span className="flex-1 text-blue-700">{entry.name}</span>
            <span className={`rounded px-2 py-0.5 text-xs font-medium ${FLAG_BADGE[flag]}`}>{flag}</span>
            {(status === "all" || entry.pose_status === "none") && <span className={`text-xs ${isPoseDone(entry) ? "text-green-700" : "text-gray-500"}`}>{poseStatusLabel(entry.pose_status)}</span>}
          </Link>
        </li>;
      })}</ul>
    </section>)}
  </div>;
}
