"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { createContext, useCallback, useContext, useEffect, useRef, useState } from "react";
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
import { api, GoSport, GoSuperset, GoWorkoutExercise, WeekActivity, WeekPlan, WeekPlanEntry, WeekWarning } from "@/lib/api";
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
import TotalsPanel, { TargetStatus, type TotalsTab } from "./totals-panel";
import { targetSummary } from "@/lib/week-plan-targets.mjs";
import { AddWorkoutPanel, ArchivedDrawer } from "./week-plan-library";
import { ActivityPanel, DayActivities } from "./week-plan-activities";
import { activitiesOn } from "@/lib/activities.mjs";
import {
  addDayRequest,
  archiveOutcome,
  archiveRequest,
  assignQueueRequest,
  blockerLabel,
  freeDays,
  moveDayRequest,
  optionalRequest,
  removeDayRequest,
  removeExerciseRequest,
  startTimeRequest,
} from "@/lib/week-plan-edits.mjs";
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
type DragData =
  | { kind: "exercise" | "group"; workoutId: string; id: string; name: string }
  // A scheduled day's badge, or a This Week entry with no day (id is the queued entry's).
  | { kind: "day"; workoutId: string; id: string; name: string; day: WeekPlanEntry["days"][number] }
  | { kind: "queue"; workoutId: string; id: string; name: string };

/** A day on the day strip, as a place to drop a day badge. */
type DayDropData = { kind: "day"; date: string };

type EditRequest = { method: string; path: string; body?: unknown };

/** The page's quick edits, for the rows and columns that offer them. */
type Edits = {
  week: string;
  /** Sends req; on success says done and reloads the week. Answers whether it succeeded. */
  edit: (req: EditRequest, done: string, what: string) => Promise<boolean>;
  archive: (entry: WeekPlanEntry) => void;
};

const EditContext = createContext<Edits | null>(null);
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
        {dnd?.droppable && <ExerciseMenu workoutId={dnd.workoutId} exercise={exercise} name={name} inChoice={group?.group_kind === "choice"} />}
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

/** An exercise's quick edits: optional or required, and remove (after a confirm). */
function ExerciseMenu({ workoutId, exercise, name, inChoice }: { workoutId: string; exercise: GoWorkoutExercise; name: string; inChoice: boolean }) {
  const edits = useContext(EditContext);
  const [confirming, setConfirming] = useState(false);
  if (!edits) return null;
  const toggle = exercise.is_optional ? "Make required" : "Make optional";
  return (
    <details className="relative shrink-0 text-xs">
      <summary className="cursor-pointer list-none rounded px-1 text-gray-500 hover:text-gray-900" aria-label={`Options for ${name}`}>
        ⋯
      </summary>
      <div className="absolute right-0 z-10 mt-1 w-48 space-y-1 rounded-md border border-gray-300 bg-white p-2 shadow-lg">
        {!(inChoice && !exercise.is_optional) && (
          <button
            type="button"
            className="block w-full rounded px-2 py-1 text-left hover:bg-gray-100"
            onClick={() => void edits.edit(optionalRequest(workoutId, exercise), `${name} is now ${exercise.is_optional ? "required" : "optional"}.`, `change ${name}`)}
          >
            {toggle}
          </button>
        )}
        {confirming ? (
          <div className="space-y-1 rounded bg-red-50 p-2" role="group" aria-label={`Remove ${name}?`}>
            <p>Remove {name}? Its sets and notes go with it.</p>
            <div className="flex gap-2">
              <button
                type="button"
                className="rounded bg-red-700 px-2 py-0.5 font-medium text-white"
                onClick={() => void edits.edit(removeExerciseRequest(workoutId, exercise.id), `Removed ${name}.`, `remove ${name}`)}
              >
                Remove
              </button>
              <button type="button" className="rounded border border-gray-300 px-2 py-0.5" onClick={() => setConfirming(false)}>
                Cancel
              </button>
            </div>
          </div>
        ) : (
          <button type="button" className="block w-full rounded px-2 py-1 text-left text-red-700 hover:bg-red-50" onClick={() => setConfirming(true)}>
            Remove…
          </button>
        )}
      </div>
    </details>
  );
}

