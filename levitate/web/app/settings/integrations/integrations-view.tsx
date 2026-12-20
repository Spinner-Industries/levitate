"use client";

import { useRouter } from "next/navigation";
import { useCallback, useEffect, useState } from "react";
import { api, Integration } from "@/lib/api";
import {
  asksToDeleteActivities,
  asksToDeleteCalendar,
  connectHref,
  connectRequest,
  connectResult,
  disconnectRequest,
  integrationCard,
  integrationNotes,
  lastSyncText,
} from "@/lib/integrations.mjs";
import { signInHref } from "@/lib/sign-in-next.mjs";
import MountainProjectCard from "./mountain-project-card";

const TONES = {
  gray: "border-gray-300 bg-gray-50 text-gray-700",
  green: "border-green-300 bg-green-50 text-green-900",
  amber: "border-amber-300 bg-amber-50 text-amber-900",
};

/** How often the page reads the list again while a first import runs. */
const IMPORT_POLL_MS = 5000;

/** Google's sign-in button, per its branding guidelines: the G logo, white, a #747775 outline, "Continue with Google". */
function GoogleButton({ label, busy, onClick }: { label: string; busy: boolean; onClick: () => void }) {
  return (
    <button
      type="button"
      disabled={busy}
      onClick={onClick}
      aria-label={label}
      className="inline-flex h-10 items-center gap-2.5 rounded border border-[#747775] bg-white px-3 font-medium text-[#1F1F1F] hover:bg-gray-50 disabled:opacity-60"
      style={{ fontFamily: "Roboto, Arial, sans-serif" }}
    >
      <svg aria-hidden="true" width="20" height="20" viewBox="0 0 48 48">
        <path fill="#EA4335" d="M24 9.5c3.54 0 6.71 1.22 9.21 3.6l6.85-6.85C35.9 2.38 30.47 0 24 0 14.62 0 6.51 5.38 2.56 13.22l7.98 6.19C12.43 13.72 17.74 9.5 24 9.5z" />
        <path fill="#4285F4" d="M46.98 24.55c0-1.57-.15-3.09-.38-4.55H24v9.02h12.94c-.58 2.96-2.26 5.48-4.78 7.18l7.73 6c4.51-4.18 7.09-10.36 7.09-17.65z" />
        <path fill="#FBBC05" d="M10.53 28.59c-.48-1.45-.76-2.99-.76-4.59s.27-3.14.76-4.59l-7.98-6.19C.92 16.46 0 20.12 0 24c0 3.88.92 7.54 2.56 10.78l7.97-6.19z" />
        <path fill="#34A853" d="M24 48c6.48 0 11.93-2.13 15.89-5.81l-7.73-6c-2.15 1.45-4.92 2.3-8.16 2.3-6.26 0-11.57-4.22-13.47-9.91l-7.98 6.19C6.51 42.62 14.62 48 24 48z" />
      </svg>
      Continue with Google
    </button>
  );
}

