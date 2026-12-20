import { expect, test, type Page } from "@playwright/test";

// The week planner (/plan/week). Signed out it sends the visitor to sign in
// and back; signed in, against a stubbed GET /week-plan, it lays out zero,
// one and many workout columns without the page itself scrolling sideways.

test("signed out, /plan/week sends the visitor to sign in and back", async ({ page }) => {
  await page.goto("/plan/week?week=2026-12-14");
  await expect(page).toHaveURL(/\/sign-in\?next=%2Fplan%2Fweek%3Fweek%3D2026-12-14$/);
});

const WEEK = "2026-12-14";

function exercise(id: string, name: string, sortOrder: number, extra: Record<string, unknown> = {}) {
  return {
    id, workout_id: "w", movement_id: null, movement_name: "", exercise_name: name, exercise_type: "set",
    section: "main", section_id: "main", sort_order: sortOrder, suggested_sets: null, suggested_reps: null,
    suggested_duration: null, suggested_distance: null, distance_unit: null, resistance_type: null, weight_type: null,
    is_bilateral: true, laterality: "bilateral", notes: null, superset_id: null, is_optional: false,
    catalog_exercise_id: null, slot_kind: "exercise", interval: null, cardio: null,
    sets: [1, 2, 3].map((i) => ({
      id: `${id}-${i}`, workout_exercise_id: id, set_index: i, set_type: "working", reps_lo: 8, reps_hi: 10,
      duration_sec: null, tempo: null, target_rpe_lo: null, target_rpe_hi: null, target_weight: 60,
      target_weight_unit: "kg", weight_hint: null, rest_after_sec: null, notes: null,
    })),
    ...extra,
  };
}

function entry(i: number, days: string[], editable = true) {
  const id = `00000000-0000-0000-0000-${String(i).padStart(12, "0")}`;
  return {
    workout_id: id,
    editable,
    archived: false,
    days: days.map((date) => ({ date, scheduled_workout_id: `${id}-${date}` })),
    unscheduled_count: i === 2 ? 2 : 0,
    queued_workout_ids: [],
    logged: i === 0 ? { sessions: 4, median_sec: 4200, last_sec: 3900 } : null,
    estimate: { required_sec: 3000 + i * 300, with_optional_sec: 3600 + i * 300, unestimated: [] },
    workout: {
      id, name: `Workout with a fairly long name number ${i + 1}`, workout_type: "personalized", created_by: "me",
      sections: [{ id: "main", name: "Main", sort_order: 0, is_optional: false, session_mode: null }],
      supersets: [{ id: `g${i}`, workout_id: id, name: "Pair", section: "main", section_id: "main", sort_order: 0, rounds: 3, group_kind: "superset", is_optional: false, rest_between_exercises_sec: 0, rest_after_round_sec: 60, setup_sec: 0, side_order: "per_exercise" }],
      exercises: [
        exercise(`a${i}`, "Back Squat", 0, { notes: "Brace before each rep." }),
        exercise(`b${i}`, "Romanian Deadlift", 1, { superset_id: `g${i}`, sets: [] , suggested_reps: 10 }),
        exercise(`c${i}`, "Calf Raise", 2, { superset_id: `g${i}`, sets: [], suggested_reps: 15 }),
        exercise(`d${i}`, "Side Plank", 3, { is_optional: true, sets: [], exercise_type: "timer", suggested_duration: 45 }),
      ],
    },
  };
}

function plan(entries: ReturnType<typeof entry>[]) {
  return {
    week_start: WEEK,
    entries,
    orphans: entries.length > 1 ? [{ scheduled_workout_id: "o1", queued_workout_id: null, date: "2026-12-16", workout_name: "Old Push" }] : [],
    totals: {
      required_sec: entries.length * 3600,
      with_optional_sec: entries.length * 4000,
      by_exercise: entries.length === 0 ? [] : [
        { key: "name:back squat", name: "Back Squat", catalog_exercise_id: null, movement_id: null, area: "legs", choice: false, sessions: 2, days: ["2026-12-14", "2026-12-17"], sets: 6, sessions_with_optional: 2, sets_with_optional: 6, exercise_ids: ["a0"] },
        { key: "name:side plank", name: "Side Plank", catalog_exercise_id: null, movement_id: null, area: "core_back", choice: false, sessions: 0, days: [], sets: 0, sessions_with_optional: 2, sets_with_optional: 2, exercise_ids: ["d0"] },
      ],
      by_movement: entries.length === 0 ? [] : [
        { key: "family:calf", kind: "family", name: "Calf Raise", family_id: "calf", movement_id: "m", area: "ankle", choice: false, sessions: 2, days: ["2026-12-14", "2026-12-17"], sets: 6, sessions_with_optional: 2, sets_with_optional: 6, exercise_ids: ["c0"] },
      ],
      by_muscle_group: entries.length === 0 ? [] : [
        { muscle_group: "Thighs", sessions: 2, days: ["2026-12-14", "2026-12-17"], sets: 6, sessions_with_optional: 2, sets_with_optional: 6, exercise_ids: ["a0"] },
      ],
      by_body_area: entries.length === 0 ? [] : [
        { area: "ankle", movements: ["family:calf"], sessions: 2, days: ["2026-12-14", "2026-12-17"], sets: 6, sessions_with_optional: 2, sets_with_optional: 6, exercise_ids: ["c0"] },
      ],
    },
    warnings: entries.length === 0 ? [] : [
      { kind: "same_workout_consecutive_days", message: "Workout with a fairly long name number 1 is on 2026-12-14 and 2026-12-15", workout_ids: [entries[0].workout_id], exercise_ids: [], days: ["2026-12-14", "2026-12-15"] },
      { kind: "duplicate_exercise_in_workout", message: "Back Squat is in Workout 1 2 times", workout_ids: [entries[0].workout_id], exercise_ids: ["a0"], days: [] },
    ],
  };
}