/** A scheduled day of a workout the caller may edit: drags to another day on the day strip, and can be removed. */
function DayBadge({ entry, day }: { entry: WeekPlanEntry; day: WeekPlanEntry["days"][number] }) {
  const edits = useContext(EditContext);
  const label = dayLabel(day.date);
  const shown = day.start_time ? `${label} ${day.start_time}` : label;
  const { attributes, listeners, setNodeRef, isDragging } = useDraggable({
    id: `day-badge:${day.scheduled_workout_id}`,
    data: { kind: "day", workoutId: entry.workout_id, id: day.scheduled_workout_id, name: `${entry.workout.name} on ${label}`, day } satisfies DragData,
  });
  return (
    <span className={`inline-flex items-center rounded border border-blue-300 bg-blue-50 text-xs font-medium text-blue-900 ${isDragging ? "opacity-40" : ""}`}>
      <button
        type="button"
        ref={setNodeRef}
        {...listeners}
        {...attributes}
        className="cursor-grab touch-none px-1.5 py-0.5"
        aria-label={`${shown}: drag to another day`}
        title="Drag onto another day of the week"
      >
        {shown}
      </button>
      <button
        type="button"
        className="border-l border-blue-200 px-1 py-0.5 hover:bg-blue-100"
        aria-label={`Remove ${label}`}
        onClick={() => void edits?.edit(removeDayRequest(day), `${entry.workout.name} is no longer on ${label}.`, `remove ${label}`)}
      >
        ×
      </button>
    </span>
  );
}

/** A This Week entry with no day yet: drags onto a day of the day strip to get one. */
function QueueBadge({ entry }: { entry: WeekPlanEntry }) {
  const queuedId = entry.queued_workout_ids[0];
  const { attributes, listeners, setNodeRef, isDragging } = useDraggable({
    id: `queue-badge:${queuedId}`,
    data: { kind: "queue", workoutId: entry.workout_id, id: queuedId, name: entry.workout.name } satisfies DragData,
  });
  return (
    <button
      type="button"
      ref={setNodeRef}
      {...listeners}
      {...attributes}
      className={`cursor-grab touch-none rounded border border-amber-300 bg-amber-50 px-1.5 py-0.5 text-xs font-medium text-amber-900 ${isDragging ? "opacity-40" : ""}`}
      aria-label={`This week, no day${entry.unscheduled_count > 1 ? ` × ${entry.unscheduled_count}` : ""}: drag onto a day to schedule it`}
      title="Drag onto a day of the week"
    >
      This week, no day{entry.unscheduled_count > 1 ? ` × ${entry.unscheduled_count}` : ""}
    </button>
  );
}

