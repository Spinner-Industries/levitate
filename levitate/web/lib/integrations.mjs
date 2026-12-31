// The Integrations page: what each provider's card says, from
// GET /integrations, connecting and disconnecting as requests through the
// session proxy, and the result a connect flow comes back with.

const MONTHS = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];

/** Providers whose connect flow is wired; any other available one offers a disabled Connect. */
const CONNECTABLE = new Set(["strava", "google_calendar", "wahoo"]);

/** Providers that import activities, whose card shows the first import's progress. */
const IMPORTS = new Set(["strava", "wahoo"]);

/** What a provider's card explains beyond its state. */
const NOTES = {
  apple_health: {
    notConnected: [
      "Apple Health is read on your iPhone. In the Levitate app, open Profile → Settings → Integrations and connect Apple Health; its workouts then show here.",
    ],
  },
  google_calendar: {
    connected: ["Your scheduled workouts go on a calendar named Levitate in your Google Calendar."],
    always: [
      "Moving a workout's event to another day or time moves the workout here; deleting the event unschedules it. Other edits (its title, description or length) are put back.",
      "Levitate writes only to its own Levitate calendar and reads nothing else in your account.",
    ],
  },
};

/**
 * A provider's card: its state in words, a tone for the badge, the reason a
 * connection needs reconnecting or its last sync stopped, the first
 * import's progress, whether Connect shows (enabled or disabled), and
 * whether it can be disconnected.
 */
export function integrationCard(p) {
  // A device provider (Apple Health) is connected from the iPhone app, never here.
  if (p.kind === "device") {
    if (!p.connected) return { state: "Set up in the Levitate iPhone app", tone: "gray", reason: null, importing: null, connect: "hidden", disconnect: false };
    return { state: "Connected", tone: p.last_error ? "amber" : "green", reason: p.last_error ?? null, importing: null, connect: "hidden", disconnect: true };
  }
  const offer = !p.available ? "hidden" : CONNECTABLE.has(p.provider) ? "enabled" : "disabled";
  if (p.connected && p.status === "needs_reconnect") {
    return { state: "Needs reconnecting", tone: "amber", reason: p.last_error ?? null, importing: null, connect: offer, disconnect: true };
  }
  if (p.connected) {
    const count = p.imported_count ?? 0;
    return {
      state: p.account_name ? `Connected as ${p.account_name}` : "Connected",
      tone: p.last_error ? "amber" : "green",
      reason: p.last_error ?? null,
      importing: p.importing && IMPORTS.has(p.provider) ? `Importing your last 90 days from ${p.name}… ${count} ${count === 1 ? "activity" : "activities"} so far.` : null,
      connect: "hidden",
      disconnect: true,
    };
  }
  if (!p.available) return { state: "Not set up here", tone: "gray", reason: null, importing: null, connect: "hidden", disconnect: false };
  return { state: "Not connected", tone: "gray", reason: null, importing: null, connect: offer, disconnect: false };
}

/**
 * Where Connect goes: the API's connect, through the session proxy, which
 * redirects to the provider. includePrivate also asks for the activities the
 * user keeps private there.
 */
export function connectHref(provider, includePrivate) {
  return `/session-api/integrations/${provider}/connect${includePrivate ? "?include_private=true" : ""}`;
}

const FAILURES = {
  denied: "you did not allow Levitate access.",
  missing_scope: "Levitate needs permission to read your activities. Connect again and leave that box ticked.",
  invalid_state: "the sign-in took too long or was already used. Try again.",
  expired: "the sign-in took too long or was already used. Try again.",
  unavailable: "it is not set up on this server.",
};

/**
 * The connect flow's result, from the ?provider=…&result=… it returns to the
 * page with: { ok, message } naming the account connected or why it was
 * not; null when the URL carries none.
 */
export function connectResult(params, providers) {
  const provider = (providers ?? []).find((p) => p.provider === params.get("provider"));
  const result = params.get("result");
  if (!provider || !result) return null;
  if (result === "connected") {
    return { ok: true, message: provider.account_name ? `Connected ${provider.name} as ${provider.account_name}.` : `Connected ${provider.name}.` };
  }
  return { ok: false, message: `${provider.name} was not connected: ${FAILURES[result] ?? "something went wrong. Try again."}` };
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

/**
 * Disconnects provider; deleteCalendar also deletes the calendar it made (Google Calendar's Levitate calendar),
 * deleteActivities the activities it imported (Apple Health's workouts, Strava's and Wahoo's rides).
 */
export function disconnectRequest(provider, deleteCalendar = false, deleteActivities = false) {
  const query = deleteCalendar ? "?delete_calendar=true" : deleteActivities ? "?delete_activities=true" : "";
  return { method: "DELETE", path: `/integrations/${provider}${query}` };
}

/** The lines a provider's card explains: what connecting does, and once connected, where things go. */
export function integrationNotes(p) {
  const notes = NOTES[p.provider];
  if (!notes || (!p.available && !p.connected)) return [];
  return [...((p.connected ? notes.connected : notes.notConnected) ?? []), ...(notes.always ?? [])];
}

/** Whether disconnecting asks to delete what the integration made there too. */
export function asksToDeleteCalendar(provider) {
  return provider === "google_calendar";
}

/** Whether disconnecting asks to delete the activities the integration imported (Apple Health's, Strava's, Wahoo's). */
export function asksToDeleteActivities(provider) {
  return provider === "apple_health" || IMPORTS.has(provider);
}

/** Starts Google Calendar's connect: the API answers with Google's consent page, { url }. */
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