const days = ["2026-12-14", "2026-12-15", "2026-12-16", "2026-12-17", "2026-12-18", "2026-12-19", "2026-12-20"];

const cases = [
  { name: "zero", body: plan([]), columns: 0 },
  { name: "one", body: plan([entry(0, ["2026-12-14", "2026-12-17"])]), columns: 1 },
  { name: "many", body: plan(Array.from({ length: 7 }, (_, i) => entry(i, i === 2 ? [] : [days[i]], i !== 3))), columns: 7 },
];

async function open(page: Page, body: unknown) {
  await page.context().addCookies([{ name: "levitate_session", value: "stub-token", url: "http://127.0.0.1:3000" }]);
  await page.route("**/session-api/week-plan**", (route) =>
    route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify(body) }));
  await page.goto(`/plan/week?week=${WEEK}`);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Week of 14 – 20 Dec 2026");
  await expect(page.getByRole("list", { name: "Days" })).toBeVisible();
}

for (const width of [1280, 390]) {
  for (const c of cases) {
    test(`${c.name} columns at ${width}px fit the page`, async ({ page }) => {
      test.skip(Boolean(process.env.PLAYWRIGHT_BASE_URL), "needs the stubbed API");
      const errors: string[] = [];
      page.on("pageerror", (error) => errors.push(error.message));
      await page.setViewportSize({ width, height: 900 });
      await open(page, c.body);

      await expect(page.getByRole("region")).toHaveCount(c.columns);
      if (c.columns === 0) await expect(page.getByText("Nothing planned for this week.")).toBeVisible();
      const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
      expect(overflow, "the page scrolls sideways").toBeLessThanOrEqual(0);
      expect(errors).toEqual([]);
    });
  }
}

test("a column shows its days, estimate, groups and read-only state as text", async ({ page }) => {
  test.skip(Boolean(process.env.PLAYWRIGHT_BASE_URL), "needs the stubbed API");
  await page.setViewportSize({ width: 1280, height: 900 });
  await open(page, plan([entry(0, ["2026-12-14", "2026-12-17"], false), entry(2, [])]));

  const column = page.getByRole("region", { name: "Workout with a fairly long name number 1" });
  await expect(column.getByText("Mon", { exact: true })).toBeVisible();
  await expect(column.getByText("Thu", { exact: true })).toBeVisible();
  await expect(column.getByText("On Mon and Thu: changes apply to both days.")).toBeVisible();
  await expect(column.getByText("Read-only")).toBeVisible();
  await expect(column.getByText("50 min · 1 h with optional")).toBeVisible();
  await expect(column.getByText("1 h 10 min median of 4")).toBeVisible();
  await expect(column.getByText("3 x 8-10 @ 60 kg")).toBeVisible();
  await expect(column.getByRole("group", { name: "Pair, Superset · 3 rounds" })).toBeVisible();
  await expect(column.getByText("Optional")).toBeVisible();

  const queued = page.getByRole("region", { name: "Workout with a fairly long name number 3" });
  await expect(queued.getByText("This week, no day × 2")).toBeVisible();
  await expect(page.getByText("Wed 16: Old Push")).toBeVisible();
  await expect(page.getByText("Planned time 2 h · 2 h 13 min with optional")).toBeVisible();

  await page.getByRole("link", { name: "Next week →" }).click();
  await expect(page).toHaveURL(/week=2026-12-21$/);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Week of 21 – 27 Dec 2026");
});

test("the totals panel switches tabs, expands a body area, marks warnings and highlights from a row", async ({ page }) => {
  test.skip(Boolean(process.env.PLAYWRIGHT_BASE_URL), "needs the stubbed API");
  await page.setViewportSize({ width: 1440, height: 900 });
  await open(page, plan([entry(0, ["2026-12-14", "2026-12-17"])]));

  const warnings = page.getByRole("region", { name: /Warnings/ });
  await expect(warnings.getByText("Warning:").first()).toBeVisible();
  await expect(warnings.getByRole("link", { name: "Mon 14" })).toHaveAttribute("href", "#day-2026-12-14");
  await expect(page.getByText("Duplicate")).toBeVisible();

  const panel = page.getByRole("region", { name: "Weekly totals" });
  await expect(panel.getByRole("row", { name: /Back Squat 2 Mon, Thu 6/ })).toBeVisible();
  await expect(panel.getByText("+2 optional").first()).toBeVisible();
  await panel.getByRole("row", { name: /Back Squat/ }).hover();
  await expect(page.locator("[data-highlighted]")).toHaveCount(1);

  await panel.getByRole("tab", { name: "Body areas" }).click();
  await panel.getByRole("button", { name: "Show movements in Ankle" }).click();
  await expect(panel.getByText("Calf Raise")).toBeVisible();
  await panel.getByRole("tab", { name: "Muscle groups" }).click();
  await expect(panel.getByRole("row", { name: /Thighs/ })).toBeVisible();

  await page.getByRole("radio", { name: "Include optional" }).check();
  await expect(page.getByText("Planned time 1 h 7 min with optional")).toBeVisible();
});

