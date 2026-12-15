"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useRef, useState } from "react";
import {
  closestCorners,
  DndContext,
  DragOverlay,
  KeyboardSensor,
  PointerSensor,
  pointerWithin,
  useDraggable,
  useDroppable,
  useSensor,
  useSensors,
  type CollisionDetection,
  type DragEndEvent,
  type DragOverEvent,
  type DragStartEvent,
} from "@dnd-kit/core";
import { sortableKeyboardCoordinates } from "@dnd-kit/sortable";
import { api, GoSuperset, GoWorkoutExercise, WeekPlan, WeekPlanEntry, WeekWarning } from "@/lib/api";
import {
  applyMove,
  canDrop,
  choiceLocked,
  dropHint,
  dropToMove,
  groupLocationOf,
  inverseMove,
  locationOf,
  moveRequest,
} from "@/lib/week-plan-move.mjs";
import { signInHref } from "@/lib/sign-in-next.mjs";
import { duplicateExerciseIds, rowForExercise, rowId, tabRows, warningTargets } from "@/lib/week-plan-totals.mjs";
import TotalsPanel, { type TotalsTab } from "./totals-panel";
import { WeekPlanReloadContext } from "./week-plan-context";
import {
  addDays,
  dayLabel,
  dayStrip,
  formatDuration,
  groupLabel,
  mondayOf,
  multiDayLine,
  prescription,
  sectionItems,
  weekRangeLabel,
} from "@/lib/week-plan.mjs";

function Badge({ children, tone = "gray" }: { children: React.ReactNode; tone?: "gray" | "amber" | "blue" }) {
  const tones = {
    gray: "border-gray-300 bg-gray-50 text-gray-700",
    amber: "border-amber-300 bg-amber-50 text-amber-900",
    blue: "border-blue-300 bg-blue-50 text-blue-900",
  };
  return <span className={`inline-block rounded border px-1.5 py-0.5 text-xs font-medium ${tones[tone]}`}>{children}</span>;
}

/** How the columns mark exercises: the ones a totals row points at, and duplicates. */
type ColumnMarks = {
  highlighted: Set<string> | null;
  duplicates: Set<string>;
  onSelect: (exerciseId: string) => void;
};

/** What a drag carries, and what a drop target says about itself. */
type DragData = { kind: "exercise" | "group"; workoutId: string; id: string; name: string };
/** A place to drop: before beforeId (an exercise, or "group:<id>"), or last when null; inside group groupId when set. */
type DropData = { workoutId: string; sectionId: string; beforeId: string | null; groupId: string | null };

/**
 * An exercise's part in drag and drop: dragged by its handle (copied when
 * its workout is read-only), and a drop target meaning "before this
 * exercise" (inside its group, for a member) in a column that takes drops.
 * lockedReason, when set, is why it cannot be dragged.
 */
type RowDnd = {
  workoutId: string;
  sectionId: string;
  groupId: string | null;
  droppable: boolean;
  copyOnly: boolean;
  hint: string | null;
  lockedReason: string | null;
};

const CHOICE_LOCKED = "A choice group needs at least two options. Add another option before moving this one out.";

