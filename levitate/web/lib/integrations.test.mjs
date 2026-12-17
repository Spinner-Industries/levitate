import assert from "node:assert/strict";
import test from "node:test";

import {
  appCallbackURL,
  asksToDeleteCalendar,
  callbackFailure,
  callbackRequest,
  connectRequest,
  disconnectRequest,
  integrationCard,
  integrationNotes,
  lastSyncText,
} from "./integrations.mjs";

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

test("Google Calendar's Connect is enabled when available; Strava's stays disabled", () => {
  const google = { ...base, provider: "google_calendar", name: "Google Calendar" };
  assert.equal(integrationCard(google).connect, "enabled");
  assert.equal(integrationCard({ ...google, connected: true, status: "needs_reconnect" }).connect, "enabled");
  assert.equal(integrationCard({ ...google, available: false }).connect, "hidden");
  assert.equal(integrationCard(base).connect, "disabled");
});

test("Google Calendar's card explains both ways, and once connected where workouts go", () => {
  const google = { ...base, provider: "google_calendar", name: "Google Calendar" };
  const notes = integrationNotes(google);
  assert.equal(notes.length, 2);
  assert.match(notes[0], /deleting the event unschedules it/);
  assert.match(notes[0], /put back/);
  const connected = integrationNotes({ ...google, connected: true, status: "connected", account_name: "athlete@example.com" });
  assert.match(connected[0], /calendar named Levitate/);
  assert.deepEqual(integrationNotes({ ...google, available: false }), []);
  assert.deepEqual(integrationNotes(base), []);
});

test("disconnecting Google Calendar can delete its calendar", () => {
  assert.equal(asksToDeleteCalendar("google_calendar"), true);
  assert.equal(asksToDeleteCalendar("strava"), false);
  assert.deepEqual(disconnectRequest("google_calendar", true), { method: "DELETE", path: "/integrations/google_calendar?delete_calendar=true" });
});

test("connecting and Google's answer", () => {
  assert.deepEqual(connectRequest("google_calendar"), { method: "GET", path: "/integrations/google-calendar/connect" });
  const search = "?state=s.sig&code=4%2F0abc&scope=email+openid&authuser=0";
  assert.deepEqual(callbackRequest("google_calendar", search), {
    method: "GET",
    path: "/integrations/google-calendar/callback?code=4%2F0abc&state=s.sig",
  });
  assert.equal(callbackRequest("google_calendar", "?error=access_denied&state=s").path, "/integrations/google-calendar/callback?state=s&error=access_denied");
  assert.equal(appCallbackURL("google_calendar", search), "levitate://integrations/google-calendar/callback?code=4%2F0abc&state=s.sig");
});

test("callbackFailure", () => {
  assert.equal(callbackFailure(400, "Google Calendar access was not granted"), "Google Calendar access was not granted");
  assert.equal(callbackFailure(404, ""), "Google Calendar is not available here.");
  assert.match(callbackFailure(502, ""), /could not be connected/);
});
