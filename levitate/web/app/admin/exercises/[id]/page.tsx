"use client";

import { use, useEffect, useState } from "react";
import Link from "next/link";
import { api, AdminExerciseUpdate, ExerciseLaterality, GoBandType, GoEquipment, GoExercise, GoMachineType, GoMovement } from "@/lib/api";
import { applicableExerciseFields, EXERCISE_LATERALITIES, exerciseLoadError, exerciseUpdateBody, lateralityName } from "@/lib/admin-exercise-form.mjs";
import MovementTypeahead from "@/app/admin/movement-typeahead";
import AliasesSection from "./aliases-section";
import FamilySection from "./family-section";
import FlagsPanel from "./flags-panel";
import { youtubeSearchURL } from "@/lib/external-links.mjs";
import { exerciseDisplayName } from "@/lib/exercise-naming.mjs";

type Status = "idle" | "loading" | "submitting" | "success" | "error";
type Form = { name: string; movementId: string; movementName: string; exerciseType: string; suggestedSets: string; suggestedReps: string; resistanceType: string; weightType: string; bandTypeId: string; machineTypeId: string; equipmentId: string; laterality: ExerciseLaterality; suggestedDuration: string; suggestedDistance: string; distanceUnit: string; notes: string; catalogStatus: string; updatedAt: string };

const EXERCISE_TYPES = ["set", "timer", "distance"];
const RESISTANCE_TYPES = ["weight", "machine", "band", "bodyweight"];
const WEIGHT_TYPES = ["barbell", "dumbbell", "kettlebell", "landmine", "ezBar", "cablePulley"];
const DISTANCE_UNITS = ["m", "km", "miles"];
const CATALOG_STATUSES = ["private", "pending", "approved", "rejected"];
const inputClass = "mt-1 w-full rounded-md border border-gray-300 px-3 py-2 text-sm focus:border-gray-500 focus:outline-none focus:ring-2 focus:ring-gray-500";
const labelClass = "block text-sm font-medium text-gray-700";
const value = (v: number | string | null | undefined) => v == null ? "" : String(v);
const initialForm = (ex: GoExercise): Form => ({ name: ex.name, movementId: ex.movement_id ?? "", movementName: ex.movement_name ?? "", exerciseType: ex.exercise_type || "set", suggestedSets: value(ex.suggested_sets), suggestedReps: value(ex.suggested_reps), resistanceType: ex.resistance_type ?? "", weightType: ex.weight_type ?? "", bandTypeId: ex.band_type_id ?? "", machineTypeId: ex.machine_type_id ?? "", equipmentId: ex.equipment_id ?? "", laterality: ex.laterality ?? (ex.is_bilateral ? "bilateral" : "unilateral"), suggestedDuration: value(ex.suggested_duration), suggestedDistance: value(ex.suggested_distance), distanceUnit: ex.distance_unit ?? "", notes: ex.notes ?? "", catalogStatus: ex.catalog_status || "pending", updatedAt: ex.updated_at ?? "" });

function missingParameters(ex: GoExercise): string[] {
  if (ex.catalog_status !== "approved" && ex.catalog_status !== "pending") return [];
  const missing: string[] = [];
  if (ex.catalog_status === "approved" && !ex.movement_id) missing.push("Movement");
  if (ex.suggested_sets == null) missing.push("Sets");
  if (ex.exercise_type === "set" && ex.suggested_reps == null) missing.push("Reps");
  if (ex.exercise_type === "timer" && ex.suggested_duration == null) missing.push("Duration");
  if (ex.exercise_type === "distance") { if (ex.suggested_distance == null) missing.push("Distance"); if (!ex.distance_unit) missing.push("Distance unit"); }
  if (ex.exercise_type === "set" || ex.exercise_type === "timer") {
    if (!ex.resistance_type) missing.push("Resistance");
    if (ex.resistance_type === "weight" && !ex.weight_type) missing.push("Weight type");
    if (ex.resistance_type === "band" && !ex.band_type_id) missing.push("Band");
    if (ex.resistance_type === "machine" && !ex.machine_type_id) missing.push("Machine");
  }
  return missing;
}

function Field({ label, id, children }: { label: string; id: string; children: React.ReactNode }) { return <div><label htmlFor={id} className={labelClass}>{label}</label>{children}</div>; }
function Section({ title, children }: { title: string; children: React.ReactNode }) { return <section className="space-y-4 rounded-lg border border-gray-200 p-5"><h2 className="text-lg font-semibold">{title}</h2><div className="grid gap-4 sm:grid-cols-2">{children}</div></section>; }

