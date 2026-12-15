"use client";

import { createContext, useContext } from "react";

/**
 * reload() re-reads GET /week-plan: the columns, estimates, totals panel and
 * warnings all redraw from the new response. Anything on the page that
 * edits the week calls it after a change.
 */
export const WeekPlanReloadContext = createContext<() => void>(() => {});

export function useWeekPlanReload(): () => void {
  return useContext(WeekPlanReloadContext);
}