function ProviderCard({
  provider,
  onConnect,
  onDisconnect,
}: {
  provider: Integration;
  onConnect: (p: Integration) => Promise<void>;
  /** removeData also deletes what the integration made: Google Calendar's calendar, the activities an importer brought in. */
  onDisconnect: (p: Integration, removeData: boolean) => Promise<boolean>;
}) {
  const [confirming, setConfirming] = useState(false);
  const [busy, setBusy] = useState(false);
  const [includePrivate, setIncludePrivate] = useState(false);
  const card = integrationCard(provider);
  const notes = integrationNotes(provider);
  const headingId = `integration-${provider.provider}`;
  const strava = provider.provider === "strava";
  const google = provider.provider === "google_calendar";

  async function disconnect(removeData: boolean) {
    setBusy(true);
    if (!(await onDisconnect(provider, removeData))) setBusy(false);
  }

  async function connect() {
    setBusy(true);
    await onConnect(provider);
    setBusy(false);
  }

  return (
    <section aria-labelledby={headingId} className="space-y-3 rounded-lg border border-gray-200 p-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 id={headingId} className="font-semibold text-gray-900">{provider.name}</h2>
        <span className={`rounded border px-1.5 py-0.5 text-xs font-medium ${TONES[card.tone as keyof typeof TONES]}`} data-integration-state>
          {card.state}
        </span>
      </div>
      {card.reason && <p className="text-sm text-amber-900">{card.reason}</p>}
      {card.importing && <p className="text-sm text-gray-700" data-integration-importing>{card.importing}</p>}
      {provider.connected && <p className="text-xs text-gray-600">{lastSyncText(provider.last_sync_at)}</p>}
      {notes.length > 0 && (
        <ul className="space-y-1 text-sm text-gray-700">
          {notes.map((note) => (
            <li key={note}>{note}</li>
          ))}
        </ul>
      )}
      {card.connect === "enabled" && strava && (
        <div className="space-y-2 text-sm">
          <label className="flex items-center gap-2">
            <input type="checkbox" checked={includePrivate} onChange={(e) => setIncludePrivate(e.target.checked)} />
            Include activities I keep private on Strava
          </label>
          {/* Strava's own button artwork, unmodified, as its brand guidelines require. */}
          <a href={connectHref(provider.provider, includePrivate)} className="inline-block" data-integration-connect>
            <img src="/strava/btn_strava_connect_with_orange.svg" alt="Connect with Strava" width={237} height={48} />
          </a>
        </div>
      )}
      <div className="flex flex-wrap gap-2 text-sm">
        {card.connect === "enabled" && google && (
          <GoogleButton label={provider.connected ? "Reconnect Google Calendar" : "Connect Google Calendar"} busy={busy} onClick={() => void connect()} />
        )}
        {card.connect === "enabled" && !strava && !google && (
          // The API's connect redirects to the provider's sign-in page (Wahoo's).
          <a href={connectHref(provider.provider)} className="rounded-md bg-blue-600 px-3 py-1.5 font-medium text-white hover:bg-blue-700" data-integration-connect>
            {provider.connected ? `Reconnect ${provider.name}` : `Connect ${provider.name}`}
          </a>
        )}
        {card.connect === "disabled" && (
          <button type="button" disabled className="cursor-not-allowed rounded-md bg-gray-300 px-3 py-1.5 font-medium text-gray-600" title="Coming soon">
            {provider.connected ? "Reconnect" : "Connect"}
          </button>
        )}
        {card.disconnect &&
          (confirming ? (
            <div role="group" aria-label={`Disconnect ${provider.name}?`} className="flex flex-wrap items-center gap-2 rounded bg-red-50 p-2">
              {provider.provider === "apple_health" ? (
                <>
                  <span>
                    Disconnect {provider.name}? Levitate forgets it here; to stop your iPhone sending workouts, disconnect it in the Levitate app too. Also delete
                    the activities it imported?
                  </span>
                  <button type="button" disabled={busy} onClick={() => void disconnect(true)} className="rounded bg-red-700 px-2 py-0.5 font-medium text-white">
                    Disconnect and delete the activities
                  </button>
                  <button type="button" disabled={busy} onClick={() => void disconnect(false)} className="rounded border border-red-700 px-2 py-0.5 font-medium text-red-700">
                    Disconnect, keep the activities
                  </button>
                </>
              ) : asksToDeleteCalendar(provider.provider) ? (
                <>
                  <span>
                    Disconnect {provider.name}? Levitate stops writing to it and forgets its sign-in. Also delete the Levitate calendar and its events from your Google
                    Calendar? A calendar you keep stays as it is; connecting again later makes a new one.
                  </span>
                  <button type="button" disabled={busy} onClick={() => void disconnect(true)} className="rounded bg-red-700 px-2 py-0.5 font-medium text-white">
                    Disconnect and delete the calendar
                  </button>
                  <button type="button" disabled={busy} onClick={() => void disconnect(false)} className="rounded border border-red-700 px-2 py-0.5 font-medium text-red-700">
                    Disconnect, keep the calendar
                  </button>
                </>
              ) : asksToDeleteActivities(provider.provider) ? (
                <>
                  <span>
                    Disconnect {provider.name}? Levitate stops reading from it and forgets its sign-in. Keep the activities already imported from {provider.name}, or
                    delete them too?
                  </span>
                  <button type="button" disabled={busy} onClick={() => void disconnect(false)} className="rounded bg-red-700 px-2 py-0.5 font-medium text-white">
                    Disconnect, keep activities
                  </button>
                  <button type="button" disabled={busy} onClick={() => void disconnect(true)} className="rounded border border-red-700 px-2 py-0.5 font-medium text-red-700">
                    Disconnect and delete imported activities
                  </button>
                </>
              ) : (
                <>
                  <span>Disconnect {provider.name}? Levitate stops reading from it and forgets its sign-in. Activities already imported stay.</span>
                  <button type="button" disabled={busy} onClick={() => void disconnect(false)} className="rounded bg-red-700 px-2 py-0.5 font-medium text-white">
                    Disconnect
                  </button>
                </>
              )}
              <button type="button" onClick={() => setConfirming(false)} className="rounded border border-gray-300 px-2 py-0.5">
                Cancel
              </button>
            </div>
          ) : (
            <button type="button" onClick={() => setConfirming(true)} className="rounded-md border border-gray-300 px-3 py-1.5 text-red-700 hover:bg-red-50">
              Disconnect…
            </button>
          ))}
      </div>
      {strava && (
        <img src="/strava/api_logo_pwrdBy_strava_horiz_orange.svg" alt="Powered by Strava" width={146} height={15} data-powered-by-strava />
      )}
    </section>
  );
}