export default function AdminExerciseDetailPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = use(params);
  const [exercise, setExercise] = useState<GoExercise | null>(null);
  const [form, setForm] = useState<Form | null>(null);
  const [movements, setMovements] = useState<GoMovement[]>([]);
  const [bands, setBands] = useState<GoBandType[]>([]);
  const [machines, setMachines] = useState<GoMachineType[]>([]);
  const [equipment, setEquipment] = useState<GoEquipment[]>([]);
  const [status, setStatus] = useState<Status>("loading");
  const [errorMsg, setErrorMsg] = useState("");
  const [signIn, setSignIn] = useState(false);

  useEffect(() => {
    Promise.all([api.getAdminExercise(id), api.listMovements(), api.listAdminBandTypes(), api.listAdminMachineTypes(), api.listEquipment()])
      .then(([ex, movs, bandItems, machineItems, equipmentItems]) => { setExercise(ex); setForm(initialForm(ex)); setMovements(movs); setBands(bandItems); setMachines(machineItems); setEquipment(equipmentItems); setStatus("idle"); })
      .catch((reason) => { const failure = exerciseLoadError(reason); setErrorMsg(failure.message); setSignIn(failure.signIn); setStatus("error"); });
  }, [id]);

  if (status === "loading") return <div className="space-y-4">{Array.from({ length: 6 }).map((_, i) => <div key={i} className="h-10 animate-pulse rounded-md border border-gray-100 bg-gray-50" />)}</div>;
  if (!exercise || !form) return <div className="space-y-3"><p className="text-red-600">{errorMsg || "Exercise not found."}</p>{signIn && <Link href="/sign-in" className="inline-block rounded-md bg-gray-900 px-4 py-2 text-sm font-medium text-white">Sign in</Link>}</div>;
  if (status === "success") return <div className="space-y-4 rounded-lg border border-green-200 bg-green-50 p-8 text-center"><p className="text-lg font-semibold text-green-800">Exercise updated.</p><Link href="/admin/exercises" className="inline-block rounded-md bg-green-700 px-5 py-2 text-sm font-medium text-white">Back to exercises queue</Link></div>;

  const set = <K extends keyof Form>(key: K, next: Form[K]) => setForm({ ...form, [key]: next });
  const fields = applicableExerciseFields(form.exerciseType, form.resistanceType);
  const gaps = missingParameters({ ...exercise, ...exerciseUpdateBody(form), movement_name: form.movementName } as GoExercise);

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    if (form!.catalogStatus === "approved" && !form!.movementId) { setErrorMsg("A movement match is required before approving."); return; }
    setStatus("submitting"); setErrorMsg("");
    try { const updated = await api.putAdminExercise(id, exerciseUpdateBody(form!) as AdminExerciseUpdate); setExercise(updated); setForm(initialForm(updated)); setStatus("success"); }
    catch (error) { setStatus("idle"); setErrorMsg(error instanceof Error ? error.message : "Update failed. Please try again."); }
  }

  return <div className="space-y-6">
    <div><Link href="/admin/exercises" className="text-sm text-gray-500 hover:text-gray-700">← Back to exercises queue</Link><h1 className="mt-2 text-3xl font-bold">{exerciseDisplayName(exercise.name, exercise.resistance_type, exercise.weight_type)}</h1><a href={youtubeSearchURL(exercise.name.trim() ? exerciseDisplayName(exercise.name, exercise.resistance_type, exercise.weight_type) : exercise.movement_name || "")} target="_blank" rel="noopener noreferrer" referrerPolicy="no-referrer" className="mt-1 inline-block text-sm text-blue-700 underline">Search YouTube ↗</a><p className="mt-1 text-sm text-gray-500">Review every exercise parameter before approving or rejecting it.</p></div>
    <FlagsPanel exerciseId={exercise.id} />
    {gaps.length > 0 && <div className="rounded-md border border-amber-200 bg-amber-50 px-4 py-3 text-sm text-amber-800"><span className="font-semibold">Missing parameters:</span> {gaps.join(", ")}</div>}
    <form onSubmit={submit} className="space-y-6">
      <Section title="Identity">
        <Field label="Name" id="name"><input id="name" required value={form.name} onChange={(e) => set("name", e.target.value)} className={inputClass} /></Field>
        <Field label="Exercise type" id="exercise_type"><select id="exercise_type" value={form.exerciseType} onChange={(e) => set("exerciseType", e.target.value)} className={inputClass}>{EXERCISE_TYPES.map((x) => <option key={x}>{x}</option>)}</select></Field>
        <div className="sm:col-span-2"><Field label="Movement match" id="movement_search"><MovementTypeahead id="movement_search" movements={movements} movementId={form.movementId} movementName={form.movementName} onChange={(movementId, movementName) => setForm({ ...form, movementId, movementName })} /></Field></div>
        <Field label="Laterality" id="laterality"><select id="laterality" value={form.laterality} onChange={(e) => set("laterality", e.target.value as ExerciseLaterality)} className={inputClass}>{EXERCISE_LATERALITIES.map((x) => <option key={x} value={x}>{lateralityName(x)}</option>)}</select></Field>
      </Section>
      <Section title="Sets & reps">
        <Field label="Suggested sets" id="suggested_sets"><input id="suggested_sets" type="number" min="0" value={form.suggestedSets} onChange={(e) => set("suggestedSets", e.target.value)} className={inputClass} /></Field>
        {fields.suggestedReps && <Field label="Suggested reps" id="suggested_reps"><input id="suggested_reps" type="number" min="0" value={form.suggestedReps} onChange={(e) => set("suggestedReps", e.target.value)} className={inputClass} /></Field>}
        {fields.resistanceType && <Field label="Resistance type" id="resistance_type"><select id="resistance_type" value={form.resistanceType} onChange={(e) => set("resistanceType", e.target.value)} className={inputClass}><option value="">Select resistance…</option>{RESISTANCE_TYPES.map((x) => <option key={x}>{x}</option>)}</select></Field>}
        {fields.weightType && <Field label="Weight type" id="weight_type"><select id="weight_type" value={form.weightType} onChange={(e) => set("weightType", e.target.value)} className={inputClass}><option value="">Select weight type…</option>{WEIGHT_TYPES.map((x) => <option key={x}>{x}</option>)}</select></Field>}
      </Section>
      {(fields.bandType || fields.machineType || fields.equipment) && <Section title="Equipment">
        {fields.bandType && <Field label="Band" id="band_type_id"><select id="band_type_id" value={form.bandTypeId} onChange={(e) => set("bandTypeId", e.target.value)} className={inputClass}><option value="">Select band…</option>{bands.map((x) => <option key={x.id} value={x.id}>{x.company} — {x.color} ({x.resistance_level})</option>)}</select></Field>}
        {fields.machineType && <Field label="Machine" id="machine_type_id"><select id="machine_type_id" value={form.machineTypeId} onChange={(e) => set("machineTypeId", e.target.value)} className={inputClass}><option value="">Select machine…</option>{machines.map((x) => <option key={x.id} value={x.id}>{x.brand ? `${x.brand} — ` : ""}{x.name}</option>)}</select></Field>}
        {fields.equipment && <Field label="Equipment" id="equipment_id"><select id="equipment_id" value={form.equipmentId} onChange={(e) => set("equipmentId", e.target.value)} className={inputClass}><option value="">No equipment</option>{equipment.map((x) => <option key={x.id} value={x.id}>{x.name}</option>)}</select></Field>}
      </Section>}
      {(fields.suggestedDuration || fields.suggestedDistance) && <Section title="Timer & distance">
        {fields.suggestedDuration && <Field label="Suggested duration (seconds)" id="suggested_duration"><input id="suggested_duration" type="number" min="0" value={form.suggestedDuration} onChange={(e) => set("suggestedDuration", e.target.value)} className={inputClass} /></Field>}
        {fields.suggestedDistance && <Field label="Suggested distance" id="suggested_distance"><input id="suggested_distance" type="number" min="0" step="any" value={form.suggestedDistance} onChange={(e) => set("suggestedDistance", e.target.value)} className={inputClass} /></Field>}
        {fields.distanceUnit && <Field label="Distance unit" id="distance_unit"><select id="distance_unit" value={form.distanceUnit} onChange={(e) => set("distanceUnit", e.target.value)} className={inputClass}><option value="">Select unit…</option>{DISTANCE_UNITS.map((x) => <option key={x}>{x}</option>)}</select></Field>}
      </Section>}
      <Section title="Catalog">
        <div className="sm:col-span-2"><Field label="Notes" id="notes"><textarea id="notes" rows={4} value={form.notes} onChange={(e) => set("notes", e.target.value)} className={inputClass} /></Field></div>
        <Field label="Catalog status" id="catalog_status"><select id="catalog_status" value={form.catalogStatus} onChange={(e) => set("catalogStatus", e.target.value)} className={inputClass}>{CATALOG_STATUSES.map((x) => <option key={x}>{x}</option>)}</select>{form.catalogStatus === "approved" && !form.movementId && <p className="mt-1 text-xs text-amber-600">A movement match is required before approving.</p>}</Field>
        <div className="space-y-2 rounded-md bg-gray-50 p-3 text-sm text-gray-600"><p><b>ID:</b> {exercise.id}</p><p><b>Created by:</b> {exercise.created_by ?? "—"}</p><p><b>Created:</b> {new Date(exercise.created_at).toLocaleString()}</p><p><b>Custom:</b> {exercise.is_custom ? "Yes" : "No"}</p><p><b>Movement category:</b> {exercise.movement_category ?? "—"}</p><p><b>Movement notes:</b> {exercise.movement_notes ?? "—"}</p></div>
      </Section>
      {errorMsg && <p className="rounded-md bg-red-50 px-4 py-3 text-sm text-red-600">{errorMsg}</p>}
      <button type="submit" disabled={status === "submitting" || (form.catalogStatus === "approved" && !form.movementId)} className="rounded-md bg-gray-900 px-5 py-2.5 text-sm font-medium text-white disabled:cursor-not-allowed disabled:opacity-50">{status === "submitting" ? "Saving…" : "Save changes"}</button>
    </form>
    <AliasesSection exercise={exercise} key={exercise.id} />
    <FamilySection exercise={exercise} bands={bands} machines={machines} equipment={equipment} />
  </div>;
}
