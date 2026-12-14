import { NextResponse } from "next/server";
import { isSameOrigin } from "@/lib/same-origin.mjs";

const COOKIE_NAME = "levitate_session";

export async function POST(req: Request) {
  if (!isSameOrigin(req)) {
    return NextResponse.json({ error: "same-origin request required" }, { status: 403 });
  }
  const response = NextResponse.json({ ok: true });
  response.cookies.set(COOKIE_NAME, "", {
    httpOnly: true,
    sameSite: "lax",
    path: "/",
    maxAge: 0,
  });
  return response;
}
