import { NextResponse } from "next/server";
import { setSessionCookie } from "@/lib/auth";
import { readJsonBody } from "@/lib/request-body.mjs";
import { isSameOrigin } from "@/lib/same-origin.mjs";

const API_BASE =
  (process.env.API_BASE_URL ?? "http://localhost:8080") + "/levitate/v1";

// Apple's identity token and code are a few KB; the API caps this at 64 KiB too.
const MAX_BODY = 64 * 1024;

export async function POST(req: Request) {
  if (!isSameOrigin(req)) {
    return NextResponse.json({ error: "same-origin request required" }, { status: 403 });
  }
  const read = await readJsonBody(req, MAX_BODY);
  if (!read.ok) {
    const error = read.status === 413 ? "request body too large" : "invalid request body";
    return NextResponse.json({ error }, { status: read.status });
  }
  const body = (read.value ?? {}) as { id_token?: unknown; authorization_code?: unknown };

  if (typeof body.id_token !== "string" || body.id_token === "") {
    return NextResponse.json({ error: "identity token required" }, { status: 400 });
  }
  if (typeof body.authorization_code !== "string" || body.authorization_code === "") {
    return NextResponse.json({ error: "authorization code required" }, { status: 400 });
  }

  const upstream = await fetch(`${API_BASE}/auth/apple`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ identity_token: body.id_token, authorization_code: body.authorization_code }),
  });

  if (!upstream.ok) {
    const text = await upstream.text();
    return NextResponse.json(
      { error: text.trim() || "Apple sign-in failed" },
      { status: upstream.status }
    );
  }

  const { token } = (await upstream.json()) as { token: string };
  const response = NextResponse.json({ ok: true });
  setSessionCookie(response, token);
  return response;
}
