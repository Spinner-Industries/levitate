import { api } from "@/lib/api";
import { notFound } from "next/navigation";
import type { Metadata } from "next";
import type { ContributorRevision } from "@/lib/api";
import { reputationStats } from "@/lib/contributor-reputation.mjs";

type Props = { params: Promise<{ userId: string }> };

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const { userId } = await params;
  return { title: `Contributor ${userId} — Levitate` };
}

// The endpoint returns approved revisions only (#3388).
function statusBadge(status: ContributorRevision["status"]) {
  return (
    <span className="inline-block rounded-full px-2 py-0.5 text-xs font-medium capitalize bg-green-100 text-green-700">
      {status}
    </span>
  );
}

export default async function ContributorProfilePage({ params }: Props) {
  const { userId } = await params;

  let reputation;
  try {
    reputation = await api.getReputation(userId);
  } catch {
    notFound();
  }

  let revisions: ContributorRevision[] = [];
  try {
    revisions = await api.getContributorRevisions(userId);
  } catch {
    // Non-fatal — show empty history if revisions endpoint fails.
  }

  const stats = reputationStats(reputation);

  return (
    <article className="space-y-8">
      <header className="space-y-1">
        <h1 className="text-3xl font-bold">Contributor Profile</h1>
        <p className="text-sm text-gray-500 font-mono break-all">{userId}</p>
      </header>

      {/* Reputation stats */}
      <section className="grid gap-4 sm:grid-cols-3">
        <div className="rounded-lg border border-gray-200 p-4 text-center">
          <p className={`text-3xl font-bold ${stats.scoreColor}`}>
            {stats.score}
          </p>
          <p className="mt-1 text-sm text-gray-500">Reputation Score</p>
        </div>
        <div className="rounded-lg border border-gray-200 p-4 text-center">
          <p className="text-3xl font-bold text-green-600">
            {stats.acceptedEdits}
          </p>
          <p className="mt-1 text-sm text-gray-500">Accepted Edits</p>
        </div>
        <div className="rounded-lg border border-gray-200 p-4 text-center">
          <p className="text-3xl font-bold text-red-600">
            {stats.rejectedEdits}
          </p>
          <p className="mt-1 text-sm text-gray-500">Rejected Edits</p>
        </div>
      </section>

      {/* Edit history */}
      <section>
        <h2 className="text-xl font-semibold mb-4">Edit History</h2>

        {revisions.length === 0 ? (
          <p className="text-sm text-gray-500">No approved edits yet.</p>
        ) : (
          <ul className="space-y-3">
            {revisions.map((rev) => (
              <li
                key={rev.id}
                className="rounded-lg border border-gray-200 p-4 space-y-1"
              >
                <div className="flex items-center justify-between gap-3 flex-wrap">
                  <div className="font-medium">
                    {rev.movement_slug ? (
                      <a
                        href={`/exercises/${rev.movement_slug}`}
                        className="text-blue-600 hover:underline"
                      >
                        {rev.movement_name}
                      </a>
                    ) : (
                      <span>{rev.movement_name}</span>
                    )}
                    <span className="ml-2 text-sm text-gray-400 font-normal">
                      v{rev.version}
                    </span>
                  </div>
                  {statusBadge(rev.status)}
                </div>

                {rev.change_summary && (
                  <p className="text-sm text-gray-600">{rev.change_summary}</p>
                )}

                <p className="text-xs text-gray-400">
                  {new Date(rev.created_at).toLocaleDateString("en-US", {
                    year: "numeric",
                    month: "short",
                    day: "numeric",
                  })}
                </p>
              </li>
            ))}
          </ul>
        )}
      </section>
    </article>
  );
}
