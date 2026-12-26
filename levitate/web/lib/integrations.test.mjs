import assert from "node:assert/strict";
import test from "node:test";

import {
  appCallbackURL,
  asksToDeleteActivities,
  asksToDeleteCalendar,
  callbackFailure,
  callbackRequest,
  connectHref,
  connectRequest,
  connectResult,
  disconnectRequest,
  integrationCard,
  integrationNotes,
  lastSyncText,
} from "./integrations.mjs";

const base = {
  provider: "strava", name: "Strava", available: true, connected: false, status: null, account_name: null,
  last_sync_at: null, last_error: null, importing: false, imported_count: 0,
};

test("a provider this deployment cannot connect says it is not set up here", () => {
  assert.deepEqual(integrationCard({ ...base, available: false }), {
    state: "Not set up here",
    tone: "gray",
    reason: null,
    importing: null,
    connect: "hidden",
    disconnect: false,
  });
});

test("Strava, available and not connected, offers Connect", () => {
  assert.deepEqual(integrationCard(base), { state: "Not connected", tone: "gray", reason: null, importing: null, connect: "enabled", disconnect: false });
});

test("a provider without a connect flow yet shows a disabled Connect", () => {
  assert.equal(integrationCard({ ...base, provider: "other", name: "Other" }).connect, "disabled");
});

test("a connected provider names the account", () => {
  const card = integrationCard({ ...base, connected: true, status: "connected", account_name: "Weekend Rider", last_sync_at: "2026-12-17T08:05:00Z" });
  assert.deepEqual(card, { state: "Connected as Weekend Rider", tone: "green", reason: null, importing: null, connect: "hidden", disconnect: true });
  assert.equal(integrationCard({ ...base, connected: true, status: "connected" }).state, "Connected");
});

test("while the first import runs the card says so, with the count", () => {
  const card = integrationCard({ ...base, connected: true, status: "connected", account_name: "Weekend Rider", importing: true, imported_count: 12 });
  assert.equal(card.importing, "Importing your last 90 days from Strava… 12 activities so far.");
  assert.equal(integrationCard({ ...base, connected: true, status: "connected", importing: true, imported_count: 1 }).importing,
    "Importing your last 90 days from Strava… 1 activity so far.");
  assert.equal(integrationCard({ ...base, connected: true, status: "connected", importing: false, imported_count: 12 }).importing, null);
});

test("a connection whose last sync stopped says why but stays connected", () => {
  const card = integrationCard({ ...base, connected: true, status: "connected", account_name: "Weekend Rider", last_error: "The import stopped." });
  assert.equal(card.state, "Connected as Weekend Rider");
  assert.equal(card.tone, "amber");
  assert.equal(card.reason, "The import stopped.");
});

