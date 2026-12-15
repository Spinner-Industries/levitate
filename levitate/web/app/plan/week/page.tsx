import type { Metadata } from "next";
import { redirect } from "next/navigation";
import { getSessionToken } from "@/lib/auth";
import { signInHref } from "@/lib/sign-in-next.mjs";
import { mondayOf, weekParam } from "@/lib/week-plan.mjs";
import WeekPlanView from "./week-plan-view";

export const metadata: Metadata = {
  title: "Week — Levitate",
};

/** The signed-in user's own week, one column per workout. Not admin-only. */
export default async function WeekPlanPage({
  searchParams,
}: {
  searchParams: Promise<{ week?: string | string[] }>;
}) {
  const { week } = await searchParams;
  const chosen = weekParam(week);
  if (!(await getSessionToken())) {
    redirect(signInHref(chosen ? `/plan/week?week=${chosen}` : "/plan/week"));
  }
  const shown = chosen ?? mondayOf(new Date());
  // Keyed by week, so changing week starts the view afresh.
  return <WeekPlanView key={shown} week={shown} />;
}
