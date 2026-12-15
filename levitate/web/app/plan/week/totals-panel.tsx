"use client";

import { Fragment, useEffect, useState } from "react";
import type { WeekCount, WeekPlan } from "@/lib/api";
import { AREA_LABELS, areaGroups, areaMovements, countText, daysText, rowId, totalsText } from "@/lib/week-plan-totals.mjs";

export type TotalsTab = "exercises" | "movements" | "body_areas" | "muscle_groups";

export const TOTALS_TABS: { id: TotalsTab; label: string }[] = [
  { id: "exercises", label: "Exercises" },
  { id: "movements", label: "Movements" },
  { id: "body_areas", label: "Body areas" },
  { id: "muscle_groups", label: "Muscle groups" },
];

function Count({ row, field, includeOptional }: { row: WeekCount; field: "sessions" | "sets"; includeOptional: boolean }) {
  const { main, extra } = countText(row, field, includeOptional);
  return (
    <td className="px-2 py-1 text-right tabular-nums">
      {main}
      {extra && <span className="block text-xs text-gray-400">{extra}</span>}
    </td>
  );
}

/** One row of a totals table: hovering or focusing it points at its exercises in the columns. */
function Row({
  row,
  label,
  selected,
  includeOptional,
  onHover,
  indent = false,
  children,
}: {
  row: WeekCount;
  label: React.ReactNode;
  selected: boolean;
  includeOptional: boolean;
  onHover: (ids: string[] | null) => void;
  indent?: boolean;
  children?: React.ReactNode;
}) {
  return (
    <tr
      tabIndex={0}
      aria-current={selected ? "true" : undefined}
      data-selected={selected || undefined}
      onMouseEnter={() => onHover(row.exercise_ids)}
      onMouseLeave={() => onHover(null)}
      onFocus={() => onHover(row.exercise_ids)}
      onBlur={() => onHover(null)}
      className={`border-t border-gray-100 align-top outline-none focus-visible:ring-2 focus-visible:ring-blue-500 hover:bg-yellow-50 ${selected ? "bg-yellow-100" : ""}`}
    >
      <td className={`px-2 py-1 ${indent ? "pl-6 text-gray-700" : ""}`}>
        {label}
        {children}
      </td>
      <Count row={row} field="sessions" includeOptional={includeOptional} />
      <td className="px-2 py-1 text-xs text-gray-600">{daysText(row.days)}</td>
      <Count row={row} field="sets" includeOptional={includeOptional} />
    </tr>
  );
}

function Head({ first, times }: { first: string; times: string }) {
  return (
    <thead>
      <tr className="text-left text-xs font-semibold text-gray-500">
        <th scope="col" className="px-2 py-1">{first}</th>
        <th scope="col" className="px-2 py-1 text-right">{times}</th>
        <th scope="col" className="px-2 py-1">Days</th>
        <th scope="col" className="px-2 py-1 text-right">Weekly sets</th>
      </tr>
    </thead>
  );
}

function rowLabel(row: { name: string; kind?: string; choice: boolean }) {
  return (
    <>
      {row.name}
      {row.kind === "family" && <span className="text-xs text-gray-500"> · all variants</span>}
      {row.choice && <span className="text-xs text-gray-500"> · choice</span>}
    </>
  );
}

