"use client";

import { useState, useEffect } from "react";
import { api, GoMovement, GoMuscle } from "@/lib/api";

const PAGE_SIZE = 24;

function MovementCard({ movement }: { movement: GoMovement }) {
  const primary = movement.muscle_links
    .filter((ml) => ml.is_primary)
    .map((ml) => ml.name);

  return (
    <a
      href={`/movements/${movement.slug ?? movement.id}`}
      className="block rounded-lg border border-gray-200 p-4 transition hover:border-gray-400 hover:shadow-sm space-y-2"
    >
      <div className="flex items-start justify-between gap-2">
        <h2 className="font-semibold leading-tight">{movement.name}</h2>
      </div>

      {movement.category && (
        <p className="text-xs font-medium uppercase tracking-wide text-gray-400">
          {movement.category}
        </p>
      )}

      {primary.length > 0 && (
        <p className="text-sm text-gray-600 capitalize">{primary.join(", ")}</p>
      )}
    </a>
  );
}

export default function MovementsPage() {
  const [search, setSearch] = useState("");
  const [category, setCategory] = useState("");
  const [muscle, setMuscle] = useState("");
  const [page, setPage] = useState(1);

  const [movements, setMovements] = useState<GoMovement[]>([]);
  const [total, setTotal] = useState(0);
  const [categories, setCategories] = useState<string[]>([]);
  const [muscles, setMuscles] = useState<GoMuscle[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  // Load muscles once on mount for the filter dropdown.
  useEffect(() => {
    api.listMuscles().then(setMuscles).catch(() => {});
  }, []);

  // Fetch movements whenever filters or page change (debounce search input).
  useEffect(() => {
    const delay = search ? 300 : 0;
    const timer = setTimeout(() => {
      setLoading(true);
      setError(null);
      api
        .listPublicMovements({
          q: search || undefined,
          category: category || undefined,
          muscle: muscle || undefined,
          page,
          limit: PAGE_SIZE,
        })
        .then((data) => {
          setMovements(data.movements);
          setTotal(data.total);
          if (data.categories.length > 0) {
            setCategories(data.categories);
          }
        })
        .catch(() => setError("Failed to load movements."))
        .finally(() => setLoading(false));
    }, delay);
    return () => clearTimeout(timer);
  }, [search, category, muscle, page]);

  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE));

  const resetPage = () => setPage(1);

  const selectClass =
    "rounded-md border border-gray-300 bg-white px-3 py-2 text-sm focus:border-gray-500 focus:outline-none focus:ring-2 focus:ring-gray-500";

  return (
    <div className="space-y-6">
      <h1 className="text-3xl font-bold">Movements</h1>

      {/* ── Filters ─────────────────────────────────────────── */}
      <div className="flex flex-wrap gap-3">
        <input
          type="search"
          aria-label="Search movements"
          placeholder="Search movements…"
          value={search}
          onChange={(e) => {
            setSearch(e.target.value);
            resetPage();
          }}
          className="rounded-md border border-gray-300 bg-white px-3 py-2 text-sm focus:border-gray-500 focus:outline-none focus:ring-2 focus:ring-gray-500 min-w-[220px] flex-1"
        />

        {categories.length > 0 && (
          <select
            aria-label="Category"
            value={category}
            onChange={(e) => {
              setCategory(e.target.value);
              resetPage();
            }}
            className={selectClass}
          >
            <option value="">All categories</option>
            {categories.map((c) => (
              <option key={c} value={c}>
                {c}
              </option>
            ))}
          </select>
        )}

        {muscles.length > 0 && (
          <select
            aria-label="Muscle"
            value={muscle}
            onChange={(e) => {
              setMuscle(e.target.value);
              resetPage();
            }}
            className={selectClass}
          >
            <option value="">All muscles</option>
            {muscles.map((m) => (
              <option key={m.id} value={m.name}>
                {m.name}
              </option>
            ))}
          </select>
        )}

        {(search || category || muscle) && (
          <button
            onClick={() => {
              setSearch("");
              setCategory("");
              setMuscle("");
              resetPage();
            }}
            className="rounded-md border border-gray-300 px-3 py-2 text-sm text-gray-600 hover:bg-gray-50"
          >
            Clear
          </button>
        )}
      </div>

      {/* ── Result count ────────────────────────────────────── */}
      {!loading && !error && (
        <p className="text-sm text-gray-500">
          {total === 0
            ? "No movements found."
            : `${total} movement${total === 1 ? "" : "s"}`}
        </p>
      )}

      {/* ── Grid ────────────────────────────────────────────── */}
      {loading ? (
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {Array.from({ length: PAGE_SIZE }).map((_, i) => (
            <div
              key={i}
              className="h-24 animate-pulse rounded-lg border border-gray-100 bg-gray-50"
            />
          ))}
        </div>
      ) : error ? (
        <p className="text-red-600">{error}</p>
      ) : movements.length === 0 ? (
        <p className="text-gray-500">No movements match your filters.</p>
      ) : (
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {movements.map((m) => (
            <MovementCard key={m.id} movement={m} />
          ))}
        </div>
      )}

      {/* ── Pagination ──────────────────────────────────────── */}
      {totalPages > 1 && (
        <div className="flex items-center justify-between border-t border-gray-200 pt-4">
          <button
            onClick={() => setPage((p) => Math.max(1, p - 1))}
            disabled={page <= 1}
            className="rounded-md border border-gray-300 px-4 py-2 text-sm disabled:opacity-40 hover:bg-gray-50 disabled:hover:bg-white"
          >
            ← Previous
          </button>
          <span className="text-sm text-gray-600">
            Page {page} of {totalPages}
          </span>
          <button
            onClick={() => setPage((p) => Math.min(totalPages, p + 1))}
            disabled={page >= totalPages}
            className="rounded-md border border-gray-300 px-4 py-2 text-sm disabled:opacity-40 hover:bg-gray-50 disabled:hover:bg-white"
          >
            Next →
          </button>
        </div>
      )}
    </div>
  );
}
