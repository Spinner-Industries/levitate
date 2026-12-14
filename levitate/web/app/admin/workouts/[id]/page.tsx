"use client";

import { useState, useEffect, use } from "react";
import Link from "next/link";
import { exerciseDisplayName } from "@/lib/exercise-naming.mjs";
import { lateralityLabel } from "@/lib/admin-exercise-form.mjs";
import {
  isMovementSlot,
  bodyAreaSlotTitle,
  isBodyAreaSlot,
  slotDefaultName,
  slotHiddenNames,
  slotLoadRows,
  slotTitle,
} from "@/lib/movement-slot.mjs";
import {
  familyDefaultLabel,
  familyHiddenLabels,
  familySlotTitle,
  isFamilySlot,
} from "@/lib/family-slot.mjs";
import {
  api,
  GoWorkoutDetail,
  GoWorkoutExercise,
  GoWorkoutExerciseSet,
  GoWorkoutSection,
  GoSuperset,
  GoSport,
} from "@/lib/api";

type Status = "idle" | "loading" | "submitting" | "success" | "error";

const CATALOG_STATUSES = ["pending", "approved", "rejected"] as const;

const STATUS_BADGE: Record<string, string> = {
  pending: "bg-yellow-100 text-yellow-800",
  approved: "bg-green-100 text-green-800",
  rejected: "bg-red-100 text-red-700",
};

function setsLabel(sets: GoWorkoutExerciseSet[]): string {
  if (!sets || sets.length === 0) return "";
  return sets
    .map((s) => {
      if (s.reps_lo != null && s.reps_hi != null && s.reps_lo !== s.reps_hi) {
        return `${s.reps_lo}–${s.reps_hi}`;
      }
      if (s.reps_lo != null) return String(s.reps_lo);
      if (s.duration_sec != null) return `${s.duration_sec}s`;
      return s.set_type;
    })
    .join(", ");
}

function OptionalBadge() {
  return (
    <span className="rounded-full bg-amber-100 px-2 py-0.5 text-xs font-medium text-amber-800">
      Optional
    </span>
  );
}

function SessionModeBadge({ mode }: { mode: GoWorkoutSection["session_mode"] }) {
  if (!mode) return null;
  return (
    <span className="rounded-full bg-sky-100 px-2 py-0.5 text-xs font-medium text-sky-800">
      {mode === "appLeads" ? "Guided" : "Self-paced"}
    </span>
  );
}

/**
 * A slot's per-equipment loads, hidden exercises and default: a movement
 * slot's (ADR 039), a family slot's, whose versions are named by their
 * equipment (ADR 040), or a body-area slot's, which takes no loads (ADR 041).
 */
function MovementSlotDetails({ exercise }: { exercise: GoWorkoutExercise }) {
  const family = isFamilySlot(exercise);
  const rows = slotLoadRows(exercise.sets);
  const hidden = family ? familyHiddenLabels(exercise) : slotHiddenNames(exercise);
  const defaultName = family ? familyDefaultLabel(exercise) : slotDefaultName(exercise);
  const setCount = exercise.sets?.length ?? 0;

  return (
    <div className="mt-2 space-y-2 text-xs text-gray-600">
      {rows.length > 0 ? (
        <table className="border-collapse">
          <thead>
            <tr className="text-gray-400">
              <th className="pr-3 text-left font-medium">Loads</th>
              {Array.from({ length: setCount }, (_, i) => (
                <th key={i} className="px-2 text-right font-medium">Set {i + 1}</th>
              ))}
            </tr>
          </thead>
          <tbody>
            {rows.map((row) => (
              <tr key={row.equipment}>
                <td className="pr-3 text-gray-700">{row.label}</td>
                {row.weights.map((weight, i) => (
                  <td key={i} className="px-2 text-right tabular-nums">{weight}</td>
                ))}
              </tr>
            ))}
          </tbody>
        </table>
      ) : (
        <p className="text-gray-400">No loads prescribed</p>
      )}
      <p>
        <span className="text-gray-400">{family ? "Hidden equipment: " : "Hidden exercises: "}</span>
        {hidden.length > 0 ? hidden.join(", ") : "None"}
      </p>
      <p>
        <span className="text-gray-400">Default: </span>
        {defaultName ?? (family
          ? "None (first equipment, then the last one used)"
          : "None (a different exercise is suggested each day)")}
      </p>
    </div>
  );
}

