"use client";

import { useEffect, useRef, useState } from "react";
import { api, GoSport, WeekActivity, WeekDoneOutside } from "@/lib/api";
import {
  activityForm,
  activityLine,
  activityRequest,
  defaultActivityDate,
  deleteActivityRequest,
  doneOutsideLines,
  sourceLink,
  sourceName,
} from "@/lib/activities.mjs";
import { climbLine, climbsSummary, durationRequest, routeLink } from "@/lib/climbs.mjs";
import { mondayOf } from "@/lib/week-plan.mjs";

type Edit = (req: { method: string; path: string; body?: unknown }, done: string, what: string) => Promise<boolean>;

/** Today in the browser's time zone, "YYYY-MM-DD": the day the user means by today. */
function localToday() {
  const now = new Date();
  return `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, "0")}-${String(now.getDate()).padStart(2, "0")}`;
}

/** A day's activities on the day strip; each opens its editor, and a day of climbing first expands to its climbs. */
export function DayActivities({
  activities,
  sports,
  onEdit,
  edit,
}: {
  activities: WeekActivity[];
  sports: GoSport[];
  onEdit: (a: WeekActivity) => void;
  edit: Edit;
}) {
  if (activities.length === 0) return null;
  return (
    <ul className="mt-1 space-y-0.5 text-xs" aria-label="Done outside workouts">
      {activities.map((a) => {
        const link = sourceLink(a);
        const source = link ? null : sourceName(a);
        return (
          <li key={a.id} data-activity-id={a.id}>
            {(a.climbs ?? []).length > 0 ? (
              <ClimbingDay activity={a} sports={sports} onEdit={onEdit} edit={edit} />
            ) : (
              <button
                type="button"
                onClick={() => onEdit(a)}
                className="w-full rounded border border-green-300 bg-green-50 px-1 py-0.5 text-left text-green-900 hover:bg-green-100"
                aria-label={`Edit ${activityLine(a, sports)}`}
              >
                {activityLine(a, sports)}
              </button>
            )}
            {link && (
              <a
                href={link.href}
                target="_blank"
                rel="noopener noreferrer"
                className="block px-1 font-bold text-gray-900 underline"
                aria-label={`${link.text}: ${a.name}`}
              >
                {link.text}
              </a>
            )}
            {source && (
              <span className="block px-1 text-gray-600" data-activity-source>
                From {source}
              </span>
            )}
          </li>
        );
      })}
    </ul>
  );
}

/**
 * A day of climbing: collapsed, its line and the hardest grade sent; expanded,
 * each climb (route, linked to its page, grade, style, pitches), the day's
 * duration to set (an import has none), and its editor.
 */
function ClimbingDay({ activity, sports, onEdit, edit }: { activity: WeekActivity; sports: GoSport[]; onEdit: (a: WeekActivity) => void; edit: Edit }) {
  const [open, setOpen] = useState(false);
  const [minutes, setMinutes] = useState(activity.duration_seconds == null ? "" : String(Math.round(activity.duration_seconds / 60)));
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const line = activityLine(activity, sports);
  const summary = climbsSummary(activity.climbs);
  const listId = `climbs-${activity.id}`;

  async function saveDuration(event: React.FormEvent) {
    event.preventDefault();
    const result = durationRequest(activity, minutes);
    if (!result.ok || !result.req) {
      setError(result.error ?? "Check the minutes.");
      return;
    }
    setError(null);
    setBusy(true);
    await edit(result.req, `Saved the duration of ${activity.name}.`, `save the duration of ${activity.name}`);
    setBusy(false);
  }

  return (
    <div className="rounded border border-green-300 bg-green-50 text-green-900">
      <button
        type="button"
        onClick={() => setOpen((o) => !o)}
        aria-expanded={open}
        aria-controls={listId}
        className="w-full px-1 py-0.5 text-left hover:bg-green-100"
      >
        <span className="block">{line}</span>
        <span className="block text-green-800" data-climbs-summary>{summary}</span>
      </button>
      {open && (
        <div id={listId} className="space-y-1.5 border-t border-green-200 p-1">
          <ol className="space-y-1" aria-label={`Climbs on ${activity.name}`}>
            {activity.climbs.map((c) => {
              const href = routeLink(c);
              return (
                <li key={c.id}>
                  {href ? (
                    <a href={href} target="_blank" rel="noopener noreferrer" className="font-medium underline hover:text-green-700">
                      {c.route_name}
                    </a>
                  ) : (
                    <span className="font-medium">{c.route_name}</span>
                  )}
                  <span className="block text-green-800">{climbLine(c)}</span>
                </li>
              );
            })}
          </ol>
          <form onSubmit={saveDuration} className="flex flex-wrap items-end gap-1">
            <label className="min-w-0 flex-1">
              <span className="block font-medium">Duration (minutes)</span>
              <input
                inputMode="numeric"
                value={minutes}
                onChange={(e) => setMinutes(e.target.value)}
                className="w-full rounded border border-gray-300 bg-white px-1 py-0.5 text-gray-900"
              />
            </label>
            <button type="submit" disabled={busy} className="rounded bg-gray-900 px-2 py-0.5 font-medium text-white hover:bg-gray-700">
              Save
            </button>
          </form>
          {error && <p role="alert" className="text-red-700">{error}</p>}
          <button type="button" onClick={() => onEdit(activity)} className="underline hover:text-green-700" aria-label={`Edit ${line}`}>
            Edit…
          </button>
        </div>
      )}
    </div>
  );
}

