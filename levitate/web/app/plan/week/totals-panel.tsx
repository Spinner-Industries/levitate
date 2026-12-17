"use client";

import { Fragment, useEffect, useState } from "react";
import type { GoSport, WeekCount, WeekPlan, WeekTarget } from "@/lib/api";
import { outsideSessions } from "@/lib/activities.mjs";
import { DoneOutside } from "./week-plan-activities";
import { AREA_LABELS, areaGroups, areaMovements, countText, daysText, rowId, totalsText } from "@/lib/week-plan-totals.mjs";
import {
  absentTargets,
  parseTargetInput,
  rangeText,
  rowSubject,
  statusLabel,
  subjectLabel,
  targetRequest,
  targetsForSubject,
} from "@/lib/week-plan-targets.mjs";

type Edit = (req: { method: string; path: string; body?: unknown }, done: string, what: string) => Promise<boolean>;

/** What a target names: { kind, movement_id | family_id | body_area | muscle_group }. */
type Subject = Record<string, string>;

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
  target,
}: {
  row: WeekCount;
  label: React.ReactNode;
  selected: boolean;
  includeOptional: boolean;
  onHover: (ids: string[] | null) => void;
  indent?: boolean;
  children?: React.ReactNode;
  /** The target cell, on tabs that take targets. */
  target?: React.ReactNode;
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
      {target !== undefined && <td className="px-2 py-1 align-top">{target}</td>}
    </tr>
  );
}

function Head({ first, times, withTarget }: { first: string; times: string; withTarget: boolean }) {
  return (
    <thead>
      <tr className="text-left text-xs font-semibold text-gray-500">
        <th scope="col" className="px-2 py-1">{first}</th>
        <th scope="col" className="px-2 py-1 text-right">{times}</th>
        <th scope="col" className="px-2 py-1">Days</th>
        <th scope="col" className="px-2 py-1 text-right">Weekly sets</th>
        {withTarget && <th scope="col" className="px-2 py-1">Target</th>}
      </tr>
    </thead>
  );
}

/** A target's status as an icon and words. */
export function TargetStatus({ status }: { status: string }) {
  const { icon, text } = statusLabel(status);
  const tone = status === "met" ? "border-green-300 bg-green-50 text-green-900" : status === "over" ? "border-amber-300 bg-amber-50 text-amber-900" : "border-red-300 bg-red-50 text-red-900";
  return (
    <span className={`inline-flex items-center gap-1 rounded border px-1 text-xs font-medium ${tone}`} data-target-status={status}>
      <span aria-hidden="true">{icon}</span>
      {text}
    </span>
  );
}

/** Setting, changing or clearing one target of a subject inline. */
function TargetEditor({ subject, existing, label, edit, onDone }: { subject: Subject; existing?: WeekTarget; label: string; edit: Edit; onDone: () => void }) {
  const [min, setMin] = useState(existing?.min_per_week?.toString() ?? "");
  const [max, setMax] = useState(existing?.max_per_week?.toString() ?? "");
  const [unit, setUnit] = useState<string>(existing?.unit ?? "sessions");
  const [error, setError] = useState<string | null>(null);

  async function save(event: React.FormEvent) {
    event.preventDefault();
    const value = parseTargetInput({ min, max, unit });
    if (!value.ok) {
      setError(value.error ?? "Check the numbers.");
      return;
    }
    setError(null);
    if (await edit(targetRequest(existing ?? null, subject, value), `Target for ${label} saved.`, `save the target for ${label}`)) onDone();
  }

  async function clear() {
    if (existing && (await edit(targetRequest(existing, subject, null), `Target for ${label} cleared.`, `clear the target for ${label}`))) onDone();
  }

  return (
    <form onSubmit={save} className="space-y-1 rounded border border-gray-300 bg-white p-2 text-xs" aria-label={`Target for ${label}`}>
      <div className="flex flex-wrap items-center gap-1">
        <label className="flex items-center gap-1">
          Min
          <input inputMode="numeric" value={min} onChange={(e) => setMin(e.target.value)} className="w-10 rounded border border-gray-300 px-1" />
        </label>
        <label className="flex items-center gap-1">
          Max
          <input inputMode="numeric" value={max} onChange={(e) => setMax(e.target.value)} className="w-10 rounded border border-gray-300 px-1" />
        </label>
        <label className="flex items-center gap-1">
          <span className="sr-only">Unit</span>
          <select value={unit} onChange={(e) => setUnit(e.target.value)} className="rounded border border-gray-300 px-1">
            <option value="sessions">sessions</option>
            <option value="sets">sets</option>
          </select>
        </label>
        <span>/ week</span>
      </div>
      {error && <p role="alert" className="text-red-700">{error}</p>}
      <div className="flex gap-1">
        <button type="submit" className="rounded bg-gray-900 px-2 py-0.5 font-medium text-white">Save</button>
        {existing && (
          <button type="button" onClick={() => void clear()} className="rounded border border-gray-300 px-2 py-0.5">Clear</button>
        )}
        <button type="button" onClick={onDone} className="rounded border border-gray-300 px-2 py-0.5">Cancel</button>
      </div>
    </form>
  );
}