test("a connection whose token stopped working says why and offers Reconnect", () => {
  const card = integrationCard({ ...base, connected: true, status: "needs_reconnect", last_error: "Strava refused the refresh token" });
  assert.deepEqual(card, {
    state: "Needs reconnecting",
    tone: "amber",
    reason: "Strava refused the refresh token",
    importing: null,
    connect: "enabled",
    disconnect: true,
  });
  assert.equal(integrationCard({ ...base, provider: "other", connected: true, status: "needs_reconnect" }).connect, "disabled");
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

test("connectHref goes to the API's connect through the session proxy", () => {
  assert.equal(connectHref("strava", false), "/session-api/integrations/strava/connect");
  assert.equal(connectHref("strava", true), "/session-api/integrations/strava/connect?include_private=true");
});

test("connectResult words the marker the connect flow returns with", () => {
  const connected = [{ ...base, connected: true, status: "connected", account_name: "Weekend Rider" }];
  const params = (q) => new URLSearchParams(q);
  assert.deepEqual(connectResult(params("provider=strava&result=connected"), connected), { ok: true, message: "Connected Strava as Weekend Rider." });
  assert.deepEqual(connectResult(params("provider=strava&result=connected"), [base]), { ok: true, message: "Connected Strava." });
  assert.deepEqual(connectResult(params("provider=strava&result=denied"), [base]), {
    ok: false,
    message: "Strava was not connected: you did not allow Levitate access.",
  });
  assert.deepEqual(connectResult(params("provider=strava&result=missing_scope"), [base]), {
    ok: false,
    message: "Strava was not connected: Levitate needs permission to read your activities. Connect again and leave that box ticked.",
  });
  for (const r of ["invalid_state", "expired"]) {
    assert.equal(connectResult(params(`provider=strava&result=${r}`), [base]).message, "Strava was not connected: the sign-in took too long or was already used. Try again.");
  }
  assert.equal(connectResult(params("provider=strava&result=unavailable"), [base]).message, "Strava was not connected: it is not set up on this server.");
  assert.equal(connectResult(params("provider=strava&result=failed"), [base]).message, "Strava was not connected: something went wrong. Try again.");
  assert.equal(connectResult(params("provider=strava&result=whatever"), [base]).message, "Strava was not connected: something went wrong. Try again.");
  assert.equal(connectResult(params(""), [base]), null);
  assert.equal(connectResult(params("provider=myspace&result=connected"), [base]), null);
});

test("disconnectRequest", () => {
  assert.deepEqual(disconnectRequest("google_calendar"), { method: "DELETE", path: "/integrations/google_calendar" });
});

test("Google Calendar's Connect is enabled when available, and its card shows no import", () => {
  const google = { ...base, provider: "google_calendar", name: "Google Calendar" };
  assert.equal(integrationCard(google).connect, "enabled");
  assert.equal(integrationCard({ ...google, connected: true, status: "needs_reconnect" }).connect, "enabled");
  assert.equal(integrationCard({ ...google, available: false }).connect, "hidden");
  // Connected and not yet synced is "importing" to the API; Google Calendar imports nothing.
  assert.equal(integrationCard({ ...google, connected: true, status: "connected", importing: true }).importing, null);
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

const wahoo = { ...base, provider: "wahoo", name: "Wahoo" };

test("Wahoo's card: not set up, not connected, connected, importing, needs reconnecting", () => {
  assert.deepEqual(integrationCard({ ...wahoo, available: false }), {
    state: "Not set up here", tone: "gray", reason: null, importing: null, connect: "hidden", disconnect: false,
  });
  assert.deepEqual(integrationCard(wahoo), { state: "Not connected", tone: "gray", reason: null, importing: null, connect: "enabled", disconnect: false });
  assert.deepEqual(integrationCard({ ...wahoo, connected: true, status: "connected", account_name: "Indoor Rider", last_sync_at: "2026-12-17T08:05:00Z" }), {
    state: "Connected as Indoor Rider", tone: "green", reason: null, importing: null, connect: "hidden", disconnect: true,
  });
  assert.equal(integrationCard({ ...wahoo, connected: true, status: "connected", importing: true, imported_count: 4 }).importing,
    "Importing your last 90 days from Wahoo… 4 activities so far.");
  assert.deepEqual(integrationCard({ ...wahoo, connected: true, status: "needs_reconnect", account_name: "Indoor Rider", last_error: "Wahoo no longer accepts Levitate's access. Connect Wahoo again." }), {
    state: "Needs reconnecting", tone: "amber", reason: "Wahoo no longer accepts Levitate's access. Connect Wahoo again.",
    importing: null, connect: "enabled", disconnect: true,
  });
  assert.deepEqual(integrationNotes(wahoo), []);
});

test("Wahoo's Connect goes to the API's connect, and its result is worded", () => {
  assert.equal(connectHref("wahoo"), "/session-api/integrations/wahoo/connect");
  const providers = [{ ...wahoo, connected: true, account_name: "Indoor Rider" }];
  assert.deepEqual(connectResult(new URLSearchParams("provider=wahoo&result=connected"), providers), { ok: true, message: "Connected Wahoo as Indoor Rider." });
  assert.deepEqual(connectResult(new URLSearchParams("provider=wahoo&result=missing_scope"), [wahoo]), {
    ok: false, message: "Wahoo was not connected: Levitate needs permission to read your activities. Connect again and leave that box ticked.",
  });
});

test("disconnecting a provider that imports can delete its imported activities", () => {
  assert.equal(asksToDeleteActivities("wahoo"), true);
  assert.equal(asksToDeleteActivities("strava"), true);
  assert.equal(asksToDeleteActivities("google_calendar"), false);
  assert.deepEqual(disconnectRequest("wahoo", false, true), { method: "DELETE", path: "/integrations/wahoo?delete_activities=true" });
  assert.deepEqual(disconnectRequest("wahoo"), { method: "DELETE", path: "/integrations/wahoo" });
});

const health = {
  provider: "apple_health", kind: "device", name: "Apple Health", available: true, connected: false, status: null, account_name: null,
  last_sync_at: null, last_error: null, importing: false, imported_count: 0,
};

test("Apple Health, until the app has synced, says to set it up in the iPhone app and offers nothing to click", () => {
  assert.deepEqual(integrationCard(health), {
    state: "Set up in the Levitate iPhone app",
    tone: "gray",
    reason: null,
    importing: null,
    connect: "hidden",
    disconnect: false,
  });
  assert.deepEqual(integrationNotes(health), [
    "Apple Health is read on your iPhone. In the Levitate app, open Profile → Settings → Integrations and connect Apple Health; its workouts then show here.",
  ]);
});

test("Apple Health, once the app has synced, is connected and can be disconnected", () => {
  const connected = { ...health, connected: true, status: "connected", last_sync_at: "2026-12-17T08:05:00Z", imported_count: 4 };
  assert.deepEqual(integrationCard(connected), {
    state: "Connected",
    tone: "green",
    reason: null,
    importing: null,
    connect: "hidden",
    disconnect: true,
  });
  // The first batch is the import: no progress to count.
  assert.equal(integrationCard({ ...connected, last_sync_at: null, importing: true }).importing, null);
  assert.deepEqual(integrationNotes(connected), []);
});

test("disconnecting Apple Health can delete the activities it imported", () => {
  assert.equal(asksToDeleteActivities("apple_health"), true);
  assert.equal(asksToDeleteCalendar("apple_health"), false);
  assert.deepEqual(disconnectRequest("apple_health", false, true), { method: "DELETE", path: "/integrations/apple_health?delete_activities=true" });
  assert.deepEqual(disconnectRequest("apple_health", false, false), { method: "DELETE", path: "/integrations/apple_health" });
});
