"use client";

import { use, useEffect, useState } from "react";
import Link from "next/link";
import { InlineConfirm, useInlineConfirm } from "@/app/admin/inline-confirm";
import StudyPreview from "@/app/admin/science/study-preview";
import { api, Study } from "@/lib/api";
import { draftPending, formChanged, publishProblems, STUDY_TYPES, studyForm, studyInput, waitForDraft } from "@/lib/science.mjs";

type StudyForm = ReturnType<typeof studyForm>;

const inputClass = "mt-1 w-full rounded-md border border-gray-300 bg-white px-3 py-2 text-sm text-gray-800 outline-none focus:border-blue-500 focus:ring-2 focus:ring-blue-100";
const STATUS_BADGE: Record<Study["status"], string> = {
  draft: "bg-amber-100 text-amber-800",
  published: "bg-green-100 text-green-800",
  archived: "bg-gray-100 text-gray-700",
};

function Field({ label, hint, children }: { label: string; hint?: string; children: React.ReactNode }) {
  return <label className="block text-sm font-medium text-gray-700">{label}{hint && <span className="ml-2 font-normal text-gray-400">{hint}</span>}{children}</label>;
}

export default function AdminStudyPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = use(params);
  const [study, setStudy] = useState<Study | null>(null);
  const [form, setForm] = useState<StudyForm | null>(null);
  const [taxonomy, setTaxonomy] = useState<string[]>([]);
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");
  const [busy, setBusy] = useState<"" | "save" | "publish" | "archive" | "redraft">("");
  const confirmAction = useInlineConfirm();

  useEffect(() => {
    api.getAdminStudy(id)
      .then((loaded) => { setStudy(loaded); setForm(studyForm(loaded)); })
      .catch((reason) => setError(reason instanceof Error ? reason.message : "Failed to load study."));
    api.studyTags().then(setTaxonomy).catch(() => setTaxonomy([]));
  }, [id]);

  // While Claude drafts the study (ADR 046), reload it until the draft lands
  // or fails; the fields stay locked until then.
  const pending = study !== null && draftPending(study);
  useEffect(() => {
    if (!pending) return;
    let cancelled = false;
    waitForDraft(() => api.getAdminStudy(id), { cancelled: () => cancelled, onPoll: setStudy })
      .then((done) => {
        if (!done) return;
        setStudy(done);
        setForm(studyForm(done));
        if (done.draft_state !== "failed") setMessage("Drafted. Review the summary before publishing.");
      })
      .catch((reason) => {
        if (!cancelled) setError(`${reason instanceof Error ? reason.message : "Failed to check the draft."} Reload to check again.`);
      });
    return () => { cancelled = true; };
  }, [id, pending]);

  function loaded(updated: Study, note: string) {
    setStudy(updated);
    setForm(studyForm(updated));
    setMessage(note);
  }

  async function run(kind: typeof busy, action: () => Promise<void>) {
    setBusy(kind);
    setError("");
    setMessage("");
    try {
      await action();
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "Something went wrong.");
    } finally {
      setBusy("");
    }
  }

  const save = () => run("save", async () => { loaded(await api.updateStudy(id, studyInput(form!)), "Saved."); });
  // Publishing acts on the saved study, so unsaved edits are saved first.
  const publish = () => run("publish", async () => {
    if (formChanged(form!, study!)) await api.updateStudy(id, studyInput(form!));
    loaded(await api.publishStudy(id), "Published. Users can see this study now.");
  });
  const archive = () => run("archive", async () => { loaded(await api.archiveStudy(id), "Unpublished. Users no longer see this study."); });
  const redraft = () => run("redraft", async () => { loaded(await api.redraftStudy(id), "Queued. Claude usually drafts it within 10 minutes; this page updates by itself."); });

  if (error && !study) return <p className="text-red-600">{error}</p>;
  if (!study || !form) return <div className="h-40 animate-pulse rounded-lg bg-gray-100" />;

  const set = <K extends keyof StudyForm>(key: K, value: StudyForm[K]) => setForm({ ...form, [key]: value });
  const toggleTag = (tag: string) => set("tags", form.tags.includes(tag) ? form.tags.filter((t) => t !== tag) : [...form.tags, tag].sort());
  const problems = publishProblems(form);
  const dirty = formChanged(form, study);
  const published = study.status === "published";
  const failed = study.draft_state === "failed";
  const askRedraft = (label: string) => confirmAction.ask(`Have Claude draft this paper again? The study type, population, sample size, duration, takeaway, details, limitations and tags are replaced${dirty ? ", and your unsaved edits are lost" : ""}.`, label, () => void redraft());

  return <div className="space-y-6">
    <Link href="/admin/science/studies" className="text-sm text-blue-700 hover:underline">← Studies</Link>
    <div className="flex flex-wrap items-start gap-3">
      <div className="min-w-0 flex-1">
        <h1 className="text-2xl font-bold">{study.title}</h1>
        <p className="mt-1 flex flex-wrap gap-3 text-sm">
          <a href={study.article_url} target="_blank" rel="noreferrer" className="text-blue-700 hover:underline">Original paper ↗</a>
          {study.open_access_url && <a href={study.open_access_url} target="_blank" rel="noreferrer" className="text-blue-700 hover:underline">Free full text ↗</a>}
          {study.pmid && <span className="font-mono text-gray-400">PMID {study.pmid}</span>}
          {study.doi && <span className="font-mono text-gray-400">{study.doi}</span>}
        </p>
      </div>
      <span className={`rounded px-2 py-1 text-xs font-medium ${STATUS_BADGE[study.status]}`}>{study.status}</span>
    </div>

    {pending && <p role="note" aria-live="polite" className="rounded border border-blue-200 bg-blue-50 p-3 text-sm text-blue-900">
      <span className="font-semibold">Drafting…</span> {study.draft_state === "queued" ? "Queued for Claude, which usually picks it up within 10 minutes." : "Claude is drafting the summary now."} This page updates by itself, and the fields unlock when the draft is in.
    </p>}

    {failed && <div role="note" className="flex flex-wrap items-center gap-3 rounded border border-red-200 bg-red-50 p-3 text-sm text-red-900">
      <p className="min-w-0 flex-1"><span className="font-semibold">Drafting failed:</span> {study.draft_error || "no reason given."} Retry, or write the summary yourself below.</p>
      <button type="button" disabled={busy !== ""} onClick={() => askRedraft("Retry")} className="h-9 rounded border border-red-700 bg-white px-3 text-sm font-medium text-red-700 disabled:opacity-50">{busy === "redraft" ? "Queueing…" : "Retry"}</button>
    </div>}

    {study.ai_drafted && !published && !pending && <p role="note" className="rounded border border-amber-200 bg-amber-50 p-3 text-sm text-amber-900">
      <span className="font-semibold">AI drafted, needs review.</span> Check every field against the original paper, especially numbers, who was studied and any causal wording, before publishing.
    </p>}

    <div className="flex flex-wrap items-start gap-2">
      <button type="button" disabled={!dirty || pending || busy !== ""} onClick={() => void save()} className="h-9 rounded border px-3 text-sm font-medium disabled:opacity-50">{busy === "save" ? "Saving…" : "Save"}</button>
      {!published && <button type="button" disabled={problems.length > 0 || pending || busy !== ""} onClick={() => void publish()} className="h-9 rounded bg-blue-700 px-3 text-sm font-medium text-white hover:bg-blue-800 disabled:opacity-50">{busy === "publish" ? "Publishing…" : dirty ? "Save and publish" : "Publish"}</button>}
      {study.status !== "archived" && <button type="button" disabled={busy !== ""} onClick={() => confirmAction.ask(published ? "Unpublish this study? Users will stop seeing it; you can publish it again later." : "Archive this draft? It stays in Studies under archived.", published ? "Unpublish" : "Archive", () => void archive())} className="h-9 rounded border border-red-700 px-3 text-sm text-red-700 disabled:opacity-50">{busy === "archive" ? "Working…" : published ? "Unpublish" : "Archive"}</button>}
      {study.status === "draft" && !pending && !failed && <button type="button" disabled={busy !== ""} onClick={() => askRedraft("Redraft")} className="h-9 rounded border px-3 text-sm disabled:opacity-50">{busy === "redraft" ? "Queueing…" : "Redraft with AI"}</button>}
      {!published && !pending && problems.length > 0 && <ul aria-label="Why publish is disabled" className="basis-full list-inside list-disc text-sm text-amber-800">{problems.map((problem) => <li key={problem}>{problem}</li>)}</ul>}
      <InlineConfirm state={confirmAction} />
    </div>
    {message && <p role="status" className="text-sm text-gray-700">{message}</p>}
    {error && <p role="alert" className="text-sm text-red-600">{error}</p>}

    <div className="grid gap-8 lg:grid-cols-[minmax(0,1fr)_24rem]">
      <form onSubmit={(event) => { event.preventDefault(); if (!pending) void save(); }}>
        <fieldset disabled={pending} aria-label={pending ? "Summary fields, locked while drafting" : undefined} className="space-y-4 disabled:opacity-60">
        <Field label="Takeaway" hint="One plain sentence for a beginner"><textarea rows={2} value={form.takeaway} onChange={(event) => set("takeaway", event.target.value)} className={inputClass} /></Field>
        <Field label="Details" hint="For an experienced lifter; Markdown"><textarea rows={10} value={form.details} onChange={(event) => set("details", event.target.value)} className={inputClass} /></Field>
        <Field label="Limitations"><textarea rows={4} value={form.limitations} onChange={(event) => set("limitations", event.target.value)} className={inputClass} /></Field>
        <div className="grid gap-4 sm:grid-cols-2">
          <Field label="Study type"><select value={form.study_type} onChange={(event) => set("study_type", event.target.value)} className={inputClass}><option value="">Choose…</option>{STUDY_TYPES.map((type) => <option key={type.value} value={type.value}>{type.label}</option>)}</select></Field>
          <Field label="Population" hint="Who was studied"><input value={form.population} onChange={(event) => set("population", event.target.value)} className={inputClass} /></Field>
          <Field label="Sample size"><input type="number" min={1} value={form.sample_size} onChange={(event) => set("sample_size", event.target.value)} className={inputClass} /></Field>
          <Field label="Duration (weeks)"><input type="number" min={0} step="any" value={form.duration_weeks} onChange={(event) => set("duration_weeks", event.target.value)} className={inputClass} /></Field>
        </div>
        <fieldset>
          <legend className="text-sm font-medium text-gray-700">Tags</legend>
          <div className="mt-2 grid grid-cols-2 gap-1 sm:grid-cols-3">
            {taxonomy.map((tag) => <label key={tag} className="flex items-center gap-2 text-sm text-gray-700"><input type="checkbox" checked={form.tags.includes(tag)} onChange={() => toggleTag(tag)} />{tag.replaceAll("_", " ")}</label>)}
          </div>
        </fieldset>
        <details className="rounded-lg border p-3">
          <summary className="cursor-pointer text-sm font-medium text-gray-700">Paper details</summary>
          <div className="mt-3 grid gap-4 sm:grid-cols-2">
            <div className="sm:col-span-2"><Field label="Title"><input value={form.title} onChange={(event) => set("title", event.target.value)} className={inputClass} /></Field></div>
            <Field label="Journal"><input value={form.journal} onChange={(event) => set("journal", event.target.value)} className={inputClass} /></Field>
            <Field label="Published on"><input type="date" value={form.published_on} onChange={(event) => set("published_on", event.target.value)} className={inputClass} /></Field>
            <Field label="DOI"><input value={form.doi} onChange={(event) => set("doi", event.target.value)} className={inputClass} /></Field>
            <Field label="PMID"><input value={form.pmid} onChange={(event) => set("pmid", event.target.value)} className={inputClass} /></Field>
            <Field label="Article URL"><input type="url" value={form.article_url} onChange={(event) => set("article_url", event.target.value)} className={inputClass} /></Field>
            <Field label="Open-access URL"><input type="url" value={form.open_access_url} onChange={(event) => set("open_access_url", event.target.value)} className={inputClass} /></Field>
            <div className="sm:col-span-2"><Field label="Authors" hint="One per line"><textarea rows={3} value={form.authors} onChange={(event) => set("authors", event.target.value)} className={inputClass} /></Field></div>
          </div>
        </details>
        </fieldset>
      </form>
      <div className="lg:sticky lg:top-6 lg:self-start"><StudyPreview study={form} /></div>
    </div>
  </div>;
}
