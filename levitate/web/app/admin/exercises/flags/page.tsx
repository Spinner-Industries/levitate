"use client";

import { useEffect, useMemo, useState } from "react";
import Link from "next/link";
import { api, ExerciseFlag } from "@/lib/api";
import { EXERCISE_FLAG_CATEGORIES, groupExerciseFlags, withoutExercise } from "@/lib/exercise-flags.mjs";
import { CategoryChip, ResolveFlagsButtons } from "../exercise-flags";

type FlagGroup = { exerciseId: string; name: string; movementName: string; count: number; categories: string[]; flags: ExerciseFlag[] };

export default function ExerciseFlagsPage() {
	const [flags, setFlags] = useState<ExerciseFlag[]>([]);
	const [loading, setLoading] = useState(true);
	const [error, setError] = useState("");
	const [category, setCategory] = useState("");
	const [message, setMessage] = useState("");

	useEffect(() => {
		api.listExerciseFlags().then(setFlags).catch((reason) => setError(reason instanceof Error ? reason.message : "Failed to load flags.")).finally(() => setLoading(false));
	}, []);

	const groups = useMemo(() => groupExerciseFlags(flags, category) as FlagGroup[], [flags, category]);

	return <div className="space-y-5">
		<div><h1 className="text-3xl font-bold">Exercise flags</h1><p className="mt-1 text-sm text-gray-500">Problems users reported on catalog exercises, most-flagged first. Resolving closes every open flag on the exercise.</p></div>
		<label className="block w-56 text-sm font-medium text-gray-700">Category
			<select value={category} onChange={(e) => setCategory(e.target.value)} className="mt-1 w-full rounded-md border border-gray-300 px-3 py-2 text-sm">
				<option value="">All categories</option>
				{EXERCISE_FLAG_CATEGORIES.map((c) => <option key={c.value} value={c.value}>{c.label}</option>)}
			</select>
		</label>
		{message && <p role="status" className="text-sm text-gray-700">{message}</p>}
		{loading ? <div className="h-40 animate-pulse rounded-lg bg-gray-100" /> : error ? <p className="text-red-600">{error}</p> : groups.length === 0 ? <p className="rounded-lg border border-gray-200 p-8 text-center text-sm text-gray-500">{category ? "No open flags in this category." : "No open exercise flags."}</p> : <ul className="space-y-4">
			{groups.map((group) => <li key={group.exerciseId} className="space-y-3 rounded-lg border border-gray-200 p-5">
				<div className="flex flex-wrap items-start justify-between gap-3">
					<div>
						<Link href={`/admin/exercises/${group.exerciseId}`} className="text-lg font-semibold text-blue-700 underline">{group.name || group.exerciseId}</Link>
						<p className="text-sm text-gray-500">{group.movementName || "No movement"} · {group.count} open flag{group.count === 1 ? "" : "s"}</p>
						<div className="mt-2 flex flex-wrap gap-1">{group.categories.map((c) => <CategoryChip key={c} category={c} />)}</div>
					</div>
					<ResolveFlagsButtons exerciseId={group.exerciseId} onResolved={(action) => { setFlags((current) => withoutExercise(current, group.exerciseId)); setMessage(`${action === "edit" ? "Marked fixed" : "Dismissed"}: ${group.name}.`); }} />
				</div>
				<ul className="space-y-1 text-sm text-gray-700">
					{group.flags.map((f) => <li key={f.id} className="flex flex-wrap gap-2"><span className="text-gray-400">{new Date(f.created_at).toLocaleDateString()}</span><CategoryChip category={f.category} />{f.reason && <span>{f.reason}</span>}</li>)}
				</ul>
			</li>)}
		</ul>}
	</div>;
}
