import { api } from "@/lib/api";
import { getSessionToken } from "@/lib/auth";
import { bugReportLinks } from "@/lib/bug-report-links.mjs";
import BugReportDetail from "./bug-report-detail";

// Read GRAFANA_URL and GITHUB_ISSUES_URL per request, never at build time.
export const dynamic = "force-dynamic";

export default async function AdminBugReportPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  const token = await getSessionToken();
  const isAdmin = token
    ? await api.getOwnRole(token).then((role) => role === "admin", () => false)
    : false;
  return <BugReportDetail id={id} {...bugReportLinks(isAdmin)} />;
}
