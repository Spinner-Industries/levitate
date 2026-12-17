import type { Metadata } from "next";
import { getSessionToken } from "@/lib/auth";
import GoogleCalendarCallbackView from "./callback-view";

export const metadata: Metadata = {
  title: "Connecting Google Calendar — Levitate",
  robots: { index: false, follow: false },
};

/**
 * Where Google sends the browser back after its consent page
 * (GOOGLE_CALENDAR_REDIRECT_URI). Signed in, the page finishes the connect;
 * with no web session, as in the iOS app's sign-in sheet, it hands Google's
 * answer to the app.
 */
export default async function GoogleCalendarCallbackPage() {
  return <GoogleCalendarCallbackView signedIn={Boolean(await getSessionToken())} />;
}
