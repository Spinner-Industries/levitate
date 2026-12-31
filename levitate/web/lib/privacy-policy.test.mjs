import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";

const policy = readFileSync(
  new URL("../app/legal/privacy/page.tsx", import.meta.url),
  "utf8",
);
const copy = policy.replace(/\s+/g, " ");

test("privacy policy covers every App Store privacy-label data type", () => {
  for (const expected of [
    "name and email address",
    "account identifier",
    "Fitness and health information",
    "Photos",
    "documents",
    "Server error records",
    "crash reports",
  ]) {
    assert.match(policy, new RegExp(expected, "i"), expected);
  }
});

test("privacy policy describes linked diagnostics and their retention", () => {
  assert.match(copy, /error records may include your account identifier/i);
  assert.match(copy, /kept for 30 days/i);
  assert.match(copy, /diagnose and fix faults/i);
});

test("privacy policy describes linked crash diagnostics and their retention", () => {
  // The app uploads MetricKit crash, hang and exit reports against
  // the account, and Crash Data is declared Linked on the privacy label.
  assert.match(copy, /Crash diagnostics\.<\/strong> When the app crashes, freezes, or is closed by iOS/);
  for (const field of ["MetricKit", "where in the app&rsquo;s code it happened", "how long a freeze lasted",
    "daily counts of how often iOS closed the app and why", "app version and build", "iOS version", "device model"]) {
    assert.match(copy, new RegExp(field), field);
  }
  assert.match(copy, /we do not collect the other performance measurements MetricKit offers/);
  assert.match(copy, /Crash reports are linked to your account/);
  assert.match(copy, /signing out discards any that have not been sent yet/);
  assert.match(copy, /Crash reports are deleted 30 days after we receive them, and deleting your account deletes them sooner/);
  assert.match(copy, /we do not use a third-party crash-reporting service/);
  assert.doesNotMatch(copy, /not linked to your Levitate account/i);
});

test("privacy policy does not claim dormant subscriptions", () => {
  for (const staleCopy of ["subscription", "RevenueCat"]) {
    assert.doesNotMatch(policy, new RegExp(staleCopy, "i"), staleCopy);
  }
});

test("legal pages do not describe features absent from the app", () => {
  // The app ships with no AI features, no coaching, and no purchases.
  // Restore the disclosures in the same release that brings a feature
  // back. Anthropic appears only as the bug-report processor (next test).
  const terms = readFileSync(
    new URL("../app/legal/terms/page.tsx", import.meta.url),
    "utf8",
  );
  for (const [name, page] of [["privacy", policy], ["terms", terms]]) {
    for (const stale of [/\bAI\b/, /\bcoach/i, /subscription/i]) {
      assert.doesNotMatch(page, stale, `${name}: ${stale}`);
    }
  }
  assert.doesNotMatch(terms, /Anthropic/i);
});

test("privacy policy names Anthropic and GitHub only for bug reports", () => {
  // Bug-report triage sends each report to Claude and files a scrubbed
  // summary on GitHub. Nothing else leaves our servers.
  const paragraphs = copy.split(/<P>/).filter((text) => /Anthropic|GitHub/.test(text));
  assert.equal(paragraphs.length, 1);
  assert.match(paragraphs[0], /Bug reports are the one exception/);
  assert.match(paragraphs[0], /including its screenshot, to Anthropic/);
  assert.match(paragraphs[0], /does not include what you wrote, your screenshot, or your name, email, or account identifier/);
  assert.match(copy, /do not sell your personal information or share it for advertising/i);
});

test("privacy policy describes bug reports, their linkage and retention", () => {
  assert.match(copy, /Bug reports\.<\/strong> When you report a problem/);
  for (const field of ["what you write", "a screenshot of the screen you were on", "app version and build",
    "iOS version", "device model", "which screen you were on", "the time", "previous 30 minutes"]) {
    assert.match(copy, new RegExp(field), field);
  }
  assert.match(copy, /never records what you typed/);
  assert.match(copy, /the report is linked to your account/);
  assert.match(copy, /screenshots, which we delete 90 days after the report is sent/);
  assert.match(copy, /Deleting your account deletes your bug reports with it/);
  assert.match(copy, /Bug reports and crash reports are seen only by the Levitate team/);
});

test("privacy policy describes profiles, social activity and push notifications", () => {
  assert.match(copy, /Profile information\.<\/strong> Your public profile has a handle and a display name/);
  assert.match(copy, /Connections and social activity\.<\/strong> We store who you follow/);
  assert.match(copy, /Notifications\.<\/strong> If you allow notifications, we store the push token/);
  assert.match(copy, /delivered through Apple&rsquo;s push notification service/);
  for (const setting of ["Share Workouts by Default", "Who Can See My Activity", "Public Share Cards",
    "Weekly Board", "Approve Followers"]) {
    assert.match(copy, new RegExp(setting), setting);
  }
  assert.match(copy, /Workouts and logs you have not shared/);
  assert.doesNotMatch(copy, /Your private workouts, logs, injuries/);
  assert.match(copy, /your device&rsquo;s push token\./);
});

test("privacy policy describes gym stats and how to opt out", () => {
  const paragraph = copy.split(/<P>/).find((text) => /Gym stats\.<\/strong>/.test(text));
  assert.ok(paragraph, "no Gym stats paragraph");
  for (const expected of [
    /They are totals only\./,
    /They never show names, a list of members, or who is at the gym\./,
    /the last eight full weeks and never the current week/,
    /at least five different members are behind it/,
    /Not enough activity yet/,
    /<strong>Include My Activity in Gym Stats<\/strong>/,
    /<strong>Profile → Settings → Public Profile<\/strong>/,
  ]) {
    assert.match(paragraph, expected);
  }
  assert.doesNotMatch(paragraph, /anonym/i);
  assert.match(copy, /The gyms you add to My Gyms, and the gym you pick when you log a session/);
  assert.match(copy, /The one exception is gym stats, described above/);
  assert.match(copy, /whether your activity counts toward gym stats/);
  assert.doesNotMatch(copy, /Equipment you own, such as gyms/);
  assert.doesNotMatch(copy, /Workouts and logs you have not shared, and your injuries/);
});
