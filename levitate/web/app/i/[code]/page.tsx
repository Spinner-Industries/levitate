import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { api } from "@/lib/api";
import { normalizeInviteCode } from "@/lib/invite.mjs";
import CopyCodeButton from "./copy-code-button";

export const metadata: Metadata = {
  title: "You've been invited to Levitate",
  description: "Install Levitate and enter your invite code to join.",
  // An invite code is for the person it was sent to, not for search.
  robots: { index: false, follow: false },
};

// The invite landing page (ADR 060): where an invite link lands when the app
// is not installed. The code is the fallback for an App Store install, which
// drops the link, so it is shown large with a Copy button.
export default async function InvitePage({ params }: { params: Promise<{ code: string }> }) {
  const code = normalizeInviteCode((await params).code);
  if (!code) notFound();

  const appStoreURL = await api
    .getAppConfig()
    .then((config) => config.app_store_url)
    .catch(() => null);

  return (
    <div className="mx-auto max-w-md space-y-8 py-8 text-center">
      {/* eslint-disable-next-line @next/next/no-img-element */}
      <img src="/levitate-mark.png" alt="Levitate" width={96} height={96} className="mx-auto rounded-2xl" />
      <div className="space-y-2">
        <h1 className="text-3xl font-bold">You&apos;ve been invited</h1>
        <p className="text-gray-600">Install Levitate, sign in, and enter this code to join.</p>
      </div>
      <div className="flex items-center justify-center gap-3">
        <code
          data-testid="invite-code"
          className="rounded-lg bg-gray-100 px-4 py-2 font-mono text-2xl font-semibold tracking-[0.3em]"
        >
          {code}
        </code>
        <CopyCodeButton code={code} />
      </div>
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
          <a href={`/i/${code}`} className="text-blue-600 underline hover:text-blue-800">
            Open it
          </a>
        </p>
      </div>
    </div>
  );
}
