import { api, ApprovedRevision } from "@/lib/api";
import { notFound } from "next/navigation";
import type { Metadata } from "next";

type Props = { params: Promise<{ slug: string }> };

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const { slug } = await params;
  try {
    const { movement } = await api.getMovementBySlug(slug);
    return { title: `${movement.name} — Revision History — Levitate` };
  } catch {
    return { title: "Revision History — Levitate" };
  }
}

function formatDate(iso: string): string {
  return new Date(iso).toLocaleDateString("en-US", {
    year: "numeric",
    month: "short",
    day: "numeric",
  });
}

export default async function ExerciseHistoryPage({ params }: Props) {
  const { slug } = await params;

  let movementData;
  try {
    movementData = await api.getMovementBySlug(slug);
  } catch {
    notFound();
  }

  const { movement } = movementData;

  let revisions: ApprovedRevision[] = [];
  try {
    revisions = await api.listApprovedRevisions(movement.id);
  } catch {
    // Non-fatal: show empty state if revisions can't be loaded
  }

  return (
    <div className="space-y-6">
      {/* ── Header ─────────────────────────────────────────────── */}
      <div>
        <a
          href={`/exercises/${slug}`}
          className="text-sm text-gray-500 hover:text-gray-700"
        >
          ← Back to {movement.name}
        </a>
        <h1 className="mt-2 text-3xl font-bold">Revision History</h1>
        <p className="mt-1 text-sm text-gray-500">
          All approved edits to{" "}
          <span className="font-medium text-gray-700">{movement.name}</span>,
          newest first.
        </p>
      </div>

      {/* ── Revision list ──────────────────────────────────────── */}
      {revisions.length === 0 ? (
        <div className="rounded-lg border border-gray-200 p-12 text-center">
          <p className="text-lg font-medium text-gray-700">No revisions yet</p>
          <p className="mt-1 text-sm text-gray-500">
            This exercise has not had any approved edits.
          </p>
        </div>
      ) : (
        <div className="overflow-hidden rounded-lg border border-gray-200">
          <table className="w-full text-sm">
            <thead className="border-b border-gray-200 bg-gray-50">
              <tr>
                <th className="px-4 py-3 text-left font-medium text-gray-600">
                  Version
                </th>
                <th className="px-4 py-3 text-left font-medium text-gray-600">
                  Contributor
                </th>
                <th className="px-4 py-3 text-left font-medium text-gray-600">
                  Change Summary
                </th>
                <th className="px-4 py-3 text-left font-medium text-gray-600">
                  Date
                </th>
                <th className="px-4 py-3" />
              </tr>
            </thead>
            <tbody className="divide-y divide-gray-100">
              {revisions.map((rev) => (
                <tr key={rev.id} className="hover:bg-gray-50">
                  <td className="px-4 py-3 font-medium text-gray-900">
                    v{rev.version}
                  </td>
                  <td className="px-4 py-3 text-gray-600">
                    {rev.submitter_name ?? (
                      <span className="italic text-gray-400">Unknown</span>
                    )}
                  </td>
                  <td className="max-w-xs px-4 py-3 text-gray-600">
                    <span className="line-clamp-2">
                      {rev.change_summary ?? (
                        <span className="italic text-gray-400">No summary</span>
                      )}
                    </span>
                  </td>
                  <td className="whitespace-nowrap px-4 py-3 text-gray-500">
                    {formatDate(rev.approved_at)}
                  </td>
                  <td className="px-4 py-3 text-right">
                    <a
                      href={`/exercises/${slug}/history/${rev.id}`}
                      className="rounded-md bg-gray-900 px-3 py-1.5 text-xs font-medium text-white hover:bg-gray-700"
                    >
                      View →
                    </a>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}
