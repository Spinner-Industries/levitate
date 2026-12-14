"use client";

import { useState, useEffect, use } from "react";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { api, PendingRevisionDetail, GoMovement } from "@/lib/api";
import { MovementListEditor } from "./movement-list-editor";
import { IconPicker } from "./icon-picker";
import { sourceURL, youtubeSearchURL } from "@/lib/external-links.mjs";

// ---------------------------------------------------------------------------
// Shared helpers
// ---------------------------------------------------------------------------

function formatDate(iso: string): string {
  return new Date(iso).toLocaleString("en-US", {
    year: "numeric",
    month: "short",
    day: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });
}

function instrToText(arr: string[] | null | undefined): string {
  if (!arr || arr.length === 0) return "";
  return arr.map((step, i) => `${i + 1}. ${step}`).join("\n");
}

// ---------------------------------------------------------------------------
// Diff field component (revision view)
// ---------------------------------------------------------------------------

function DiffField({
  label,
  current,
  proposed,
  conflict = false,
}: {
  label: string;
  current: string | null | undefined;
  proposed: string | null | undefined;
  conflict?: boolean;
}) {
  const normalCurrent = (current ?? "").trim();
  const normalProposed = (proposed ?? "").trim();
  const changed = normalCurrent !== normalProposed;

  if (!normalCurrent && !normalProposed) return null;

  return (
    <div>
      <h3 className="mb-2 text-sm font-semibold uppercase tracking-wide text-gray-500">
        {label}
        {changed && !conflict && (
          <span className="ml-2 rounded bg-amber-100 px-1.5 py-0.5 text-xs font-normal text-amber-700">
            changed
          </span>
        )}
        {conflict && (
          <span className="ml-2 rounded bg-red-100 px-1.5 py-0.5 text-xs font-normal text-red-700">
            conflict — changed since submitted
          </span>
        )}
      </h3>
      <div className="grid grid-cols-2 gap-3">
        <div
          className={`rounded-md border p-3 text-sm ${
            changed ? "border-red-200 bg-red-50" : "border-gray-200 bg-gray-50"
          }`}
        >
          <p className="mb-1 text-xs font-medium text-gray-400">Current</p>
          {normalCurrent ? (
            <p className="whitespace-pre-wrap text-gray-700">{normalCurrent}</p>
          ) : (
            <p className="italic text-gray-400">—</p>
          )}
        </div>
        <div
          className={`rounded-md border p-3 text-sm ${
            changed
              ? "border-green-200 bg-green-50"
              : "border-gray-200 bg-gray-50"
          }`}
        >
          <p className="mb-1 text-xs font-medium text-gray-400">Proposed</p>
          {normalProposed ? (
            <p className="whitespace-pre-wrap text-gray-700">
              {normalProposed}
            </p>
          ) : (
            <p className="italic text-gray-400">—</p>
          )}
        </div>
      </div>
    </div>
  );
}

// ---------------------------------------------------------------------------
// Movement detail / edit view
// ---------------------------------------------------------------------------

type MovementActionState =
  | "idle"
  | "saving"
  | "approving"
  | "rejecting"
  | "done_approve"
  | "done_reject"
  | "error";

