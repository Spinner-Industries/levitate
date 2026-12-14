"use client";

import { useState } from "react";
import Link from "next/link";
import { api, GoExercise } from "@/lib/api";
import { addAlias, aliasConflictMessage, aliasConflictTarget, removeAlias } from "@/lib/exercise-aliases.mjs";

type Conflict = { message: string; exerciseId: string | null };

const inputClass = "w-full rounded-md border border-gray-300 px-3 py-2 text-sm focus:border-gray-500 focus:outline-none focus:ring-2 focus:ring-gray-500";

/**
 * "Also called" (ADR 068): the other names a catalog exercise is known by. They
 * belong to its family, so every equipment version shares them; saving
 * replaces the family's set.
 */
export default function AliasesSection({ exercise }: { exercise: GoExercise }) {
  const [saved, setSaved] = useState<string[]>(exercise.aliases ?? []);
  const [aliases, setAliases] = useState<string[]>(exercise.aliases ?? []);
  const [input, setInput] = useState("");
  const [error, setError] = useState("");
  const [conflictTarget, setConflictTarget] = useState<Conflict | null>(null);
  const [busy, setBusy] = useState(false);
  const [status, setStatus] = useState("");

  if (!exercise.family_id || exercise.is_custom) return null;
  const familyId = exercise.family_id;
  const familyName = exercise.family_name ?? exercise.name;
  const dirty = JSON.stringify(aliases) !== JSON.stringify(saved);

  function add() {
    const result = addAlias(aliases, input, familyName);
    setError(result.error);
    setStatus("");
    if (!result.error) { setAliases(result.aliases); setInput(""); }
  }

  async function save() {
    setBusy(true); setError(""); setConflictTarget(null); setStatus("");
    try {
      const result = await api.patchExerciseFamilyAliases(familyId, aliases);
      if (result.status === "saved") {
        const stored = result.family.aliases ?? [];
        setSaved(stored); setAliases(stored); setStatus("Saved.");
      } else {
        const families = await api.listExerciseFamilies().catch(() => []);
        const target = aliasConflictTarget(result, families);
        setConflictTarget({ message: aliasConflictMessage(result, target), exerciseId: target.exerciseId });
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : "Could not save the aliases.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <section className="space-y-4 rounded-lg border border-gray-200 p-5">
      <div>
        <h2 className="text-lg font-semibold">Also called</h2>
        <p className="mt-1 text-sm text-gray-500">Other names people use for {familyName}. Search finds the exercise by any of them; they apply to every equipment version.</p>
      </div>
      {aliases.length > 0 ? (
        <ul className="flex flex-wrap gap-2">
          {aliases.map((alias) => (
            <li key={alias} className="flex items-center gap-1 rounded-full bg-gray-100 py-1 pl-3 pr-1 text-sm text-gray-800">
              {alias}
              <button type="button" aria-label={`Remove ${alias}`} onClick={() => { setAliases(removeAlias(aliases, alias)); setStatus(""); }} className="rounded-full px-2 text-gray-500 hover:bg-gray-200 hover:text-gray-900">×</button>
            </li>
          ))}
        </ul>
      ) : (
        <p className="text-sm text-gray-500">No other names yet.</p>
      )}
      <div className="flex gap-2">
        <input
          value={input}
          onChange={(e) => setInput(e.target.value)}
          onKeyDown={(e) => { if (e.key === "Enter") { e.preventDefault(); add(); } }}
          placeholder="Add another name, e.g. RDL"
          aria-label="New alias"
          maxLength={60}
          className={inputClass}
        />
        <button type="button" onClick={add} disabled={!input.trim()} className="rounded-md border border-gray-300 px-4 py-2 text-sm font-medium text-gray-800 disabled:cursor-not-allowed disabled:opacity-50">Add</button>
      </div>
      {error && <p role="alert" className="rounded-md bg-red-50 px-4 py-3 text-sm text-red-600">{error}</p>}
      {conflictTarget && (
        <p role="alert" className="rounded-md bg-red-50 px-4 py-3 text-sm text-red-700">
          {conflictTarget.message}{" "}
          {conflictTarget.exerciseId && <Link href={`/admin/exercises/${conflictTarget.exerciseId}`} className="underline">Open it →</Link>}
        </p>
      )}
      {status && <p role="status" className="text-sm text-green-700">{status}</p>}
      <button
        type="button"
        onClick={save}
        disabled={busy || !dirty}
        className="rounded-md bg-gray-900 px-4 py-2 text-sm font-medium text-white disabled:cursor-not-allowed disabled:opacity-50"
      >
        {busy ? "Saving…" : "Save aliases"}
      </button>
    </section>
  );
}
