import { api } from "@/lib/api";
import { getSessionToken } from "@/lib/auth";
import { notFound } from "next/navigation";
import type { Metadata } from "next";
import SourcesSection from "./SourcesSection";
import { PoseIcon } from "@/app/pose-figure";
import { MuscleDiagram } from "@/app/muscle-map";

type Props = { params: Promise<{ slug: string }> };

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const { slug } = await params;
  try {
    const { movement } = await api.getMovementBySlug(slug);
    return { title: `${movement.name} — Levitate` };
  } catch {
    return { title: "Exercise — Levitate" };
  }
}

export default async function ExercisePage({ params }: Props) {
  const { slug } = await params;

  let data;
  try {
    data = await api.getMovementBySlug(slug);
  } catch {
    notFound();
  }

  const { movement, sources, relations, voteScore } = data;
  const token = await getSessionToken();
  const signedIn = Boolean(token);
  // Adding and verifying sources is admin only (#3388).
  const isAdmin = token
    ? await api.getOwnRole(token).then((role) => role === "admin", () => false)
    : false;

  // Derive primary / secondary muscles from the muscle_links join table.
  const primaryMuscles = movement.muscle_links
    .filter((ml) => ml.is_primary)
    .map((ml) => ml.name);
  const secondaryMuscles = movement.muscle_links
    .filter((ml) => !ml.is_primary)
    .map((ml) => ml.name);

  // instructions / secondary_muscles arrive as JSON arrays.
  const instructions: string[] = Array.isArray(movement.instructions)
    ? (movement.instructions as string[])
    : [];

  return (
    <article className="space-y-8">
      {/* ── Header ─────────────────────────────────────────── */}
      <header className="space-y-2">
        <div className="flex items-start justify-between gap-4">
          <div className="flex items-center gap-4">
            {movement.pose && <PoseIcon pose={movement.pose} size={64} label={`${movement.name} figure`} className="shrink-0 text-gray-900" />}
            <h1 className="text-4xl font-bold">{movement.name}</h1>
          </div>
          <div className="flex shrink-0 gap-2">
            <a
              href={`/exercises/${movement.slug}/history`}
              className="rounded-md border border-gray-300 px-4 py-2 text-sm font-medium text-gray-700 hover:bg-gray-50"
            >
              History
            </a>
            <a
              href={`/exercises/${movement.slug}/edit`}
              className="rounded-md border border-gray-300 px-4 py-2 text-sm font-medium text-gray-700 hover:bg-gray-50"
            >
              Edit
            </a>
          </div>
        </div>
      </header>

      {/* ── Description / notes ────────────────────────────── */}
      {movement.notes && (
        <p className="text-lg text-gray-700">{movement.notes}</p>
      )}

      {/* ── Video ──────────────────────────────────────────── */}
      {movement.video_url && (
        <video
          src={movement.video_url}
          controls
          loop
          className="w-full rounded-lg"
        />
      )}

      {/* ── Instructions ───────────────────────────────────── */}
      {instructions.length > 0 && (
        <section>
          <h2 className="text-xl font-semibold mb-3">Instructions</h2>
          <ol className="list-decimal space-y-2 pl-5">
            {instructions.map((step, i) => (
              <li key={i} className="text-gray-700">
                {step}
              </li>
            ))}
          </ol>
        </section>
      )}

      {/* ── Muscles ─────────────────────────────────────────── */}
      <section className="flex flex-col gap-6 sm:flex-row sm:items-start">
        <div className="grid flex-1 gap-4">
          {primaryMuscles.length > 0 && (
            <div>
              <h3 className="text-sm font-semibold uppercase tracking-wide text-gray-500">
                Primary Muscles
              </h3>
              <p className="mt-1 capitalize">{primaryMuscles.join(", ")}</p>
            </div>
          )}

          {secondaryMuscles.length > 0 && (
            <div>
              <h3 className="text-sm font-semibold uppercase tracking-wide text-gray-500">
                Secondary Muscles
              </h3>
              <p className="mt-1 capitalize">{secondaryMuscles.join(", ")}</p>
            </div>
          )}
        </div>

        <MuscleDiagram links={movement.muscle_links} className="sm:w-1/2" />
      </section>

      {/* ── Coaching cues ──────────────────────────────────── */}
      {movement.cues && (
        <section>
          <h2 className="text-xl font-semibold mb-2">Coaching Cues</h2>
          <p className="text-gray-700">{movement.cues}</p>
        </section>
      )}

      {/* ── Common mistakes ────────────────────────────────── */}
      {movement.common_mistakes && (
        <section>
          <h2 className="text-xl font-semibold mb-2">Common Mistakes</h2>
          <p className="text-gray-700">{movement.common_mistakes}</p>
        </section>
      )}

      {/* ── Variations / relations ─────────────────────────── */}
      {relations.length > 0 && (
        <section>
          <h2 className="text-xl font-semibold mb-3">Variations</h2>
          <ul className="space-y-2">
            {relations.map((rel) => {
              const isParent = rel.parent_movement_id === movement.id;
              const relatedName = isParent
                ? rel.child_movement_name
                : rel.parent_movement_name;
              const relatedSlug = isParent
                ? rel.child_movement_slug
                : rel.parent_movement_slug;
              return (
                <li key={rel.id} className="flex items-center gap-3">
                  <span className="w-24 shrink-0 rounded bg-gray-100 px-2 py-0.5 text-center text-xs font-medium uppercase text-gray-500">
                    {rel.type}
                  </span>
                  {relatedSlug ? (
                    <a
                      href={`/exercises/${relatedSlug}`}
                      className="text-blue-600 hover:underline"
                    >
                      {relatedName}
                    </a>
                  ) : (
                    <span>{relatedName}</span>
                  )}
                </li>
              );
            })}
          </ul>
        </section>
      )}

      <SourcesSection movementId={movement.id} initialSources={sources} signedIn={signedIn} isAdmin={isAdmin} />

      {/* ── Community score ────────────────────────────────── */}
      <p className="text-sm text-gray-500">
        Community score:{" "}
        <span className="font-medium">
          {voteScore > 0 ? "+" : ""}
          {voteScore}
        </span>
      </p>
    </article>
  );
}