/** The ids of a column's exercise rows, in the order they are drawn. */
async function columnOrder(page: Page, name: string) {
  return page.getByRole("region", { name }).locator("[data-exercise-id]").evaluateAll((rows) => rows.map((r) => r.getAttribute("data-exercise-id")));
}

/** Two of the caller's workouts, then a trainer's (read-only) one; after a move the stub answers with moved. */
function dragWeek() {
  const a = entry(0, ["2026-12-14"]);
  const b = entry(1, ["2026-12-15", "2026-12-18"]);
  const t = entry(3, ["2026-12-16"], false);
  b.workout.exercises[0].exercise_name = "Goblet Squat";
  b.workout.exercises[3].exercise_name = "Copenhagen Plank";
  return { a, b, t };
}

test("drags an exercise from one workout to another, then undoes it", async ({ page }) => {
  test.skip(Boolean(process.env.PLAYWRIGHT_BASE_URL), "needs the stubbed API");
  await page.setViewportSize({ width: 1600, height: 1000 });
  const { a, b, t } = dragWeek();
  const before = plan([a, b, t]);
  // What the API answers once a0 has moved into B before d1.
  const moved = structuredClone(before);
  const squat = moved.entries[0].workout.exercises.shift()!;
  const order = ["a1", "b1", "c1", "a0", "d1"];
  moved.entries[1].workout.exercises.splice(3, 0, { ...squat, workout_id: b.workout_id });
  moved.entries[1].workout.exercises.forEach((e) => { e.sort_order = order.indexOf(e.id); });

  let current = before;
  const moves: { url: string; body: unknown }[] = [];
  await page.context().addCookies([{ name: "levitate_session", value: "stub-token", url: "http://127.0.0.1:3000" }]);
  await page.route("**/session-api/week-plan**", (route) =>
    route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify(current) }));
  await page.route("**/session-api/my-workouts/**/move", async (route) => {
    moves.push({ url: new URL(route.request().url()).pathname, body: route.request().postDataJSON() });
    current = moves.length === 1 ? moved : before;
    await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ id: "a0", source: {}, target: {} }) });
  });
  await page.goto(`/plan/week?week=${WEEK}`);

  const colA = "Workout with a fairly long name number 1";
  const colB = "Workout with a fairly long name number 2";
  await expect(page.getByRole("region", { name: colB }).locator("[data-exercise-id]")).toHaveCount(4);

  const handle = page.getByRole("region", { name: colA }).getByRole("button", { name: "Move Back Squat" });
  const target = page.getByRole("region", { name: colB }).locator('[data-exercise-id="d1"]');
  const from = (await handle.boundingBox())!;
  await page.mouse.move(from.x + from.width / 2, from.y + from.height / 2);
  await page.mouse.down();
  await page.mouse.move(from.x + 20, from.y + 20, { steps: 5 });
  const to = (await target.boundingBox())!;
  await page.mouse.move(to.x + to.width / 2, to.y + 8, { steps: 20 });
  await expect(page.locator("[data-drag-overlay]")).toContainText(`Move to ${colB}: applies to Tue and Fri`);
  await page.mouse.up();

  await expect.poll(() => moves.length).toBe(1);
  expect(moves[0].url).toBe(`/session-api/my-workouts/${a.workout_id}/exercises/a0/move`);
  expect(moves[0].body).toEqual({ target_workout_id: b.workout_id, section_id: "main", superset_id: null, position: 3, copy: false });
  await expect.poll(() => columnOrder(page, colB)).toEqual(order);
  await expect.poll(() => columnOrder(page, colA)).toEqual(["b0", "c0", "d0"]);
  await expect(page.getByRole("status").filter({ hasText: `Moved Back Squat to ${colB}.` })).toBeVisible();

  await page.getByRole("button", { name: "Undo" }).click();
  await expect.poll(() => moves.length).toBe(2);
  expect(moves[1].url).toBe(`/session-api/my-workouts/${b.workout_id}/exercises/a0/move`);
  expect(moves[1].body).toEqual({ target_workout_id: a.workout_id, section_id: "main", superset_id: null, position: 1, copy: false });
  await expect.poll(() => columnOrder(page, colA)).toEqual(["a0", "b0", "c0", "d0"]);
});

test("a keyboard pick-up shows drop targets on the caller's workouts only", async ({ page }) => {
  test.skip(Boolean(process.env.PLAYWRIGHT_BASE_URL), "needs the stubbed API");
  await page.setViewportSize({ width: 1600, height: 1000 });
  const { a, b, t } = dragWeek();
  await open(page, plan([a, b, t]));

  const readOnly = page.getByRole("region", { name: "Workout with a fairly long name number 4" });
  await expect(readOnly.getByRole("button", { name: "Copy Back Squat" })).toBeVisible();
  await page.getByRole("region", { name: "Workout with a fairly long name number 1" }).getByRole("button", { name: "Move Back Squat" }).focus();
  await page.keyboard.press("Space");
  await expect(page.locator("[data-drag-overlay]")).toBeVisible();
  await expect(page.getByRole("region", { name: "Workout with a fairly long name number 2" }).locator("[data-drop-end]")).toHaveCount(1);
  await expect(readOnly.locator("[data-drop-end]")).toHaveCount(0);
  await page.keyboard.press("Escape");
  await expect(page.locator("[data-drag-overlay]")).toHaveCount(0);
});

