// The Integrations page: what each provider's card says, from
// GET /integrations, and disconnecting as a request through the session
// proxy. Connecting is each integration's own flow; until it is wired, an
// available provider offers a disabled Connect.

const MONTHS = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];

/**
 * A provider's card: its state in words, a tone for the badge, the reason a
 * connection needs reconnecting, whether Connect shows (and disabled), and
 * whether it can be disconnected.
 */
export function integrationCard(p) {
  if (p.connected && p.status === "needs_reconnect") {
    return { state: "Needs reconnecting", tone: "amber", reason: p.last_error ?? null, connect: p.available ? "disabled" : "hidden", disconnect: true };
  }
  if (p.connected) {
    return { state: p.account_name ? `Connected as ${p.account_name}` : "Connected", tone: "green", reason: null, connect: "hidden", disconnect: true };
  }
  if (!p.available) return { state: "Not available here", tone: "gray", reason: null, connect: "hidden", disconnect: false };
  return { state: "Not connected", tone: "gray", reason: null, connect: "disabled", disconnect: false };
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
