// The Integrations page: what each provider's card says, from
// GET /integrations, and connecting and disconnecting as requests through
// the session proxy. Connecting is each integration's own flow; until it is
// wired, an available provider offers a disabled Connect.

/** Providers whose connect flow is wired: their Connect is enabled. */
const CONNECTABLE = new Set(["google_calendar"]);

/** What a provider's card explains beyond its state. */
const NOTES = {
  google_calendar: {
    connected: ["Your scheduled workouts go on a calendar named Levitate in your Google Calendar."],
    always: [
      "Moving a workout's event to another day or time moves the workout here; deleting the event unschedules it. Other edits (its title, description or length) are put back.",
      "Levitate writes only to its own Levitate calendar and reads nothing else in your account.",
    ],
  },
};

const MONTHS = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];

/**
 * A provider's card: its state in words, a tone for the badge, the reason a
 * connection needs reconnecting, whether Connect shows (and disabled), and
 * whether it can be disconnected.
 */
export function integrationCard(p) {
  const offer = !p.available ? "hidden" : CONNECTABLE.has(p.provider) ? "enabled" : "disabled";
  if (p.connected && p.status === "needs_reconnect") {
    return { state: "Needs reconnecting", tone: "amber", reason: p.last_error ?? null, connect: offer, disconnect: true };
  }
  if (p.connected) {
    return { state: p.account_name ? `Connected as ${p.account_name}` : "Connected", tone: "green", reason: null, connect: "hidden", disconnect: true };
  }
  if (!p.available) return { state: "Not available here", tone: "gray", reason: null, connect: "hidden", disconnect: false };
  return { state: "Not connected", tone: "gray", reason: null, connect: offer, disconnect: false };
}

/** The lines a provider's card explains: what connecting does, and once connected, where things go. */
export function integrationNotes(p) {
  const notes = NOTES[p.provider];
  if (!notes || (!p.available && !p.connected)) return [];
  return [...(p.connected ? notes.connected : []), ...notes.always];
}

/** Whether disconnecting asks to delete what the integration made there too. */
export function asksToDeleteCalendar(provider) {
  return provider === "google_calendar";
}

/** Starts a provider's connect: the API answers with the provider's consent page, { url }. */
export function connectRequest(provider) {
  return { method: "GET", path: `/integrations/${provider.replaceAll("_", "-")}/connect` };
}

/** Google's answer on the redirect page, only the parts the API reads. */
function answer(search) {
  const params = new URLSearchParams(search);
  const out = new URLSearchParams();
  for (const key of ["code", "state", "error"]) {
    const value = params.get(key);
    if (value) out.set(key, value);
  }
  return out.toString();
}

/** Finishes a connect with Google's answer (the redirect page's query), through the session proxy. */
export function callbackRequest(provider, search) {
  return { method: "GET", path: `/integrations/${provider.replaceAll("_", "-")}/callback?${answer(search)}` };
}

/**
 * The app's link for Google's answer, when the redirect page has no web
 * session: a connect started in the iOS app, whose sign-in sheet keeps no
 * cookies. The app's sheet ends on it and finishes the connect itself.
 */
export function appCallbackURL(provider, search) {
  return `levitate://integrations/${provider.replaceAll("_", "-")}/callback?${answer(search)}`;
}

/** What the redirect page says when the API refused Google's answer. */
export function callbackFailure(status, text) {
  if (status === 404) return "Google Calendar is not available here.";
  if (status === 400) return text || "Google Calendar access was not granted.";
  return "Google Calendar could not be connected. Try again in a moment.";
}

/** "Last synced 17 Dec 2026, 08:05" in timeZone (the browser's by default), or "Never synced". */
export function lastSyncText(at, timeZone) {
  if (!at) return "Never synced";
  const parts = Object.fromEntries(
    new Intl.DateTimeFormat("en-GB", { timeZone, year: "numeric", month: "numeric", day: "numeric", hour: "2-digit", minute: "2-digit", hourCycle: "h23" })
      .formatToParts(new Date(at))
      .map((p) => [p.type, p.value]),
  );
  return `Last synced ${Number(parts.day)} ${MONTHS[Number(parts.month) - 1]} ${parts.year}, ${parts.hour}:${parts.minute}`;
}

/** Disconnects provider; deleteCalendar also deletes the calendar it made (Google Calendar's Levitate calendar). */
export function disconnectRequest(provider, deleteCalendar = false) {
  return { method: "DELETE", path: `/integrations/${provider}${deleteCalendar ? "?delete_calendar=true" : ""}` };
}
