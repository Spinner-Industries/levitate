import { api } from "@/lib/api";
import { notFound } from "next/navigation";
import type { Metadata } from "next";

type Props = { params: Promise<{ slug: string; revisionId: string }> };

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const { slug, revisionId } = await params;
  try {
    const { movement } = await api.getMovementBySlug(slug);
    const revision = await api.getRevision(movement.id, revisionId);
    return { title: `${movement.name} v${revision.version} — Levitate` };
  } catch {
    return { title: "Revision Snapshot — Levitate" };
  }
}

function formatDate(iso: string): string {
  return new Date(iso).toLocaleString("en-US", {
    year: "numeric",
    month: "short",
    day: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });
}

export default async function RevisionSnapshotPage({ params }: Props) {
  const { slug, revisionId } = await params;

  let movementData;
  try {
    movementData = await api.getMovementBySlug(slug);
  } catch {
    notFound();
  }

  const { movement } = movementData;

  let revision;
  try {
    revision = await api.getRevision(movement.id, revisionId);
  } catch {
    notFound();
  }

  const instructions: string[] = Array.isArray(revision.instructions)
    ? (revision.instructions as string[])
    : [];

  return (
    <article className="space-y-8">
      {/* ── Header ─────────────────────────────────────────────── */}
      <header className="space-y-1">
        <a
          href={`/exercises/${slug}/history`}
          className="text-sm text-gray-500 hover:text-gray-700"
        >
          ← Revision history
        </a>
        <h1 className="mt-2 text-3xl font-bold">
          {movement.name}
          <span className="ml-3 text-xl font-normal text-gray-400">
            v{revision.version}
          </span>
        </h1>

        <dl className="mt-3 flex flex-wrap gap-x-8 gap-y-1 text-sm text-gray-600">
          <div>
            <dt className="inline font-medium text-gray-500">Contributor: </dt>
            <dd className="inline">
              {revision.submitter_name ?? (
                <span className="italic text-gray-400">Unknown</span>
              )}
            </dd>
          </div>
          <div>
            <dt className="inline font-medium text-gray-500">Approved: </dt>
            <dd className="inline">{formatDate(revision.approved_at)}</dd>
          </div>
        </dl>

        {revision.change_summary && (
          <div className="mt-3 rounded-md border border-gray-200 bg-gray-50 px-4 py-3 text-sm text-gray-700">
            <span className="font-medium text-gray-500">Change summary: </span>
            {revision.change_summary}
          </div>
        )}

        <div className="mt-2 inline-block rounded-full bg-green-50 px-3 py-1 text-xs font-medium text-green-700">
          Read-only snapshot
        </div>
      </header>

      {/* ── Description ────────────────────────────────────────── */}
      {revision.description && (
        <section>
          <h2 className="mb-2 text-sm font-semibold uppercase tracking-wide text-gray-500">
            Description
          </h2>
          <p className="text-gray-700">{revision.description}</p>
        </section>
      )}

      {/* ── Instructions ───────────────────────────────────────── */}
      {instructions.length > 0 && (
        <section>
          <h2 className="mb-3 text-sm font-semibold uppercase tracking-wide text-gray-500">
            Instructions
          </h2>
          <ol className="list-decimal space-y-2 pl-5">
            {instructions.map((step, i) => (
              <li key={i} className="text-gray-700">
                {step}
              </li>
            ))}
          </ol>
        </section>
      )}

      {/* ── Common mistakes ────────────────────────────────────── */}
      {revision.common_mistakes && (
        <section>
          <h2 className="mb-2 text-sm font-semibold uppercase tracking-wide text-gray-500">
            Common Mistakes
          </h2>
          <p className="text-gray-700">{revision.common_mistakes}</p>
        </section>
      )}

      {/* ── Coaching cues ──────────────────────────────────────── */}
      {revision.cues && (
        <section>
          <h2 className="mb-2 text-sm font-semibold uppercase tracking-wide text-gray-500">
            Coaching Cues
          </h2>
          <p className="text-gray-700">{revision.cues}</p>
        </section>
      )}

      {/* ── Footer nav ─────────────────────────────────────────── */}
      <div className="border-t border-gray-200 pt-6 flex gap-4 text-sm">
        <a
          href={`/exercises/${slug}/history`}
          className="text-gray-500 hover:text-gray-700"
        >
          ← All revisions
        </a>
        <a
          href={`/exercises/${slug}`}
          className="text-blue-600 hover:underline"
        >
          View current exercise →
        </a>
      </div>
    </article>
  );
}
