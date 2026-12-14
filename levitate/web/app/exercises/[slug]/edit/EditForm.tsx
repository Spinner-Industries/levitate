"use client";

import { useState } from "react";
import { api, GoMovement } from "@/lib/api";

type Status = "idle" | "submitting" | "success" | "error";

export default function EditForm({
  movement,
  slug,
  signedIn,
}: {
  movement: GoMovement;
  slug: string;
  signedIn: boolean;
}) {
  const [status, setStatus] = useState<Status>("idle");
  const [errorMsg, setErrorMsg] = useState("");

  // Form fields — pre-populated from the movement's current revision values.
  const [description, setDescription] = useState(movement.notes ?? "");
  const [instructions, setInstructions] = useState(
    Array.isArray(movement.instructions)
      ? (movement.instructions as string[]).join("\n")
      : ""
  );
  const [commonMistakes, setCommonMistakes] = useState(
    movement.common_mistakes ?? ""
  );
  const [cues, setCues] = useState(movement.cues ?? "");
  const [changeSummary, setChangeSummary] = useState("");

  if (!signedIn) {
    return (
      <div className="rounded-lg border border-gray-200 p-8 text-center">
        <p className="text-lg font-medium text-gray-800">Sign in required</p>
        <p className="mt-1 text-sm text-gray-500">
          You must be signed in to suggest edits to exercises.
        </p>
      </div>
    );
  }

  if (status === "success") {
    return (
      <div className="rounded-lg border border-green-200 bg-green-50 p-8 text-center space-y-4">
        <p className="text-lg font-semibold text-green-800">
          Your edit has been submitted for review.
        </p>
        <p className="text-sm text-green-700">
          A moderator will review your changes and apply them if approved.
          Thank you for contributing!
        </p>
        <a
          href={`/exercises/${slug}`}
          className="inline-block rounded-md bg-green-700 px-5 py-2 text-sm font-medium text-white hover:bg-green-800"
        >
          Back to exercise
        </a>
      </div>
    );
  }

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    if (!changeSummary.trim()) return;

    setStatus("submitting");
    setErrorMsg("");

    const instructionSteps = instructions
      .split("\n")
      .map((s) => s.trim())
      .filter(Boolean);

    try {
      await api.submitRevision(movement.id, {
        description: description.trim() || undefined,
        instructions: instructionSteps.length > 0 ? instructionSteps : undefined,
        common_mistakes: commonMistakes.trim() || undefined,
        cues: cues.trim() || undefined,
        change_summary: changeSummary.trim(),
      });
      setStatus("success");
    } catch (err) {
      setStatus("error");
      setErrorMsg(
        err instanceof Error ? err.message : "Submission failed. Please try again."
      );
    }
  }

  const labelClass = "block text-sm font-medium text-gray-700";
  const textareaClass =
    "mt-1 w-full rounded-md border border-gray-300 px-3 py-2 text-sm focus:border-gray-500 focus:outline-none focus:ring-2 focus:ring-gray-500 resize-y";

  return (
    <form onSubmit={handleSubmit} className="space-y-6">
      <div>
        <label htmlFor="description" className={labelClass}>
          Description
        </label>
        <textarea
          id="description"
          value={description}
          onChange={(e) => setDescription(e.target.value)}
          className={textareaClass}
          rows={4}
          placeholder="Describe the exercise…"
        />
      </div>

      <div>
        <label htmlFor="instructions" className={labelClass}>
          Instructions{" "}
          <span className="font-normal text-gray-400">(one step per line)</span>
        </label>
        <textarea
          id="instructions"
          value={instructions}
          onChange={(e) => setInstructions(e.target.value)}
          className={textareaClass}
          rows={6}
          placeholder={"Lie flat on the bench.\nGrip the bar slightly wider than shoulder-width.\n…"}
        />
      </div>

      <div>
        <label htmlFor="common_mistakes" className={labelClass}>
          Common Mistakes
        </label>
        <textarea
          id="common_mistakes"
          value={commonMistakes}
          onChange={(e) => setCommonMistakes(e.target.value)}
          className={textareaClass}
          rows={3}
          placeholder="Describe common form errors…"
        />
      </div>

      <div>
        <label htmlFor="cues" className={labelClass}>
          Coaching Cues
        </label>
        <textarea
          id="cues"
          value={cues}
          onChange={(e) => setCues(e.target.value)}
          className={textareaClass}
          rows={3}
          placeholder="Short cues for the coach or athlete…"
        />
      </div>

      <div>
        <label htmlFor="change_summary" className={labelClass}>
          Change Summary <span className="text-red-500">*</span>
        </label>
        <input
          id="change_summary"
          type="text"
          value={changeSummary}
          onChange={(e) => setChangeSummary(e.target.value)}
          required
          className="mt-1 w-full rounded-md border border-gray-300 px-3 py-2 text-sm focus:border-gray-500 focus:outline-none focus:ring-2 focus:ring-gray-500"
          placeholder="Briefly describe what you changed and why…"
        />
      </div>

      {status === "error" && (
        <p className="rounded-md bg-red-50 px-4 py-3 text-sm text-red-600">
          {errorMsg}
        </p>
      )}

      <button
        type="submit"
        disabled={status === "submitting" || !changeSummary.trim()}
        className="rounded-md bg-gray-900 px-5 py-2.5 text-sm font-medium text-white hover:bg-gray-700 disabled:cursor-not-allowed disabled:opacity-50"
      >
        {status === "submitting" ? "Submitting…" : "Submit for review"}
      </button>
    </form>
  );
}
