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
    totals: { required_sec: entries.length * 3600, with_optional_sec: entries.length * 4000 },
    warnings: [],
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