function ExerciseRow({
  exercise,
  superset,
}: {
  exercise: GoWorkoutExercise;
  superset: GoSuperset | null;
}) {
  const isFamily = isFamilySlot(exercise);
  const isBodyArea = isBodyAreaSlot(exercise);
  const isSlot = isMovementSlot(exercise) || isFamily || isBodyArea;
  const bilateralLabel = lateralityLabel(exercise.laterality, exercise.is_bilateral);
  const bilateralCls = bilateralLabel === "bilateral"
    ? "text-blue-700 bg-blue-50"
    : "text-gray-500 bg-gray-50";

  const setCount = superset
    ? superset.rounds
    : exercise.suggested_sets ?? (exercise.sets?.length ? exercise.sets.length : null);
  const repsLabel = setsLabel(exercise.sets) ||
    (exercise.suggested_reps != null ? String(exercise.suggested_reps) : "");

  return (
    <div className="flex items-start gap-3 py-3">
      <div className="flex-1 min-w-0">
        <div className="flex flex-wrap items-center gap-2">
          <span className="font-medium text-gray-900 text-sm">
            {isFamily
              ? familySlotTitle(exercise)
              : isBodyArea
              ? bodyAreaSlotTitle(exercise)
              : isSlot
              ? slotTitle(exercise)
              : exercise.exercise_name ? exerciseDisplayName(exercise.exercise_name, exercise.resistance_type, exercise.weight_type) : exercise.movement_name}
          </span>
          {isSlot && (
            <span className="rounded-full bg-indigo-50 px-2 py-0.5 text-xs font-medium text-indigo-700">
              {isFamily ? "Trainee picks the equipment" : "Trainee picks the exercise"}
            </span>
          )}
          {exercise.section !== "main" && (
            <span className="rounded-full bg-gray-100 px-2 py-0.5 text-xs capitalize text-gray-500">
              {exercise.section}
            </span>
          )}
          {!isSlot && (
            <span className={`rounded-full px-2 py-0.5 text-xs font-medium ${bilateralCls}`}>
              {bilateralLabel}
            </span>
          )}
          {exercise.is_optional && <OptionalBadge />}
          {exercise.catalog_exercise_id && (
            <Link
              href={`/admin/exercises/${exercise.catalog_exercise_id}`}
              className="text-xs text-indigo-600 hover:text-indigo-800 hover:underline"
            >
              correct bilateral →
            </Link>
          )}
        </div>
        <div className="mt-1 flex flex-wrap items-center gap-3 text-xs text-gray-500">
          {setCount != null && (
            <span>
              {setCount} {setCount === 1 ? "set" : "sets"}
              {repsLabel ? ` × ${repsLabel}` : ""}
            </span>
          )}
          {exercise.exercise_type !== "set" && (
            <span className="capitalize">{exercise.exercise_type}</span>
          )}
          {exercise.suggested_duration != null && (
            <span>{exercise.suggested_duration}s</span>
          )}
          {exercise.suggested_distance != null && (
            <span>
              {exercise.suggested_distance} {exercise.distance_unit ?? ""}
            </span>
          )}
          {exercise.resistance_type && (
            <span className="capitalize">{exercise.resistance_type}</span>
          )}
        </div>
        {isSlot && <MovementSlotDetails exercise={exercise} />}
        {exercise.notes && (
          <p className="mt-1 text-xs italic text-gray-400">{exercise.notes}</p>
        )}
      </div>
    </div>
  );
}

function SupersetBlock({
  superset,
  exercises,
}: {
  superset: GoSuperset;
  exercises: GoWorkoutExercise[];
}) {
  const isChoice = superset.group_kind === "choice";

  return (
    <div className="rounded-lg border border-indigo-100 bg-indigo-50/40 px-4 py-3">
      <div className="mb-2 flex items-center gap-2">
        <span className="text-xs font-semibold uppercase tracking-wide text-indigo-600">
          {isChoice ? "Choose one" : "Superset"}
        </span>
        {superset.name && (
          <span className="text-xs text-indigo-500">{superset.name}</span>
        )}
        {!isChoice && (
          <span className="text-xs text-indigo-500">
            {superset.rounds} {superset.rounds === 1 ? "round" : "rounds"}
          </span>
        )}
        {superset.setup_sec > 0 && (
          <span className="text-xs text-indigo-500">
            {superset.setup_sec}s setup
          </span>
        )}
        {superset.side_order === "per_side" && (
          <span className="text-xs text-indigo-500">
            All left, then all right
          </span>
        )}
        {superset.is_optional && <OptionalBadge />}
      </div>
      <div className="divide-y divide-indigo-100">
        {exercises.map((ex) => (
          <ExerciseRow
            key={ex.id}
            exercise={ex}
            superset={isChoice ? null : superset}
          />
        ))}
      </div>
    </div>
  );
}

