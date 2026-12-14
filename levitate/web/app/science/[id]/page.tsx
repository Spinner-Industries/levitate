"use client";

import Link from "next/link";
import { use, useEffect, useState } from "react";
import { Disclaimer, EvidenceLegend, Markdown, StudyTypeBadge } from "@/app/science/science-parts";
import { api, Study } from "@/lib/api";
import { studyGlance, tagLabel } from "@/lib/science-library.mjs";

export default function StudyPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = use(params);
  const [study, setStudy] = useState<Study | null>(null);
  const [state, setState] = useState<"loading" | "ready" | "missing" | "sign-in" | "error">("loading");

  useEffect(() => {
    api
      .getStudy(id)
      .then((loaded) => { setStudy(loaded); setState("ready"); })
      .catch((reason: Error) => {
        if (reason.message.includes("401")) setState("sign-in");
        else if (reason.message.includes("404")) setState("missing");
        else setState("error");
      });
  }, [id]);

  const back = <Link href="/science" className="text-sm text-gray-500 hover:text-gray-900">← Science</Link>;

  if (state === "loading") return <div className="h-40 animate-pulse rounded-lg bg-gray-100" />;
  if (state !== "ready" || !study) {
    return (
      <div className="space-y-4">
        {back}
        {state === "sign-in" ? (
          <div className="rounded-lg border border-gray-200 p-6">
            <p className="text-gray-600">Sign in to read this study.</p>
            <Link href="/sign-in" className="mt-3 inline-block rounded-md bg-gray-900 px-4 py-2 text-sm font-medium text-white">Sign in</Link>
          </div>
        ) : (
          <p className="text-gray-600">{state === "missing" ? "This study isn't available." : "Failed to load this study."}</p>
        )}
        <Disclaimer />
      </div>
    );
  }

  const linkClass = "inline-flex items-center justify-center rounded-md px-4 py-2 text-sm font-medium";
  return (
    <article className="space-y-6">
      {back}
      <header className="space-y-3">
        <div className="flex flex-wrap items-center gap-2 text-sm text-gray-500">
          <StudyTypeBadge type={study.study_type} />
          <span>{[study.journal, study.published_on.slice(0, 4)].filter(Boolean).join(" · ")}</span>
        </div>
        <h1 className="text-2xl font-semibold leading-snug text-gray-900">{study.takeaway}</h1>
        <p className="text-base text-gray-600">{study.title}</p>
        {study.authors.length > 0 && <p className="text-xs text-gray-500">{study.authors.length > 3 ? `${study.authors.slice(0, 3).join(", ")} et al.` : study.authors.join(", ")}</p>}
        <Disclaimer />
      </header>

      <section aria-labelledby="glance" className="rounded-lg bg-gray-50 p-4">
        <h2 id="glance" className="mb-3 text-sm font-semibold uppercase tracking-wide text-gray-500">At a glance</h2>
        <dl className="grid gap-3 sm:grid-cols-2">
          {studyGlance(study).map((fact) => (
            <div key={fact.label}>
              <dt className="text-xs text-gray-500">{fact.label}</dt>
              <dd className="text-sm text-gray-900">{fact.value}</dd>
            </div>
          ))}
        </dl>
      </section>

      <section aria-labelledby="details" className="space-y-2 text-gray-800">
        <h2 id="details" className="text-lg font-semibold">What they did and found</h2>
        <Markdown text={study.details} />
      </section>

      {study.limitations && (
        <section aria-labelledby="limitations" className="rounded-lg border border-amber-200 bg-amber-50 p-4 text-amber-900">
          <h2 id="limitations" className="font-semibold">Limitations</h2>
          <p className="mt-1 whitespace-pre-line text-sm">{study.limitations}</p>
        </section>
      )}

      {study.tags.length > 0 && (
        <ul aria-label="Topics" className="flex flex-wrap gap-2">
          {study.tags.map((tag) => <li key={tag} className="rounded-full bg-gray-100 px-3 py-1 text-xs text-gray-700">{tagLabel(tag)}</li>)}
        </ul>
      )}

      <div className="flex flex-col gap-3 sm:flex-row">
        <a href={study.article_url} target="_blank" rel="noopener noreferrer" className={`${linkClass} bg-gray-900 text-white`}>Read the paper ↗</a>
        {study.open_access_url && (
          <a href={study.open_access_url} target="_blank" rel="noopener noreferrer" className={`${linkClass} border border-gray-300 text-gray-800`}>Read free version ↗</a>
        )}
      </div>

      <EvidenceLegend />
    </article>
  );
}
