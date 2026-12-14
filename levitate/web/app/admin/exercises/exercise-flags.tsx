"use client";

import { useState } from "react";
import { api, ExerciseFlagAction } from "@/lib/api";
import { categoryLabel } from "@/lib/exercise-flags.mjs";

export function CategoryChip({ category }: { category: string }) {
	return <span className="rounded-full bg-red-50 px-2 py-0.5 text-xs font-medium text-red-800">{categoryLabel(category)}</span>;
}

/** Mark fixed / Dismiss: resolves every open flag on the exercise. */
export function ResolveFlagsButtons({ exerciseId, onResolved }: { exerciseId: string; onResolved: (action: ExerciseFlagAction) => void }) {
	const [busy, setBusy] = useState<ExerciseFlagAction | null>(null);
	const [error, setError] = useState("");

	async function resolve(action: ExerciseFlagAction) {
		setBusy(action); setError("");
		try { await api.resolveExerciseFlags(exerciseId, action); window.dispatchEvent(new Event("exercise-flags-changed")); onResolved(action); }
		catch (reason) { setError(reason instanceof Error ? reason.message : "Could not resolve flags."); }
		finally { setBusy(null); }
	}

	return <div className="flex flex-wrap items-center gap-2">
		<button type="button" disabled={busy !== null} onClick={() => resolve("edit")} className="h-9 rounded bg-green-700 px-3 text-sm font-medium text-white disabled:opacity-50">{busy === "edit" ? "Saving…" : "Mark fixed"}</button>
		<button type="button" disabled={busy !== null} onClick={() => resolve("none")} className="h-9 rounded border border-gray-300 px-3 text-sm font-medium text-gray-700 disabled:opacity-50">{busy === "none" ? "Saving…" : "Dismiss"}</button>
		{error && <p role="alert" className="text-sm text-red-600">{error}</p>}
	</div>;
}
