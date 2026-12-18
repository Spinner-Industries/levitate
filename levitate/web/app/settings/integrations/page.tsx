import type { Metadata } from "next";
import { redirect } from "next/navigation";
import { getSessionToken } from "@/lib/auth";
import { signInHref } from "@/lib/sign-in-next.mjs";
import IntegrationsView from "./integrations-view";

export const metadata: Metadata = {
  title: "Integrations — Levitate",
};

/** The signed-in user's links to other services. Not admin-only. */
export default async function IntegrationsPage() {
  if (!(await getSessionToken())) redirect(signInHref("/settings/integrations"));
  return <IntegrationsView />;
}
