import assert from "node:assert/strict";
import test from "node:test";
import { appSiteAssociation } from "./app-site-association.mjs";

test("lists the configured app IDs with the universal-link paths", () => {
  const aasa = appSiteAssociation({ APPLE_APP_IDS: "TEAM.example.App, TEAM.example.App.staging" });
  assert.deepEqual(aasa.applinks.details, [
    {
      appIDs: ["TEAM.example.App", "TEAM.example.App.staging"],
      components: [
        { "/": "/i/*", comment: "Invite links" },
        { "/": "/w/*", comment: "Shared sessions" },
        { "/": "/t/*", comment: "Together session join codes" },
      ],
    },
  ]);
});

test("is null when no app IDs are configured", () => {
  for (const APPLE_APP_IDS of [undefined, "", " , "]) {
    assert.equal(appSiteAssociation({ APPLE_APP_IDS }), null, String(APPLE_APP_IDS));
  }
});
