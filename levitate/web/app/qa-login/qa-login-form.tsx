"use client";

import { useRouter } from "next/navigation";
import { useState } from "react";

export default function QALoginForm() {
  const router = useRouter();
  const [secret, setSecret] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);

  async function submit(event: React.FormEvent) {
    event.preventDefault();
    setLoading(true);
    setError(null);
    try {
      const response = await fetch("/api/auth/qa", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ secret }),
      });
      if (!response.ok) {
        const data = (await response.json()) as { error?: string };
        setError(data.error ?? "QA login failed.");
        return;
      }
      router.push("/");
      router.refresh();
    } catch {
      setError("Network error. Please try again.");
    } finally {
      setLoading(false);
    }
  }

  return (
    <form onSubmit={submit} className="mx-auto max-w-sm space-y-6">
      <h1 className="text-3xl font-bold">QA login</h1>
      <p className="text-sm text-gray-500">Staging only. Signs in as the QA agent user.</p>
      <label className="block space-y-1 text-sm font-medium">
        <span>QA secret</span>
        <input
          type="password"
          name="secret"
          autoComplete="off"
          value={secret}
          onChange={(event) => setSecret(event.target.value)}
          className="w-full rounded-md border px-3 py-2"
        />
      </label>
      <button
        type="submit"
        disabled={loading || secret === ""}
        className="w-full rounded-md bg-black px-4 py-2 text-sm font-medium text-white disabled:opacity-50"
      >
        {loading ? "Signing in…" : "Sign in"}
      </button>
      {error && (
        <p className="rounded-md bg-red-50 px-3 py-2 text-sm text-red-700">{error}</p>
      )}
    </form>
  );
}