/**
 * Adding an activity, or editing one (activity set): sport, name, date,
 * duration, distance and notes. An edit can change what PATCH takes (sport,
 * name, duration, notes), and delete the activity after a confirm.
 */
export function ActivityPanel({
  week,
  sports,
  activity,
  edit,
  onClose,
}: {
  week: string;
  sports: GoSport[];
  activity: WeekActivity | null;
  edit: Edit;
  onClose: () => void;
}) {
  const [form, setForm] = useState(() => activityForm(activity, defaultActivityDate(week, localToday())));
  const [error, setError] = useState<string | null>(null);
  const [confirming, setConfirming] = useState(false);
  const [busy, setBusy] = useState(false);
  // The week's activities carry no notes, so an edit reads them from the
  // activity. Until they have loaded, or the user has typed notes of their
  // own, Save leaves notes out rather than overwrite the saved ones.
  const [notesLoad, setNotesLoad] = useState<"loading" | "loaded" | "failed">(activity ? "loading" : "loaded");
  const notesEdited = useRef(false);

  useEffect(() => {
    if (!activity) return;
    let cancelled = false;
    api
      .activity(activity.id)
      .then((full) => {
        if (cancelled) return;
        // Notes the user started typing meanwhile are theirs; keep them.
        if (!notesEdited.current) setForm((f) => ({ ...f, notes: full.notes ?? "" }));
        setNotesLoad("loaded");
      })
      .catch(() => { if (!cancelled) setNotesLoad("failed"); });
    return () => { cancelled = true; };
  }, [activity]);

  const set = (field: keyof typeof form) => (e: React.ChangeEvent<HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement>) => {
    if (field === "notes") notesEdited.current = true;
    setForm((f) => ({ ...f, [field]: e.target.value }));
  };

  async function save(event: React.FormEvent) {
    event.preventDefault();
    const result = activityRequest(form, activity, { notesKnown: notesLoad === "loaded" || notesEdited.current });
    if (!result.ok || !result.req) {
      setError(result.error ?? "Check the form.");
      return;
    }
    setError(null);
    setBusy(true);
    const name = form.name.trim();
    const outside = !activity && mondayOf(form.date) !== week ? ` It is in the week of ${mondayOf(form.date)}.` : "";
    const ok = await edit(result.req, activity ? `Saved ${name}.` : `Added ${name}.${outside}`, activity ? `save ${name}` : `add ${name}`);
    setBusy(false);
    if (ok) onClose();
  }

  async function remove() {
    if (!activity) return;
    setBusy(true);
    const ok = await edit(deleteActivityRequest(activity), `Deleted ${activity.name}.`, `delete ${activity.name}`);
    setBusy(false);
    if (ok) onClose();
  }

  const title = activity ? `Edit ${activity.name}` : "Add activity";
  const input = "w-full rounded border border-gray-300 px-2 py-1 disabled:bg-gray-100 disabled:text-gray-500";
  return (
    <section aria-label={title} className="space-y-3 rounded-lg border border-gray-300 bg-white p-4 text-sm shadow-sm">
      <div className="flex items-center justify-between gap-2">
        <h2 className="font-semibold">{title}</h2>
        <button type="button" onClick={onClose} className="text-gray-500 hover:text-gray-900" aria-label="Close">
          ×
        </button>
      </div>
      <p className="text-xs text-gray-600">Something done outside a workout, like a ride or a day of climbing. It counts in the week apart from what is planned.</p>
      <form onSubmit={save} className="grid gap-3 sm:grid-cols-2">
        <label className="space-y-1">
          <span className="block text-xs font-medium text-gray-700">Sport</span>
          <select value={form.sport} onChange={set("sport")} className={input}>
            <option value="">Choose…</option>
            {sports.map((s) => (
              <option key={s.name} value={s.name}>{s.label}</option>
            ))}
          </select>
        </label>
        <label className="space-y-1">
          <span className="block text-xs font-medium text-gray-700">Name</span>
          <input value={form.name} onChange={set("name")} className={input} placeholder="Morning ride" />
        </label>
        <label className="space-y-1">
          <span className="block text-xs font-medium text-gray-700">Date</span>
          <input type="date" value={form.date} onChange={set("date")} disabled={Boolean(activity)} className={input} />
        </label>
        <label className="space-y-1">
          <span className="block text-xs font-medium text-gray-700">Duration (minutes)</span>
          <input inputMode="numeric" value={form.minutes} onChange={set("minutes")} className={input} />
        </label>
        <label className="space-y-1">
          <span className="block text-xs font-medium text-gray-700">Distance (km, optional)</span>
          <input inputMode="decimal" value={form.km} onChange={set("km")} disabled={Boolean(activity)} className={input} />
        </label>
        <label className="space-y-1 sm:col-span-2">
          <span className="block text-xs font-medium text-gray-700">Notes (optional)</span>
          <textarea value={form.notes} onChange={set("notes")} rows={2} className={input} />
          {notesLoad === "failed" && (
            <span className="block text-xs text-amber-900">Its notes could not be loaded. Saving keeps them as they are unless you type new ones.</span>
          )}
        </label>
        {activity && <p className="text-xs text-gray-500 sm:col-span-2">The date and distance cannot be changed; delete the activity and add it again instead.</p>}
        {sports.length === 0 && <p className="text-xs text-amber-900 sm:col-span-2">The list of sports could not be loaded. Try again in a moment.</p>}
        {error && <p role="alert" className="text-red-700 sm:col-span-2">{error}</p>}
        <div className="flex flex-wrap items-center gap-2 sm:col-span-2">
          <button type="submit" disabled={busy} className="rounded-md bg-gray-900 px-3 py-1.5 font-medium text-white hover:bg-gray-700">
            {activity ? "Save" : "Add activity"}
          </button>
          <button type="button" onClick={onClose} className="rounded-md border border-gray-300 px-3 py-1.5 hover:bg-gray-50">
            Cancel
          </button>
          {activity &&
            (confirming ? (
              <span role="group" aria-label={`Delete ${activity.name}?`} className="ml-auto flex items-center gap-2 rounded bg-red-50 p-1.5">
                Delete {activity.name}?
                <button type="button" disabled={busy} onClick={() => void remove()} className="rounded bg-red-700 px-2 py-0.5 font-medium text-white">
                  Delete
                </button>
                <button type="button" onClick={() => setConfirming(false)} className="rounded border border-gray-300 px-2 py-0.5">
                  Keep it
                </button>
              </span>
            ) : (
              <button type="button" onClick={() => setConfirming(true)} className="ml-auto rounded-md px-3 py-1.5 text-red-700 hover:bg-red-50">
                Delete…
              </button>
            ))}
        </div>
      </form>
    </section>
  );
}

/** The totals panel's "Done outside workouts": the week's activities by sport. */
export function DoneOutside({ done, sports }: { done: WeekDoneOutside | undefined; sports: GoSport[] }) {
  const { total, rows } = doneOutsideLines(done, sports);
  return (
    <div className="space-y-1 border-t border-gray-200 pt-3 text-sm" data-done-outside>
      <h3 id="done-outside-heading" className="font-semibold">Done outside workouts</h3>
      {total ? (
        <>
          <p className="text-xs text-gray-600">{total}</p>
          <ul className="space-y-0.5">
            {rows.map((r: { sport: string; label: string; text: string }) => (
              <li key={r.sport} className="flex justify-between gap-2">
                <span>{r.label}</span>
                <span className="tabular-nums text-gray-700">{r.text}</span>
              </li>
            ))}
          </ul>
        </>
      ) : (
        <p className="text-xs text-gray-500">Nothing this week. Use Add activity for a ride, a run or a day of climbing.</p>
      )}
    </div>
  );
}
