"use client";

import { useRouter } from "next/navigation";
import { useCallback, useEffect, useState } from "react";
import { api, Integration } from "@/lib/api";
import { connectHref, connectResult, disconnectRequest, integrationCard, lastSyncText } from "@/lib/integrations.mjs";
import { signInHref } from "@/lib/sign-in-next.mjs";
import MountainProjectCard from "./mountain-project-card";

const TONES = {
  gray: "border-gray-300 bg-gray-50 text-gray-700",
  green: "border-green-300 bg-green-50 text-green-900",
  amber: "border-amber-300 bg-amber-50 text-amber-900",
};

/** How often the page reads the list again while a first import runs. */
const IMPORT_POLL_MS = 5000;

function ProviderCard({ provider, onDisconnect }: { provider: Integration; onDisconnect: (p: Integration) => Promise<boolean> }) {
  const [confirming, setConfirming] = useState(false);
  const [busy, setBusy] = useState(false);
  const [includePrivate, setIncludePrivate] = useState(false);
  const card = integrationCard(provider);
  const headingId = `integration-${provider.provider}`;
  const strava = provider.provider === "strava";

  async function disconnect() {
    setBusy(true);
    if (!(await onDisconnect(provider))) setBusy(false);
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
        {card.connect === "disabled" && (
          <button type="button" disabled className="cursor-not-allowed rounded-md bg-gray-300 px-3 py-1.5 font-medium text-gray-600" title="Coming soon">
            {provider.connected ? "Reconnect" : "Connect"}
          </button>
        )}
        {card.disconnect &&
          (confirming ? (
            <div role="group" aria-label={`Disconnect ${provider.name}?`} className="flex flex-wrap items-center gap-2 rounded bg-red-50 p-2">
              <span>Disconnect {provider.name}? Levitate stops reading from it and forgets its sign-in. Activities already imported stay.</span>
              <button type="button" disabled={busy} onClick={() => void disconnect()} className="rounded bg-red-700 px-2 py-0.5 font-medium text-white">
                Disconnect
              </button>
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
  const importing = providers?.some((p) => p.importing) ?? false;
  useEffect(() => {
    if (!importing) return;
    const timer = setTimeout(reload, IMPORT_POLL_MS);
    return () => clearTimeout(timer);
  }, [importing, providers, reload]);

  async function disconnect(p: Integration): Promise<boolean> {
    setNotice(null);
    try {
      const res = await api.send(disconnectRequest(p.provider));
      if (res.ok) {
        setNotice(`Disconnected ${p.name}.`);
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
            <ProviderCard key={p.provider} provider={p} onDisconnect={disconnect} />
          ))}
        </div>
      )}
      <MountainProjectCard />
    </div>
  );
}
