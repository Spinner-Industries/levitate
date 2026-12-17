import assert from "node:assert/strict";
import test from "node:test";

import { disconnectRequest, integrationCard, lastSyncText } from "./integrations.mjs";

const base = { provider: "strava", name: "Strava", available: true, connected: false, status: null, account_name: null, last_sync_at: null, last_error: null };

test("a provider this deployment cannot connect", () => {
  assert.deepEqual(integrationCard({ ...base, available: false }), {
    state: "Not available here",
    tone: "gray",
    reason: null,
    connect: "hidden",
    disconnect: false,
  });
});

test("an available provider not connected shows a disabled Connect", () => {
  assert.deepEqual(integrationCard(base), { state: "Not connected", tone: "gray", reason: null, connect: "disabled", disconnect: false });
});

test("a connected provider names the account", () => {
  const card = integrationCard({ ...base, connected: true, status: "connected", account_name: "Weekend Rider" });
  assert.deepEqual(card, { state: "Connected as Weekend Rider", tone: "green", reason: null, connect: "hidden", disconnect: true });
  assert.equal(integrationCard({ ...base, connected: true, status: "connected" }).state, "Connected");
});

test("a connection whose token stopped working says why", () => {
  const card = integrationCard({ ...base, connected: true, status: "needs_reconnect", last_error: "Strava refused the refresh token" });
  assert.deepEqual(card, {
    state: "Needs reconnecting",
    tone: "amber",
    reason: "Strava refused the refresh token",
    connect: "disabled",
    disconnect: true,
  });
});

test("a connection that was unavailable since still disconnects", () => {
  const card = integrationCard({ ...base, available: false, connected: true, status: "connected" });
  assert.equal(card.disconnect, true);
  assert.equal(card.connect, "hidden");
});

test("lastSyncText", () => {
  assert.equal(lastSyncText(null), "Never synced");
  assert.equal(lastSyncText("2026-12-17T08:05:00Z", "UTC"), "Last synced 17 Dec 2026, 08:05");
});

test("disconnectRequest", () => {
  assert.deepEqual(disconnectRequest("google_calendar"), { method: "DELETE", path: "/integrations/google_calendar" });
});
