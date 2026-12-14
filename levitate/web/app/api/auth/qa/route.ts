import { NextResponse } from "next/server";
import { setSessionCookie } from "@/lib/auth";
import { qaLoginEnabled } from "@/lib/qa-login.mjs";
import { isSameOrigin } from "@/lib/same-origin.mjs";

const API_BASE =
  (process.env.API_BASE_URL ?? "http://localhost:8080") + "/levitate/v1";

// Read APP_ENV per request, never at build time.
export const dynamic = "force-dynamic";

/**
 * Staging-only: exchanges the QA secret for a session as the fixed QA user, so
 * automated QA can get past Sign in with Apple. 404 everywhere but staging.
 */
export async function POST(req: Request) {
  if (!qaLoginEnabled()) {
    return NextResponse.json({ error: "not found" }, { status: 404 });
  }
  if (!isSameOrigin(req)) {
    return NextResponse.json({ error: "same-origin request required" }, { status: 403 });
  }

  let body: { secret?: unknown };
  try {
    body = (await req.json()) as { secret?: unknown };
  } catch {
    return NextResponse.json({ error: "invalid request body" }, { status: 400 });
  }
  if (typeof body.secret !== "string" || body.secret === "") {
    return NextResponse.json({ error: "secret required" }, { status: 400 });
  }

  const upstream = await fetch(`${API_BASE}/auth/qa`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ secret: body.secret }),
  });
  if (!upstream.ok) {
    return NextResponse.json(
      { error: upstream.status === 404 ? "QA login is not enabled on the API" : "QA login failed" },
      { status: upstream.status },
    );
  }

  const { token } = (await upstream.json()) as { token: string };
  const response = NextResponse.json({ ok: true });
  setSessionCookie(response, token);
  return response;
}
