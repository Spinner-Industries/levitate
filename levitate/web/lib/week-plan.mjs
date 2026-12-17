// The week planner's data shaping: week dates, day and time labels, and a
// compact prescription for each exercise. Dates are "YYYY-MM-DD" days, read
// in UTC so a day never shifts with the browser's time zone.

const DAY = 24 * 60 * 60 * 1000;
const WEEKDAYS = ["Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"];
const MONTHS = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];
const ISO_DAY = /^\d{4}-\d{2}-\d{2}$/;

function toDate(day) {
  return new Date(`${day}T00:00:00Z`);
}

function toDay(date) {
  return date.toISOString().slice(0, 10);
}

/** The Monday of the week that day (a "YYYY-MM-DD" day or a Date, read in UTC) falls in. */
export function mondayOf(day) {
  const date = typeof day === "string" ? toDate(day) : day;
  const sinceMonday = (date.getUTCDay() + 6) % 7;
  return toDay(new Date(Date.UTC(date.getUTCFullYear(), date.getUTCMonth(), date.getUTCDate()) - sinceMonday * DAY));
}

/** The week a ?week= value names, as its Monday; null when it is not a real day. */
export function weekParam(raw) {
  if (typeof raw !== "string" || !ISO_DAY.test(raw)) return null;
  const date = toDate(raw);
  if (Number.isNaN(date.getTime()) || toDay(date) !== raw) return null;
  return mondayOf(date);
}

export function addDays(day, n) {
  return toDay(new Date(toDate(day).getTime() + n * DAY));
}

/** "Mon" for a day. */
export function dayLabel(day) {
  return WEEKDAYS[toDate(day).getUTCDay()];
}

/** "14 – 20 Dec 2026", or "28 Dec – 3 Jan 2027" across months. */
export function weekRangeLabel(monday) {
  const start = toDate(monday);
  const end = toDate(addDays(monday, 6));
  const endText = `${end.getUTCDate()} ${MONTHS[end.getUTCMonth()]} ${end.getUTCFullYear()}`;
  if (start.getUTCMonth() === end.getUTCMonth()) return `${start.getUTCDate()} – ${endText}`;
  return `${start.getUTCDate()} ${MONTHS[start.getUTCMonth()]} – ${endText}`;
}

/** "45 min", "1 h 5 min", "2 h", rounded to the minute. */
export function formatDuration(seconds) {
  const minutes = Math.round((seconds ?? 0) / 60);
  const h = Math.floor(minutes / 60);
  const m = minutes % 60;
  if (h === 0) return `${m} min`;
  return m === 0 ? `${h} h` : `${h} h ${m} min`;
}

function joinWords(words) {
  if (words.length <= 1) return words.join("");
  return `${words.slice(0, -1).join(", ")} and ${words.at(-1)}`;
}

/** The line a workout on more than one day carries, or null. */
export function multiDayLine(days) {
  const labels = days.map((d) => dayLabel(d.date));
  if (labels.length < 2) return null;
  const which = labels.length === 2 ? "both days" : `all ${labels.length} days`;
  return `On ${joinWords(labels)}: changes apply to ${which}.`;
}

function seconds(sec) {
  if (sec < 60) return `${sec} s`;
  const m = Math.floor(sec / 60);
  const s = sec % 60;
  return s === 0 ? `${m} min` : `${m} min ${s} s`;
}

/** One set as "8-10 @ 60 kg", "30 s" or "12 @ bodyweight". */
export function setShape(set, exercise) {
  let work = "";
  if (set.duration_sec != null) work = seconds(set.duration_sec);
  else if (set.reps_lo != null && set.reps_hi != null) work = set.reps_lo === set.reps_hi ? `${set.reps_lo}` : `${set.reps_lo}-${set.reps_hi}`;
  else if (set.reps_lo != null || set.reps_hi != null) work = `${set.reps_lo ?? set.reps_hi}`;
  else if (exercise?.suggested_reps != null) work = `${exercise.suggested_reps}`;
  else if (exercise?.suggested_duration != null) work = seconds(exercise.suggested_duration);
  let load = "";
  if (set.target_weight != null) load = `${set.target_weight} ${set.target_weight_unit ?? "lb"}`;
  else if (set.weight_hint) load = set.weight_hint;
  return load ? `${work} @ ${load}` : work;
}

function shapes(exercise, sets) {
  const each = sets.map((s) => setShape(s, exercise));
  return each.every((s) => s === each[0]) ? { uniform: true, text: each[0] } : { uniform: false, text: each.join(", ") };
}

function sided(exercise, text) {
  return text && exercise.laterality === "unilateral" ? `${text} each side` : text;
}

