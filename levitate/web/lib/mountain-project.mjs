// The Integrations page's Mountain Project card: importing a tick export (the
// CSV from the user's profile, Ticks → Export CSV) through the session proxy,
// first as a dry run to preview, then for real. How the preview and the result
// are worded, and where the imported days are on the week planner.

import { mondayOf } from "./week-plan.mjs";

/** The API refuses a tick export over 2 MB. */
export const MAX_TICK_EXPORT_BYTES = 2 * 1024 * 1024;

const TOO_LARGE = "That file is over 2 MB. A tick export is far smaller; check you chose the CSV from Mountain Project.";
const WEEKDAYS = ["Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"];
const MONTHS = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];

/** The import's path under /levitate/v1; a dry run writes nothing. */
export function importPath(dryRun) {
  return `/activities/import/mountain-project${dryRun ? "?dry_run=true" : ""}`;
}

/** Why file cannot be sent, or null: empty, or over the API's cap. */
export function tickFileProblem(file) {
  if (file.size === 0) return "That file is empty.";
  if (file.size > MAX_TICK_EXPORT_BYTES) return TOO_LARGE;
  return null;
}

function count(n, one, many = `${one}s`) {
  return `${n} ${n === 1 ? one : many}`;
}

/** "4 Oct 2026". */
function dateText(day) {
  const d = new Date(`${day}T00:00:00Z`);
  return `${d.getUTCDate()} ${MONTHS[d.getUTCMonth()]} ${d.getUTCFullYear()}`;
}

/**
 * What an import added, or a preview would add, in one paragraph: the climbs,
 * the days they go on, the file's dates, and the days already imported that
 * have nothing new. Says so plainly when nothing is new.
 */
export function importSummary(result) {
  if (!result.from) return "This file has no ticks to import.";
  const unchanged = result.days_unchanged;
  if (result.climbs_added === 0) {
    const prefix = result.dry_run ? "Nothing new to add" : "Nothing new was added";
    if (unchanged === 0) return `${prefix}.`;
    return `${prefix}: ${unchanged === 1 ? "the 1 day" : `all ${unchanged} days`} in this file ${unchanged === 1 ? "is" : "are"} already imported.`;
  }
  const climbs = count(result.climbs_added, "climb");
  const created = count(result.days_created, "new day");
  const updated = count(result.days_updated, "day");
  let what;
  if (result.days_created && result.days_updated) what = `${climbs}: ${created} and ${updated} already imported getting new climbs`;
  else if (result.days_created) what = `${climbs} on ${created}`;
  else what = `${climbs} on ${updated} already imported`;
  const range = result.from === result.to ? `on ${dateText(result.from)}` : `from ${dateText(result.from)} to ${dateText(result.to)}`;
  const rest = unchanged ? ` ${count(unchanged, "day")} already imported ${unchanged === 1 ? "has" : "have"} nothing new.` : "";
  return `${result.dry_run ? "" : "Imported "}${what}, ${range}.${rest}`;
}

/** Each day the import adds to: "Sat 10 Oct 2026 · Climbing: Red Rock", whether it is new, and its new routes. */
export function previewDays(result) {
  return result.days.map((day) => {
    const d = new Date(`${day.local_date}T00:00:00Z`);
    const climbs = count(day.climbs.length, "climb");
    return {
      key: day.external_id,
      title: `${WEEKDAYS[d.getUTCDay()]} ${dateText(day.local_date)} · ${day.name}`,
      note: day.created ? `new day · ${climbs}` : count(day.climbs.length, "new climb"),
      routes: day.climbs.map((c) => c.route_name),
    };
  });
}

/** "Row 7: …" for each row not imported. */
export function skippedLines(result) {
  return result.skipped.map((s) => `Row ${s.row}: ${s.reason}`);
}

/** The week planner on the latest day imported, else on the file's last date; null for an empty file. */
export function importedWeekHref(result) {
  const latest = result.days.reduce((max, d) => (d.local_date > max ? d.local_date : max), "") || result.to;
  return latest ? `/plan/week?week=${mondayOf(latest)}` : null;
}

/** The import's response ({ ok, status, text }) as a result, signed out, or an error to show. */
export function importOutcome(res) {
  if (res.ok) {
    try {
      return { kind: "result", result: JSON.parse(res.text) };
    } catch {
      return { kind: "error", message: "The server's answer could not be read. Try again in a moment." };
    }
  }
  if (res.status === 401) return { kind: "signed_out" };
  if (res.status === 413) return { kind: "error", message: TOO_LARGE };
  if (res.status === 400 && res.text) return { kind: "error", message: res.text };
  return { kind: "error", message: "The server did not accept it. Try again in a moment." };
}
