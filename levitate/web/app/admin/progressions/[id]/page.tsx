"use client";

import { use, useEffect, useState } from "react";
import Link from "next/link";
import { InlineConfirm, useInlineConfirm } from "@/app/admin/inline-confirm";
import { api, AdminProgressionDetail, AdminProgressionWorkout } from "@/lib/api";

const STATE_BADGE: Record<AdminProgressionWorkout["state"], string> = {
  live: "bg-green-100 text-green-800",
  deleted: "bg-red-100 text-red-700",
  missing: "bg-red-100 text-red-700",
};

function WorkoutRow({ workout }: { workout: AdminProgressionWorkout }) {
  const name = workout.name ?? workout.structure_name;
  return <li className="flex items-center gap-3 px-4 py-2 text-sm">
    <span className={`rounded px-2 py-0.5 text-xs font-medium ${STATE_BADGE[workout.state]}`}>{workout.state}</span>
    {workout.workout_id ? <Link href={`/admin/workouts/${workout.workout_id}`} className="text-blue-700 hover:underline">{name}</Link> : <span className="text-gray-700">{name}</span>}
    {workout.state === "live" && <span className="text-gray-500">{workout.exercise_count} exercise{workout.exercise_count === 1 ? "" : "s"} · {workout.catalog_status}</span>}
    {workout.state === "live" && workout.exercise_count === 0 && <span className="text-xs font-medium text-amber-700">empty</span>}
    <span className="ml-auto font-mono text-xs text-gray-400">{workout.root_id}</span>
  </li>;
}

export default function AdminProgressionPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = use(params);
  const [detail, setDetail] = useState<AdminProgressionDetail | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const confirmAction = useInlineConfirm();

  useEffect(() => {
    api.getAdminProgression(id).then(setDetail).catch((reason) => setError(reason instanceof Error ? reason.message : "Failed to load progression."));
  }, [id]);

  async function toggleMarketplace() {
    if (!detail) return;
    setBusy(true);
    setError("");
    try {
      const updated = await api.setProgressionMarketplace(detail.id, !detail.is_marketplace);
      setDetail({ ...detail, is_marketplace: updated.is_marketplace });
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "Could not update.");
    } finally {
      setBusy(false);
    }
  }

  function confirmRemove() {
    if (!detail) return;
    confirmAction.ask(`Permanently delete "${detail.name}" and every version?${detail.enrollment_count ? `\n\n${detail.enrollment_count} enrollment${detail.enrollment_count === 1 ? "" : "s"} and their scheduled days will be deleted too.` : ""}\n\nThis cannot be undone.`, "Delete", remove);
  }

  async function remove() {
    if (!detail) return;
    setBusy(true);
    try {
      await api.deleteAdminProgression(detail.id);
      window.location.href = "/admin/progressions";
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "Could not delete.");
      setBusy(false);
    }
  }

  if (error && !detail) return <p className="text-red-600">{error}</p>;
  if (!detail) return <div className="h-40 animate-pulse rounded-lg bg-gray-100" />;

  const broken = detail.missing_workout_count;
  return <div className="max-w-4xl space-y-6">
    <Link href="/admin/progressions" className="text-sm text-blue-700 hover:underline">← Progressions</Link>
    <div className="flex flex-wrap items-start gap-3">
      <div className="flex-1">
        <h1 className="text-3xl font-bold">{detail.name}</h1>
        <p className="mt-1 text-sm text-gray-500">
          {detail.category} · {detail.difficulty} · {detail.total_weeks} weeks · {detail.workouts_per_week}/week · v{detail.version} · owner {detail.creator_name ?? detail.created_by ?? "—"}
        </p>
      </div>
      <span className={`rounded px-2 py-1 text-xs font-medium ${detail.is_marketplace ? "bg-green-100 text-green-800" : "bg-gray-100 text-gray-700"}`}>{detail.is_marketplace ? "In Marketplace" : "Private"}</span>
      <button type="button" disabled={busy} onClick={() => void toggleMarketplace()} className="h-9 rounded bg-blue-700 px-3 text-sm font-medium text-white hover:bg-blue-800 disabled:opacity-50">{detail.is_marketplace ? "Unpublish" : "Publish"}</button>
      <button type="button" disabled={busy} onClick={confirmRemove} className="h-9 rounded border border-red-700 px-3 text-sm text-red-700 disabled:opacity-50">Delete</button>
    </div>
    <InlineConfirm state={confirmAction} />
    {error && <p className="text-sm text-red-600">{error}</p>}
    {broken > 0 && <p role="alert" className="rounded border border-red-200 bg-red-50 p-3 text-sm text-red-800">
      {broken} of {detail.workout_ref_count} scheduled workouts are deleted or missing. In the app those days can&apos;t be opened, and Start Program would schedule them anyway.
    </p>}
    <dl className="grid gap-3 text-sm sm:grid-cols-2">
      {detail.goal && <div><dt className="font-medium text-gray-500">Goal</dt><dd>{detail.goal}</dd></div>}
      {detail.description && <div><dt className="font-medium text-gray-500">Description</dt><dd>{detail.description}</dd></div>}
      <div><dt className="font-medium text-gray-500">Enrollments</dt><dd>{detail.active_enrollment_count} active · {detail.enrollment_count} total</dd></div>
      <div><dt className="font-medium text-gray-500">Source</dt><dd>{detail.source}</dd></div>
    </dl>
    {detail.structure_error && <p className="text-sm text-red-700">{detail.structure_error}</p>}
    {detail.weeks.length === 0 && !detail.structure_error && <p className="text-sm text-gray-500">This progression has no weeks.</p>}
    {detail.weeks.map((week) => <section key={week.week} className="rounded-lg border">
      <h2 className="border-b bg-gray-50 px-4 py-2 text-sm font-semibold">Week {week.week}</h2>
      <ul className="divide-y">{week.workouts.map((workout, index) => <WorkoutRow key={`${workout.root_id}-${index}`} workout={workout} />)}</ul>
    </section>)}
  </div>;
}
