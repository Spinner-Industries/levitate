"use client";

import { useEffect, useState } from "react";
import { usePathname } from "next/navigation";
import { api } from "@/lib/api";
import { pendingCounts, SUGGESTIONS_HREF } from "@/lib/catalog-suggestions.mjs";
import { CATALOG_DATA_LINKS, submissionCounts } from "@/lib/reference-lists.mjs";
import { EXERCISE_FLAGS_HREF, flaggedExerciseCount } from "@/lib/exercise-flags.mjs";
import { POSES_HREF } from "@/lib/pose-queue.mjs";

type EntityType = keyof typeof SUGGESTIONS_HREF;
type NavLink = { href: string; label: string; suggestions?: EntityType; moreSuggestions?: { suggestions: EntityType; label: string }[]; flags?: boolean; poses?: boolean };
type SubmissionKind = "band_types" | "machine_types" | "gyms";

const NAV_LINKS: NavLink[] = [
  { href: "/admin/media", label: "Media" },
  { href: POSES_HREF, label: "Poses", poses: true },
  { href: "/admin/review", label: "Movements", suggestions: "movement" },
  // Family relinks onto movement patterns (ADR 041) and alias suggestions
  // (ADR 068) are their own queue.
  { href: "/admin/exercises", label: "Exercises", suggestions: "exercise", moreSuggestions: [{ suggestions: "family", label: "Family suggestions" }], flags: true },
  { href: "/admin/workouts", label: "Workouts", suggestions: "workout" },
  { href: "/admin/progressions", label: "Progressions" },
  { href: "/admin/science", label: "Science" },
  { href: "/admin/archive", label: "Archive" },
  { href: "/admin/users", label: "Users" },
  { href: "/admin/bug-reports", label: "Bug reports" },
];

function linkClass(active: boolean) {
  return `flex items-center rounded-md px-3 py-2 text-sm ${active ? "bg-gray-100 font-medium text-gray-900" : "text-gray-600 hover:bg-gray-100 hover:text-gray-900"}`;
}

export default function AdminNav() {
  const pathname = usePathname();
  const [counts, setCounts] = useState<Record<EntityType, number> | null>(null);
  const [submissions, setSubmissions] = useState<Record<SubmissionKind, number> | null>(null);
  const [flaggedExercises, setFlaggedExercises] = useState(0);
  const [generatedPoseCount, setGeneratedPoseCount] = useState(0);

  useEffect(() => {
    api.listCatalogSuggestions({ status: "pending" }).then((rows) => setCounts(pendingCounts(rows))).catch(() => setCounts(null));
		const loadSubmissions = () => api.listCatalogSubmissions().then((value) => setSubmissions(submissionCounts(value))).catch(() => setSubmissions(null));
		void loadSubmissions();
		const loadFlags = () => api.listExerciseFlags().then((rows) => setFlaggedExercises(flaggedExerciseCount(rows))).catch(() => setFlaggedExercises(0));
		void loadFlags();
		api.listAdminPoses(new URLSearchParams({ status: "generated", limit: "1" }).toString()).then((page) => setGeneratedPoseCount(page.total)).catch(() => setGeneratedPoseCount(0));
		window.addEventListener("catalog-submissions-changed", loadSubmissions);
		window.addEventListener("exercise-flags-changed", loadFlags);
		return () => {
			window.removeEventListener("catalog-submissions-changed", loadSubmissions);
			window.removeEventListener("exercise-flags-changed", loadFlags);
		};
  }, [pathname]);

  return (
    <>
    <ul className="flex flex-wrap gap-1 md:block md:space-y-1">
      {NAV_LINKS.map(({ href, label, suggestions, moreSuggestions = [], flags, poses }) => {
        const queues = [...(suggestions ? [{ suggestions, label: "Suggestions" }] : []), ...moreSuggestions];
        const onSuggestions = queues.some((queue) => pathname.startsWith(SUGGESTIONS_HREF[queue.suggestions])) || (!!flags && pathname.startsWith(EXERCISE_FLAGS_HREF));
        return (
          <li key={href}>
            <a href={href} className={linkClass(pathname.startsWith(href) && !onSuggestions)}>
              {label}
              {poses && generatedPoseCount > 0 && <span className="ml-auto rounded-full bg-blue-100 px-2 text-xs font-medium text-blue-800" title={`${generatedPoseCount} generated pose${generatedPoseCount === 1 ? "" : "s"} to review`}>{generatedPoseCount}</span>}
            </a>
            {queues.map((queue) => {
              const suggestionsHref = SUGGESTIONS_HREF[queue.suggestions];
              const count = counts ? counts[queue.suggestions] : 0;
              return (
                <a key={queue.suggestions} href={suggestionsHref} className={`${linkClass(pathname.startsWith(suggestionsHref))} md:ml-3`}>
                  {queue.label}
                  {count > 0 && <span className="ml-auto rounded-full bg-blue-100 px-2 text-xs font-medium text-blue-800">{count}</span>}
                </a>
              );
            })}
            {flags && (
              <a href={EXERCISE_FLAGS_HREF} className={`${linkClass(pathname.startsWith(EXERCISE_FLAGS_HREF))} md:ml-3`}>
                Flags
                {flaggedExercises > 0 && <span className="ml-auto rounded-full bg-red-100 px-2 text-xs font-medium text-red-800" title={`${flaggedExercises} flagged exercise${flaggedExercises === 1 ? "" : "s"}`}>{flaggedExercises}</span>}
              </a>
            )}
          </li>
        );
      })}
    </ul>
    <p className="mb-3 mt-6 text-xs font-semibold uppercase tracking-wide text-gray-500">Catalog data</p>
    <ul className="flex flex-wrap gap-1 md:block md:space-y-1">
      {(CATALOG_DATA_LINKS as Array<{ href: string; label: string; submissions?: SubmissionKind }>).map(({ href, label, submissions: kind }) => {
        const count = kind && submissions ? submissions[kind] : 0;
        return (
          <li key={href}>
            <a href={href} className={linkClass(pathname.startsWith(href))}>
              {label}
              {count > 0 && <span className="ml-auto rounded-full bg-amber-100 px-2 text-xs font-medium text-amber-800" title={`${count} pending submission${count === 1 ? "" : "s"}`}>{count}</span>}
            </a>
          </li>
        );
      })}
    </ul>
    </>
  );
}