function MovementDetailView({
  movementId,
  token,
}: {
  movementId: string;
  token: string;
}) {
  const [movement, setMovement] = useState<GoMovement | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);

  const [name, setName] = useState("");
  const [category, setCategory] = useState("");
  const [videoUrl, setVideoUrl] = useState("");
  const [notes, setNotes] = useState("");
  const [icon, setIcon] = useState("");
  const [instructions, setInstructions] = useState<string[]>([]);
  const [secondaryMuscles, setSecondaryMuscles] = useState<string[]>([]);
  const [muscleLinks, setMuscleLinks] = useState<
    Array<{ name: string; is_primary: boolean }>
  >([]);
  const [commonMistakes, setCommonMistakes] = useState("");
  const [cues, setCues] = useState("");
  const [catalogNote, setCatalogNote] = useState("");
  const [photo, setPhoto] = useState<string | null | undefined>(undefined);
  const [photoPreview, setPhotoPreview] = useState<string | null>(null);

  const [actionState, setActionState] = useState<MovementActionState>("idle");
  const [rejectNote, setRejectNote] = useState("");
  const [showRejectForm, setShowRejectForm] = useState(false);
  const [actionError, setActionError] = useState("");

  useEffect(() => {
    api
      .getAdminMovement(movementId, token)
      .then((m) => {
        setMovement(m);
        setName(m.name);
        setCategory(m.category);
        setVideoUrl(m.video_url ?? "");
        setNotes(m.notes ?? "");
        setIcon(m.icon ?? "");
        setInstructions(Array.isArray(m.instructions) ? m.instructions : []);
        setSecondaryMuscles(
          Array.isArray(m.secondary_muscles) ? m.secondary_muscles : [],
        );
        setMuscleLinks(m.muscle_links ?? []);
        setCommonMistakes(m.common_mistakes ?? "");
        setCues(m.cues ?? "");
        setCatalogNote(m.catalog_note ?? "");
      })
      .catch(() => setLoadError("Failed to load movement."));
  }, [movementId, token]);

  if (loadError) {
    return <p className="text-red-600">{loadError}</p>;
  }

  if (!movement) {
    return (
      <div className="space-y-4">
        {Array.from({ length: 6 }).map((_, i) => (
          <div
            key={i}
            className="h-10 animate-pulse rounded-md border border-gray-100 bg-gray-50"
          />
        ))}
      </div>
    );
  }

  if (actionState === "done_approve") {
    return (
      <div className="rounded-lg border border-green-200 bg-green-50 p-8 text-center space-y-4">
        <p className="text-lg font-semibold text-green-800">
          Movement approved.
        </p>
        <p className="text-sm text-green-700">
          The movement is now live in the catalog.
        </p>
        <Link
          href="/admin/review"
          className="inline-block rounded-md bg-green-700 px-5 py-2 text-sm font-medium text-white hover:bg-green-800"
        >
          Back to queue
        </Link>
      </div>
    );
  }

  if (actionState === "done_reject") {
    return (
      <div className="rounded-lg border border-gray-200 bg-gray-50 p-8 text-center space-y-4">
        <p className="text-lg font-semibold text-gray-800">
          Movement rejected.
        </p>
        <Link
          href="/admin/review"
          className="inline-block rounded-md bg-gray-900 px-5 py-2 text-sm font-medium text-white hover:bg-gray-700"
        >
          Back to queue
        </Link>
      </div>
    );
  }

  async function handleSave(e: React.FormEvent) {
    e.preventDefault();
    setActionState("saving");
    setActionError("");

    try {
      const updated = await api.putAdminMovement(
        movementId,
        {
          name: name.trim(),
          category: category.trim(),
          muscle_links: muscleLinks
            .map((link) => ({ ...link, name: link.name.trim() }))
            .filter((link) => link.name),
          icon: icon.trim(),
          video_url: videoUrl.trim() || null,
          notes: notes.trim() || null,
          ...(photo !== undefined ? { photo } : {}),
          instructions: instructions
            .map((value) => value.trim())
            .filter(Boolean),
          secondary_muscles: secondaryMuscles
            .map((value) => value.trim())
            .filter(Boolean),
          common_mistakes: commonMistakes.trim(),
          cues: cues.trim(),
          catalog_note: catalogNote.trim(),
        },
        token,
      );
      setMovement(updated);
      setPhoto(undefined);
      setActionState("idle");
    } catch (err) {
      setActionState("error");
      setActionError(
        err instanceof Error ? err.message : "Save failed. Please try again.",
      );
    }
  }

  function handlePhoto(event: React.ChangeEvent<HTMLInputElement>) {
    const file = event.target.files?.[0];
    if (!file) return;
    const reader = new FileReader();
    reader.onload = () => {
      const result = String(reader.result);
      setPhotoPreview(result);
      setPhoto(result.split(",", 2)[1] ?? "");
    };
    reader.readAsDataURL(file);
  }

  async function handleApprove() {
    setActionState("approving");
    setActionError("");
    try {
      await api.approveMovement(movementId, token);
      setActionState("done_approve");
    } catch {
      setActionState("error");
      setActionError("Approval failed. Please try again.");
    }
  }

  async function handleReject() {
    if (!rejectNote.trim()) return;
    setActionState("rejecting");
    setActionError("");
    try {
      await api.rejectMovement(movementId, rejectNote.trim(), token);
      setActionState("done_reject");
    } catch {
      setActionState("error");
      setActionError("Rejection failed. Please try again.");
    }
  }

  const labelClass = "block text-sm font-medium text-gray-700";
  const inputClass =
    "mt-1 w-full rounded-md border border-gray-300 px-3 py-2 text-sm focus:border-gray-500 focus:outline-none focus:ring-2 focus:ring-gray-500";
  const textareaClass =
    "mt-1 w-full rounded-md border border-gray-300 px-3 py-2 text-sm focus:border-gray-500 focus:outline-none focus:ring-2 focus:ring-gray-500 resize-y";
  const busy =
    actionState === "saving" ||
    actionState === "approving" ||
    actionState === "rejecting";

  return (
    <div className="space-y-8">
      <div>
        <Link
          href="/admin/review"
          className="text-sm text-gray-500 hover:text-gray-700"
        >
          ← Movement review queue
        </Link>
        <h1 className="mt-2 text-3xl font-bold">{movement.name}</h1>
        <a
          href={youtubeSearchURL(movement.name)}
          target="_blank"
          rel="noopener noreferrer"
          referrerPolicy="no-referrer"
          className="mt-1 inline-block text-sm text-blue-700 underline"
        >
          Search YouTube ↗
        </a>
        <dl className="mt-2 flex flex-wrap gap-x-8 gap-y-1 text-sm text-gray-600">
          <div>
            <dt className="inline font-medium text-gray-500">Status: </dt>
            <dd className="inline capitalize">{movement.catalog_status}</dd>
          </div>
          {movement.created_at && (
            <div>
              <dt className="inline font-medium text-gray-500">Created: </dt>
              <dd className="inline">{formatDate(movement.created_at)}</dd>
            </div>
          )}
        </dl>
      </div>

      <form onSubmit={handleSave} className="space-y-8">
        <section className="space-y-4 rounded-lg border border-gray-200 p-5">
          <h2 className="text-lg font-semibold">Identity</h2>
          <div className="grid gap-4 md:grid-cols-2">
            <label className={labelClass}>
              Name
              <input
                value={name}
                onChange={(e) => setName(e.target.value)}
                required
                className={inputClass}
              />
            </label>
            <div className={`${labelClass} md:col-span-2`}>
              Icon
              <div className="mt-1">
                <IconPicker value={icon} onChange={setIcon} />
              </div>
            </div>
          </div>
          <div className="rounded-md bg-gray-50 px-3 py-2 text-sm text-gray-600">
            <span className="font-medium">Slug:</span> {movement.slug ?? "—"}{" "}
            <span className="text-gray-400">
              (read-only; generated from the name when the movement is created)
            </span>
          </div>
        </section>

        <section className="space-y-4 rounded-lg border border-gray-200 p-5">
          <h2 className="text-lg font-semibold">Classification</h2>
          <div className="grid gap-4 md:grid-cols-2">
            <label className={labelClass}>
              Category
              <input
                value={category}
                onChange={(e) => setCategory(e.target.value)}
                className={inputClass}
              />
            </label>
          </div>
          <fieldset className="space-y-2">
            <legend className={labelClass}>Muscle links</legend>
            {muscleLinks.map((link, index) => (
              <div key={index} className="flex items-center gap-2">
                <input
                  aria-label={`Muscle ${index + 1}`}
                  value={link.name}
                  onChange={(e) =>
                    setMuscleLinks(
                      muscleLinks.map((item, i) =>
                        i === index ? { ...item, name: e.target.value } : item,
                      ),
                    )
                  }
                  className={inputClass}
                />
                <label className="mt-1 flex items-center gap-2 whitespace-nowrap text-sm">
                  <input
                    type="checkbox"
                    checked={link.is_primary}
                    onChange={(e) =>
                      setMuscleLinks(
                        muscleLinks.map((item, i) =>
                          i === index
                            ? { ...item, is_primary: e.target.checked }
                            : item,
                        ),
                      )
                    }
                  />
                  Primary
                </label>
                <button
                  type="button"
                  aria-label="Move up"
                  disabled={index === 0}
                  onClick={() => {
                    const next = [...muscleLinks];
                    [next[index - 1], next[index]] = [
                      next[index],
                      next[index - 1],
                    ];
                    setMuscleLinks(next);
                  }}
                  className="mt-1 rounded border px-2 py-2 disabled:opacity-30"
                >
                  ↑
                </button>
                <button
                  type="button"
                  aria-label="Move down"
                  disabled={index === muscleLinks.length - 1}
                  onClick={() => {
                    const next = [...muscleLinks];
                    [next[index + 1], next[index]] = [
                      next[index],
                      next[index + 1],
                    ];
                    setMuscleLinks(next);
                  }}
                  className="mt-1 rounded border px-2 py-2 disabled:opacity-30"
                >
                  ↓
                </button>
                <button
                  type="button"
                  onClick={() =>
                    setMuscleLinks(muscleLinks.filter((_, i) => i !== index))
                  }
                  className="mt-1 rounded border border-red-200 px-2 py-2 text-sm text-red-700"
                >
                  Remove
                </button>
              </div>
            ))}
            <button
              type="button"
              onClick={() =>
                setMuscleLinks([
                  ...muscleLinks,
                  { name: "", is_primary: false },
                ])
              }
              className="rounded border px-3 py-1.5 text-sm"
            >
              Add muscle
            </button>
            <p className="text-xs text-gray-500">
              Muscles targeted is read-only because it is derived from these
              links.
            </p>
          </fieldset>
          <MovementListEditor
            label="Secondary muscles"
            values={secondaryMuscles}
            onChange={setSecondaryMuscles}
            placeholder="Muscle name"
          />
        </section>

        <section className="space-y-4 rounded-lg border border-gray-200 p-5">
          <h2 className="text-lg font-semibold">Content</h2>
          <label className={labelClass}>
            Description
            <textarea
              value={notes}
              onChange={(e) => setNotes(e.target.value)}
              className={textareaClass}
              rows={4}
            />
          </label>
          <MovementListEditor
            label="Instructions"
            values={instructions}
            onChange={setInstructions}
            placeholder="Instruction step"
          />
          <label className={labelClass}>
            Common mistakes
            <textarea
              value={commonMistakes}
              onChange={(e) => setCommonMistakes(e.target.value)}
              className={textareaClass}
              rows={4}
            />
          </label>
          <label className={labelClass}>
            Cues
            <textarea
              value={cues}
              onChange={(e) => setCues(e.target.value)}
              className={textareaClass}
              rows={4}
            />
          </label>
        </section>

        <section className="space-y-4 rounded-lg border border-gray-200 p-5">
          <h2 className="text-lg font-semibold">Media</h2>
          <label className={labelClass}>
            Video URL
            <input
              type="url"
              value={videoUrl}
              onChange={(e) => setVideoUrl(e.target.value)}
              className={inputClass}
              placeholder="https://…"
            />
          </label>
          {sourceURL(videoUrl) && (
            <p className="text-sm text-gray-600">
              <a
                href={sourceURL(videoUrl)!}
                target="_blank"
                rel="noopener noreferrer"
                referrerPolicy="no-referrer"
                className="text-blue-700 underline"
              >
                Open video ↗
              </a>{" "}
              This video remains hidden in the app until it is reviewed in the media queue.
            </p>
          )}
          {(photoPreview || (movement.has_photo && photo !== "")) && (
            <img
              src={
                photoPreview ?? `/session-api/movements/${movement.id}/photo`
              }
              alt={`Current photo for ${movement.name}`}
              className="max-h-64 rounded-md border object-contain"
            />
          )}
          <label className={labelClass}>
            Photo
            <input
              type="file"
              accept="image/*"
              onChange={handlePhoto}
              className={inputClass}
            />
          </label>
          <button
            type="button"
            onClick={() => {
              setPhoto("");
              setPhotoPreview(null);
            }}
            className="rounded border border-red-200 px-3 py-2 text-sm text-red-700"
          >
            Clear photo
          </button>
          <p className="text-sm text-amber-700">
            Uploads require approval in Admin Media before they become visible
            in the app.
          </p>
        </section>

        <section className="space-y-4 rounded-lg border border-gray-200 p-5">
          <h2 className="text-lg font-semibold">Catalog</h2>
          <label className={labelClass}>
            Catalog note
            <textarea
              value={catalogNote}
              onChange={(e) => setCatalogNote(e.target.value)}
              className={textareaClass}
              rows={3}
            />
          </label>
          <dl className="grid gap-2 rounded-md bg-gray-50 p-3 text-sm text-gray-600 md:grid-cols-2">
            <div>
              <dt className="font-medium">Catalog status</dt>
              <dd>{movement.catalog_status} (managed by approve/reject)</dd>
            </div>
            <div>
              <dt className="font-medium">Custom</dt>
              <dd>
                {movement.is_custom ? "Yes" : "No"} (managed by catalog
                lifecycle)
              </dd>
            </div>
            <div>
              <dt className="font-medium">Created by</dt>
              <dd>{movement.created_by ?? "System"} (audit metadata)</dd>
            </div>
            <div>
              <dt className="font-medium">Created at</dt>
              <dd>{formatDate(movement.created_at)} (audit metadata)</dd>
            </div>
            <div>
              <dt className="font-medium">Current revision</dt>
              <dd>
                {movement.current_revision_id ?? "None"} (managed by revision
                workflow)
              </dd>
            </div>
            <div>
              <dt className="font-medium">Has photo</dt>
              <dd>
                {movement.has_photo ? "Yes" : "No"} (derived from approved
                media)
              </dd>
            </div>
          </dl>
        </section>

        {actionState === "error" && actionError && (
          <p className="rounded-md bg-red-50 px-4 py-3 text-sm text-red-600">
            {actionError}
          </p>
        )}

        <button
          type="submit"
          disabled={busy}
          className="rounded-md bg-gray-900 px-5 py-2.5 text-sm font-medium text-white hover:bg-gray-700 disabled:cursor-not-allowed disabled:opacity-50"
        >
          {actionState === "saving" ? "Saving…" : "Save changes"}
        </button>
      </form>

      {/* Approve / Reject */}
      {movement.catalog_status === "pending" && (
        <div className="border-t border-gray-200 pt-6 space-y-4">
          <h2 className="text-lg font-semibold">Decision</h2>

          {actionState === "error" && actionError && (
            <p className="rounded-md bg-red-50 px-4 py-3 text-sm text-red-600">
              {actionError}
            </p>
          )}

          <div className="flex items-center gap-3">
            <button
              onClick={handleApprove}
              disabled={busy}
              className="rounded-md bg-green-700 px-5 py-2.5 text-sm font-medium text-white hover:bg-green-800 disabled:cursor-not-allowed disabled:opacity-50"
            >
              {actionState === "approving" ? "Approving…" : "Approve"}
            </button>

            {!showRejectForm && (
              <button
                onClick={() => setShowRejectForm(true)}
                disabled={busy}
                className="rounded-md border border-red-300 px-5 py-2.5 text-sm font-medium text-red-700 hover:bg-red-50 disabled:cursor-not-allowed disabled:opacity-50"
              >
                Reject
              </button>
            )}
          </div>

          {showRejectForm && (
            <div className="rounded-lg border border-red-200 bg-red-50 p-4 space-y-3">
              <label className="block text-sm font-medium text-red-800">
                Rejection note{" "}
                <span className="font-normal text-red-600">(required)</span>
              </label>
              <textarea
                value={rejectNote}
                onChange={(e) => setRejectNote(e.target.value)}
                rows={3}
                placeholder="Explain why this movement is being rejected…"
                className="w-full rounded-md border border-red-300 bg-white px-3 py-2 text-sm focus:border-red-500 focus:outline-none focus:ring-2 focus:ring-red-500 resize-y"
              />
              <div className="flex gap-2">
                <button
                  onClick={handleReject}
                  disabled={!rejectNote.trim() || busy}
                  className="rounded-md bg-red-700 px-4 py-2 text-sm font-medium text-white hover:bg-red-800 disabled:cursor-not-allowed disabled:opacity-50"
                >
                  {actionState === "rejecting"
                    ? "Rejecting…"
                    : "Confirm Reject"}
                </button>
                <button
                  onClick={() => {
                    setShowRejectForm(false);
                    setRejectNote("");
                  }}
                  className="rounded-md border border-gray-300 px-4 py-2 text-sm text-gray-600 hover:bg-gray-50"
                >
                  Cancel
                </button>
              </div>
            </div>
          )}
        </div>
      )}

      {movement.catalog_status !== "pending" && (
        <div className="border-t border-gray-200 pt-6">
          <p className="text-sm text-gray-500">
            This movement has already been{" "}
            <span className="font-medium capitalize">
              {movement.catalog_status}
            </span>{" "}
            and is not pending review.
          </p>
        </div>
      )}
    </div>
  );
}

