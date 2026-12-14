"use client";

import Link from "next/link";
import { useEffect, useMemo, useState } from "react";
import { api, GoExercise } from "@/lib/api";
import { exerciseMatchesFilters, exercisePrescription } from "@/lib/catalog-browse.mjs";

const TYPES = ["set", "timer", "distance"];

function ExerciseCard({ exercise }: { exercise: GoExercise }) {
  return (
    <article className="space-y-2 rounded-lg border border-gray-200 p-4">
      <div className="flex items-start justify-between gap-3">
        <h2 className="font-semibold leading-tight">{exercise.name}</h2>
        <span className="shrink-0 rounded-full bg-gray-100 px-2 py-0.5 text-xs font-medium capitalize text-gray-600">
          {exercise.exercise_type}
        </span>
      </div>
      {exercise.movement_name && (
        <p className="text-sm text-gray-600">{exercise.movement_name}</p>
      )}
      <p className="text-xs text-gray-500">{exercisePrescription(exercise)}</p>
      {exercise.notes && (
        <p className="line-clamp-2 text-sm text-gray-500">{exercise.notes}</p>
      )}
    </article>
  );
}

export default function ExercisesPage() {
  const [exercises, setExercises] = useState<GoExercise[]>([]);
  const [search, setSearch] = useState("");
  const [type, setType] = useState("");
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [requiresSignIn, setRequiresSignIn] = useState(false);

  useEffect(() => {
    api
      .listExercises()
      .then(setExercises)
      .catch((reason: Error) => {
        if (reason.message.includes("401")) setRequiresSignIn(true);
        else setError("Failed to load exercises.");
      })
      .finally(() => setLoading(false));
  }, []);

  const filtered = useMemo(
    () => exercises.filter((exercise) => exerciseMatchesFilters(exercise, search, type)),
    [exercises, search, type],
  );

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-3xl font-bold">Exercises</h1>
        <p className="mt-1 text-gray-600">Browse the approved exercise catalog.</p>
      </div>

      {requiresSignIn ? (
        <div className="rounded-lg border border-gray-200 p-6">
          <p className="text-gray-600">Sign in to browse catalog exercises.</p>
          <Link
            href="/sign-in"
            className="mt-3 inline-block rounded-md bg-gray-900 px-4 py-2 text-sm font-medium text-white"
          >
            Sign in
          </Link>
        </div>
      ) : (
        <>
          <div className="flex flex-wrap gap-3">
            <input
              type="search"
              aria-label="Search exercises"
              placeholder="Search exercises or movements…"
              value={search}
              onChange={(event) => setSearch(event.target.value)}
              className="min-w-[220px] flex-1 rounded-md border border-gray-300 bg-white px-3 py-2 text-sm focus:border-gray-500 focus:outline-none focus:ring-2 focus:ring-gray-500"
            />
            <select
              aria-label="Exercise type"
              value={type}
              onChange={(event) => setType(event.target.value)}
              className="rounded-md border border-gray-300 bg-white px-3 py-2 text-sm focus:border-gray-500 focus:outline-none focus:ring-2 focus:ring-gray-500"
            >
              <option value="">All types</option>
              {TYPES.map((value) => (
                <option key={value} value={value} className="capitalize">
                  {value.charAt(0).toUpperCase() + value.slice(1)}
                </option>
              ))}
            </select>
          </div>

          {loading ? (
            <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
              {Array.from({ length: 12 }).map((_, index) => (
                <div key={index} className="h-28 animate-pulse rounded-lg border border-gray-100 bg-gray-50" />
              ))}
            </div>
          ) : error ? (
            <p className="text-red-600">{error}</p>
          ) : filtered.length === 0 ? (
            <p className="text-gray-500">No exercises match your filters.</p>
          ) : (
            <>
              <p className="text-sm text-gray-500">
                {filtered.length} exercise{filtered.length === 1 ? "" : "s"}
              </p>
              <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
                {filtered.map((exercise) => (
                  <ExerciseCard key={exercise.id} exercise={exercise} />
                ))}
              </div>
            </>
          )}
        </>
      )}
    </div>
  );
}
