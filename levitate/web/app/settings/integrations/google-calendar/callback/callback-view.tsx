"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useRef, useState } from "react";
import { api } from "@/lib/api";
import { appCallbackURL, callbackFailure, callbackRequest } from "@/lib/integrations.mjs";

export default function GoogleCalendarCallbackView({ signedIn }: { signedIn: boolean }) {
  const router = useRouter();
  const [failure, setFailure] = useState<string | null>(null);
  const sent = useRef(false);

  useEffect(() => {
    // Google's answer is spent once; a second request would be refused.
    if (sent.current) return;
    sent.current = true;
    const search = window.location.search;
    if (!signedIn) {
      window.location.replace(appCallbackURL("google_calendar", search));
      return;
    }
    api
      .send(callbackRequest("google_calendar", search))
      .then((res) => {
        if (res.ok) router.replace("/settings/integrations?provider=google_calendar&result=connected");
        else setFailure(callbackFailure(res.status, res.text));
      })
      .catch(() => setFailure(callbackFailure(0, "")));
  }, [signedIn, router]);

  return (
    <div className="space-y-4">
      <h1 className="text-2xl font-bold">Google Calendar</h1>
      {failure ? (
        <p role="alert" className="text-red-700">{failure}</p>
      ) : signedIn ? (
        <p role="status">Connecting your Google Calendar…</p>
      ) : (
        <p role="status">
          Finishing in the Levitate app… If nothing happens, sign in on this site and connect Google Calendar again from Integrations.
        </p>
      )}
      <Link href="/settings/integrations" className="text-sm underline">
        Back to Integrations
      </Link>
    </div>
  );
}