function ExerciseRow({ exercise, group, marks, dnd }: { exercise: GoWorkoutExercise; group?: GoSuperset; marks: ColumnMarks; dnd?: RowDnd }) {
  const name = exercise.exercise_name || exercise.movement_name;
  const summary = prescription(exercise, group);
  const highlighted = marks.highlighted?.has(exercise.id) ?? false;
  const { attributes, listeners, setNodeRef: setDragRef, setActivatorNodeRef, isDragging } = useDraggable({
    id: `drag:${exercise.id}`,
    data: { kind: "exercise", workoutId: dnd?.workoutId ?? "", id: exercise.id, name } satisfies DragData,
    disabled: !dnd || Boolean(dnd.lockedReason),
  });
  const { setNodeRef: setDropRef, isOver } = useDroppable({
    id: `before:${exercise.id}`,
    data: { workoutId: dnd?.workoutId ?? "", sectionId: dnd?.sectionId ?? "", beforeId: exercise.id, groupId: dnd?.groupId ?? null } satisfies DropData,
    disabled: !dnd?.droppable,
  });
  const setRef = useCallback((node: HTMLElement | null) => { setDragRef(node); setDropRef(node); }, [setDragRef, setDropRef]);
  return (
    <li
      ref={setRef}
      className={`-mx-1 rounded px-1 py-1.5 ${highlighted ? "bg-yellow-100 ring-1 ring-yellow-400" : ""} ${isDragging ? "opacity-40" : ""}`}
      data-highlighted={highlighted || undefined}
      data-exercise-id={exercise.id}
      title={exercise.notes ?? undefined}
    >
      {isOver && (
        <p className="mb-1 border-t-2 border-blue-600 pt-0.5 text-xs font-medium text-blue-800" data-drop-hint>
          {dnd?.hint}
        </p>
      )}
      <div className="flex items-baseline justify-between gap-2">
        {dnd?.lockedReason && (
          <button
            type="button"
            aria-disabled="true"
            aria-label={`${name} can't be moved out: ${dnd.lockedReason}`}
            title={dnd.lockedReason}
            className="shrink-0 cursor-not-allowed rounded px-0.5 text-gray-300"
          >
            <span aria-hidden="true">⠿</span>
          </button>
        )}
        {dnd && !dnd.lockedReason && (
          <button
            type="button"
            ref={setActivatorNodeRef}
            {...listeners}
            {...attributes}
            aria-label={`${dnd.copyOnly ? "Copy" : "Move"} ${name}`}
            title={dnd.copyOnly ? "Drag to copy (read-only workout)" : "Drag to move; hold Alt to copy"}
            className="shrink-0 cursor-grab touch-none rounded px-0.5 text-gray-400 hover:text-gray-700"
          >
            <span aria-hidden="true">⠿</span>
          </button>
        )}
        <button
          type="button"
          onClick={() => marks.onSelect(exercise.id)}
          className="min-w-0 flex-1 text-left text-sm text-gray-900 hover:underline"
          title="Show in weekly totals"
        >
          {name}
        </button>
        <span className="flex shrink-0 gap-1">
          {marks.duplicates.has(exercise.id) && <Badge tone="amber">Duplicate</Badge>}
          {exercise.is_optional && <Badge>Optional</Badge>}
        </span>
      </div>
      {summary && <p className="text-xs text-gray-600">{summary}</p>}
      {exercise.notes && (
        <details className="text-xs text-gray-600">
          <summary className="cursor-pointer text-gray-500">Note</summary>
          <p className="mt-1 whitespace-pre-line">{exercise.notes}</p>
        </details>
      )}
    </li>
  );
}

/** The end of a section, as a drop target, shown only while dragging over a column that takes drops. */
function SectionEnd({ workoutId, sectionId, hint }: { workoutId: string; sectionId: string; hint: string }) {
  const { setNodeRef, isOver } = useDroppable({
    id: `end:${workoutId}:${sectionId}`,
    data: { workoutId, sectionId, beforeId: null, groupId: null } satisfies DropData,
  });
  return (
    <li
      ref={setNodeRef}
      data-drop-end
      className={`mt-1 rounded border border-dashed px-2 py-1 text-xs ${isOver ? "border-blue-600 bg-blue-50 font-medium text-blue-800" : "border-gray-300 text-gray-500"}`}
    >
      {isOver ? hint : "Drop here to add at the end"}
    </li>
  );
}

/** The end of a group, as a drop target: an exercise dropped here joins the group last. */
function GroupEnd({ workoutId, sectionId, groupId, hint }: { workoutId: string; sectionId: string; groupId: string; hint: string }) {
  const { setNodeRef, isOver } = useDroppable({
    id: `group-end:${groupId}`,
    data: { workoutId, sectionId, beforeId: null, groupId } satisfies DropData,
  });
  return (
    <li
      ref={setNodeRef}
      data-drop-group-end
      className={`mt-1 rounded border border-dashed px-2 py-1 text-xs ${isOver ? "border-blue-600 bg-blue-50 font-medium text-blue-800" : "border-gray-300 text-gray-500"}`}
    >
      {isOver ? hint : "Drop here to add to this group"}
    </li>
  );
}

