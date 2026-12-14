import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { cache } from "react";
import { api } from "@/lib/api";
import {
  athleteName,
  formatDuration,
  formatSessionDate,
  formatVolume,
  normalizePostId,
  trainedWithLine,
} from "@/lib/shared-session.mjs";

// The post is read once for both the metadata and the page. An API that
// cannot be reached shows the download block, as a hidden post does.
const loadPost = cache((id: string) => api.getPublicPost(id).catch(() => null));

export async function generateMetadata({ params }: { params: Promise<{ id: string }> }): Promise<Metadata> {
  const id = normalizePostId((await params).id);
  const post = id ? await loadPost(id) : null;
  return {
    title: post ? `${athleteName(post)} trained with Levitate` : "Train with Levitate",
    description: post ? `${post.workout_name} on ${formatSessionDate(post.date)}` : "Get Levitate on the App Store.",
    // A shared session is for the people it was sent to, not for search.
    robots: { index: false, follow: false },
  };
}

// The share-card page (ADR 060): where the link on a session's share card
// lands when the app is not installed. It shows the session only when its
// author has public cards on; otherwise, or when the post is gone, just the
// download block.
export default async function SharedSessionPage({ params }: { params: Promise<{ id: string }> }) {
  const id = normalizePostId((await params).id);
  if (!id) notFound();

  const [post, appStoreURL] = await Promise.all([
    loadPost(id),
    api
      .getAppConfig()
      .then((config) => config.app_store_url)
      .catch(() => null),
  ]);
  const duration = post && formatDuration(post.duration_seconds);
  const volume = post && formatVolume(post.volume_lb);
  const trainedWith = post && trainedWithLine(post.trained_with);

  return (
    <div className="mx-auto max-w-md space-y-8 py-8 text-center">
      {/* eslint-disable-next-line @next/next/no-img-element */}
      <img src="/levitate-mark.png" alt="Levitate" width={96} height={96} className="mx-auto rounded-2xl" />
      {post ? (
        <div data-testid="session-summary" className="space-y-4">
          <div className="space-y-1">
            <h1 className="text-3xl font-bold">{athleteName(post)} trained with Levitate</h1>
            <p className="text-gray-600">{formatSessionDate(post.date)}</p>
            {trainedWith && (
              <p data-testid="session-trained-with" className="text-gray-600">
                {trainedWith}
              </p>
            )}
          </div>
          <div className="space-y-3 rounded-xl bg-gray-100 px-4 py-5">
            <p data-testid="session-workout" className="text-xl font-semibold">
              {post.workout_name}
            </p>
            {(duration || volume) && (
              <dl className="flex justify-center gap-8">
                {duration && (
                  <div>
                    <dt className="text-sm text-gray-600">Duration</dt>
                    <dd data-testid="session-duration" className="text-lg font-medium">
                      {duration}
                    </dd>
                  </div>
                )}
                {volume && (
                  <div>
                    <dt className="text-sm text-gray-600">Volume</dt>
                    <dd data-testid="session-volume" className="text-lg font-medium">
                      {volume}
                    </dd>
                  </div>
                )}
              </dl>
            )}
          </div>
        </div>
      ) : (
        <div className="space-y-2">
          <h1 className="text-3xl font-bold">Train with Levitate</h1>
          <p className="text-gray-600">Log your workouts and share them with friends.</p>
        </div>
      )}
      <div className="space-y-3">
        {appStoreURL && (
          <a
            href={appStoreURL}
            className="block rounded-lg bg-black px-4 py-3 font-medium text-white hover:bg-gray-800"
          >
            Download on the App Store
          </a>
        )}
        <p className="text-sm text-gray-600">
          Already have the app?{" "}
          <a href={`/w/${id}`} className="text-blue-600 underline hover:text-blue-800">
            Open in Levitate
          </a>
        </p>
      </div>
    </div>
  );
}