test("a failed move puts the exercise back and says why", async ({ page }) => {
  test.skip(Boolean(process.env.PLAYWRIGHT_BASE_URL), "needs the stubbed API");
  await page.setViewportSize({ width: 1600, height: 1000 });
  const { a, b, t } = dragWeek();
  await page.route("**/session-api/my-workouts/**/move", (route) =>
    route.fulfill({ status: 400, contentType: "text/plain", body: "the target workout has no such section" }));
  await open(page, plan([a, b, t]));

  const handle = page.getByRole("region", { name: "Workout with a fairly long name number 1" }).getByRole("button", { name: "Move Back Squat" });
  const target = page.getByRole("region", { name: "Workout with a fairly long name number 2" }).locator('[data-exercise-id="d1"]');
  const from = (await handle.boundingBox())!;
  await page.mouse.move(from.x + from.width / 2, from.y + from.height / 2);
  await page.mouse.down();
  await page.mouse.move(from.x + 20, from.y + 20, { steps: 5 });
  const to = (await target.boundingBox())!;
  await page.mouse.move(to.x + to.width / 2, to.y + 8, { steps: 20 });
  await page.mouse.up();

  await expect(page.getByRole("status").filter({ hasText: "Could not move Back Squat: the target workout has no such section." })).toBeVisible();
  await expect.poll(() => columnOrder(page, "Workout with a fairly long name number 1")).toEqual(["a0", "b0", "c0", "d0"]);
});

/** Drags from the middle of from to near the top of to with the mouse, past the 5 px activation distance. */
async function dragTo(page: Page, from: import("@playwright/test").Locator, to: import("@playwright/test").Locator) {
  const start = (await from.boundingBox())!;
  await page.mouse.move(start.x + start.width / 2, start.y + start.height / 2);
  await page.mouse.down();
  await page.mouse.move(start.x + 20, start.y + 20, { steps: 5 });
  const end = (await to.boundingBox())!;
  await page.mouse.move(end.x + end.width / 2, end.y + 8, { steps: 20 });
}

test("drops a standalone exercise into a superset in another workout", async ({ page }) => {
  test.skip(Boolean(process.env.PLAYWRIGHT_BASE_URL), "needs the stubbed API");
  await page.setViewportSize({ width: 1600, height: 1000 });
  const { a, b, t } = dragWeek();
  const before = plan([a, b, t]);
  const moved = structuredClone(before);
  const squat = moved.entries[0].workout.exercises.shift()!;
  const order = ["a1", "b1", "a0", "c1", "d1"];
  moved.entries[1].workout.exercises.push({ ...squat, workout_id: b.workout_id, superset_id: "g1" } as unknown as typeof squat);
  moved.entries[1].workout.exercises.forEach((e) => { e.sort_order = order.indexOf(e.id); });

  let current = before;
  const moves: { url: string; body: unknown }[] = [];
  await page.context().addCookies([{ name: "levitate_session", value: "stub-token", url: "http://127.0.0.1:3000" }]);
  await page.route("**/session-api/week-plan**", (route) =>
    route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify(current) }));
  await page.route("**/session-api/my-workouts/**/move", async (route) => {
    moves.push({ url: new URL(route.request().url()).pathname, body: route.request().postDataJSON() });
    current = moved;
    await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ id: "a0", source: {}, target: {} }) });
  });
  await page.goto(`/plan/week?week=${WEEK}`);

  const colA = page.getByRole("region", { name: "Workout with a fairly long name number 1" });
  const colB = page.getByRole("region", { name: "Workout with a fairly long name number 2" });
  await dragTo(page, colA.getByRole("button", { name: "Move Back Squat" }), colB.locator('[data-exercise-id="c1"]'));
  await expect(page.locator("[data-drag-overlay]")).toContainText("Move to Workout with a fairly long name number 2, into Pair");
  await page.mouse.up();

  await expect.poll(() => moves.length).toBe(1);
  expect(moves[0].url).toBe(`/session-api/my-workouts/${a.workout_id}/exercises/a0/move`);
  expect(moves[0].body).toEqual({ target_workout_id: b.workout_id, section_id: "main", superset_id: "g1", position: 2, copy: false });
  await expect(colB.locator('[data-group-id="g1"] [data-exercise-id="a0"]')).toBeVisible();
  await expect.poll(() => columnOrder(page, "Workout with a fairly long name number 2")).toEqual(order);
  await expect(page.getByRole("status").filter({ hasText: "Moved Back Squat to Workout with a fairly long name number 2, into Pair." })).toBeVisible();
});

