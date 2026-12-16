"use client";

import { useEffect, useState } from "react";
import { api, type GoWorkout } from "@/lib/api";
import { addDays, dayLabel } from "@/lib/week-plan.mjs";
import { addDayRequest, searchWorkouts, unarchiveRequest } from "@/lib/week-plan-edits.mjs";

type Edit = (req: { method: string; path: string; body?: unknown }, done: string, what: string) => Promise<boolean>;

/** A searchable list of the caller's workouts, adding one to a chosen day of the week. */
export function AddWorkoutPanel({ week, edit, onClose }: { week: string; edit: Edit; onClose: () => void }) {
  const [workouts, setWorkouts] = useState<GoWorkout[] | null>(null);
  const [failed, setFailed] = useState(false);
  const [query, setQuery] = useState("");
  const [day, setDay] = useState(week);

  useEffect(() => {
    api.myWorkouts().then(setWorkouts).catch(() => setFailed(true));
  }, []);

  const shown: GoWorkout[] = workouts ? searchWorkouts(workouts, query) : [];
  return (
    <section aria-labelledby="add-workout-heading" className="space-y-3 rounded-lg border border-gray-300 p-4">
      <div className="flex items-center justify-between gap-2">
        <h2 id="add-workout-heading" className="font-semibold">Add a workout to the week</h2>
        <button type="button" onClick={onClose} className="text-sm text-gray-600 hover:text-gray-900">Close</button>
      </div>
      <div className="flex flex-wrap gap-3 text-sm">
        <label className="flex items-center gap-2">
          Search
          <input
            type="search"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            className="rounded-md border border-gray-300 px-2 py-1"
            placeholder="Workout name"
          />
        </label>
        <label className="flex items-center gap-2">
          Day
          <select value={day} onChange={(e) => setDay(e.target.value)} className="rounded-md border border-gray-300 px-2 py-1">
            {Array.from({ length: 7 }, (_, i) => addDays(week, i)).map((d) => (
              <option key={d} value={d}>{dayLabel(d)} {Number(d.slice(8))}</option>
            ))}
          </select>
        </label>
      </div>
      {failed && <p role="alert" className="text-sm text-red-600">Your workouts could not be loaded.</p>}
      {!workouts && !failed && <p className="text-sm text-gray-500">Loading your workouts…</p>}
      {workouts && shown.length === 0 && <p className="text-sm text-gray-500">No workout matches.</p>}
      <ul className="max-h-64 divide-y divide-gray-100 overflow-y-auto">
        {shown.map((w) => (
          <li key={w.id} className="flex items-center justify-between gap-2 py-1.5 text-sm">
            <span className="min-w-0 truncate">{w.name}</span>
            <button
              type="button"
              onClick={() => void edit(addDayRequest(w.id, day), `Added ${w.name} on ${dayLabel(day)}.`, `add ${w.name}`)}
              className="shrink-0 rounded-md border border-gray-300 px-2 py-0.5 hover:bg-gray-50"
              aria-label={`Add ${w.name} on ${dayLabel(day)} ${Number(day.slice(8))}`}
            >
              Add
            </button>
          </li>
        ))}
      </ul>
    </section>
  );
}

/** The caller's archived workouts, each with Restore. */
export function ArchivedDrawer({ edit, onClose }: { edit: Edit; onClose: () => void }) {
  const [workouts, setWorkouts] = useState<GoWorkout[] | null>(null);
  const [failed, setFailed] = useState(false);
  const [version, setVersion] = useState(0);

  useEffect(() => {
    api.myWorkouts(true).then(setWorkouts).catch(() => setFailed(true));
  }, [version]);

  async function restore(w: GoWorkout) {
    if (await edit(unarchiveRequest(w.id), `Restored ${w.name}.`, `restore ${w.name}`)) setVersion((v) => v + 1);
  }

  return (
    <section aria-labelledby="archived-heading" className="space-y-3 rounded-lg border border-gray-300 p-4">
      <div className="flex items-center justify-between gap-2">
        <h2 id="archived-heading" className="font-semibold">Archived workouts</h2>
        <button type="button" onClick={onClose} className="text-sm text-gray-600 hover:text-gray-900">Close</button>
      </div>
      {failed && <p role="alert" className="text-sm text-red-600">Archived workouts could not be loaded.</p>}
      {!workouts && !failed && <p className="text-sm text-gray-500">Loading…</p>}
      {workouts && workouts.length === 0 && <p className="text-sm text-gray-500">Nothing is archived.</p>}
      <ul className="max-h-64 divide-y divide-gray-100 overflow-y-auto">
        {workouts?.map((w) => (
          <li key={w.id} className="flex items-center justify-between gap-2 py-1.5 text-sm">
            <span className="min-w-0 truncate">{w.name}</span>
            <button
              type="button"
              onClick={() => void restore(w)}
              className="shrink-0 rounded-md border border-gray-300 px-2 py-0.5 hover:bg-gray-50"
              aria-label={`Restore ${w.name}`}
            >
              Restore
            </button>
          </li>
        ))}
      </ul>
    </section>
  );
}
