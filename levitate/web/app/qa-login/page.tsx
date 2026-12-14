import { notFound } from "next/navigation";
import { qaLoginEnabled } from "@/lib/qa-login.mjs";
import QALoginForm from "./qa-login-form";

// Read APP_ENV per request, never at build time.
export const dynamic = "force-dynamic";

/** Staging-only sign-in for automated QA. Not served anywhere else. */
export default function QALoginPage() {
  if (!qaLoginEnabled()) notFound();
  return <QALoginForm />;
}