test("drags a whole group by its header to another workout", async ({ page }) => {
  test.skip(Boolean(process.env.PLAYWRIGHT_BASE_URL), "needs the stubbed API");
  await page.setViewportSize({ width: 1600, height: 1000 });
  const { a, b, t } = dragWeek();
  const moves: { url: string; body: unknown }[] = [];
  await page.route("**/session-api/my-workouts/**/move", async (route) => {
    moves.push({ url: new URL(route.request().url()).pathname, body: route.request().postDataJSON() });
    await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ id: "g0", source: {}, target: {} }) });
  });
  await open(page, plan([a, b, t]));

  const colA = page.getByRole("region", { name: "Workout with a fairly long name number 1" });
  const colB = page.getByRole("region", { name: "Workout with a fairly long name number 2" });
  await dragTo(page, colA.getByRole("button", { name: "Move group Pair" }), colB.locator("[data-drop-end]"));
  await expect(colB.locator("[data-drop-group-end]")).toHaveCount(0);
  await page.mouse.up();

  await expect.poll(() => moves.length).toBe(1);
  expect(moves[0].url).toBe(`/session-api/my-workouts/${a.workout_id}/supersets/g0/move`);
  expect(moves[0].body).toEqual({ target_workout_id: b.workout_id, section_id: "main", superset_id: null, position: 0, copy: false });
  // The stub answers the reload with the week as it was, so check the change by its notice.
  await expect(page.getByRole("status").filter({ hasText: "Moved Pair to Workout with a fairly long name number 2." })).toBeVisible();
});

test("quick edits send narrow requests, and a blocked archive offers to unschedule", async ({ page }) => {
  test.skip(Boolean(process.env.PLAYWRIGHT_BASE_URL), "needs the stubbed API");
  await page.setViewportSize({ width: 1600, height: 1000 });
  const { a, b } = dragWeek();
  const calls: { method: string; path: string; body: unknown }[] = [];
  await open(page, plan([a, b]));
  await page.route("**/session-api/**", async (route) => {
    const request = route.request();
    const url = new URL(request.url());
    if (url.pathname.endsWith("/week-plan")) return route.fallback();
    calls.push({ method: request.method(), path: url.pathname + url.search, body: request.postData() ? request.postDataJSON() : null });
    if (url.pathname.endsWith("/archive") && !url.search.includes("unschedule")) {
      return route.fulfill({ status: 409, contentType: "application/json", body: JSON.stringify({
        error: "This workout is still planned.",
        blockers: [{ kind: "scheduled", id: "s9", date: "2026-12-21" }, { kind: "recurring", id: "r1" }],
      }) });
    }
    return route.fulfill({ status: 204, body: "" });
  });

  const colA = page.getByRole("region", { name: "Workout with a fairly long name number 1" });
  await colA.getByLabel("Options for Back Squat").click();
  await colA.getByRole("button", { name: "Make optional" }).click();
  await expect.poll(() => calls.length).toBe(1);
  expect(calls[0]).toEqual({ method: "PATCH", path: `/session-api/my-workouts/${a.workout_id}/exercises/a0`, body: { is_optional: true } });
  await expect(page.getByRole("status").filter({ hasText: "Back Squat is now optional." })).toBeVisible();

  await colA.getByRole("button", { name: "Remove Mon" }).click();
  await expect.poll(() => calls.length).toBe(2);
  expect(calls[1]).toMatchObject({ method: "DELETE", path: `/session-api/scheduled-workouts/${a.workout_id}-2026-12-14` });

  await colA.getByLabel("Options for Workout with a fairly long name number 1").click();
  await colA.getByRole("button", { name: "Archive workout…" }).click();
  const alert = page.getByRole("alert").filter({ hasText: "is still planned" });
  await expect(alert.getByText("Scheduled on Mon 21 Dec")).toBeVisible();
  await expect(alert.getByText("Repeats every week")).toBeVisible();
  await alert.getByRole("button", { name: "Unschedule and archive" }).click();
  await expect.poll(() => calls.at(-1)?.path).toBe(`/session-api/my-workouts/${a.workout_id}/archive?unschedule=true`);
  await expect(page.getByRole("status").filter({ hasText: "Archived Workout with a fairly long name number 1." })).toBeVisible();
});

test("targets show their range and status, sum up above the columns, and set inline", async ({ page }) => {
  test.skip(Boolean(process.env.PLAYWRIGHT_BASE_URL), "needs the stubbed API");
  await page.setViewportSize({ width: 1600, height: 1000 });
  const { a, b } = dragWeek();
  const week = {
    ...plan([a, b]),
    targets: [
      { id: "t1", kind: "family", movement_id: null, family_id: "calf", body_area: null, muscle_group: null, unit: "sessions",
        min_per_week: 3, max_per_week: null, notes: null, subject_name: "Calf Raise", actual: 2, actual_with_optional: 2, status: "under" },
      { id: "t2", kind: "body_area", movement_id: null, family_id: null, body_area: "ankle", muscle_group: null, unit: "sets",
        min_per_week: 4, max_per_week: 8, notes: null, subject_name: "ankle", actual: 6, actual_with_optional: 6, status: "met" },
      { id: "t3", kind: "movement", movement_id: "pull-up", family_id: null, body_area: null, muscle_group: null, unit: "sessions",
        min_per_week: 2, max_per_week: 4, notes: null, subject_name: "Pull-up", actual: 0, actual_with_optional: 0, status: "under" },
    ],
  };
  const posts: unknown[] = [];
  await open(page, week);
  await page.route("**/session-api/weekly-training-targets", async (route) => {
    posts.push(route.request().postDataJSON());
    await route.fulfill({ status: 201, contentType: "application/json", body: "{}" });
  });

  await expect(page.getByRole("heading", { name: /1 of 3 targets met/ })).toBeVisible();
  await expect(page.getByText("Calf Raise: 2 of 3+ sessions / week (under)")).toBeVisible();

  const panel = page.getByRole("region", { name: "Weekly totals" });
  await panel.getByRole("tab", { name: "Movements" }).click();
  const calf = panel.getByRole("row", { name: /Calf Raise/ }).first();
  await expect(calf.getByText("3+ sessions / week")).toBeVisible();
  await expect(calf.locator('[data-target-status="under"]')).toHaveText(/Under/);
  await expect(panel.locator("[data-absent-target]")).toContainText("Pull-up");

  await panel.getByRole("tab", { name: "Muscle groups" }).click();
  await panel.getByRole("button", { name: "Set a target for Thighs" }).click();
  await panel.getByLabel("Min").fill("2");
  await panel.getByLabel("Max").fill("1");
  await panel.getByRole("button", { name: "Save" }).click();
  await expect(panel.getByRole("alert")).toHaveText("The minimum cannot be more than the maximum.");
  await panel.getByLabel("Max").fill("3");
  await panel.getByRole("button", { name: "Save" }).click();
  await expect.poll(() => posts.length).toBe(1);
  expect(posts[0]).toEqual({ kind: "muscle_group", muscle_group: "Thighs", unit: "sessions", min_per_week: 2, max_per_week: 3 });
});

