"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import { api, GoSuperset, GoWorkoutExercise, WeekPlan, WeekPlanEntry } from "@/lib/api";
import { signInHref } from "@/lib/sign-in-next.mjs";
import {
  addDays,
  dayLabel,
  dayStrip,
  formatDuration,
  groupLabel,
  mondayOf,
  multiDayLine,
  prescription,
  sectionItems,
  weekRangeLabel,
} from "@/lib/week-plan.mjs";

function Badge({ children, tone = "gray" }: { children: React.ReactNode; tone?: "gray" | "amber" | "blue" }) {
  const tones = {
    gray: "border-gray-300 bg-gray-50 text-gray-700",
    amber: "border-amber-300 bg-amber-50 text-amber-900",
    blue: "border-blue-300 bg-blue-50 text-blue-900",
  };
  return <span className={`inline-block rounded border px-1.5 py-0.5 text-xs font-medium ${tones[tone]}`}>{children}</span>;
}

function ExerciseRow({ exercise, group }: { exercise: GoWorkoutExercise; group?: GoSuperset }) {
  const name = exercise.exercise_name || exercise.movement_name;
  const summary = prescription(exercise, group);
  return (
    <li className="py-1.5" title={exercise.notes ?? undefined}>
      <div className="flex items-baseline justify-between gap-2">
        <span className="text-sm text-gray-900">{name}</span>
        {exercise.is_optional && <Badge>Optional</Badge>}
      </div>
      {summary && <p className="text-xs text-gray-600">{summary}</p>}
      {exercise.notes && (
        <details className="text-xs text-gray-600">
          <summary className="cursor-pointer text-gray-500">Note</summary>
          <p className="mt-1 whitespace-pre-line">{exercise.notes}</p>
        </details>
      )}
    </li>
  );
}

function WorkoutColumn({ entry }: { entry: WeekPlanEntry }) {
  const headingId = `workout-${entry.workout_id}`;
  const daysLine = multiDayLine(entry.days);
  const { estimate, logged } = entry;
  return (
    <section aria-labelledby={headingId} className="w-72 shrink-0 space-y-3 rounded-lg border border-gray-200 p-4">
      <h2 id={headingId} className="font-semibold leading-snug text-gray-900">{entry.workout.name}</h2>
      <div className="flex flex-wrap gap-1.5">
        {entry.days.map((day) => (
          <Badge key={day.scheduled_workout_id} tone="blue">{dayLabel(day.date)}</Badge>
        ))}
        {entry.unscheduled_count > 0 && (
          <Badge tone="amber">This week, no day{entry.unscheduled_count > 1 ? ` × ${entry.unscheduled_count}` : ""}</Badge>
        )}
        {!entry.editable && <Badge>Read-only</Badge>}
        {entry.archived && <Badge>Archived</Badge>}
      </div>
      {daysLine && <p className="text-xs font-medium text-gray-700">{daysLine}</p>}
      <dl className="grid grid-cols-[auto_1fr] gap-x-2 text-xs text-gray-600">
        <dt>Estimate</dt>
        <dd>
          {formatDuration(estimate.required_sec)}
          {estimate.with_optional_sec > estimate.required_sec && ` · ${formatDuration(estimate.with_optional_sec)} with optional`}
        </dd>
        {logged && (
          <>
            <dt>Logged</dt>
            <dd>
              {formatDuration(logged.median_sec)} median of {logged.sessions}
            </dd>
          </>
        )}
      </dl>
      {sectionItems(entry.workout).map(({ section, items }) => (
        <div key={section.id}>
          <h3 className="flex items-center gap-2 border-b border-gray-100 pb-1 text-xs font-semibold uppercase tracking-wide text-gray-500">
            {section.name}
            {section.is_optional && <Badge>Optional</Badge>}
          </h3>
          <ul className="divide-y divide-gray-100">
            {items.map((item) =>
              item.kind === "exercise" ? (
                <ExerciseRow key={item.exercise.id} exercise={item.exercise} />
              ) : (
                <li key={item.group.id} className="py-1.5">
                  <div role="group" aria-label={`${item.group.name || groupLabel(item.group)}, ${groupLabel(item.group)}`} className="rounded-md border border-gray-300 px-2 py-1">
                    <p className="flex items-center justify-between gap-2 text-xs font-medium text-gray-700">
                      <span>{item.group.name ? `${item.group.name} · ${groupLabel(item.group)}` : groupLabel(item.group)}</span>
                      {item.group.is_optional && <Badge>Optional</Badge>}
                    </p>
                    <ul className="divide-y divide-gray-100">
                      {item.members.map((member: GoWorkoutExercise) => (
                        <ExerciseRow key={member.id} exercise={member} group={item.group} />
                      ))}
                    </ul>
                  </div>
                </li>
              ),
            )}
          </ul>
        </div>
      ))}
    </section>
  );
}