export default function IntegrationsView() {
  const router = useRouter();
  const [providers, setProviders] = useState<Integration[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [version, setVersion] = useState(0);
  const reload = useCallback(() => setVersion((v) => v + 1), []);

  useEffect(() => {
    let cancelled = false;
    api
      .integrations()
      .then((loaded) => {
        if (cancelled) return;
        setProviders(loaded);
        // Back from a connect flow: say how it went, once, and drop the
        // marker from the address.
        const result = connectResult(new URLSearchParams(window.location.search), loaded);
        if (result) {
          setNotice(result.message);
          router.replace("/settings/integrations");
        }
      })
      .catch((reason: Error & { status?: number }) => {
        if (cancelled) return;
        if (reason.status === 401) router.replace(signInHref("/settings/integrations"));
        else setError("Your integrations could not be loaded. Try again in a moment.");
      });
    return () => { cancelled = true; };
  }, [version, router]);

  // While a first import runs, read the list again now and then, so its
  // count goes up and the card settles when it is done.
  const importing = providers?.some((p) => integrationCard(p).importing) ?? false;
  useEffect(() => {
    if (!importing) return;
    const timer = setTimeout(reload, IMPORT_POLL_MS);
    return () => clearTimeout(timer);
  }, [importing, providers, reload]);

  /** Google Calendar's connect: asks the API for Google's consent page and goes there; Google comes back to the redirect page. */
  async function connect(p: Integration) {
    setNotice(null);
    try {
      const res = await api.send(connectRequest(p.provider));
      if (res.ok) {
        window.location.assign((JSON.parse(res.text) as { url: string }).url);
        return;
      }
      if (res.status === 401) router.replace(signInHref("/settings/integrations"));
      else setNotice(`Could not connect ${p.name}: ${res.text || "the server did not accept it"}.`);
    } catch {
      setNotice(`Could not connect ${p.name}: the request did not reach the server.`);
    }
  }

  async function disconnect(p: Integration, removeData: boolean): Promise<boolean> {
    setNotice(null);
    const deleteCalendar = removeData && asksToDeleteCalendar(p.provider);
    const deleteActivities = removeData && asksToDeleteActivities(p.provider);
    try {
      const res = await api.send(disconnectRequest(p.provider, deleteCalendar, deleteActivities));
      if (res.ok) {
        setNotice(
          deleteCalendar
            ? `Disconnected ${p.name} and deleted the Levitate calendar.`
            : deleteActivities
              ? `Disconnected ${p.name} and deleted the activities it imported.`
              : `Disconnected ${p.name}.`,
        );
        reload();
        return true;
      }
      if (res.status === 401) router.replace(signInHref("/settings/integrations"));
      else setNotice(`Could not disconnect ${p.name}: ${res.text || "the server did not accept it"}.`);
    } catch {
      setNotice(`Could not disconnect ${p.name}: the request did not reach the server.`);
    }
    return false;
  }

  return (
    <div className="space-y-6">
      <header>
        <h1 className="text-2xl font-bold">Integrations</h1>
        <p className="text-sm text-gray-600">Services Levitate can read your training from or write your plan to.</p>
      </header>
      {notice && <p role="status" className="rounded-md border border-gray-300 bg-white p-2 text-sm shadow-sm">{notice}</p>}
      {error && <p role="alert" className="text-red-600">{error}</p>}
      {!providers && !error && <div className="h-32 animate-pulse rounded-lg bg-gray-100" aria-label="Loading your integrations" />}
      {providers && (
        <div className="space-y-4">
          {providers.map((p) => (
            <ProviderCard key={p.provider} provider={p} onConnect={connect} onDisconnect={disconnect} />
          ))}
        </div>
      )}
      <MountainProjectCard />
    </div>
  );
}
