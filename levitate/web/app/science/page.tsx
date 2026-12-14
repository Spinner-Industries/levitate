"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { Disclaimer, EvidenceLegend, StudyTypeBadge } from "@/app/science/science-parts";
import { api, Study } from "@/lib/api";
import { tagLabel } from "@/lib/science-library.mjs";

function formatDate(date: string) {
  return new Date(`${date}T00:00:00Z`).toLocaleDateString("en-US", { year: "numeric", month: "short", timeZone: "UTC" });
}

function StudyCard({ study }: { study: Study }) {
  return (
    <Link href={`/science/${study.id}`} className="block space-y-2 rounded-lg border border-gray-200 p-4 hover:border-gray-400">
      <div className="flex flex-wrap items-center gap-2 text-xs text-gray-500">
        <StudyTypeBadge type={study.study_type} />
        <span>{[study.journal, formatDate(study.published_on)].filter(Boolean).join(" · ")}</span>
      </div>
      <h2 className="font-semibold leading-snug text-gray-900">{study.takeaway}</h2>
      <p className="text-sm text-gray-600">{study.title}</p>
      {study.population && <p className="text-xs text-gray-500">Studied: {study.population}</p>}
    </Link>
  );
}

export default function SciencePage() {
  const [studies, setStudies] = useState<Study[]>([]);
  const [cursor, setCursor] = useState<string | null>(null);
  const [tags, setTags] = useState<string[]>([]);
  const [search, setSearch] = useState("");
  const [query, setQuery] = useState("");
  const [tag, setTag] = useState("");
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [requiresSignIn, setRequiresSignIn] = useState(false);

  function failed(reason: Error) {
    if (reason.message.includes("401")) setRequiresSignIn(true);
    else setError("Failed to load studies.");
  }

  useEffect(() => {
    api.studyTags().then(setTags).catch(() => setTags([]));
  }, []);

  // Search runs on the server, which ranks matches; wait for typing to pause.
  useEffect(() => {
    const timer = setTimeout(() => setQuery(search.trim()), 300);
    return () => clearTimeout(timer);
  }, [search]);

  useEffect(() => {
    setLoading(true);
    setError(null);
    api
      .listStudies({ q: query, tag })
      .then((page) => { setStudies(page.studies); setCursor(page.next_cursor); })
      .catch(failed)
      .finally(() => setLoading(false));
  }, [query, tag]);

  function loadMore() {
    setLoading(true);
    api
      .listStudies({ q: query, tag, cursor })
      .then((page) => { setStudies((current) => [...current, ...page.studies]); setCursor(page.next_cursor); })
      .catch(failed)
      .finally(() => setLoading(false));
  }

  const filtering = Boolean(query || tag);

  return (
    <div className="space-y-6">
      <div className="space-y-1">
        <h1 className="text-3xl font-bold">Science</h1>
        <p className="text-gray-600">Plain-language summaries of strength-training research, each reviewed before it is published.</p>
        <Disclaimer />
      </div>

      {requiresSignIn ? (
        <div className="rounded-lg border border-gray-200 p-6">
          <p className="text-gray-600">Sign in to browse the Science library.</p>
          <Link href="/sign-in" className="mt-3 inline-block rounded-md bg-gray-900 px-4 py-2 text-sm font-medium text-white">
            Sign in
          </Link>
        </div>
      ) : (
        <>
          <input
            type="search"
            placeholder="Search studies…"
            aria-label="Search studies"
            value={search}
            onChange={(event) => setSearch(event.target.value)}
            className="w-full rounded-md border border-gray-300 bg-white px-3 py-2 text-sm focus:border-gray-500 focus:outline-none focus:ring-2 focus:ring-gray-500"
          />
          {tags.length > 0 && (
            <div role="group" aria-label="Filter by topic" className="flex flex-wrap gap-2">
              {["", ...tags].map((value) => (
                <button
                  key={value || "all"}
                  type="button"
                  aria-pressed={tag === value}
                  onClick={() => setTag(value)}
                  className={`rounded-full border px-3 py-1 text-sm ${tag === value ? "border-gray-900 bg-gray-900 text-white" : "border-gray-300 text-gray-700 hover:border-gray-500"}`}
                >
                  {value ? tagLabel(value) : "All topics"}
                </button>
              ))}
            </div>
          )}
          <EvidenceLegend />

          {error ? (
            <p className="text-red-600">{error}</p>
          ) : (
            <>
              {studies.length > 0 && (
                <div className="grid gap-4 sm:grid-cols-2">
                  {studies.map((study) => <StudyCard key={study.id} study={study} />)}
                </div>
              )}
              {loading ? (
                <div className="h-24 animate-pulse rounded-lg bg-gray-100" />
              ) : studies.length === 0 ? (
                <p className="rounded-lg border border-dashed border-gray-300 p-8 text-center text-gray-500">
                  {filtering ? "No studies match. Try another search or topic." : "No studies have been published yet. Check back soon."}
                </p>
              ) : (
                cursor && (
                  <button type="button" onClick={loadMore} className="rounded-md border border-gray-300 px-4 py-2 text-sm">
                    Load more
                  </button>
                )
              )}
            </>
          )}
        </>
      )}
    </div>
  );
}