/**
 * A compact prescription: "3 x 8-10 @ 60 kg", "3 x 30 s", "10, 8, 6",
 * "5 min", "8 x 20 s on / 10 s off". In a group, one round's set; the group
 * box carries the rounds.
 */
export function prescription(exercise, group) {
  if (exercise.exercise_type === "interval" && exercise.interval) {
    const { work_duration_sec: work, rest_duration_sec: rest, rounds } = exercise.interval;
    return `${rounds} x ${seconds(work)} on / ${seconds(rest)} off`;
  }
  const sets = exercise.sets ?? [];
  if (sets.length > 0) {
    const { uniform, text } = shapes(exercise, sets);
    if (group || !uniform) return sided(exercise, text);
    return sided(exercise, sets.length === 1 ? text : `${sets.length} x ${text}`);
  }
  if (exercise.suggested_reps != null) {
    const n = exercise.suggested_sets ?? 1;
    return sided(exercise, group || n === 1 ? `${exercise.suggested_reps}` : `${n} x ${exercise.suggested_reps}`);
  }
  if (exercise.suggested_duration != null) {
    const text = seconds(exercise.suggested_duration);
    return sided(exercise, exercise.cardio?.modality && exercise.cardio.modality !== "any" ? `${text} · ${exercise.cardio.modality}` : text);
  }
  if (exercise.suggested_distance != null) return `${exercise.suggested_distance} ${exercise.distance_unit ?? ""}`.trim();
  return "";
}

/** "Superset · 3 rounds" or "Choose one". */
export function groupLabel(group) {
  if (group.group_kind === "choice") return "Choose one";
  const rounds = Math.max(group.rounds ?? 1, 1);
  return `Superset · ${rounds} ${rounds === 1 ? "round" : "rounds"}`;
}

function bySortOrder(a, b) {
  return (a.sort_order ?? 0) - (b.sort_order ?? 0);
}

/**
 * @typedef {{ kind: "exercise", exercise: any } | { kind: "group", group: any, members: any[] }} SectionItem
 */

/**
 * The workout's sections in order, each with its items: standalone
 * exercises and groups in one order, a group sitting at its lowest member
 * (as the apps lay a section out). Empty sections are left out.
 *
 * @returns {{ section: any, items: SectionItem[] }[]}
 */
export function sectionItems(workout) {
  const sections = [...(workout.sections ?? [])].sort(bySortOrder);
  const sectionOf = (item) => {
    const byId = sections.find((s) => s.id === item.section_id);
    if (byId) return byId.id;
    return sections.find((s) => s.name.toLowerCase() === (item.section ?? "").toLowerCase())?.id ?? null;
  };
  const exercises = [...(workout.exercises ?? [])].sort(bySortOrder);
  return sections
    .map((section) => {
      const positioned = exercises
        .filter((e) => !e.superset_id && sectionOf(e) === section.id)
        .map((e) => ({ at: e.sort_order ?? 0, item: /** @type {SectionItem} */ ({ kind: "exercise", exercise: e }) }));
      for (const group of workout.supersets ?? []) {
        if (sectionOf(group) !== section.id) continue;
        const members = exercises.filter((e) => e.superset_id === group.id);
        positioned.push({ at: members[0]?.sort_order ?? Number.MAX_SAFE_INTEGER, item: /** @type {SectionItem} */ ({ kind: "group", group, members }) });
      }
      positioned.sort((a, b) => a.at - b.at);
      return { section, items: positioned.map((p) => p.item) };
    })
    .filter((s) => s.items.length > 0);
}

/**
 * The seven days of the week from monday, each with the workouts scheduled
 * on it and their estimated time, required and with optional work.
 */
export function dayStrip(monday, entries) {
  return Array.from({ length: 7 }, (_, i) => {
    const date = addDays(monday, i);
    const workouts = [];
    let requiredSec = 0;
    let withOptionalSec = 0;
    for (const entry of entries) {
      for (const day of entry.days) {
        if (day.date !== date) continue;
        workouts.push({ workoutId: entry.workout_id, name: entry.workout.name, scheduledWorkoutId: day.scheduled_workout_id, startTime: day.start_time ?? null });
        requiredSec += entry.estimate?.required_sec ?? 0;
        withOptionalSec += entry.estimate?.with_optional_sec ?? 0;
      }
    }
    // Workouts for the day as a whole first, then by start time.
    workouts.sort((a, b) => (a.startTime ?? "").localeCompare(b.startTime ?? ""));
    return { date, label: dayLabel(date), workouts, requiredSec, withOptionalSec };
  });
}
