// Activities on the week planner: things done outside a workout (a ride, a
// day of climbing). How each is worded, the add and edit forms as requests
// through the session proxy ({ method, path, body? }, path relative to
// /levitate/v1), and the totals' "Done outside workouts".

import { addDays, formatDuration } from "./week-plan.mjs";

/** The sport's label from the sports list, else its name in words. */
export function sportLabel(sport, sports) {
  const found = (sports ?? []).find((s) => s.name === sport);
  if (found) return found.label;
  const words = sport.replace(/_/g, " ");
  return words.charAt(0).toUpperCase() + words.slice(1);
}

/** "800 m", "25 km", "12.5 km"; "" for none. */
export function formatDistance(meters) {
  if (meters == null) return "";
  if (meters < 1000) return `${Math.round(meters)} m`;
  return `${Math.round(meters / 100) / 10} km`;
}

/** "Cycling · Morning ride · 1 h · 25 km", leaving out what it lacks. */
export function activityLine(activity, sports) {
  const parts = [sportLabel(activity.sport, sports), activity.name];
  if (activity.duration_seconds != null) parts.push(formatDuration(activity.duration_seconds));
  if (activity.distance_meters != null) parts.push(formatDistance(activity.distance_meters));
  return parts.join(" · ");
}

const SOURCES = { strava: "Strava", mountain_project: "Mountain Project", apple_health: "Apple Health", wahoo: "Wahoo" };

/**
 * An imported activity's link back to its source: { href, text } with the
 * wording Strava's brand guidelines ask for ("View on Strava"); null for a
 * manual activity or one without a web page.
 */
export function sourceLink(activity) {
  const name = SOURCES[activity.source];
  if (!name || !activity.external_url) return null;
  let url;
  try {
    url = new URL(activity.external_url);
  } catch {
    return null;
  }
  if (url.protocol !== "https:" && url.protocol !== "http:") return null;
  return { href: activity.external_url, text: `View on ${name}` };
}

/**
 * Where an imported activity came from, as a small label ("Apple Health"),
 * when it has no web page to link back to; null for a manual one, or one
 * whose link says it.
 */
export function sourceLabel(activity) {
  const name = SOURCES[activity.source];
  return name && !sourceLink(activity) ? name : null;
}

/** The activities on date, in the order the week lists them. */
export function activitiesOn(activities, date) {
  return (activities ?? []).filter((a) => a.local_date === date);
}

/** The date a new activity starts on: today when it is in the week, else the week's Monday. */
export function defaultActivityDate(monday, today) {
  return today >= monday && today <= addDays(monday, 6) ? today : monday;
}

/** The form's fields for activity (to edit), or empty on date (to add). */
export function activityForm(activity, date = "") {
  if (!activity) return { sport: "", name: "", date, minutes: "", km: "", notes: "" };
  return {
    sport: activity.sport,
    name: activity.name,
    date: activity.local_date,
    minutes: activity.duration_seconds == null ? "" : String(Math.round(activity.duration_seconds / 60)),
    km: activity.distance_meters == null ? "" : String(Math.round(activity.distance_meters / 10) / 100),
    notes: activity.notes ?? "",
  };
}

/**
 * The form as a request: a POST of a manual activity, or, given existing, a
 * PATCH of what an edit may change (sport, name, duration, notes; an empty
 * duration keeps the stored one). { ok: false, error } when a field is wrong.
 * The API keeps the date as local_date; started_at, which it also needs, is
 * that day's noon in UTC. An edit sends notes only when notesKnown: the week
 * carries no notes, so until the activity's own have loaded (or the user has
 * typed some) the form's empty notes would overwrite the saved ones.
 *
 * @param {{ sport: string, name: string, date: string, minutes: string, km: string, notes: string }} form
 * @param {{ id: string } | null} [existing]
 * @param {{ notesKnown?: boolean }} [options]
 */
export function activityRequest(form, existing = null, { notesKnown = true } = {}) {
  const name = form.name.trim();
  if (!form.sport) return { ok: false, error: "Choose a sport." };
  if (!name) return { ok: false, error: "Give it a name." };
  if (!form.date) return { ok: false, error: "Choose a date." };
  const minutes = form.minutes.trim();
  if (minutes && !/^\d+$/.test(minutes)) return { ok: false, error: "Minutes must be a whole number, 0 or more." };
  const km = form.km.trim();
  if (km && !(/^\d+(\.\d+)?$/.test(km))) return { ok: false, error: "Distance must be a number of kilometres, 0 or more." };
  const duration = minutes ? Number(minutes) * 60 : null;
  if (existing) {
    /** @type {{ sport: string, name: string, notes?: string, duration_seconds?: number }} */
    const body = { sport: form.sport, name };
    if (notesKnown) body.notes = form.notes;
    if (duration != null) body.duration_seconds = duration;
    return { ok: true, req: { method: "PATCH", path: `/activities/${existing.id}`, body } };
  }
  return {
    ok: true,
    req: {
      method: "POST",
      path: "/activities",
      body: {
        sport: form.sport,
        name,
        started_at: `${form.date}T12:00:00Z`,
        local_date: form.date,
        duration_seconds: duration,
        distance_meters: km ? Math.round(Number(km) * 1000) : null,
        notes: form.notes.trim() || null,
      },
    },
  };
}

export function deleteActivityRequest(activity) {
  return { method: "DELETE", path: `/activities/${activity.id}` };
}

function sessions(n) {
  return `${n} ${n === 1 ? "session" : "sessions"}`;
}

/** totals.done_outside in words: the week's total, and one line per sport. */
export function doneOutsideLines(done, sports) {
  if (!done || done.sessions === 0) return { total: null, rows: [] };
  const withTime = (n, sec) => (sec > 0 ? `${sessions(n)} · ${formatDuration(sec)}` : sessions(n));
  return {
    total: withTime(done.sessions, done.duration_sec),
    rows: done.by_sport.map((row) => ({
      sport: row.sport,
      label: sportLabel(row.sport, sports),
      text: row.distance_meters > 0 ? `${withTime(row.sessions, row.duration_sec)} · ${formatDistance(row.distance_meters)}` : withTime(row.sessions, row.duration_sec),
    })),
  };
}

/** The sessions done outside a workout in area this week. */
export function outsideSessions(done, area) {
  return done?.by_body_area?.find((r) => r.area === area)?.sessions ?? 0;
}
