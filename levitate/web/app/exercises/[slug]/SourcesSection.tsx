"use client";

import { useState } from "react";
import { InlineConfirm, useInlineConfirm } from "@/app/admin/inline-confirm";
import { api, type MovementSource } from "@/lib/api";
import { sourceURL } from "@/lib/external-links.mjs";

const TYPE_COLORS: Record<string, string> = {
  journal: "bg-blue-100 text-blue-700",
  video: "bg-red-100 text-red-700",
  book: "bg-green-100 text-green-700",
  website: "bg-purple-100 text-purple-700",
  podcast: "bg-yellow-100 text-yellow-700",
};

function typeBadgeClass(type: string): string {
  return TYPE_COLORS[type.toLowerCase()] ?? "bg-gray-100 text-gray-700";
}

type Props = {
  movementId: string;
  initialSources: MovementSource[];
  signedIn: boolean;
  /** Adding and verifying sources is admin only; the API answers 403 to anyone else. */
  isAdmin: boolean;
};

export default function SourcesSection({ movementId, initialSources, signedIn, isAdmin }: Props) {
  const [sources, setSources] = useState(initialSources);
  const [showForm, setShowForm] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const confirmAction = useInlineConfirm();

  // Form fields
  const [srcType, setSrcType] = useState("website");
  const [title, setTitle] = useState("");
  const [author, setAuthor] = useState("");
  const [url, setUrl] = useState("");
  const [publisher, setPublisher] = useState("");
  const [publishedAt, setPublishedAt] = useState("");

  function resetForm() {
    setTitle("");
    setAuthor("");
    setUrl("");
    setPublisher("");
    setPublishedAt("");
    setSrcType("website");
    setError(null);
    setShowForm(false);
  }

  async function handleAdd(e: React.FormEvent) {
    e.preventDefault();
    if (!isAdmin) return;
    setSubmitting(true);
    setError(null);
    try {
      const created = await api.addSource(movementId, {
        type: srcType,
        title,
        author: author || undefined,
        url: url || undefined,
        publisher: publisher || undefined,
        published_at: publishedAt || undefined,
      });
      setSources((prev) => [...prev, created]);
      resetForm();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Failed to add source");
    } finally {
      setSubmitting(false);
    }
  }

  async function handleVerify(sourceId: string) {
    if (!isAdmin) return;
    try {
      const updated = await api.verifySource(movementId, sourceId);
      setSources((prev) => prev.map((s) => (s.id === sourceId ? updated : s)));
    } catch (err) {
      alert(err instanceof Error ? err.message : "Failed to verify source");
    }
  }

  // Asked inline: window.confirm returns false unasked where native dialogs
  // are suppressed, so the delete silently never ran (#1610).
  function confirmDelete(sourceId: string) {
    if (!signedIn) return;
    confirmAction.ask("Remove this source?", "Remove", () => handleDelete(sourceId), sourceId);
  }

  async function handleDelete(sourceId: string) {
    if (!signedIn) return;
    try {
      await api.deleteSource(movementId, sourceId);
      setSources((prev) => prev.filter((s) => s.id !== sourceId));
    } catch (err) {
      alert(err instanceof Error ? err.message : "Failed to delete source");
    }
  }

  return (
    <section>
      <div className="flex items-center justify-between mb-3">
        <h2 className="text-xl font-semibold">Sources</h2>
        {isAdmin && !showForm && (
          <button
            onClick={() => setShowForm(true)}
            className="text-sm font-medium text-blue-600 hover:text-blue-800"
          >
            + Add Source
          </button>
        )}
      </div>

      {sources.length === 0 && !showForm && (
        <p className="text-sm text-gray-500">No sources yet.</p>
      )}

      {sources.length > 0 && (
        <ul className="space-y-3 mb-4">
          {sources.map((src) => (
            <li
              key={src.id}
              className="flex flex-wrap items-start gap-3 rounded-lg border border-gray-200 p-3"
            >
              <span
                className={`mt-0.5 shrink-0 rounded-full px-2 py-0.5 text-xs font-medium capitalize ${typeBadgeClass(src.type)}`}
              >
                {src.type}
              </span>

              <div className="flex-1 min-w-0">
                {sourceURL(src.url) ? (
                  <a
                    href={sourceURL(src.url)!}
                    target="_blank"
                    rel="noopener noreferrer"
                    className="font-medium text-blue-600 hover:underline break-words"
                  >
                    {src.title}
                  </a>
                ) : (
                  <span className="font-medium">{src.title}</span>
                )}
                {src.is_verified && (
                  <span className="ml-2 inline-flex items-center text-xs font-medium text-green-700">
                    ✓ verified
                  </span>
                )}
                <div className="mt-0.5 text-xs text-gray-500">
                  {[
                    src.author,
                    src.publisher,
                    src.published_at
                      ? new Date(src.published_at).getFullYear().toString()
                      : null,
                  ]
                    .filter(Boolean)
                    .join(" · ")}
                </div>
              </div>

              {signedIn && (
                <div className="flex shrink-0 gap-3">
                  {isAdmin && !src.is_verified && (
                    <button
                      onClick={() => handleVerify(src.id)}
                      className="text-xs text-green-600 hover:text-green-800"
                      title="Mark as verified (admin only)"
                    >
                      Verify
                    </button>
                  )}
                  <button
                    onClick={() => confirmDelete(src.id)}
                    className="text-xs text-red-500 hover:text-red-700"
                  >
                    Delete
                  </button>
                </div>
              )}
              <InlineConfirm state={confirmAction} id={src.id} />
            </li>
          ))}
        </ul>
      )}

      {isAdmin && showForm && (
        <form
          onSubmit={handleAdd}
          className="space-y-3 rounded-lg border border-gray-200 p-4"
        >
          <h3 className="font-medium">Add a Source</h3>
          {error && <p className="text-sm text-red-600">{error}</p>}

          <div className="grid gap-3 sm:grid-cols-2">
            <div>
              <label className="block text-xs font-medium text-gray-600 mb-1">
                Type *
              </label>
              <select
                value={srcType}
                onChange={(e) => setSrcType(e.target.value)}
                className="w-full rounded border border-gray-300 px-2 py-1.5 text-sm"
                required
              >
                <option value="website">Website</option>
                <option value="journal">Journal</option>
                <option value="book">Book</option>
                <option value="video">Video</option>
                <option value="podcast">Podcast</option>
                <option value="other">Other</option>
              </select>
            </div>

            <div>
              <label className="block text-xs font-medium text-gray-600 mb-1">
                Title *
              </label>
              <input
                type="text"
                value={title}
                onChange={(e) => setTitle(e.target.value)}
                className="w-full rounded border border-gray-300 px-2 py-1.5 text-sm"
                placeholder="Source title"
                required
              />
            </div>

            <div>
              <label className="block text-xs font-medium text-gray-600 mb-1">
                Author
              </label>
              <input
                type="text"
                value={author}
                onChange={(e) => setAuthor(e.target.value)}
                className="w-full rounded border border-gray-300 px-2 py-1.5 text-sm"
                placeholder="Author name"
              />
            </div>

            <div>
              <label className="block text-xs font-medium text-gray-600 mb-1">
                URL
              </label>
              <input
                type="url"
                value={url}
                onChange={(e) => setUrl(e.target.value)}
                className="w-full rounded border border-gray-300 px-2 py-1.5 text-sm"
                placeholder="https://..."
              />
            </div>

            <div>
              <label className="block text-xs font-medium text-gray-600 mb-1">
                Publisher
              </label>
              <input
                type="text"
                value={publisher}
                onChange={(e) => setPublisher(e.target.value)}
                className="w-full rounded border border-gray-300 px-2 py-1.5 text-sm"
                placeholder="Publisher or journal name"
              />
            </div>

            <div>
              <label className="block text-xs font-medium text-gray-600 mb-1">
                Published Date
              </label>
              <input
                type="date"
                value={publishedAt}
                onChange={(e) => setPublishedAt(e.target.value)}
                className="w-full rounded border border-gray-300 px-2 py-1.5 text-sm"
              />
            </div>
          </div>

          <div className="flex justify-end gap-2 pt-1">
            <button
              type="button"
              onClick={resetForm}
              className="rounded px-3 py-1.5 text-sm text-gray-600 hover:text-gray-900"
            >
              Cancel
            </button>
            <button
              type="submit"
              disabled={submitting}
              className="rounded bg-blue-600 px-3 py-1.5 text-sm font-medium text-white hover:bg-blue-700 disabled:opacity-50"
            >
              {submitting ? "Adding…" : "Add Source"}
            </button>
          </div>
        </form>
      )}
    </section>
  );
}
