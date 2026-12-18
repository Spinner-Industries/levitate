"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { api, MountainProjectImport } from "@/lib/api";
import {
  importedWeekHref,
  importOutcome,
  importPath,
  importSummary,
  previewDays,
  skippedLines,
  tickFileProblem,
} from "@/lib/mountain-project.mjs";
import { signInHref } from "@/lib/sign-in-next.mjs";

type State =
  | { phase: "idle" }
  | { phase: "previewing" | "importing"; file: File }
  | { phase: "preview" | "done"; file: File; result: MountainProjectImport }
  | { phase: "error"; message: string };

function Skipped({ result }: { result: MountainProjectImport }) {
  const lines = skippedLines(result);
  if (lines.length === 0) return null;
  return (
    <div className="text-xs text-amber-900">
      <p className="font-medium">{lines.length === 1 ? "1 row skipped" : `${lines.length} rows skipped`}</p>
      <ul className="list-disc pl-5">
        {lines.map((line: string) => (
          <li key={line}>{line}</li>
        ))}
      </ul>
    </div>
  );
}

/**
 * Mountain Project has no API for a user's climbs, so this card imports the
 * tick export the user downloads: a dry run to preview what it adds, then the
 * import. It needs no connection, so it is always available.
 */
export default function MountainProjectCard() {
  const router = useRouter();
  const [state, setState] = useState<State>({ phase: "idle" });

  async function send(file: File, dryRun: boolean) {
    setState({ phase: dryRun ? "previewing" : "importing", file });
    try {
      const outcome = importOutcome(await api.importTicks(importPath(dryRun), file));
      if (outcome.kind === "signed_out") return router.replace(signInHref("/settings/integrations"));
      if (outcome.kind === "error") return setState({ phase: "error", message: outcome.message });
      setState({ phase: dryRun ? "preview" : "done", file, result: outcome.result });
    } catch {
      setState({ phase: "error", message: "The file did not reach the server. Try again in a moment." });
    }
  }

  function choose(event: React.ChangeEvent<HTMLInputElement>) {
    const file = event.target.files?.[0];
    // Cleared, so choosing the same file again (a re-import) still fires.
    event.target.value = "";
    if (!file) return;
    const problem = tickFileProblem(file);
    if (problem) return setState({ phase: "error", message: problem });
    void send(file, true);
  }

  const busy = state.phase === "previewing" || state.phase === "importing";
  const weekHref = state.phase === "done" ? importedWeekHref(state.result) : null;
  return (
    <section aria-labelledby="integration-mountain_project" className="space-y-3 rounded-lg border border-gray-200 p-4 text-sm">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 id="integration-mountain_project" className="font-semibold text-gray-900">Mountain Project</h2>
        <span className="rounded border border-gray-300 bg-gray-50 px-1.5 py-0.5 text-xs font-medium text-gray-700">Import a file</span>
      </div>
      <p className="text-gray-700">Mountain Project cannot be connected, but it lets you download your ticks. Each day of climbing becomes a climbing activity, with its routes.</p>
      <ol className="list-decimal space-y-0.5 pl-5 text-gray-700">
        <li>On mountainproject.com, open your profile.</li>
        <li>Open Ticks and choose Export CSV.</li>
        <li>Choose that file here. You will see what it adds before anything is saved.</li>
      </ol>
      <p className="text-xs text-gray-600">
        To update, import a newer export whenever you like: days and climbs already here stay as they are, with your edits, and only new ones are added.
      </p>
      <label className="block space-y-1">
        <span className="block text-xs font-medium text-gray-700">Tick export (CSV)</span>
        <input type="file" accept=".csv,text/csv" onChange={choose} disabled={busy} className="block text-sm" />
      </label>

      {state.phase === "previewing" && <p role="status">Reading {state.file.name}…</p>}
      {state.phase === "importing" && <p role="status">Importing {state.file.name}…</p>}
      {state.phase === "error" && <p role="alert" className="text-red-700">{state.message}</p>}

      {state.phase === "preview" && (
        <div className="space-y-2 rounded-md border border-gray-200 bg-gray-50 p-3" role="region" aria-label="Import preview">
          <p className="font-medium" data-import-summary>{importSummary(state.result)}</p>
          {state.result.days.length > 0 && (
            <ul className="max-h-80 space-y-1 overflow-y-auto">
              {previewDays(state.result).map((day: { key: string; title: string; note: string; routes: string[] }) => (
                <li key={day.key}>
                  <span className="font-medium">{day.title}</span> <span className="text-xs text-gray-600">({day.note})</span>
                  <span className="block text-xs text-gray-700">{day.routes.join(", ")}</span>
                </li>
              ))}
            </ul>
          )}
          <Skipped result={state.result} />
          <div className="flex flex-wrap gap-2">
            <button type="button" onClick={() => void send(state.file, false)} className="rounded-md bg-gray-900 px-3 py-1.5 font-medium text-white hover:bg-gray-700">
              Import
            </button>
            <button type="button" onClick={() => setState({ phase: "idle" })} className="rounded-md border border-gray-300 px-3 py-1.5 hover:bg-gray-50">
              Cancel
            </button>
          </div>
        </div>
      )}

      {state.phase === "done" && (
        <div className="space-y-2 rounded-md border border-green-300 bg-green-50 p-3 text-green-900" role="region" aria-label="Import result">
          <p className="font-medium" data-import-summary>{importSummary(state.result)}</p>
          <Skipped result={state.result} />
          {weekHref && (
            <Link href={weekHref} className="font-medium underline">
              See your climbing days on the week planner
            </Link>
          )}
        </div>
      )}
    </section>
  );
}