export default function WeekPlanView({ week }: { week: string }) {
  const router = useRouter();
  const [plan, setPlan] = useState<WeekPlan | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let cancelled = false;
    api
      .weekPlan(week)
      .then((loaded) => { if (!cancelled) setPlan(loaded); })
      .catch((reason: Error & { status?: number }) => {
        if (cancelled) return;
        if (reason.status === 401) router.replace(signInHref(`/plan/week?week=${week}`));
        else setError("Your week could not be loaded. Try again in a moment.");
      });
    return () => { cancelled = true; };
  }, [week, router]);

  const thisWeek = mondayOf(new Date());
  const strip = plan ? dayStrip(week, plan.entries) : [];
  const empty = plan && plan.entries.length === 0 && plan.orphans.length === 0;

  return (
    <div className="relative left-1/2 w-[calc(100vw-3rem)] max-w-[1600px] -translate-x-1/2 space-y-6">
      <header className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="text-2xl font-bold">Week of {weekRangeLabel(week)}</h1>
          {plan && (
            <p className="text-sm text-gray-600">
              Planned time {formatDuration(plan.totals.required_sec)}
              {plan.totals.with_optional_sec > plan.totals.required_sec && ` · ${formatDuration(plan.totals.with_optional_sec)} with optional`}
            </p>
          )}
        </div>
        <nav aria-label="Choose week" className="flex flex-wrap items-center gap-2 text-sm">
          <Link href={`/plan/week?week=${addDays(week, -7)}`} className="rounded-md border border-gray-300 px-3 py-1.5 hover:bg-gray-50">
            ← Previous week
          </Link>
          <Link
            href={`/plan/week?week=${thisWeek}`}
            aria-current={week === thisWeek ? "page" : undefined}
            className="rounded-md border border-gray-300 px-3 py-1.5 hover:bg-gray-50"
          >
            This week
          </Link>
          <Link href={`/plan/week?week=${addDays(week, 7)}`} className="rounded-md border border-gray-300 px-3 py-1.5 hover:bg-gray-50">
            Next week →
          </Link>
        </nav>
      </header>

      {error && <p role="alert" className="text-red-600">{error}</p>}
      {!plan && !error && <div className="h-40 animate-pulse rounded-lg bg-gray-100" aria-label="Loading your week" />}

      {plan && (
        <>
          <ol aria-label="Days" className="grid grid-cols-2 gap-2 sm:grid-cols-4 lg:grid-cols-7">
            {strip.map((day) => (
              <li key={day.date} className="min-w-0 rounded-md border border-gray-200 p-2">
                <p className="text-xs font-semibold text-gray-700">
                  {day.label} {Number(day.date.slice(8))}
                </p>
                {day.workouts.length === 0 ? (
                  <p className="text-xs text-gray-400">Rest</p>
                ) : (
                  <>
                    <ul className="text-xs text-gray-900">
                      {day.workouts.map((w) => (
                        <li key={w.scheduledWorkoutId} className="truncate">{w.name}</li>
                      ))}
                    </ul>
                    <p className="text-xs text-gray-500">{formatDuration(day.requiredSec)}</p>
                  </>
                )}
              </li>
            ))}
          </ol>

          {plan.orphans.length > 0 && (
            <div className="rounded-md border border-amber-300 bg-amber-50 p-3 text-sm text-amber-900">
              <p className="font-medium">Planned workouts that no longer exist</p>
              <ul className="mt-1 list-disc pl-5">
                {plan.orphans.map((o) => (
                  <li key={o.scheduled_workout_id ?? o.queued_workout_id}>
                    {o.date ? `${dayLabel(o.date)} ${Number(o.date.slice(8))}` : "This week, no day"}: {o.workout_name || "a deleted workout"}
                  </li>
                ))}
              </ul>
            </div>
          )}

          {empty ? (
            <div className="rounded-lg border border-dashed border-gray-300 p-8 text-center">
              <p className="font-medium text-gray-900">Nothing planned for this week.</p>
              <p className="mt-1 text-sm text-gray-600">
                Schedule workouts or add them to This Week in the Levitate app, and they show up here.
              </p>
            </div>
          ) : (
            <div className="flex gap-4 overflow-x-auto pb-4">
              {plan.entries.map((entry) => (
                <WorkoutColumn key={entry.workout_id} entry={entry} />
              ))}
            </div>
          )}
        </>
      )}
    </div>
  );
}
