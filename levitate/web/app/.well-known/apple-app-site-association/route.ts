import { NextResponse } from "next/server";
import { appSiteAssociation } from "@/lib/app-site-association.mjs";

// Read APPLE_APP_IDS per request, never at build time.
export const dynamic = "force-dynamic";

/**
 * Universal links (ADR 060). Apple fetches this without following redirects
 * and wants JSON. A deployment with no app IDs configured serves a 404.
 */
export function GET() {
  const aasa = appSiteAssociation();
  if (!aasa) {
    return NextResponse.json({ error: "not found" }, { status: 404 });
  }
  return NextResponse.json(aasa);
}
