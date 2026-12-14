"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import ScienceTabs from "@/app/admin/science/science-tabs";
import { api, SciencePaper } from "@/lib/api";
import { draftRequest, FEED_QUERIES, feedLoadError } from "@/lib/science.mjs";

const controlClass = "h-10 rounded-md border border-gray-300 bg-white px-3 text-sm text-gray-700 outline-none focus:border-blue-500 focus:ring-2 focus:ring-blue-100";

const paperKey = (paper: SciencePaper) => paper.pmid ?? paper.doi ?? paper.title;

export default function AdminSciencePage() {
  const [query, setQuery] = useState("");
  const [papers, setPapers] = useState<SciencePaper[]>([]);
  const [cursor, setCursor] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [signIn, setSignIn] = useState(false);
  const [pasted, setPasted] = useState("");
  // The paper (or "pasted") being queued for drafting.
  const [drafting, setDrafting] = useState<string | null>(null);
  const [draftError, setDraftError] = useState("");

  useEffect(() => {
    setLoading(true);
    setError("");
    setSignIn(false);
    api.scienceFeed(query)
      .then((page) => { setPapers(page.papers); setCursor(page.next_cursor); })
      .catch((reason) => { const failure = feedLoadError(reason); setError(failure.message); setSignIn(failure.signIn); })
      .finally(() => setLoading(false));
  }, [query]);

  async function loadMore() {
    if (!cursor) return;
    setLoading(true);
    try {
      const page = await api.scienceFeed(query, cursor);
      setPapers((current) => [...current, ...page.papers]);
      setCursor(page.next_cursor);
    } catch (reason) {
      const failure = feedLoadError(reason);
      setError(failure.message);
      setSignIn(failure.signIn);
    } finally {
      setLoading(false);
    }
  }

  async function draft(source: string | SciencePaper, key: string) {
    const body = draftRequest(source);
    if (!body) return;
    setDrafting(key);
    setDraftError("");
    try {
      const result = await api.draftStudy(body);
      const id = result.status === "created" ? result.study.id : result.studyId;
      if (id) window.location.href = `/admin/science/${id}`;
      else setDraftError("That paper is already a study.");
    } catch (reason) {
      setDraftError(reason instanceof Error ? reason.message : "Queueing the draft failed.");
    } finally {
      setDrafting(null);
    }
  }

  return <div className="space-y-5">
    <ScienceTabs />
    <div className="flex flex-wrap items-end gap-3 rounded-lg border border-gray-200 bg-gray-50 p-3">
      <label className="text-sm text-gray-600">Topic<br />
        <select value={query} onChange={(event) => setQuery(event.target.value)} aria-label="Feed query" className={controlClass}>
          {FEED_QUERIES.map((option) => <option key={option.label} value={option.value}>{option.label}</option>)}
        </select>
      </label>
      <form className="flex flex-1 flex-wrap items-end gap-2" onSubmit={(event) => { event.preventDefault(); void draft(pasted, "pasted"); }}>
        <label className="min-w-60 flex-1 text-sm text-gray-600">Paste DOI / PMID<br />
          <input value={pasted} onChange={(event) => setPasted(event.target.value)} placeholder="10.1519/JSC.0000000000004900 or 39400002" aria-label="DOI or PMID" className={`${controlClass} w-full`} />
        </label>
        <button type="submit" disabled={!pasted.trim() || drafting !== null} className="h-10 rounded bg-blue-700 px-3 text-sm font-medium text-white hover:bg-blue-800 disabled:opacity-50">{drafting === "pasted" ? "Queueing…" : "Draft with AI"}</button>
      </form>
    </div>
    {drafting && <p role="status" className="text-sm text-gray-600">Fetching the paper and queueing it for Claude to draft.</p>}
    {draftError && <p role="alert" className="text-sm text-red-600">{draftError}</p>}
    {error ? <div className="space-y-3"><p role="alert" className="text-red-600">{error}</p>{signIn && <Link href="/sign-in" className="inline-block rounded-md bg-gray-900 px-4 py-2 text-sm font-medium text-white">Sign in</Link>}</div> : <>
      <ul className="divide-y rounded-lg border">
        {papers.map((paper) => {
          const key = paperKey(paper);
          return <li key={key} className="flex flex-wrap items-start gap-3 px-4 py-3">
            <div className="min-w-0 flex-1">
              <a href={paper.article_url} target="_blank" rel="noreferrer" className="font-medium text-blue-700 hover:underline">{paper.title}</a>
              <p className="mt-1 text-sm text-gray-500">{[paper.journal, paper.published_on, ...paper.publication_types].filter(Boolean).join(" · ")}</p>
              <p className="mt-1 flex flex-wrap gap-2 text-xs">
                {paper.pmid && <span className="font-mono text-gray-400">PMID {paper.pmid}</span>}
                {paper.doi && <span className="font-mono text-gray-400">{paper.doi}</span>}
                {paper.open_access && <a href={paper.open_access_url ?? paper.article_url} target="_blank" rel="noreferrer" className="rounded bg-green-100 px-1.5 font-medium text-green-800">Open access</a>}
              </p>
            </div>
            {paper.already_imported
              ? <button type="button" disabled={drafting !== null} onClick={() => void draft(paper, key)} className="h-9 rounded border px-3 text-sm text-gray-700 disabled:opacity-50"><span className="mr-2 rounded bg-gray-100 px-1.5 text-xs">Already imported</span>Open study</button>
              : <button type="button" disabled={drafting !== null} onClick={() => void draft(paper, key)} className="h-9 rounded bg-blue-700 px-3 text-sm font-medium text-white hover:bg-blue-800 disabled:opacity-50">{drafting === key ? "Queueing…" : "Draft with AI"}</button>}
          </li>;
        })}
        {!loading && !papers.length && <li className="p-10 text-center text-gray-500">No recent papers for this topic.</li>}
      </ul>
      {loading ? <div className="h-20 animate-pulse rounded-lg bg-gray-100" /> : cursor && <button type="button" onClick={() => void loadMore()} className="h-9 rounded border px-3 text-sm">Load more</button>}
    </>}
  </div>;
}
