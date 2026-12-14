"use client";

import { useEffect, useState } from "react";
import { api, ExerciseFlag } from "@/lib/api";
import { CategoryChip, ResolveFlagsButtons } from "../exercise-flags";

/** The exercise's open flags, so the admin can fix and close them in one place. */
export default function FlagsPanel({ exerciseId }: { exerciseId: string }) {
	const [flags, setFlags] = useState<ExerciseFlag[]>([]);
	const [message, setMessage] = useState("");

	useEffect(() => {
		api.listFlagsForExercise(exerciseId).then(setFlags).catch(() => setFlags([]));
	}, [exerciseId]);

	if (message) return <p role="status" className="rounded-md border border-green-200 bg-green-50 px-4 py-3 text-sm text-green-800">{message}</p>;
	if (flags.length === 0) return null;

	return <section className="space-y-3 rounded-lg border border-red-200 bg-red-50/40 p-5">
		<div className="flex flex-wrap items-center justify-between gap-3">
			<h2 className="text-lg font-semibold">Open flags ({flags.length})</h2>
			<ResolveFlagsButtons exerciseId={exerciseId} onResolved={(action) => { setFlags([]); setMessage(action === "edit" ? "Flags marked fixed." : "Flags dismissed."); }} />
		</div>
		<ul className="space-y-1 text-sm text-gray-700">
			{flags.map((f) => <li key={f.id} className="flex flex-wrap gap-2"><span className="text-gray-400">{new Date(f.created_at).toLocaleDateString()}</span><CategoryChip category={f.category} />{f.reason && <span>{f.reason}</span>}</li>)}
		</ul>
	</section>;
}
