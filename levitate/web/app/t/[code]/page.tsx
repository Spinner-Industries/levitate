import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { appStoreURL, normalizeTogetherCode } from "@/lib/together.mjs";
import CopyCodeButton from "../../i/[code]/copy-code-button";

export const metadata: Metadata = {
  title: "Work out together on Levitate",
  description: "Open Levitate and enter the code to join the session.",
  // A session code is for the people it was shared with, not for search.
  robots: { index: false, follow: false },
};

// Read APP_STORE_URL per request, never at build time.
export const dynamic = "force-dynamic";

// The together-session join page (ADR 063): where a /t/<code> link or QR
// lands when the app is not installed. Like the invite page it shows the
// code large, to type in after an App Store install drops the link. It shows
// nothing about the session and makes no API call.
export default async function TogetherJoinPage({ params }: { params: Promise<{ code: string }> }) {
  const code = normalizeTogetherCode((await params).code);
  if (!code) notFound();
  const storeURL = appStoreURL();

  return (
    <div className="mx-auto max-w-md space-y-8 py-8 text-center">
      {/* eslint-disable-next-line @next/next/no-img-element */}
      <img src="/levitate-mark.png" alt="Levitate" width={96} height={96} className="mx-auto rounded-2xl" />
      <div className="space-y-2">
        <h1 className="text-3xl font-bold">Work out together</h1>
        <p className="text-gray-600">Open Levitate and enter this code to join the session.</p>
      </div>
      <div className="flex items-center justify-center gap-3">
        <code
          data-testid="together-code"
          className="rounded-lg bg-gray-100 px-4 py-2 font-mono text-4xl font-semibold tracking-[0.3em]"
        >
          {code}
        </code>
        <CopyCodeButton code={code} />
      </div>
      <div className="space-y-3">
        <a
          href={`/t/${code}`}
          className="block rounded-lg bg-black px-4 py-3 font-medium text-white hover:bg-gray-800"
        >
          Open in Levitate
        </a>
        {storeURL && (
          <p className="text-sm text-gray-600">
            Don&apos;t have the app?{" "}
            <a href={storeURL} className="text-blue-600 underline hover:text-blue-800">
              Download on the App Store
            </a>
          </p>
        )}
      </div>
    </div>
  );
}
