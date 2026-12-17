// The week planner's quick edits as requests through the session proxy:
// { method, path, body? }, path relative to /levitate/v1. Each changes only
// what it names: making an exercise optional sends is_optional and nothing
// else, and moving a day sends its notes back, as PUT replaces them.

import { addDays, dayLabel } from "./week-plan.mjs";

const MONTHS = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];

function shortDate(day) {
  return `${Number(day.slice(8))} ${MONTHS[Number(day.slice(5, 7)) - 1]}`;
}

/** Make an exercise optional, or required again. */
export function optionalRequest(workoutId, exercise) {
  return { method: "PATCH", path: `/my-workouts/${workoutId}/exercises/${exercise.id}`, body: { is_optional: !exercise.is_optional } };
}

export function removeExerciseRequest(workoutId, exerciseId) {
  return { method: "DELETE", path: `/my-workouts/${workoutId}/exercises/${exerciseId}` };
}

/** Schedule workoutId on date. */
export function addDayRequest(workoutId, date) {
  return { method: "POST", path: "/scheduled-workouts", body: { workout_id: workoutId, date } };
}

/** Take a scheduled day (a week-plan day) off. */
export function removeDayRequest(day) {
  return { method: "DELETE", path: `/scheduled-workouts/${day.scheduled_workout_id}` };
}

/** Move a scheduled day to date, keeping its notes. */
export function moveDayRequest(day, date) {
  return { method: "PUT", path: `/scheduled-workouts/${day.scheduled_workout_id}`, body: { date, notes: day.notes ?? null } };
}

/** Set a scheduled day's start time ("HH:MM"), or clear it with "" or null, keeping its day and notes. */
export function startTimeRequest(day, time) {
  return { method: "PUT", path: `/scheduled-workouts/${day.scheduled_workout_id}`, body: { date: day.date, start_time: time || null, notes: day.notes ?? null } };
}

/** Give one session of a This Week entry a day. */
export function assignQueueRequest(queuedWorkoutId, date) {
  return { method: "POST", path: `/queued-workouts/${queuedWorkoutId}/assign`, body: { date } };
}

/** Archive a workout; with unschedule, the plans that still hold it go first. */
export function archiveRequest(workoutId, unschedule) {
  return { method: "POST", path: `/my-workouts/${workoutId}/archive${unschedule ? "?unschedule=true" : ""}` };
}

export function unarchiveRequest(workoutId) {
  return { method: "POST", path: `/my-workouts/${workoutId}/unarchive` };
}

/**
 * What an archive answered: archived; blocked, with what still holds the
 * workout (a 409 carrying blockers); or an error with the server's text.
 */
export function archiveOutcome(status, text) {
  if (status >= 200 && status < 300) return { kind: "archived" };
  if (status === 409) {
    try {
      const body = JSON.parse(text);
      if (Array.isArray(body.blockers)) return { kind: "blocked", message: body.error ?? "", blockers: body.blockers };
    } catch {
      // A 409 without blockers is the workout having changed: an error like any other.
    }
  }
  return { kind: "error", message: text };
}

/** "Scheduled on Tue 22 Dec", "In This Week for the week of 20 Dec", "Repeats every week". */
export function blockerLabel(blocker) {
  if (blocker.kind === "scheduled") return `Scheduled on ${dayLabel(blocker.date)} ${shortDate(blocker.date)}`;
  if (blocker.kind === "queued") return `In This Week for the week of ${shortDate(blocker.week_start)}`;
  return "Repeats every week";
}

/** The days of the week from monday that entry is not scheduled on. */
export function freeDays(entry, monday) {
  const taken = new Set(entry.days.map((d) => d.date));
  return Array.from({ length: 7 }, (_, i) => addDays(monday, i)).filter((d) => !taken.has(d));
}

/** Workouts whose name contains query, ignoring case; all of them for a blank query. */
export function searchWorkouts(workouts, query) {
  const q = query.trim().toLowerCase();
  return q ? workouts.filter((w) => w.name.toLowerCase().includes(q)) : workouts;
}
