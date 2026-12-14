"use client";

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { api, GoBandType, GoEquipment, GoExercise, GoExerciseFamily, GoMachineType } from "@/lib/api";
import {
  familyVersionRows,
  VARIANT_RESISTANCE_TYPES,
  VARIANT_WEIGHT_TYPES,
  variantBody,
} from "@/lib/family-slot.mjs";
import { equipmentLabel } from "@/lib/movement-slot.mjs";

type VariantForm = { resistanceType: string; weightType: string; bandTypeId: string; machineTypeId: string; equipmentId: string };
type Notice = { text: string; exerciseId: string | null };

const inputClass = "mt-1 w-full rounded-md border border-gray-300 px-3 py-2 text-sm focus:border-gray-500 focus:outline-none focus:ring-2 focus:ring-gray-500";
const labelClass = "block text-sm font-medium text-gray-700";
const emptyForm: VariantForm = { resistanceType: "weight", weightType: "", bandTypeId: "", machineTypeId: "", equipmentId: "" };

/**
 * An exercise's family (ADR 040): its equipment versions, and "Add equipment
 * version", which creates an approved catalog version with the same name and
 * movement and only the equipment chosen here.
 */
export default function FamilySection({
  exercise,
  bands,
  machines,
  equipment,
}: {
  exercise: GoExercise;
  bands: GoBandType[];
  machines: GoMachineType[];
  equipment: GoEquipment[];
}) {
  const [family, setFamily] = useState<GoExerciseFamily | null>(null);
  const [form, setForm] = useState<VariantForm>(emptyForm);
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState<Notice | null>(null);
  const [error, setError] = useState("");

  const loadFamily = useCallback(() => {
    if (!exercise.family_id) return;
    api.listExerciseFamilies(exercise.movement_id)
      .then((families) => setFamily(families.find((f) => f.id === exercise.family_id) ?? null))
      .catch(() => setFamily(null));
  }, [exercise.family_id, exercise.movement_id]);

  useEffect(() => { loadFamily(); }, [loadFamily]);

  if (!exercise.family_id) return null;

  const rows: Array<{ id: string; label: string; status: string; isCustom: boolean; isCurrent: boolean }> =
    familyVersionRows(family, exercise.id);
  const body = variantBody(form);
  const set = <K extends keyof VariantForm>(key: K, value: VariantForm[K]) => setForm({ ...form, [key]: value });

  async function addVersion() {
    if (!body) return;
    setBusy(true); setError(""); setNotice(null);
    try {
      const result = await api.createExerciseVariant(exercise.id, body);
      if (result.status === "created") {
        setNotice({ text: "Added an approved equipment version.", exerciseId: result.exercise.id });
        setForm(emptyForm);
        loadFamily();
      } else {
        setNotice({ text: "This exercise already has that equipment.", exerciseId: result.exerciseId });
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : "Could not add the equipment version.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <section className="space-y-4 rounded-lg border border-gray-200 p-5">
      <div>
        <h2 className="text-lg font-semibold">Family</h2>
        <p className="mt-1 text-sm text-gray-500">
          {family?.name ?? exercise.family_name ?? "—"}: the same exercise on each piece of equipment.
        </p>
      </div>
      {rows.length > 0 && (
        <ul className="divide-y divide-gray-100 rounded-md border border-gray-100 text-sm">
          {rows.map((row) => (
            <li key={row.id} className="flex items-center justify-between px-3 py-2">
              {row.isCurrent ? (
                <span className="font-medium text-gray-900">{row.label} (this exercise)</span>
              ) : (
                <Link href={`/admin/exercises/${row.id}`} className="text-indigo-600 hover:underline">{row.label}</Link>
              )}
              <span className="text-xs text-gray-400">{row.isCustom ? "private" : row.status}</span>
            </li>
          ))}
        </ul>
      )}
      <div className="grid gap-4 sm:grid-cols-2">
        <div>
          <label htmlFor="variant_resistance_type" className={labelClass}>Resistance type</label>
          <select id="variant_resistance_type" value={form.resistanceType} onChange={(e) => set("resistanceType", e.target.value)} className={inputClass}>
            {VARIANT_RESISTANCE_TYPES.map((x) => <option key={x} value={x}>{equipmentLabel(x)}</option>)}
          </select>
        </div>
        {form.resistanceType === "weight" && (
          <div>
            <label htmlFor="variant_weight_type" className={labelClass}>Weight type</label>
            <select id="variant_weight_type" value={form.weightType} onChange={(e) => set("weightType", e.target.value)} className={inputClass}>
              <option value="">Select weight type…</option>
              {VARIANT_WEIGHT_TYPES.map((x) => <option key={x} value={x}>{equipmentLabel(x)}</option>)}
            </select>
          </div>
        )}
        {form.resistanceType === "band" && (
          <div>
            <label htmlFor="variant_band_type_id" className={labelClass}>Band</label>
            <select id="variant_band_type_id" value={form.bandTypeId} onChange={(e) => set("bandTypeId", e.target.value)} className={inputClass}>
              <option value="">Any band</option>
              {bands.map((x) => <option key={x.id} value={x.id}>{x.company} — {x.color} ({x.resistance_level})</option>)}
            </select>
          </div>
        )}
        {form.resistanceType === "machine" && (
          <div>
            <label htmlFor="variant_machine_type_id" className={labelClass}>Machine</label>
            <select id="variant_machine_type_id" value={form.machineTypeId} onChange={(e) => set("machineTypeId", e.target.value)} className={inputClass}>
              <option value="">Any machine</option>
              {machines.map((x) => <option key={x.id} value={x.id}>{x.brand ? `${x.brand} — ` : ""}{x.name}</option>)}
            </select>
          </div>
        )}
        {form.resistanceType === "bodyweight" && (
          <div>
            <label htmlFor="variant_equipment_id" className={labelClass}>Equipment</label>
            <select id="variant_equipment_id" value={form.equipmentId} onChange={(e) => set("equipmentId", e.target.value)} className={inputClass}>
              <option value="">No equipment</option>
              {equipment.map((x) => <option key={x.id} value={x.id}>{x.name}</option>)}
            </select>
          </div>
        )}
      </div>
      {notice && (
        <p className="rounded-md bg-green-50 px-4 py-3 text-sm text-green-800">
          {notice.text}{" "}
          {notice.exerciseId && <Link href={`/admin/exercises/${notice.exerciseId}`} className="underline">Open it →</Link>}
        </p>
      )}
      {error && <p className="rounded-md bg-red-50 px-4 py-3 text-sm text-red-600">{error}</p>}
      <button
        type="button"
        onClick={addVersion}
        disabled={busy || !body}
        className="rounded-md border border-gray-300 px-4 py-2 text-sm font-medium text-gray-800 disabled:cursor-not-allowed disabled:opacity-50"
      >
        {busy ? "Adding…" : "Add equipment version"}
      </button>
    </section>
  );
}