/**
 * A superset or choice group: its header drags the whole group (copied from
 * a read-only workout) and is a drop target meaning "before this group"; its
 * members drag and take drops like any exercise.
 */
function GroupItem({
  entry,
  sectionId,
  group,
  members,
  marks,
  drag,
}: {
  entry: WeekPlanEntry;
  sectionId: string;
  group: GoSuperset;
  members: GoWorkoutExercise[];
  marks: ColumnMarks;
  drag: { active: boolean; copy: boolean; kind: DragData["kind"] | null };
}) {
  const droppable = canDrop(entry);
  const label = group.name ? `${group.name} · ${groupLabel(group)}` : groupLabel(group);
  const name = group.name || groupLabel(group);
  const groupDrag = useDraggable({
    id: `drag-group:${group.id}`,
    data: { kind: "group", workoutId: entry.workout_id, id: group.id, name } satisfies DragData,
  });
  const before = useDroppable({
    id: `before-group:${group.id}`,
    data: { workoutId: entry.workout_id, sectionId, beforeId: `group:${group.id}`, groupId: null } satisfies DropData,
    disabled: !droppable,
  });
  const { setNodeRef: setDragRef, setActivatorNodeRef, attributes, listeners, isDragging } = groupDrag;
  const { setNodeRef: setDropRef, isOver } = before;
  const topHint = drag.active && droppable ? dropHint(entry, drag.copy) : null;
  // A dragged group cannot go inside a group, so only an exercise drag offers places inside.
  const insideHint = drag.active && droppable && drag.kind === "exercise" ? dropHint(entry, drag.copy, name) : null;
  const locked = droppable && choiceLocked(group, members) ? CHOICE_LOCKED : null;
  return (
    <li ref={setDragRef} className={`py-1.5 ${isDragging ? "opacity-40" : ""}`} data-group-id={group.id}>
      {isOver && (
        <p className="mb-1 border-t-2 border-blue-600 pt-0.5 text-xs font-medium text-blue-800" data-drop-hint>
          {topHint}
        </p>
      )}
      <div role="group" aria-label={`${name}, ${groupLabel(group)}`} className="rounded-md border border-gray-300 px-2 py-1">
        {/* The header alone is the "before this group" target, so it never overlaps a member's. */}
        <p ref={setDropRef} className="flex items-center justify-between gap-2 text-xs font-medium text-gray-700">
          <span className="flex items-center gap-1">
            <button
              type="button"
              ref={setActivatorNodeRef}
              {...listeners}
              {...attributes}
              aria-label={`${droppable ? "Move" : "Copy"} group ${name}`}
              title={droppable ? "Drag to move the whole group; hold Alt to copy" : "Drag to copy the whole group (read-only workout)"}
              className="cursor-grab touch-none rounded px-0.5 text-gray-400 hover:text-gray-700"
            >
              <span aria-hidden="true">⠿</span>
            </button>
            {label}
          </span>
          {group.is_optional && <Badge>Optional</Badge>}
        </p>
        <ul className="divide-y divide-gray-100">
          {members.map((member) => (
            <ExerciseRow
              key={member.id}
              exercise={member}
              group={group}
              marks={marks}
              dnd={{
                workoutId: entry.workout_id,
                sectionId,
                groupId: group.id,
                droppable: droppable && drag.kind !== "group",
                copyOnly: !droppable,
                hint: insideHint,
                lockedReason: locked,
              }}
            />
          ))}
          {insideHint && <GroupEnd workoutId={entry.workout_id} sectionId={sectionId} groupId={group.id} hint={insideHint} />}
        </ul>
      </div>
    </li>
  );
}