function WorkoutStructure({ detail }: { detail: GoWorkoutDetail }) {
  const supersetMap = new Map<string, GoSuperset>(
    detail.supersets.map((s) => [s.id, s])
  );

  const sections: GoWorkoutSection[] = detail.sections?.length
    ? [...detail.sections].sort((a, b) => a.sort_order - b.sort_order)
    : Array.from(new Set(detail.exercises.map((exercise) => exercise.section))).map(
        (name, sort_order) => ({ id: name, name, sort_order, is_optional: false, session_mode: null })
      );

  return (
    <div className="space-y-6">
      {sections.map((section) => {
        const sectionExercises = detail.exercises.filter(
          (e) => e.section_id === section.id ||
            (!e.section_id && e.section.toLowerCase() === section.name.toLowerCase())
        );
        if (sectionExercises.length === 0) return null;

        const rendered: React.ReactNode[] = [];
        const seenSupersets = new Set<string>();

        for (const ex of sectionExercises) {
          if (ex.superset_id) {
            if (seenSupersets.has(ex.superset_id)) continue;
            seenSupersets.add(ex.superset_id);
            const superset = supersetMap.get(ex.superset_id);
            const members = sectionExercises.filter(
              (e) => e.superset_id === ex.superset_id
            );
            if (superset) {
              rendered.push(
                <SupersetBlock
                  key={ex.superset_id}
                  superset={superset}
                  exercises={members}
                />
              );
            }
          } else {
            rendered.push(
              <div
                key={ex.id}
                className="divide-y divide-gray-100 rounded-lg border border-gray-200 bg-white px-4"
              >
                <ExerciseRow exercise={ex} superset={null} />
              </div>
            );
          }
        }

        return (
          <div key={section.id}>
            <div className="mb-2 flex items-center gap-2">
              <h3 className="text-xs font-semibold uppercase tracking-wide text-gray-400 capitalize">
                {section.name}
              </h3>
              {section.is_optional && <OptionalBadge />}
              <SessionModeBadge mode={section.session_mode} />
            </div>
            <div className="space-y-2">{rendered}</div>
          </div>
        );
      })}
    </div>
  );
}