/** A day of the day strip: while a day badge is dragged, the place to drop it. */
function DayCell({ date, accepting, children }: { date: string; accepting: boolean; children: React.ReactNode }) {
  const { setNodeRef, isOver } = useDroppable({ id: `day:${date}`, data: { kind: "day", date } satisfies DayDropData, disabled: !accepting });
  return (
    <li
      ref={setNodeRef}
      id={`day-${date}`}
      data-day={date}
      className={`min-w-0 scroll-mt-4 rounded-md border p-2 ${isOver ? "border-blue-600 bg-blue-50" : accepting ? "border-dashed border-blue-300" : "border-gray-200"}`}
    >
      {children}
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

/** Adding a day to a workout, and giving a This Week entry its day, without dragging. */
function DayControls({ entry }: { entry: WeekPlanEntry }) {
  const edits = useContext(EditContext);
  if (!edits) return null;
  const days = freeDays(entry, edits.week);
  const queuedId = entry.queued_workout_ids[0];
  const pick = (label: string, onPick: (date: string) => void, dates: string[]) => (
    <select
      aria-label={`${label} for ${entry.workout.name}`}
      value=""
      onChange={(e) => e.target.value && onPick(e.target.value)}
      className="rounded border border-gray-300 px-1 py-0.5 text-xs text-gray-700"
    >
      <option value="">{label}…</option>
      {dates.map((d) => (
        <option key={d} value={d}>{dayLabel(d)} {Number(d.slice(8))}</option>
      ))}
    </select>
  );
  return (
    <div className="flex flex-wrap gap-2">
      {entry.days.map((day) => (
        <StartTime key={`${day.scheduled_workout_id}:${day.start_time ?? ""}`} entry={entry} day={day} />
      ))}
      {days.length > 0 &&
        pick("Add a day", (date) => void edits.edit(addDayRequest(entry.workout_id, date), `${entry.workout.name} added on ${dayLabel(date)}.`, `add a day`), days)}
      {entry.unscheduled_count > 0 && queuedId &&
        pick("Give it a day", (date) => void edits.edit(assignQueueRequest(queuedId, date), `${entry.workout.name} scheduled on ${dayLabel(date)}.`, `schedule ${entry.workout.name}`), days)}
    </div>
  );
}

/** A scheduled day's optional start time: set, changed or cleared; a workout with none is for the day as a whole. */
function StartTime({ entry, day }: { entry: WeekPlanEntry; day: WeekPlanEntry["days"][number] }) {
  const edits = useContext(EditContext);
  // Keyed by the saved time, so a reload with another time starts afresh.
  const [value, setValue] = useState(day.start_time ?? "");
  if (!edits) return null;
  const label = `${dayLabel(day.date)} ${Number(day.date.slice(8))}`;
  const name = entry.workout.name;
  return (
    <form
      aria-label={`Start time for ${name} on ${label}`}
      className="flex items-center gap-1 text-xs"
      onSubmit={(e) => {
        e.preventDefault();
        if (value && value !== day.start_time) void edits.edit(startTimeRequest(day, value), `${name} on ${label} starts at ${value}.`, `set the time`);
      }}
    >
      <label className="text-gray-600">
        {dayLabel(day.date)} at
        <input
          type="time"
          value={value}
          onChange={(e) => setValue(e.target.value)}
          aria-label={`Start time on ${label}`}
          className="ml-1 rounded border border-gray-300 px-1 py-0.5 text-gray-700"
        />
      </label>
      <button type="submit" disabled={!value || value === day.start_time} className="rounded border border-gray-300 px-1.5 py-0.5 disabled:opacity-50">
        Set
      </button>
      {day.start_time && (
        <button
          type="button"
          onClick={() => void edits.edit(startTimeRequest(day, null), `${name} on ${label} has no start time.`, `clear the time`)}
          className="rounded border border-gray-300 px-1.5 py-0.5"
          aria-label={`Clear the start time on ${label}`}
        >
          Clear
        </button>
      )}
    </form>
  );
}

/** A workout's own menu: archive it. */
function ColumnMenu({ entry }: { entry: WeekPlanEntry }) {
  const edits = useContext(EditContext);
  if (!edits) return null;
  return (
    <details className="relative shrink-0 text-xs">
      <summary className="cursor-pointer list-none rounded px-1 text-gray-500 hover:text-gray-900" aria-label={`Options for ${entry.workout.name}`}>
        ⋯
      </summary>
      <div className="absolute right-0 z-10 mt-1 w-44 rounded-md border border-gray-300 bg-white p-1 shadow-lg">
        <button type="button" className="block w-full rounded px-2 py-1 text-left hover:bg-gray-100" onClick={() => edits.archive(entry)}>
          Archive workout…
        </button>
      </div>
    </details>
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
      <div className="flex items-start justify-between gap-2">
        <h2 id={headingId} className="scroll-mt-4 font-semibold leading-snug text-gray-900">{entry.workout.name}</h2>
        {droppable && <ColumnMenu entry={entry} />}
      </div>
      <div className="flex flex-wrap gap-1.5">
        {entry.days.map((day) =>
          droppable ? (
            <DayBadge key={day.scheduled_workout_id} entry={entry} day={day} />
          ) : (
            <Badge key={day.scheduled_workout_id} tone="blue">{day.start_time ? `${dayLabel(day.date)} ${day.start_time}` : dayLabel(day.date)}</Badge>
          ),
        )}
        {entry.unscheduled_count > 0 &&
          (droppable && entry.queued_workout_ids.length > 0 ? (
            <QueueBadge entry={entry} />
          ) : (
            <Badge tone="amber">This week, no day{entry.unscheduled_count > 1 ? ` × ${entry.unscheduled_count}` : ""}</Badge>
          ))}
        {!entry.editable && <Badge>Read-only</Badge>}
        {entry.archived && <Badge>Archived</Badge>}
      </div>
      {droppable && <DayControls entry={entry} />}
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

/** "5 of 7 targets met", with the misses in words. */
function TargetsSummary({ targets }: { targets: WeekPlan["targets"] }) {
  const { text, misses } = targetSummary(targets);
  if (!text) return null;
  return (
    <section aria-labelledby="targets-heading" className="rounded-md border border-gray-200 p-3 text-sm">
      <h2 id="targets-heading" className="flex items-center gap-2 font-semibold">
        <TargetStatus status={misses.length === 0 ? "met" : "under"} />
        {text}
      </h2>
      {misses.length > 0 && (
        <ul className="mt-1 list-disc pl-5 text-gray-700">
          {misses.map((m: string) => (
            <li key={m}>{m}</li>
          ))}
        </ul>
      )}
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
  const [archiveBlocked, setArchiveBlocked] = useState<{ entry: WeekPlanEntry; message: string; blockers: { kind: string; id: string; date?: string; week_start?: string }[] } | null>(null);
  const [panel, setPanel] = useState<"add" | "archived" | "activity" | null>(null);
  // The activity the activity panel edits; null adds one.
  const [editingActivity, setEditingActivity] = useState<WeekActivity | null>(null);
  const [sports, setSports] = useState<GoSport[]>([]);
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

  // The sports an activity can be, for its form and labels; without them the
  // form says so and the labels fall back to the sport's name.
  useEffect(() => {
    let cancelled = false;
    api.listSports().then((loaded) => { if (!cancelled) setSports(loaded); }).catch(() => {});
    return () => { cancelled = true; };
  }, []);

  const openActivity = (activity: WeekActivity | null) => {
    setEditingActivity(activity);
    setPanel("activity");
  };

  const thisWeek = mondayOf(new Date());
  const strip = plan ? dayStrip(week, plan.entries) : [];
  const activities = plan?.activities ?? [];
  const empty = plan && plan.entries.length === 0 && plan.orphans.length === 0 && activities.length === 0;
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
    const overData = event.over?.data.current as DropData | DayDropData | undefined;
    const copy = copying;
    setDragging(null);
    setOverHint(null);
    if (active.kind === "day" || active.kind === "queue") {
      if (overData && "kind" in overData && overData.kind === "day") dropOnDay(active, overData.date);
      return;
    }
    if (overData && "kind" in overData) return;
    const over = overData;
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

  /** A day badge dropped on a day: the scheduled day moves, or the This Week entry gets that day. */
  function dropOnDay(active: Extract<DragData, { kind: "day" | "queue" }>, date: string) {
    const label = `${dayLabel(date)} ${Number(date.slice(8))}`;
    if (active.kind === "day") {
      if (active.day.date === date) return;
      void edit(moveDayRequest(active.day, date), `Moved ${active.name} to ${label}.`, `move ${active.name}`);
    } else {
      void edit(assignQueueRequest(active.id, date), `Scheduled ${active.name} on ${label}.`, `schedule ${active.name}`);
    }
  }

  /** Sends a quick edit; on success says done and reloads the totals, warnings and estimates with the week. */
  async function edit(req: EditRequest, done: string, what: string): Promise<boolean> {
    setNotice(null);
    try {
      const res = await api.send(req);
      if (res.ok) {
        setNotice({ text: done });
        reload();
        return true;
      }
      if (res.status === 401) router.replace(signInHref(`/plan/week?week=${week}`));
      else if (res.status === 409) {
        setNotice({ text: `Could not ${what}: ${res.text || "the workout changed elsewhere"}. The week has been reloaded.` });
        reload();
      } else setNotice({ text: `Could not ${what}: ${res.text || "the server did not accept it"}.` });
    } catch {
      setNotice({ text: `Could not ${what}: the request did not reach the server.` });
    }
    return false;
  }

  /** Archives a workout; when plans still hold it, lists them and offers to unschedule. */
  async function archive(entry: WeekPlanEntry, unschedule = false) {
    setNotice(null);
    const name = entry.workout.name;
    try {
      const res = await api.send(archiveRequest(entry.workout_id, unschedule));
      if (res.status === 401) return router.replace(signInHref(`/plan/week?week=${week}`));
      const outcome = archiveOutcome(res.status, res.text);
      if (outcome.kind === "archived") {
        setArchiveBlocked(null);
        setNotice({ text: `Archived ${name}. Find it under Archived workouts to restore it.` });
        reload();
      } else if (outcome.kind === "blocked") {
        setArchiveBlocked({ entry, message: outcome.message, blockers: outcome.blockers });
      } else {
        setArchiveBlocked(null);
        setNotice({ text: `Could not archive ${name}: ${outcome.message || "the server did not accept it"}.` });
      }
    } catch {
      setNotice({ text: `Could not archive ${name}: the request did not reach the server.` });
    }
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
        <div className="flex gap-2 text-sm">
          <button
            type="button"
            aria-expanded={panel === "add"}
            onClick={() => setPanel(panel === "add" ? null : "add")}
            className="rounded-md bg-gray-900 px-3 py-1.5 font-medium text-white hover:bg-gray-700"
          >
            Add workout
          </button>
          <button
            type="button"
            aria-expanded={panel === "activity" && !editingActivity}
            onClick={() => (panel === "activity" && !editingActivity ? setPanel(null) : openActivity(null))}
            className="rounded-md border border-gray-300 px-3 py-1.5 hover:bg-gray-50"
          >
            Add activity
          </button>
          <button
            type="button"
            aria-expanded={panel === "archived"}
            onClick={() => setPanel(panel === "archived" ? null : "archived")}
            className="rounded-md border border-gray-300 px-3 py-1.5 hover:bg-gray-50"
          >
            Archived workouts
          </button>
        </div>
      </header>

      {panel === "add" && <AddWorkoutPanel week={week} edit={edit} onClose={() => setPanel(null)} />}
      {panel === "archived" && <ArchivedDrawer edit={edit} onClose={() => setPanel(null)} />}
      {panel === "activity" && (
        <ActivityPanel
          key={editingActivity?.id ?? "new"}
          week={week}
          sports={sports}
          activity={editingActivity}
          edit={edit}
          onClose={() => { setPanel(null); setEditingActivity(null); }}
        />
      )}

      {error && <p role="alert" className="text-red-600">{error}</p>}
      {!plan && !error && <div className="h-40 animate-pulse rounded-lg bg-gray-100" aria-label="Loading your week" />}

      {plan && (
        <EditContext.Provider value={{ week, edit, archive: (entry) => void archive(entry) }}>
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
              draggable: "To pick up an exercise, group or day, press Space or Enter. While dragging, use the arrow keys to move it, hold Alt to copy instead of move, and press Space or Enter to drop, or Escape to cancel.",
            },
          }}
        >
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

          {archiveBlocked && (
            <div role="alert" className="space-y-2 rounded-md border border-amber-400 bg-amber-50 p-3 text-sm text-amber-950">
              <p className="font-medium">
                {archiveBlocked.entry.workout.name} is still planned, so it was not archived.
              </p>
              <ul className="list-disc pl-5">
                {archiveBlocked.blockers.map((b) => (
                  <li key={`${b.kind}-${b.id}`}>{blockerLabel(b)}</li>
                ))}
              </ul>
              <div className="flex gap-2">
                <button
                  type="button"
                  onClick={() => void archive(archiveBlocked.entry, true)}
                  className="rounded-md bg-amber-800 px-3 py-1 font-medium text-white hover:bg-amber-900"
                >
                  Unschedule and archive
                </button>
                <button type="button" onClick={() => setArchiveBlocked(null)} className="rounded-md border border-amber-400 px-3 py-1 hover:bg-amber-100">
                  Keep it
                </button>
              </div>
            </div>
          )}

          <ol aria-label="Days" className="grid grid-cols-2 gap-2 sm:grid-cols-4 lg:grid-cols-7">
            {strip.map((day) => (
              <DayCell key={day.date} date={day.date} accepting={dragging?.kind === "day" || dragging?.kind === "queue"}>
                <p className="text-xs font-semibold text-gray-700">
                  {day.label} {Number(day.date.slice(8))}
                </p>
                {day.workouts.length === 0 ? (
                  activitiesOn(activities, day.date).length === 0 && <p className="text-xs text-gray-400">Rest</p>
                ) : (
                  <>
                    <ul className="text-xs text-gray-900">
                      {day.workouts.map((w) => (
                        <li key={w.scheduledWorkoutId} className="truncate">
                          {w.startTime && <span className="font-medium tabular-nums">{w.startTime} </span>}
                          {w.name}
                        </li>
                      ))}
                    </ul>
                    <p className="text-xs text-gray-500">{formatDuration(includeOptional ? day.withOptionalSec : day.requiredSec)}</p>
                  </>
                )}
                <DayActivities activities={activitiesOn(activities, day.date)} sports={sports} onEdit={openActivity} edit={edit} />
              </DayCell>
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
                Use Add workout to put one of your workouts on a day, or schedule from the Levitate app. Add activity records a ride or a day of climbing.
              </p>
            </div>
          ) : (
            <div className="space-y-6 lg:flex lg:items-start lg:gap-6 lg:space-y-0">
              <div className="min-w-0 flex-1 space-y-4">
                <TargetsSummary targets={plan.targets ?? []} />
                <Warnings warnings={plan.warnings} entries={plan.entries} />
                <div className="flex gap-4 overflow-x-auto pb-4">
                  {plan.entries.map((entry) => (
                    <WorkoutColumn
                      key={entry.workout_id}
                      entry={entry}
                      marks={marks}
                      includeOptional={includeOptional}
                      drag={{ active: dragging?.kind === "exercise" || dragging?.kind === "group", copy: copying, kind: dragging?.kind === "exercise" || dragging?.kind === "group" ? dragging.kind : null }}
                    />
                  ))}
                </div>
              </div>
              <aside className="lg:sticky lg:top-4 lg:w-[26rem] lg:shrink-0">
                <TotalsPanel
                  totals={plan.totals}
                  tab={tab}
                  onTab={setTab}
                  includeOptional={includeOptional}
                  selectedRowId={selectedRowId}
                  onHover={setHovered}
                  targets={plan.targets ?? []}
                  edit={edit}
                  sports={sports}
                />
              </aside>
            </div>
          )}
          <DragOverlay>
            {dragging && (
              <div className="w-64 rounded-md border border-gray-400 bg-white px-2 py-1.5 text-sm shadow-lg" data-drag-overlay>
                <p className="font-medium">{dragging.name}</p>
                <p className="text-xs text-gray-600">
                  {dragging.kind === "day" || dragging.kind === "queue"
                    ? "Drop on a day of the week"
                    : (overHint ?? (copying ? "Copy: drop on one of your workouts" : "Move: drop on one of your workouts"))}
                </p>
              </div>
            )}
          </DragOverlay>
        </DndContext>
        </EditContext.Provider>
      )}
    </div>
    </WeekPlanReloadContext.Provider>
  );
}