const SPORTS = [
  { id: "s1", name: "cycling", label: "Cycling", sort_order: 1, is_active: true },
  { id: "s2", name: "climbing", label: "Climbing", sort_order: 4, is_active: true },
];

/** A week with one workout, a ride on Tuesday counted under done_outside, and a run imported from Strava on Friday. */
function activityWeek() {
  const body = plan([entry(0, ["2026-12-14", "2026-12-17"])]);
  return {
    ...body,
    activities: [
      { id: "act1", sport: "cycling", name: "Morning ride", local_date: "2026-12-15", duration_seconds: 3600, distance_meters: 25000, elevation_gain_meters: null, source: "manual", external_url: null },
      { id: "act2", sport: "running", name: "Lunch run", local_date: "2026-12-18", duration_seconds: 1800, distance_meters: null, elevation_gain_meters: null, source: "strava", external_url: "https://www.strava.com/activities/901" },
      { id: "act4", sport: "cycling", name: "Trainer ride", local_date: "2026-12-19", duration_seconds: 2700, distance_meters: 30000, elevation_gain_meters: 120, source: "wahoo", external_url: null },
    ],
    totals: {
      ...body.totals,
      by_body_area: [
        ...body.totals.by_body_area,
        { area: "cardio", movements: [], sessions: 1, days: ["2026-12-14"], sets: 1, sessions_with_optional: 1, sets_with_optional: 1, exercise_ids: [] },
      ],
      done_outside: {
        sessions: 1,
        duration_sec: 3600,
        by_sport: [{ sport: "cycling", sessions: 1, duration_sec: 3600, distance_meters: 25000 }],
        by_body_area: [{ area: "cardio", sessions: 1, duration_sec: 3600 }],
      },
    },
  };
}

async function openWithActivities(page: Page, requests: { method: string; path: string; body: unknown }[]) {
  await page.route("**/session-api/sports", (route) =>
    route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify(SPORTS) }));
  await page.route("**/session-api/activities**", async (route) => {
    const req = route.request();
    const path = new URL(req.url()).pathname;
    if (req.method() === "GET") {
      await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ ...activityWeek().activities[0], notes: "Windy" }) });
      return;
    }
    requests.push({ method: req.method(), path, body: req.postData() ? req.postDataJSON() : null });
    await route.fulfill({ status: req.method() === "POST" ? 201 : req.method() === "DELETE" ? 204 : 200, contentType: "application/json", body: req.method() === "DELETE" ? "" : "{}" });
  });
  await open(page, activityWeek());
}

test("an activity from Apple Health is labelled with where it came from", async ({ page }) => {
  test.skip(Boolean(process.env.PLAYWRIGHT_BASE_URL), "needs the stubbed API");
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.route("**/session-api/sports", (route) =>
    route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify(SPORTS) }));
  const week = activityWeek();
  await open(page, {
    ...week,
    activities: [
      ...week.activities,
      { id: "act3", sport: "cycling", name: "Outdoor Cycle", local_date: "2026-12-16", duration_seconds: 2700, distance_meters: 18000, elevation_gain_meters: 120, source: "apple_health", external_url: null },
    ],
  });

  const wednesday = page.locator('[data-day="2026-12-16"]');
  await expect(wednesday.getByRole("button", { name: "Edit Cycling · Outdoor Cycle · 45 min · 18 km" })).toBeVisible();
  await expect(wednesday.locator("[data-activity-source]")).toHaveText("Apple Health");
  await expect(wednesday.getByRole("link", { name: /^View on/ })).toHaveCount(0);
  // A manual activity carries no label, and a Strava one says it in its link.
  await expect(page.locator('[data-day="2026-12-15"] [data-activity-source]')).toHaveCount(0);
  await expect(page.locator('[data-day="2026-12-18"] [data-activity-source]')).toHaveCount(0);
});