// ---------------------------------------------------------------------------
// Revision detail view (existing)
// ---------------------------------------------------------------------------

type RevisionActionState =
  "idle" | "approving" | "rejecting" | "done_approve" | "done_reject" | "error";

function RevisionDetailView({
  revisionId,
  token,
}: {
  revisionId: string;
  token: string;
}) {
  const [revision, setRevision] = useState<PendingRevisionDetail | null>(null);
  const [loading, setLoading] = useState(true);
  const [fetchError, setFetchError] = useState<string | null>(null);

  const [actionState, setActionState] = useState<RevisionActionState>("idle");
  const [rejectNote, setRejectNote] = useState("");
  const [showRejectForm, setShowRejectForm] = useState(false);
  const [actionError, setActionError] = useState("");

  useEffect(() => {
    api
      .getPendingRevision(revisionId, token)
      .then(setRevision)
      .catch(() => setFetchError("Failed to load revision."))
      .finally(() => setLoading(false));
  }, [revisionId, token]);

  if (loading) {
    return (
      <div className="space-y-4">
        <div className="h-8 w-64 animate-pulse rounded bg-gray-100" />
        <div className="h-48 animate-pulse rounded-lg border border-gray-100 bg-gray-50" />
      </div>
    );
  }

  if (fetchError || !revision) {
    return (
      <p className="text-red-600">{fetchError ?? "Revision not found."}</p>
    );
  }

  async function handleApprove() {
    if (!revision) return;
    setActionState("approving");
    setActionError("");
    try {
      await api.approveRevision(revision.movement_id, revision.id, token);
      setActionState("done_approve");
    } catch (err) {
      setActionState("error");
      setActionError(
        err instanceof Error && err.message.startsWith("This revision is out of date")
          ? err.message
          : "Approval failed. Please try again.",
      );
    }
  }

  async function handleReject() {
    if (!revision || !rejectNote.trim()) return;
    setActionState("rejecting");
    setActionError("");
    try {
      await api.rejectRevision(
        revision.movement_id,
        revision.id,
        rejectNote.trim(),
        token,
      );
      setActionState("done_reject");
    } catch {
      setActionState("error");
      setActionError("Rejection failed. Please try again.");
    }
  }

  if (actionState === "done_approve") {
    return (
      <div className="rounded-lg border border-green-200 bg-green-50 p-8 text-center space-y-4">
        <p className="text-lg font-semibold text-green-800">
          Revision approved.
        </p>
        <p className="text-sm text-green-700">
          The movement has been updated with the proposed changes.
        </p>
        <Link
          href="/admin/review"
          className="inline-block rounded-md bg-green-700 px-5 py-2 text-sm font-medium text-white hover:bg-green-800"
        >
          Back to queue
        </Link>
      </div>
    );
  }

  if (actionState === "done_reject") {
    return (
      <div className="rounded-lg border border-gray-200 bg-gray-50 p-8 text-center space-y-4">
        <p className="text-lg font-semibold text-gray-800">
          Revision rejected.
        </p>
        <Link
          href="/admin/review"
          className="inline-block rounded-md bg-gray-900 px-5 py-2 text-sm font-medium text-white hover:bg-gray-700"
        >
          Back to queue
        </Link>
      </div>
    );
  }

  const isPending = revision.status === "pending";
  const conflicts = revision.conflict_fields ?? [];

  // A pending revision applies only the fields its submitter changed (and
  // refuses conflicting ones); the rest keep the movement's current value, so
  // show them unchanged rather than as a revert.
  function proposedValue<T>(field: string, proposed: T, current: T): T {
    const applied = revision?.changed_fields;
    if (!applied) return proposed;
    return applied.includes(field) || conflicts.includes(field)
      ? proposed
      : current;
  }

  return (
    <div className="space-y-8">
      <div>
        <Link
          href="/admin/review"
          className="text-sm text-gray-500 hover:text-gray-700"
        >
          ← Review queue
        </Link>
        <h1 className="mt-2 text-3xl font-bold">
          {revision.movement_name}
          <span className="ml-3 text-xl font-normal text-gray-400">
            v{revision.version}
          </span>
        </h1>

        {revision.movement_slug && (
          <Link
            href={`/exercises/${revision.movement_slug}`}
            className="mt-1 inline-block text-sm text-blue-600 hover:underline"
          >
            View exercise page →
          </Link>
        )}

        <dl className="mt-3 flex flex-wrap gap-x-8 gap-y-1 text-sm text-gray-600">
          <div>
            <dt className="inline font-medium text-gray-500">Submitter: </dt>
            <dd className="inline">
              {revision.submitter_name ?? (
                <span className="italic text-gray-400">Unknown</span>
              )}
            </dd>
          </div>
          <div>
            <dt className="inline font-medium text-gray-500">Date: </dt>
            <dd className="inline">{formatDate(revision.created_at)}</dd>
          </div>
          <div>
            <dt className="inline font-medium text-gray-500">Status: </dt>
            <dd className="inline capitalize">{revision.status}</dd>
          </div>
        </dl>

        {revision.change_summary && (
          <div className="mt-3 rounded-md border border-gray-200 bg-gray-50 px-4 py-3 text-sm text-gray-700">
            <span className="font-medium text-gray-500">Change summary: </span>
            {revision.change_summary}
          </div>
        )}
      </div>

      <div className="space-y-6">
        <h2 className="text-xl font-semibold">Field-by-field diff</h2>

        {isPending && conflicts.length > 0 && (
          <p className="rounded-md border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-700">
            This revision is out of date: fields it changes were changed on the
            movement after it was submitted. Approving it is refused — reject it
            and ask for a fresh edit.
          </p>
        )}

        <DiffField
          label="Description"
          current={revision.current_notes}
          proposed={proposedValue(
            "description",
            revision.description,
            revision.current_notes,
          )}
          conflict={conflicts.includes("description")}
        />
        <DiffField
          label="Instructions"
          current={instrToText(revision.current_instructions)}
          proposed={instrToText(
            proposedValue(
              "instructions",
              revision.instructions,
              revision.current_instructions,
            ),
          )}
          conflict={conflicts.includes("instructions")}
        />
        <DiffField
          label="Common Mistakes"
          current={revision.current_common_mistakes}
          proposed={proposedValue(
            "common_mistakes",
            revision.common_mistakes,
            revision.current_common_mistakes,
          )}
          conflict={conflicts.includes("common_mistakes")}
        />
        <DiffField
          label="Coaching Cues"
          current={revision.current_cues}
          proposed={proposedValue(
            "cues",
            revision.cues,
            revision.current_cues,
          )}
          conflict={conflicts.includes("cues")}
        />
      </div>

      {isPending && (
        <div className="border-t border-gray-200 pt-6 space-y-4">
          {actionError && (
            <p className="rounded-md bg-red-50 px-4 py-3 text-sm text-red-600">
              {actionError}
            </p>
          )}

          <div className="flex items-center gap-3">
            <button
              onClick={handleApprove}
              disabled={
                actionState === "approving" || actionState === "rejecting"
              }
              className="rounded-md bg-green-700 px-5 py-2.5 text-sm font-medium text-white hover:bg-green-800 disabled:cursor-not-allowed disabled:opacity-50"
            >
              {actionState === "approving" ? "Approving…" : "Approve"}
            </button>

            {!showRejectForm && (
              <button
                onClick={() => setShowRejectForm(true)}
                disabled={actionState === "approving"}
                className="rounded-md border border-red-300 px-5 py-2.5 text-sm font-medium text-red-700 hover:bg-red-50 disabled:cursor-not-allowed disabled:opacity-50"
              >
                Reject
              </button>
            )}
          </div>

          {showRejectForm && (
            <div className="rounded-lg border border-red-200 bg-red-50 p-4 space-y-3">
              <label className="block text-sm font-medium text-red-800">
                Rejection note{" "}
                <span className="font-normal text-red-600">(required)</span>
              </label>
              <textarea
                value={rejectNote}
                onChange={(e) => setRejectNote(e.target.value)}
                rows={3}
                placeholder="Explain why this revision is being rejected…"
                className="w-full rounded-md border border-red-300 bg-white px-3 py-2 text-sm focus:border-red-500 focus:outline-none focus:ring-2 focus:ring-red-500 resize-y"
              />
              <div className="flex gap-2">
                <button
                  onClick={handleReject}
                  disabled={
                    !rejectNote.trim() ||
                    actionState === "rejecting" ||
                    actionState === "approving"
                  }
                  className="rounded-md bg-red-700 px-4 py-2 text-sm font-medium text-white hover:bg-red-800 disabled:cursor-not-allowed disabled:opacity-50"
                >
                  {actionState === "rejecting"
                    ? "Rejecting…"
                    : "Confirm Reject"}
                </button>
                <button
                  onClick={() => {
                    setShowRejectForm(false);
                    setRejectNote("");
                  }}
                  className="rounded-md border border-gray-300 px-4 py-2 text-sm text-gray-600 hover:bg-gray-50"
                >
                  Cancel
                </button>
              </div>
            </div>
          )}
        </div>
      )}

      {!isPending && (
        <div className="border-t border-gray-200 pt-6">
          <p className="text-sm text-gray-500">
            This revision has already been{" "}
            <span className="font-medium capitalize">{revision.status}</span>{" "}
            and cannot be changed.
          </p>
          <Link
            href="/admin/review"
            className="mt-3 inline-block text-sm text-blue-600 hover:underline"
          >
            ← Back to queue
          </Link>
        </div>
      )}
    </div>
  );
}

// ---------------------------------------------------------------------------
// Main page — dispatches to movement or revision view
// ---------------------------------------------------------------------------

export default function ReviewDetailPage({
  params,
}: {
  params: Promise<{ revisionId: string }>;
}) {
  const { revisionId } = use(params);
  const searchParams = useSearchParams();
  const type = searchParams.get("type");

  const token = "session-cookie";

  if (type === "movement") {
    return <MovementDetailView movementId={revisionId} token={token} />;
  }

  return <RevisionDetailView revisionId={revisionId} token={token} />;
}