export default function TotalsPanel({
  totals,
  tab,
  onTab,
  includeOptional,
  selectedRowId,
  onHover,
}: {
  totals: WeekPlan["totals"];
  tab: TotalsTab;
  onTab: (tab: TotalsTab) => void;
  includeOptional: boolean;
  selectedRowId: string | null;
  onHover: (ids: string[] | null) => void;
}) {
  const [expanded, setExpanded] = useState<Set<string>>(new Set());
  const [copied, setCopied] = useState<string | null>(null);

  useEffect(() => {
    if (selectedRowId) document.querySelector("[data-totals] tr[data-selected]")?.scrollIntoView({ block: "nearest" });
  }, [selectedRowId, tab]);

  function copy() {
    navigator.clipboard
      .writeText(totalsText(tab, totals, includeOptional))
      .then(() => setCopied("Copied as text."))
      .catch(() => setCopied("Could not copy. Select the table and copy it instead."));
  }

  function toggle(area: string) {
    setExpanded((prev) => {
      const next = new Set(prev);
      if (next.has(area)) next.delete(area);
      else next.add(area);
      return next;
    });
  }

  const rowProps = (row: WeekCount & { key?: string; choice?: boolean; area?: string; muscle_group?: string }) => ({
    row,
    selected: rowId(row) === selectedRowId,
    includeOptional,
    onHover,
  });

  return (
    <section aria-labelledby="totals-heading" className="space-y-3 rounded-lg border border-gray-200 p-4" data-totals>
      <div className="flex items-center justify-between gap-2">
        <h2 id="totals-heading" className="font-semibold">Weekly totals</h2>
        <button type="button" onClick={copy} className="rounded-md border border-gray-300 px-2 py-1 text-xs hover:bg-gray-50">
          Copy as text
        </button>
      </div>
      <p aria-live="polite" className="text-xs text-gray-500">{copied}</p>
      <div role="tablist" aria-label="Totals by" className="flex flex-wrap gap-1">
        {TOTALS_TABS.map((t) => (
          <button
            key={t.id}
            id={`totals-tab-${t.id}`}
            type="button"
            role="tab"
            aria-selected={tab === t.id}
            aria-controls="totals-tabpanel"
            onClick={() => { setCopied(null); onTab(t.id); }}
            className={`rounded-md px-2 py-1 text-sm ${tab === t.id ? "bg-gray-900 text-white" : "border border-gray-300 text-gray-700 hover:bg-gray-50"}`}
          >
            {t.label}
          </button>
        ))}
      </div>
      <div id="totals-tabpanel" role="tabpanel" aria-labelledby={`totals-tab-${tab}`} className="overflow-x-auto">
        <table className="w-full text-sm">
          {(tab === "exercises" || tab === "movements") && (
            <>
              <Head first={tab === "exercises" ? "Exercise" : "Movement"} times="Times / week" />
              {areaGroups(tab === "exercises" ? totals.by_exercise : totals.by_movement).map((group: { area: string; label: string; rows: (WeekCount & { key: string; name: string; kind?: string; choice: boolean })[] }) => (
                <tbody key={group.area}>
                  <tr>
                    <th scope="rowgroup" colSpan={4} className="bg-gray-50 px-2 py-1 text-left text-xs font-semibold uppercase tracking-wide text-gray-500">
                      {group.label}
                    </th>
                  </tr>
                  {group.rows.map((row) => (
                    <Row key={rowId(row)} {...rowProps(row)} label={rowLabel(row)} />
                  ))}
                </tbody>
              ))}
            </>
          )}
          {tab === "body_areas" && (
            <>
              <Head first="Body area" times="Days trained" />
              <tbody>
                {totals.by_body_area.map((area) => {
                  const open = expanded.has(area.area);
                  const label = AREA_LABELS[area.area as keyof typeof AREA_LABELS] ?? area.area;
                  return (
                    <Fragment key={area.area}>
                      <Row {...rowProps(area)} label={label}>
                        <button
                          type="button"
                          aria-expanded={open}
                          onClick={() => toggle(area.area)}
                          className="ml-2 text-xs text-blue-700 underline"
                        >
                          {open ? "Hide movements" : "Show movements"}
                          <span className="sr-only"> in {label}</span>
                        </button>
                      </Row>
                      {open && areaMovements(area, totals.by_movement).map((row: (typeof totals.by_movement)[number]) => (
                        <Row key={rowId(row)} {...rowProps(row)} label={rowLabel(row)} indent />
                      ))}
                    </Fragment>
                  );
                })}
              </tbody>
            </>
          )}
          {tab === "muscle_groups" && (
            <>
              <Head first="Muscle group" times="Sessions" />
              <tbody>
                {totals.by_muscle_group.map((group) => (
                  <Row key={group.muscle_group} {...rowProps(group)} label={group.muscle_group} />
                ))}
              </tbody>
            </>
          )}
        </table>
        {totals.by_exercise.length === 0 && <p className="px-2 py-3 text-sm text-gray-500">Nothing to count this week.</p>}
      </div>
    </section>
  );
}