/**
 * A row's target cell: each target (one per unit) as its range and status,
 * each editable, and a way to add one for a unit not yet targeted.
 */
function TargetCell({ subject, targets, label, edit }: { subject: Subject | null; targets: WeekTarget[]; label: string; edit?: Edit }) {
  const [editing, setEditing] = useState<string | null>(null);
  if (!subject) return <span className="text-xs text-gray-400">—</span>;
  const mine = targetsForSubject(targets, subject) as WeekTarget[];
  return (
    <div className="space-y-1">
      {mine.map((t) =>
        editing === t.id && edit ? (
          <TargetEditor key={t.id} subject={subject} existing={t} label={label} edit={edit} onDone={() => setEditing(null)} />
        ) : (
          <div key={t.id} className="flex flex-wrap items-center gap-1 text-xs">
            {edit ? (
              <button type="button" onClick={() => setEditing(t.id)} className="underline decoration-dotted" aria-label={`Edit target for ${label}: ${rangeText(t)}`}>
                {rangeText(t)}
              </button>
            ) : (
              <span>{rangeText(t)}</span>
            )}
            <TargetStatus status={t.status} />
          </div>
        ),
      )}
      {edit && mine.length < 2 && (editing === "new" ? (
        <TargetEditor subject={subject} label={label} edit={edit} onDone={() => setEditing(null)} />
      ) : (
        <button type="button" onClick={() => setEditing("new")} className="text-xs text-blue-700 underline" aria-label={`Set a target for ${label}`}>
          {mine.length === 0 ? "Set target" : "Add target"}
        </button>
      ))}
    </div>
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
  targets = [],
  edit,
  sports = [],
}: {
  totals: WeekPlan["totals"];
  tab: TotalsTab;
  onTab: (tab: TotalsTab) => void;
  includeOptional: boolean;
  selectedRowId: string | null;
  onHover: (ids: string[] | null) => void;
  /** The week's targets, with their status; editable when edit is given. */
  targets?: WeekTarget[];
  edit?: Edit;
  /** The sports list, for the activities' labels. */
  sports?: GoSport[];
}) {
  const [expanded, setExpanded] = useState<Set<string>>(new Set());
  const [copied, setCopied] = useState<string | null>(null);
  const [targetsOnly, setTargetsOnly] = useState(false);
  const withTarget = tab !== "exercises";
  const columns = withTarget ? 5 : 4;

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

  // The target cell of a row on a tab that takes targets; rowTab says which
  // kind of row it is (a body area's movement rows are movement rows).
  const targetFor = (rowTab: TotalsTab, row: Record<string, unknown>, label: string) =>
    withTarget ? <TargetCell subject={rowSubject(rowTab, row)} targets={targets} label={label} edit={edit} /> : undefined;
  const hasTarget = (rowTab: TotalsTab, row: Record<string, unknown>) => {
    const subject = rowSubject(rowTab, row);
    return subject !== null && targetsForSubject(targets, subject).length > 0;
  };
  const shown = <T extends Record<string, unknown>>(rowTab: TotalsTab, rows: T[]) => (targetsOnly ? rows.filter((r) => hasTarget(rowTab, r)) : rows);
  const absent = absentTargets(tab, totals, targets) as WeekTarget[];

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
      {withTarget && (
        <label className="flex items-center gap-2 text-xs text-gray-700">
          <input type="checkbox" checked={targetsOnly} onChange={(e) => setTargetsOnly(e.target.checked)} />
          Targets only
        </label>
      )}
      <div id="totals-tabpanel" role="tabpanel" aria-labelledby={`totals-tab-${tab}`} className="overflow-x-auto">
        <table className="w-full text-sm">
          {(tab === "exercises" || tab === "movements") && (
            <>
              <Head first={tab === "exercises" ? "Exercise" : "Movement"} times="Times / week" withTarget={withTarget} />
              {areaGroups(tab === "exercises" ? totals.by_exercise : shown("movements", totals.by_movement)).map((group: { area: string; label: string; rows: (WeekCount & { key: string; name: string; kind?: string; choice: boolean })[] }) => (
                <tbody key={group.area}>
                  <tr>
                    <th scope="rowgroup" colSpan={columns} className="bg-gray-50 px-2 py-1 text-left text-xs font-semibold uppercase tracking-wide text-gray-500">
                      {group.label}
                    </th>
                  </tr>
                  {group.rows.map((row) => (
                    <Row key={rowId(row)} {...rowProps(row)} label={rowLabel(row)} target={targetFor("movements", row, row.name)} />
                  ))}
                </tbody>
              ))}
            </>
          )}
          {tab === "body_areas" && (
            <>
              <Head first="Body area" times="Days trained" withTarget />
              <tbody>
                {shown("body_areas", totals.by_body_area).map((area) => {
                  const open = expanded.has(area.area);
                  const label = AREA_LABELS[area.area as keyof typeof AREA_LABELS] ?? area.area;
                  const outside = outsideSessions(totals.done_outside, area.area);
                  const labelWithOutside = (
                    <>
                      {label}
                      {outside > 0 && (
                        <span className="block text-xs text-green-800" data-outside-sessions>
                          +{outside} done outside a workout
                        </span>
                      )}
                    </>
                  );
                  return (
                    <Fragment key={area.area}>
                      <Row {...rowProps(area)} label={labelWithOutside} target={targetFor("body_areas", area, label)}>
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
                        <Row key={rowId(row)} {...rowProps(row)} label={rowLabel(row)} indent target={targetFor("movements", row, row.name)} />
                      ))}
                    </Fragment>
                  );
                })}
              </tbody>
            </>
          )}
          {tab === "muscle_groups" && (
            <>
              <Head first="Muscle group" times="Sessions" withTarget />
              <tbody>
                {shown("muscle_groups", totals.by_muscle_group).map((group) => (
                  <Row key={group.muscle_group} {...rowProps(group)} label={group.muscle_group} target={targetFor("muscle_groups", group, group.muscle_group)} />
                ))}
              </tbody>
            </>
          )}
          {absent.length > 0 && (
            <tbody>
              <tr>
                <th scope="rowgroup" colSpan={columns} className="bg-gray-50 px-2 py-1 text-left text-xs font-semibold uppercase tracking-wide text-gray-500">
                  Not in this week
                </th>
              </tr>
              {absent.map((t) => (
                <tr key={t.id} className="border-t border-gray-100 align-top" data-absent-target>
                  <td className="px-2 py-1">{subjectLabel(t)}</td>
                  <td className="px-2 py-1 text-right tabular-nums">0</td>
                  <td className="px-2 py-1 text-xs text-gray-600">—</td>
                  <td className="px-2 py-1 text-right tabular-nums">0</td>
                  <td className="px-2 py-1">
                    <TargetCell subject={{ kind: t.kind, ...(t.movement_id ? { movement_id: t.movement_id } : {}), ...(t.family_id ? { family_id: t.family_id } : {}), ...(t.body_area ? { body_area: t.body_area } : {}), ...(t.muscle_group ? { muscle_group: t.muscle_group } : {}) }} targets={[t]} label={subjectLabel(t)} edit={edit} />
                  </td>
                </tr>
              ))}
            </tbody>
          )}
        </table>
        {totals.by_exercise.length === 0 && absent.length === 0 && <p className="px-2 py-3 text-sm text-gray-500">Nothing to count this week.</p>}
      </div>
      <DoneOutside done={totals.done_outside} sports={sports} />
    </section>
  );
}