function WorkoutColumn({
  entry,
  marks,
  includeOptional,
  drag,
}: {
  entry: WeekPlanEntry;
  marks: ColumnMarks;
  includeOptional: boolean;
  drag: { active: boolean; copy: boolean; kind: DragData["kind"] | null };
}) {
  const headingId = `workout-${entry.workout_id}`;
  const droppable = canDrop(entry);
  const hint = drag.active && droppable ? dropHint(entry, drag.copy) : null;
  const laidOut = sectionItems(entry.workout);
  // While dragging, a column that takes drops shows its empty sections too.
  const sections =
    drag.active && droppable
      ? [...entry.workout.sections]
          .sort((a, b) => a.sort_order - b.sort_order)
          .map((section) => ({ section, items: laidOut.find((s) => s.section.id === section.id)?.items ?? [] }))
      : laidOut;
  const daysLine = multiDayLine(entry.days);
  const { estimate, logged } = entry;
  return (
    <section aria-labelledby={headingId} className="w-72 shrink-0 space-y-3 rounded-lg border border-gray-200 p-4">
      <h2 id={headingId} className="scroll-mt-4 font-semibold leading-snug text-gray-900">{entry.workout.name}</h2>
      <div className="flex flex-wrap gap-1.5">
        {entry.days.map((day) => (
          <Badge key={day.scheduled_workout_id} tone="blue">{dayLabel(day.date)}</Badge>
        ))}
        {entry.unscheduled_count > 0 && (
          <Badge tone="amber">This week, no day{entry.unscheduled_count > 1 ? ` × ${entry.unscheduled_count}` : ""}</Badge>
        )}
        {!entry.editable && <Badge>Read-only</Badge>}
        {entry.archived && <Badge>Archived</Badge>}
      </div>
      {daysLine && <p className="text-xs font-medium text-gray-700">{daysLine}</p>}
      <dl className="grid grid-cols-[auto_1fr] gap-x-2 text-xs text-gray-600">
        <dt>Estimate</dt>
        <dd>
          {includeOptional ? (
            `${formatDuration(estimate.with_optional_sec)} with optional`
          ) : (
            <>
              {formatDuration(estimate.required_sec)}
              {estimate.with_optional_sec > estimate.required_sec && (
                <span className="text-gray-400"> · {formatDuration(estimate.with_optional_sec)} with optional</span>
              )}
            </>
          )}
        </dd>
        {logged && (
          <>
            <dt>Logged</dt>
            <dd>
              {formatDuration(logged.median_sec)} median of {logged.sessions}
            </dd>
          </>
        )}
      </dl>
      {sections.map(({ section, items }) => (
        <div key={section.id}>
          <h3 className="flex items-center gap-2 border-b border-gray-100 pb-1 text-xs font-semibold uppercase tracking-wide text-gray-500">
            {section.name}
            {section.is_optional && <Badge>Optional</Badge>}
          </h3>
          <ul className="divide-y divide-gray-100">
            {items.map((item) =>
              item.kind === "exercise" ? (
                <ExerciseRow
                  key={item.exercise.id}
                  exercise={item.exercise}
                  marks={marks}
                  dnd={{ workoutId: entry.workout_id, sectionId: section.id, groupId: null, droppable, copyOnly: !droppable, hint, lockedReason: null }}
                />
              ) : (
                <GroupItem
                  key={item.group.id}
                  entry={entry}
                  sectionId={section.id}
                  group={item.group}
                  members={item.members}
                  marks={marks}
                  drag={drag}
                />
              ),
            )}
            {hint && <SectionEnd workoutId={entry.workout_id} sectionId={section.id} hint={hint} />}
          </ul>
        </div>
      ))}
    </section>
  );
}

function Warnings({ warnings, entries }: { warnings: WeekWarning[]; entries: WeekPlanEntry[] }) {
  if (warnings.length === 0) return null;
  return (
    <section aria-labelledby="warnings-heading" className="rounded-md border border-amber-300 bg-amber-50 p-3 text-sm text-amber-950">
      <h2 id="warnings-heading" className="font-semibold">
        <span aria-hidden="true">⚠ </span>Warnings ({warnings.length})
      </h2>
      <ul className="mt-1 space-y-1">
        {warnings.map((w, i) => {
          const { workouts, days } = warningTargets(w, entries);
          return (
            <li key={i}>
              <span className="font-medium">Warning: </span>
              {w.message}
              {(workouts.length > 0 || days.length > 0) && (
                <span className="ml-1 inline-flex flex-wrap gap-x-2">
                  {workouts.map((t: { id: string; name: string }) => (
                    <a key={t.id} href={`#workout-${t.id}`} className="underline">{t.name}</a>
                  ))}
                  {days.map((d: { date: string; label: string }) => (
                    <a key={d.date} href={`#day-${d.date}`} className="underline">{d.label}</a>
                  ))}
                </span>
              )}
            </li>
          );
        })}
      </ul>
    </section>
  );
}