test("the week shows its activities on their day and in the totals", async ({ page }) => {
  test.skip(Boolean(process.env.PLAYWRIGHT_BASE_URL), "needs the stubbed API");
  await page.setViewportSize({ width: 1440, height: 900 });
  await openWithActivities(page, []);

  const tuesday = page.locator('[data-day="2026-12-15"]');
  await expect(tuesday.getByRole("button", { name: "Edit Cycling · Morning ride · 1 h · 25 km" })).toBeVisible();
  await expect(tuesday.getByText("Rest")).toHaveCount(0);
  // A manual activity has no source to link to; an imported one links back.
  await expect(tuesday.getByRole("link", { name: /^View on/ })).toHaveCount(0);
  const imported = page.locator('[data-day="2026-12-18"]').getByRole("link", { name: "View on Strava: Lunch run" });
  await expect(imported).toHaveAttribute("href", "https://www.strava.com/activities/901");
  await expect(imported).toHaveText("View on Strava");
  await expect(page.locator('[data-day="2026-12-18"] [data-activity-source]')).toHaveCount(0);
  // Wahoo has no page to link to: its rides say where they came from.
  const saturday = page.locator('[data-day="2026-12-19"]');
  await expect(saturday.locator("[data-activity-source]")).toHaveText("Wahoo");
  await expect(saturday.getByRole("link", { name: /^View on/ })).toHaveCount(0);
  await expect(tuesday.locator("[data-activity-source]")).toHaveCount(0);

  const panel = page.getByRole("region", { name: "Weekly totals" });
  const outside = panel.locator("[data-done-outside]");
  await expect(outside.getByRole("heading", { name: "Done outside workouts" })).toBeVisible();
  await expect(outside.getByText("1 session · 1 h", { exact: true })).toBeVisible();
  await expect(outside.getByRole("listitem").filter({ hasText: "Cycling" })).toContainText("1 session · 1 h · 25 km");

  await panel.getByRole("tab", { name: "Body areas" }).click();
  await expect(panel.getByRole("row", { name: /Cardio/ }).locator("[data-outside-sessions]")).toHaveText("+1 done outside a workout");
  await expect(panel.getByRole("row", { name: /Ankle/ }).locator("[data-outside-sessions]")).toHaveCount(0);
});

test("adds, edits and deletes an activity", async ({ page }) => {
  test.skip(Boolean(process.env.PLAYWRIGHT_BASE_URL), "needs the stubbed API");
  await page.setViewportSize({ width: 1440, height: 900 });
  const requests: { method: string; path: string; body: unknown }[] = [];
  await openWithActivities(page, requests);

  await page.getByRole("button", { name: "Add activity" }).click();
  const add = page.getByRole("region", { name: "Add activity" });
  await add.getByRole("button", { name: "Add activity" }).click();
  await expect(add.getByRole("alert")).toHaveText("Choose a sport.");
  await add.getByLabel("Sport").selectOption("cycling");
  await add.getByLabel("Name").fill("Evening ride");
  await add.getByLabel("Date").fill("2026-12-16");
  await add.getByLabel("Duration (minutes)").fill("60");
  await add.getByLabel("Distance (km, optional)").fill("20");
  await add.getByRole("button", { name: "Add activity" }).click();
  await expect.poll(() => requests.length).toBe(1);
  expect(requests[0]).toEqual({
    method: "POST",
    path: "/session-api/activities",
    body: { sport: "cycling", name: "Evening ride", started_at: "2026-12-16T12:00:00Z", local_date: "2026-12-16", duration_seconds: 3600, distance_meters: 20000, notes: null },
  });
  await expect(page.getByRole("status")).toContainText("Added Evening ride.");
  await expect(add).toHaveCount(0);

  await page.getByRole("button", { name: "Edit Cycling · Morning ride · 1 h · 25 km" }).click();
  const editor = page.getByRole("region", { name: "Edit Morning ride" });
  await expect(editor.getByLabel("Notes (optional)")).toHaveValue("Windy");
  await expect(editor.getByLabel("Date")).toBeDisabled();
  await editor.getByLabel("Duration (minutes)").fill("90");
  await editor.getByRole("button", { name: "Save" }).click();
  await expect.poll(() => requests.length).toBe(2);
  expect(requests[1]).toEqual({
    method: "PATCH",
    path: "/session-api/activities/act1",
    body: { sport: "cycling", name: "Morning ride", notes: "Windy", duration_seconds: 5400 },
  });

  await page.getByRole("button", { name: "Edit Cycling · Morning ride · 1 h · 25 km" }).click();
  await page.getByRole("region", { name: "Edit Morning ride" }).getByRole("button", { name: "Delete…" }).click();
  await page.getByRole("group", { name: "Delete Morning ride?" }).getByRole("button", { name: "Delete" }).click();
  await expect.poll(() => requests.length).toBe(3);
  expect(requests[2]).toEqual({ method: "DELETE", path: "/session-api/activities/act1", body: null });
  await expect(page.getByRole("status")).toContainText("Deleted Morning ride.");
});