export default function AdminWorkoutDetailPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = use(params);

  const token = "session-cookie";
  const [detail, setDetail] = useState<GoWorkoutDetail | null>(null);
  const [sports, setSports] = useState<GoSport[]>([]);
  const [status, setStatus] = useState<Status>("loading");
  const [errorMsg, setErrorMsg] = useState("");

  // Form fields
  const [name, setName] = useState("");
  const [workoutType, setWorkoutType] = useState("professional");
  const [defaultSessionMode, setDefaultSessionMode] = useState("youLead");
  const [defaultRestDuration, setDefaultRestDuration] = useState("60");
  const [setupDuration, setSetupDuration] = useState("0");
  const [notes, setNotes] = useState("");
  const [sportId, setSportId] = useState("");
  const [catalogStatus, setCatalogStatus] = useState("pending");
  const [catalogNote, setCatalogNote] = useState("");
  const [editPermission, setEditPermission] = useState("full");

  useEffect(() => {
    if (!token) return;
    setStatus("loading");

    Promise.all([api.getAdminWorkout(id, token), api.listSports()])
      .then(([d, sportOptions]) => {
        setDetail(d);
        setSports(sportOptions);
        setName(d.name);
        setWorkoutType(d.workout_type);
        setDefaultSessionMode(d.default_session_mode);
        setDefaultRestDuration(String(d.default_rest_duration));
        setSetupDuration(String(d.setup_duration));
        setNotes(d.notes ?? "");
        setSportId(d.sport_id ?? "");
        setCatalogStatus(d.catalog_status || "pending");
        setCatalogNote(d.catalog_note ?? "");
        setEditPermission(d.edit_permission);
        setStatus("idle");
      })
      .catch(() => {
        setErrorMsg("Failed to load workout.");
        setStatus("error");
      });
  }, [token, id]);

  if (status === "loading") {
    return (
      <div className="space-y-4">
        {Array.from({ length: 6 }).map((_, i) => (
          <div
            key={i}
            className="h-10 animate-pulse rounded-md border border-gray-100 bg-gray-50"
          />
        ))}
      </div>
    );
  }

  if (status === "error" && !detail) {
    return <p className="text-red-600">{errorMsg || "Workout not found."}</p>;
  }

  if (status === "success") {
    return (
      <div className="rounded-lg border border-green-200 bg-green-50 p-8 text-center space-y-4">
        <p className="text-lg font-semibold text-green-800">Workout updated.</p>
        <Link
          href="/admin/workouts"
          className="inline-block rounded-md bg-green-700 px-5 py-2 text-sm font-medium text-white hover:bg-green-800"
        >
          Back to workouts queue
        </Link>
      </div>
    );
  }

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    if (!token) return;
    setStatus("submitting");
    setErrorMsg("");

    try {
      await api.patchAdminWorkout(
        id,
        {
          name: name.trim() || undefined,
          workout_type: workoutType,
          default_session_mode: defaultSessionMode,
          default_rest_duration: Number(defaultRestDuration),
          setup_duration: Number(setupDuration),
          notes: notes.trim() || null,
          sport_id: sportId || null,
          catalog_status: catalogStatus,
          catalog_note: catalogNote.trim() || null,
          edit_permission: editPermission,
        },
        token
      );
      setStatus("success");
    } catch (err) {
      setStatus("idle");
      setErrorMsg(
        err instanceof Error ? err.message : "Update failed. Please try again."
      );
    }
  }

  const labelClass = "block text-sm font-medium text-gray-700";
  const inputClass =
    "mt-1 w-full rounded-md border border-gray-300 px-3 py-2 text-sm focus:border-gray-500 focus:outline-none focus:ring-2 focus:ring-gray-500";

  const statusBadge = STATUS_BADGE[detail?.catalog_status ?? "pending"] ?? "bg-gray-100 text-gray-600";

  return (
    <div className="space-y-8">
      <div>
        <Link
          href="/admin/workouts"
          className="text-sm text-gray-500 hover:text-gray-700"
        >
          ← Back to workouts queue
        </Link>
        <div className="mt-2 flex flex-wrap items-center gap-3">
          <h1 className="text-3xl font-bold">{detail?.name}</h1>
          <span
            className={`inline-flex rounded-full px-2 py-0.5 text-xs font-medium capitalize ${statusBadge}`}
          >
            {detail?.catalog_status}
          </span>
        </div>
        {detail?.sport_name && (
          <p className="mt-1 text-sm capitalize text-gray-500">
            {detail.sport_name}
          </p>
        )}
        <p className="mt-1 text-sm text-gray-400">
          {detail?.exercise_count ?? 0} exercise
          {detail?.exercise_count !== 1 ? "s" : ""}
        </p>
      </div>

      <div className="grid grid-cols-1 gap-8 lg:grid-cols-2">
        {/* Left: workout structure (read-only) */}
        <div>
          <h2 className="mb-4 text-lg font-semibold text-gray-800">
            Workout Structure
          </h2>
          <p className="mb-4 text-xs text-gray-400">
            Exercise order and set counts are not editable here. Flag for
            re-import if structure is wrong.
          </p>
          {detail && <WorkoutStructure detail={detail} />}
        </div>

        {/* Right: edit form */}
        <div>
          <h2 className="mb-4 text-lg font-semibold text-gray-800">
            Review &amp; Edit
          </h2>
          <form onSubmit={handleSubmit} className="space-y-6">
            <div className="space-y-4 rounded-lg border border-gray-200 p-4">
              <h3 className="font-semibold text-gray-900">Identity</h3>
              <div>
                <label htmlFor="name" className={labelClass}>Title</label>
                <input id="name" name="name" required type="text" value={name} onChange={(e) => setName(e.target.value)} className={inputClass} />
              </div>
              <div>
                <label htmlFor="workout_type" className={labelClass}>Workout type</label>
                <select id="workout_type" name="workout_type" value={workoutType} onChange={(e) => setWorkoutType(e.target.value)} className={inputClass}>
                  <option value="personalized">Personalized</option>
                  <option value="professional">Professional</option>
                </select>
              </div>
              <div>
                <label htmlFor="sport_id" className={labelClass}>Sport</label>
                <select id="sport_id" name="sport_id" value={sportId} onChange={(e) => setSportId(e.target.value)} className={inputClass}>
                  <option value="">No sport</option>
                  {sports.map((sport) => <option key={sport.id} value={sport.id}>{sport.label}</option>)}
                </select>
              </div>
            </div>

            <div className="space-y-4 rounded-lg border border-gray-200 p-4">
              <h3 className="font-semibold text-gray-900">Session</h3>
              <div>
                <label htmlFor="default_session_mode" className={labelClass}>Default session mode</label>
                <select id="default_session_mode" name="default_session_mode" value={defaultSessionMode} onChange={(e) => setDefaultSessionMode(e.target.value)} className={inputClass}>
                  <option value="youLead">You Lead</option>
                  <option value="appLeads">App Leads</option>
                </select>
              </div>
              <div className="grid grid-cols-2 gap-4">
                <div>
                  <label htmlFor="default_rest_duration" className={labelClass}>Default rest</label>
                  <div className="relative"><input id="default_rest_duration" name="default_rest_duration" required min="0" step="1" type="number" value={defaultRestDuration} onChange={(e) => setDefaultRestDuration(e.target.value)} className={`${inputClass} pr-16`} /><span className="pointer-events-none absolute bottom-2 right-3 text-sm text-gray-500">seconds</span></div>
                </div>
                <div>
                  <label htmlFor="setup_duration" className={labelClass}>Setup duration</label>
                  <div className="relative"><input id="setup_duration" name="setup_duration" required min="0" step="1" type="number" value={setupDuration} onChange={(e) => setSetupDuration(e.target.value)} className={`${inputClass} pr-16`} /><span className="pointer-events-none absolute bottom-2 right-3 text-sm text-gray-500">seconds</span></div>
                </div>
              </div>
            </div>

            <div className="space-y-4 rounded-lg border border-gray-200 p-4">
              <h3 className="font-semibold text-gray-900">Catalog</h3>
              <div>
                <label htmlFor="notes" className={labelClass}>Description / Notes</label>
                <textarea id="notes" name="notes" value={notes} onChange={(e) => setNotes(e.target.value)} rows={4} className={inputClass} placeholder="Optional notes or description…" />
              </div>
              <fieldset>
                <legend className={labelClass}>Catalog Status</legend>
                <div className="mt-2 flex gap-4">
                  {CATALOG_STATUSES.map((s) => (
                    <label key={s} className="flex items-center gap-2 text-sm">
                      <input
                        id={s === "pending" ? "catalog_status" : undefined}
                        type="radio"
                        name="catalog_status"
                        value={s}
                        checked={catalogStatus === s}
                        onChange={() => setCatalogStatus(s)}
                        className="h-4 w-4 border-gray-300 text-gray-900"
                      />
                      <span className="capitalize">{s}</span>
                    </label>
                  ))}
                </div>
              </fieldset>
              <div>
                <label htmlFor="catalog_note" className={labelClass}>Catalog note</label>
                <textarea id="catalog_note" name="catalog_note" value={catalogNote} onChange={(e) => setCatalogNote(e.target.value)} rows={3} className={inputClass} placeholder="Review notes, including a rejection reason…" />
              </div>
            </div>

            <div className="space-y-4 rounded-lg border border-gray-200 p-4">
              <h3 className="font-semibold text-gray-900">Versioning</h3>
              <div>
                <label htmlFor="edit_permission" className={labelClass}>Edit permission</label>
                <select id="edit_permission" name="edit_permission" value={editPermission} onChange={(e) => setEditPermission(e.target.value)} className={inputClass}>
                  <option value="full">Full</option>
                  <option value="reorder">Reorder</option>
                  <option value="skipOnly">Skip only</option>
                </select>
              </div>
              <dl className="grid grid-cols-2 gap-3 text-xs text-gray-500">
                <div><dt>Root ID</dt><dd className="break-all text-gray-700">{detail?.root_id}</dd></div>
                <div><dt>Version</dt><dd className="text-gray-700">{detail?.version}</dd></div>
                <div><dt>Created</dt><dd className="text-gray-700">{detail && new Date(detail.created_at).toLocaleString()}</dd></div>
                <div><dt>Updated</dt><dd className="text-gray-700">{detail && new Date(detail.updated_at).toLocaleString()}</dd></div>
              </dl>
            </div>

            {errorMsg && (
              <p className="rounded-md bg-red-50 px-4 py-3 text-sm text-red-600">
                {errorMsg}
              </p>
            )}

            <button
              type="submit"
              disabled={status === "submitting"}
              className="rounded-md bg-gray-900 px-5 py-2.5 text-sm font-medium text-white hover:bg-gray-700 disabled:cursor-not-allowed disabled:opacity-50"
            >
              {status === "submitting" ? "Saving…" : "Save changes"}
            </button>
          </form>
        </div>
      </div>
    </div>
  );
}
