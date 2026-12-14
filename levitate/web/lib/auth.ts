// Server-side auth helpers — only safe to call from Server Components and Route Handlers.
import { cookies } from "next/headers";
import type { NextResponse } from "next/server";

export const SESSION_COOKIE = "levitate_session";
const SESSION_MAX_AGE = 30 * 24 * 60 * 60;

/** Returns the JWT from the session cookie, or undefined if not signed in. */
export async function getSessionToken(): Promise<string | undefined> {
  const jar = await cookies();
  return jar.get(SESSION_COOKIE)?.value;
}

/** Starts a session: stores the API's JWT the way every sign-in path does. */
export function setSessionCookie(response: NextResponse, token: string): void {
  response.cookies.set(SESSION_COOKIE, token, {
    httpOnly: true,
    sameSite: "lax",
    path: "/",
    maxAge: SESSION_MAX_AGE,
    secure: process.env.NODE_ENV === "production",
  });
}