test("a scheduled day's start time is shown, set and cleared", async ({ page }) => {
  test.skip(Boolean(process.env.PLAYWRIGHT_BASE_URL), "needs the stubbed API");
  await page.setViewportSize({ width: 1600, height: 1000 });
  const { a, b } = dragWeek();
  const timed = { ...a, days: a.days.map((d) => ({ ...d, start_time: "07:30" as string | null })) };
  const calls: { method: string; path: string; body: unknown }[] = [];
  await open(page, plan([timed, b]));
  await page.route("**/session-api/**", async (route) => {
    const request = route.request();
    const url = new URL(request.url());
    if (url.pathname.endsWith("/week-plan")) return route.fallback();
    calls.push({ method: request.method(), path: url.pathname, body: request.postData() ? request.postDataJSON() : null });
    return route.fulfill({ status: 200, contentType: "application/json", body: "{}" });
  });

  const colA = page.getByRole("region", { name: "Workout with a fairly long name number 1" });
  await expect(colA.getByRole("button", { name: "Mon 07:30: drag to another day" })).toBeVisible();
  await expect(page.getByRole("list", { name: "Days" }).getByText("07:30")).toBeVisible();
  await expect(colA.getByLabel("Start time on Mon 14")).toHaveValue("07:30");

  const colB = page.getByRole("region", { name: "Workout with a fairly long name number 2" });
  await colB.getByLabel("Start time on Tue 15").fill("18:15");
  await colB.getByRole("form", { name: /on Tue 15$/ }).getByRole("button", { name: "Set", exact: true }).click();
  await expect.poll(() => calls.length).toBe(1);
  expect(calls[0]).toEqual({
    method: "PUT",
    path: `/session-api/scheduled-workouts/${b.workout_id}-2026-12-15`,
    body: { date: "2026-12-15", start_time: "18:15", notes: null },
  });
  await expect(page.getByRole("status").filter({ hasText: "starts at 18:15." })).toBeVisible();

  await colA.getByRole("button", { name: "Clear the start time on Mon 14" }).click();
  await expect.poll(() => calls.length).toBe(2);
  expect(calls[1]).toEqual({
    method: "PUT",
    path: `/session-api/scheduled-workouts/${a.workout_id}-2026-12-14`,
    body: { date: "2026-12-14", start_time: null, notes: null },
  });
});

const climb = (id: string, over: Record<string, unknown>) => ({
  id, activity_id: "act2", position: 0, route_name: "Route", grade: "5.10a", route_type: "sport", style: "lead", lead_style: "redpoint",
  pitches: 1, length_meters: null, location: null, notes: null, stars: null, external_url: null, ...over,
});

/** activityWeek with an imported day of climbing on Thursday. */
function climbingWeek() {
  const body = activityWeek();
  return {
    ...body,
    activities: [
      ...body.activities,
      {
        id: "act2", sport: "climbing", name: "Climbing: Red Rock", local_date: "2026-12-17", duration_seconds: null, distance_meters: null,
        elevation_gain_meters: null, source: "mountain_project",
        climbs: [
          climb("c1", { route_name: "Potato Chip", grade: "V4", route_type: "boulder", style: "send", lead_style: "flash", external_url: "https://www.mountainproject.com/route/105733001/potato-chip" }),
          climb("c2", { route_name: "Crimson Chrysalis", grade: "5.8", route_type: "trad", lead_style: "onsight", pitches: 9, position: 1 }),
          climb("c3", { route_name: "Sunny and Steep", grade: "5.12a", lead_style: "fell_hung", position: 2 }),
        ],
      },
    ],
  };
}

test("a day of climbing expands to its climbs, and takes a duration", async ({ page }) => {
  test.skip(Boolean(process.env.PLAYWRIGHT_BASE_URL), "needs the stubbed API");
  await page.setViewportSize({ width: 1440, height: 900 });
  const requests: { method: string; path: string; body: unknown }[] = [];
  await page.route("**/session-api/sports", (route) =>
    route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify(SPORTS) }));
  await page.route("**/session-api/activities/**", async (route) => {
    const req = route.request();
    requests.push({ method: req.method(), path: new URL(req.url()).pathname, body: req.postData() ? req.postDataJSON() : null });
    await route.fulfill({ status: 200, contentType: "application/json", body: "{}" });
  });
  await open(page, climbingWeek());

  const thursday = page.locator('[data-day="2026-12-17"]');
  const row = thursday.getByRole("button", { name: /Climbing · Climbing: Red Rock/ });
  await expect(row).toHaveAttribute("aria-expanded", "false");
  await expect(row.locator("[data-climbs-summary]")).toHaveText("3 climbs · hardest 5.8, V4");
  await expect(thursday.getByRole("list", { name: "Climbs on Climbing: Red Rock" })).toHaveCount(0);

  await row.click();
  await expect(row).toHaveAttribute("aria-expanded", "true");
  const climbs = thursday.getByRole("list", { name: "Climbs on Climbing: Red Rock" }).getByRole("listitem");
  await expect(climbs).toHaveCount(3);
  await expect(climbs.nth(0).getByRole("link", { name: "Potato Chip" })).toHaveAttribute("href", "https://www.mountainproject.com/route/105733001/potato-chip");
  await expect(climbs.nth(0)).toContainText("V4 · Send, flash");
  await expect(climbs.nth(1)).toContainText("5.8 · Lead, onsight · 9 pitches");
  await expect(climbs.nth(2)).toContainText("5.12a · Lead, fell/hung · 1 pitch");

  await thursday.getByLabel("Duration (minutes)").fill("240");
  await thursday.getByRole("button", { name: "Save" }).click();
  await expect.poll(() => requests.length).toBe(1);
  expect(requests[0]).toEqual({ method: "PATCH", path: "/session-api/activities/act2", body: { duration_seconds: 14400 } });
  await expect(page.getByRole("status")).toContainText("Saved the duration of Climbing: Red Rock.");
});
