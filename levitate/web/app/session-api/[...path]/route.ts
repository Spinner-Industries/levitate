import { POSE_VERSION_HEADER } from "@/lib/api";
import { getSessionToken } from "@/lib/auth";
import { isSameOrigin } from "@/lib/same-origin.mjs";
import { NextResponse } from "next/server";

const API_BASE =
  (process.env.API_BASE_URL ?? "http://localhost:8080") + "/levitate/v1";

type RouteContext = { params: Promise<{ path: string[] }> };

async function proxy(request: Request, context: RouteContext) {
  if (!["GET", "HEAD"].includes(request.method) && !isSameOrigin(request)) {
    return NextResponse.json({ error: "same-origin request required" }, { status: 403 });
  }
  const token = await getSessionToken();
  if (!token) {
    return NextResponse.json({ error: "sign in required" }, { status: 401 });
  }

  const { path } = await context.params;
  const incomingURL = new URL(request.url);
  const upstreamURL = new URL(`${API_BASE}/${path.map(encodeURIComponent).join("/")}`);
  upstreamURL.search = incomingURL.search;

  const headers = new Headers({ Authorization: `Bearer ${token}`, ...POSE_VERSION_HEADER });
  const contentType = request.headers.get("content-type");
  if (contentType) headers.set("Content-Type", contentType);

  const method = request.method;
  const upstream = await fetch(upstreamURL, {
    method,
    headers,
    body: method === "GET" || method === "HEAD" ? undefined : await request.arrayBuffer(),
    cache: "no-store",
  });

  const responseHeaders = new Headers();
  responseHeaders.set("Cache-Control", "private, no-store");
  responseHeaders.set("X-Content-Type-Options", "nosniff");
  const upstreamContentType = upstream.headers.get("content-type");
  if (upstreamContentType) responseHeaders.set("Content-Type", upstreamContentType);
  const upstreamDisposition = upstream.headers.get("content-disposition");
  if (upstreamDisposition) responseHeaders.set("Content-Disposition", upstreamDisposition);
  return new Response(upstream.body, { status: upstream.status, headers: responseHeaders });
}

export const GET = proxy;
export const POST = proxy;
export const PUT = proxy;
export const PATCH = proxy;
export const DELETE = proxy;