/** The last change, and the call that undoes it. */
type Undo = {
  label: string;
  call: ReturnType<typeof inverseMove>;
};

/** Pointer drags drop where the pointer is; keyboard drags on the nearest target. */
const collisionDetection: CollisionDetection = (args) => {
  const hits = pointerWithin(args);
  return hits.length > 0 ? hits : closestCorners(args);
};

export default function WeekPlanView({ week }: { week: string }) {
  const router = useRouter();
  const [plan, setPlan] = useState<WeekPlan | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [version, setVersion] = useState(0);
  const [includeOptional, setIncludeOptional] = useState(false);
  const [tab, setTab] = useState<TotalsTab>("exercises");
  const [hovered, setHovered] = useState<string[] | null>(null);
  const [selectedExercise, setSelectedExercise] = useState<string | null>(null);
  const reload = useCallback(() => setVersion((v) => v + 1), []);
  const [dragging, setDragging] = useState<DragData | null>(null);
  const [altDown, setAltDown] = useState(false);
  const [overHint, setOverHint] = useState<string | null>(null);
  const [notice, setNotice] = useState<{ text: string; undo?: Undo } | null>(null);
  const latest = useRef({ plan, copy: false, overHint });
  const sensors = useSensors(
    useSensor(PointerSensor, { activationConstraint: { distance: 5 } }),
    useSensor(KeyboardSensor, { coordinateGetter: sortableKeyboardCoordinates }),
  );

  // Holding Alt (Option) while dragging copies instead of moving.
  useEffect(() => {
    if (!dragging) return;
    const onKey = (event: KeyboardEvent) => setAltDown(event.altKey);
    window.addEventListener("keydown", onKey);
    window.addEventListener("keyup", onKey);
    return () => {
      window.removeEventListener("keydown", onKey);
      window.removeEventListener("keyup", onKey);
    };
  }, [dragging]);

  useEffect(() => {
    let cancelled = false;
    api
      .weekPlan(week)
      .then((loaded) => { if (!cancelled) setPlan(loaded); })
      .catch((reason: Error & { status?: number }) => {
        if (cancelled) return;
        if (reason.status === 401) router.replace(signInHref(`/plan/week?week=${week}`));
        else setError("Your week could not be loaded. Try again in a moment.");
      });
    return () => { cancelled = true; };
  }, [week, version, router]);

  const thisWeek = mondayOf(new Date());
  const strip = plan ? dayStrip(week, plan.entries) : [];
  const empty = plan && plan.entries.length === 0 && plan.orphans.length === 0;
  const rows: { exercise_ids: string[] }[] = plan ? tabRows(tab, plan.totals) : [];
  const selectedRowId: string | null = selectedExercise ? rowForExercise(rows, selectedExercise) : null;
  const selectedIds = rows.find((r) => rowId(r) === selectedRowId)?.exercise_ids;
  const sourceEntry = dragging && plan ? plan.entries.find((e) => e.workout_id === dragging.workoutId) : undefined;
  const copying = Boolean(dragging) && (altDown || (sourceEntry ? !canDrop(sourceEntry) : false));
  useEffect(() => {
    latest.current = { plan, copy: copying, overHint };
  });

  const entryOf = (workoutId: string) => plan?.entries.find((e) => e.workout_id === workoutId);

  function onDragStart(event: DragStartEvent) {
    setNotice(null);
    setAltDown(Boolean((event.activatorEvent as KeyboardEvent | PointerEvent | null)?.altKey));
    setDragging(event.active.data.current as DragData);
  }

  function onDragOver(event: DragOverEvent) {
    const active = event.active.data.current as DragData;
    const over = event.over?.data.current as DropData | undefined;
    const target = over ? entryOf(over.workoutId) : undefined;
    const group = over?.groupId && active.kind === "exercise" ? target?.workout.supersets.find((g) => g.id === over.groupId) : undefined;
    setOverHint(target ? dropHint(target, copying, group ? group.name || groupLabel(group) : undefined) : null);
  }

  function onDragEnd(event: DragEndEvent) {
    const active = event.active.data.current as DragData;
    const over = event.over?.data.current as DropData | undefined;
    const copy = copying;
    setDragging(null);
    setOverHint(null);
    const source = entryOf(active.workoutId);
    if (!plan || !over || !source) return;
    const move = dropToMove(plan, active, over, copy);
    if (!move) return;
    const from = move.kind === "group" ? groupLocationOf(source.workout, move.groupId) : locationOf(source.workout, move.exerciseId);
    const before = plan;
    setPlan(applyMove(plan, move));
    const what = `${copy ? "copy" : "move"} ${move.kind === "group" ? "group " : ""}${active.name}`;
    const target = entryOf(move.targetWorkoutId);
    const into = move.kind === "exercise" && move.groupId ? target?.workout.supersets.find((g) => g.id === move.groupId) : undefined;
    const done = `${copy ? "Copied" : "Moved"} ${active.name} to ${target?.workout.name}${into ? `, into ${into.name || groupLabel(into)}` : ""}.`;
    const call =
      move.kind === "group"
        ? api.moveWorkoutSuperset(move.sourceWorkoutId, move.groupId, moveRequest(move))
        : api.moveWorkoutExercise(move.sourceWorkoutId, move.exerciseId, moveRequest(move));
    call
      .then((result) => {
        const copiedMembers =
          move.kind === "group" && copy ? result.target.exercises.filter((e) => e.superset_id === result.id).map((e) => e.id) : [];
        setNotice({
          text: done,
          undo: { label: `${copy ? "copy" : "move"} of ${active.name}`, call: inverseMove(move, from, result.id, copiedMembers) },
        });
        reload();
      })
      .catch((reason: Error & { status?: number }) => failed(reason, before, what));
  }

  /** A failed change: a 409 reloads the week; anything else puts it back as it was. */
  function failed(reason: Error & { status?: number }, before: WeekPlan | null, what: string) {
    if (reason.status === 401) {
      router.replace(signInHref(`/plan/week?week=${week}`));
    } else if (reason.status === 409) {
      setNotice({ text: `Could not ${what}: a workout changed elsewhere (in the app, or a new version from adaptive training). The week has been reloaded; try again.` });
      reload();
    } else {
      if (before) setPlan(before);
      setNotice({ text: `Could not ${what}: ${reason.message || "the server did not accept it"}.` });
    }
  }

  function undo(u: Undo) {
    setNotice(null);
    const c = u.call;
    let call: Promise<unknown>;
    if (c.kind === "delete") call = api.deleteWorkoutExercise(c.workoutId, c.exerciseId);
    else if (c.kind === "move") call = api.moveWorkoutExercise(c.workoutId, c.exerciseId, c.body);
    else if (c.kind === "move-group") call = api.moveWorkoutSuperset(c.workoutId, c.groupId, c.body);
    // The group goes first, so its members are standalone and no choice rule stops their delete.
    else call = c.exerciseIds.reduce<Promise<unknown>>(
      (chain, id) => chain.then(() => api.deleteWorkoutExercise(c.workoutId, id)),
      api.deleteWorkoutSuperset(c.workoutId, c.groupId),
    );
    call
      .then(() => {
        setNotice({ text: `Undid the ${u.label}.` });
        reload();
      })
      .catch((reason: Error & { status?: number }) => failed(reason, null, `undo the ${u.label}`));
  }

  const announcements = {
    onDragStart: ({ active }: { active: { data: { current?: unknown } } }) =>
      `Picked up ${(active.data.current as DragData).name}. Use the arrow keys to move between workouts and sections, hold Alt to copy, Space or Enter to drop, Escape to cancel.`,
    onDragOver: ({ active, over }: { active: { data: { current?: unknown } }; over: { data: { current?: unknown } } | null }) =>
      over ? `${(active.data.current as DragData).name}: ${latest.current.overHint ?? "here"}.` : `${(active.data.current as DragData).name} is not over a workout that takes it.`,
    onDragEnd: ({ active, over }: { active: { data: { current?: unknown } }; over: { data: { current?: unknown } } | null }) =>
      over
        ? `${latest.current.copy ? "Copied" : "Moved"} ${(active.data.current as DragData).name}.`
        : `${(active.data.current as DragData).name} was dropped outside a workout; nothing changed.`,
    onDragCancel: ({ active }: { active: { data: { current?: unknown } } }) =>
      `Cancelled. ${(active.data.current as DragData).name} stays where it was.`,
  };

  const marks: ColumnMarks = {
    highlighted: hovered ? new Set(hovered) : selectedIds ? new Set(selectedIds) : null,
    duplicates: plan ? duplicateExerciseIds(plan.warnings) : new Set(),
    onSelect: (id) => setSelectedExercise((current) => (current === id ? null : id)),
  };

  return (
    <WeekPlanReloadContext.Provider value={reload}>
    <div className="relative left-1/2 w-[calc(100vw-3rem)] max-w-[1600px] -translate-x-1/2 space-y-6">
      <header className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="text-2xl font-bold">Week of {weekRangeLabel(week)}</h1>
          {plan && (
            <p className="text-sm text-gray-600">
              {includeOptional
                ? `Planned time ${formatDuration(plan.totals.with_optional_sec)} with optional`
                : `Planned time ${formatDuration(plan.totals.required_sec)}`}
              {!includeOptional && plan.totals.with_optional_sec > plan.totals.required_sec && (
                <span className="text-gray-400"> · {formatDuration(plan.totals.with_optional_sec)} with optional</span>
              )}
            </p>
          )}
        </div>
        <fieldset className="flex items-center gap-3 text-sm">
          <legend className="sr-only">Count optional work</legend>
          <label className="flex items-center gap-1">
            <input type="radio" name="optional" checked={!includeOptional} onChange={() => setIncludeOptional(false)} />
            Required only
          </label>
          <label className="flex items-center gap-1">
            <input type="radio" name="optional" checked={includeOptional} onChange={() => setIncludeOptional(true)} />
            Include optional
          </label>
        </fieldset>
        <nav aria-label="Choose week" className="flex flex-wrap items-center gap-2 text-sm">
          <Link href={`/plan/week?week=${addDays(week, -7)}`} className="rounded-md border border-gray-300 px-3 py-1.5 hover:bg-gray-50">
            ← Previous week
          </Link>
          <Link
            href={`/plan/week?week=${thisWeek}`}
            aria-current={week === thisWeek ? "page" : undefined}
            className="rounded-md border border-gray-300 px-3 py-1.5 hover:bg-gray-50"
          >
            This week
          </Link>
          <Link href={`/plan/week?week=${addDays(week, 7)}`} className="rounded-md border border-gray-300 px-3 py-1.5 hover:bg-gray-50">
            Next week →
          </Link>
        </nav>
      </header>

      {error && <p role="alert" className="text-red-600">{error}</p>}
      {!plan && !error && <div className="h-40 animate-pulse rounded-lg bg-gray-100" aria-label="Loading your week" />}

      {plan && (
        <>
          <ol aria-label="Days" className="grid grid-cols-2 gap-2 sm:grid-cols-4 lg:grid-cols-7">
            {strip.map((day) => (
              <li key={day.date} id={`day-${day.date}`} className="min-w-0 scroll-mt-4 rounded-md border border-gray-200 p-2">
                <p className="text-xs font-semibold text-gray-700">
                  {day.label} {Number(day.date.slice(8))}
                </p>
                {day.workouts.length === 0 ? (
                  <p className="text-xs text-gray-400">Rest</p>
                ) : (
                  <>
                    <ul className="text-xs text-gray-900">
                      {day.workouts.map((w) => (
                        <li key={w.scheduledWorkoutId} className="truncate">{w.name}</li>
                      ))}
                    </ul>
                    <p className="text-xs text-gray-500">{formatDuration(includeOptional ? day.withOptionalSec : day.requiredSec)}</p>
                  </>
                )}
              </li>
            ))}
          </ol>

          {plan.orphans.length > 0 && (
            <div className="rounded-md border border-amber-300 bg-amber-50 p-3 text-sm text-amber-900">
              <p className="font-medium">Planned workouts that no longer exist</p>
              <ul className="mt-1 list-disc pl-5">
                {plan.orphans.map((o) => (
                  <li key={o.scheduled_workout_id ?? o.queued_workout_id}>
                    {o.date ? `${dayLabel(o.date)} ${Number(o.date.slice(8))}` : "This week, no day"}: {o.workout_name || "a deleted workout"}
                  </li>
                ))}
              </ul>
            </div>
          )}

          {empty ? (
            <div className="rounded-lg border border-dashed border-gray-300 p-8 text-center">
              <p className="font-medium text-gray-900">Nothing planned for this week.</p>
              <p className="mt-1 text-sm text-gray-600">
                Schedule workouts or add them to This Week in the Levitate app, and they show up here.
              </p>
            </div>
          ) : (
            <div className="space-y-6 lg:flex lg:items-start lg:gap-6 lg:space-y-0">
              <div className="min-w-0 flex-1 space-y-4">
                <Warnings warnings={plan.warnings} entries={plan.entries} />
                {notice && (
                  <div role="status" className="flex flex-wrap items-center gap-3 rounded-md border border-gray-300 bg-white p-2 text-sm shadow-sm">
                    <span>{notice.text}</span>
                    {notice.undo && (
                      <button type="button" onClick={() => undo(notice.undo!)} className="rounded border border-gray-400 px-2 py-0.5 font-medium hover:bg-gray-50">
                        Undo
                      </button>
                    )}
                    <button type="button" onClick={() => setNotice(null)} className="ml-auto text-gray-500 hover:text-gray-900" aria-label="Dismiss">
                      ×
                    </button>
                  </div>
                )}
                <DndContext
                  sensors={sensors}
                  collisionDetection={collisionDetection}
                  onDragStart={onDragStart}
                  onDragOver={onDragOver}
                  onDragEnd={onDragEnd}
                  onDragCancel={() => { setDragging(null); setOverHint(null); }}
                  accessibility={{
                    announcements,
                    screenReaderInstructions: {
                      draggable: "To pick up an exercise, press Space or Enter. While dragging, use the arrow keys to move it, hold Alt to copy instead of move, and press Space or Enter to drop, or Escape to cancel.",
                    },
                  }}
                >
                  <div className="flex gap-4 overflow-x-auto pb-4">
                    {plan.entries.map((entry) => (
                      <WorkoutColumn
                        key={entry.workout_id}
                        entry={entry}
                        marks={marks}
                        includeOptional={includeOptional}
                        drag={{ active: Boolean(dragging), copy: copying, kind: dragging?.kind ?? null }}
                      />
                    ))}
                  </div>
                  <DragOverlay>
                    {dragging && (
                      <div className="w-64 rounded-md border border-gray-400 bg-white px-2 py-1.5 text-sm shadow-lg" data-drag-overlay>
                        <p className="font-medium">{dragging.name}</p>
                        <p className="text-xs text-gray-600">{overHint ?? (copying ? "Copy: drop on one of your workouts" : "Move: drop on one of your workouts")}</p>
                      </div>
                    )}
                  </DragOverlay>
                </DndContext>
              </div>
              <aside className="lg:sticky lg:top-4 lg:w-[26rem] lg:shrink-0">
                <TotalsPanel
                  totals={plan.totals}
                  tab={tab}
                  onTab={setTab}
                  includeOptional={includeOptional}
                  selectedRowId={selectedRowId}
                  onHover={setHovered}
                />
              </aside>
            </div>
          )}
        </>
      )}
    </div>
    </WeekPlanReloadContext.Provider>
  );
}
