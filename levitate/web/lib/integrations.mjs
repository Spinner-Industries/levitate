// The Integrations page: what each provider's card says, from
// GET /integrations, connecting and disconnecting as requests through the
// session proxy, and the result a connect flow comes back with.

const MONTHS = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];

/** Providers whose connect flow is wired; any other available one offers a disabled Connect. */
const CONNECTABLE = new Set(["strava"]);

/**
 * A provider's card: its state in words, a tone for the badge, the reason a
 * connection needs reconnecting or its last sync stopped, the first
 * import's progress, whether Connect shows (enabled or disabled), and
 * whether it can be disconnected.
 */
export function integrationCard(p) {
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
      importing: p.importing ? `Importing your last 90 days from ${p.name}… ${count} ${count === 1 ? "activity" : "activities"} so far.` : null,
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

export function disconnectRequest(provider) {
  return { method: "DELETE", path: `/integrations/${provider}` };
}
