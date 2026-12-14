/**
 * Where a deployment's logs and issues live, for the admin bug-report page.
 * Read on the server at request time and handed to an admin only (#3394): the
 * Grafana host is private, so it must never be built into a browser bundle.
 * Unset, as on a local stack, the page shows request IDs and issue numbers
 * without links.
 * @param {boolean} isAdmin
 * @param {Record<string, string | undefined>} env
 */
export function bugReportLinks(isAdmin, env = process.env) {
  if (!isAdmin) return { grafanaURL: "", issuesURL: "" };
  return {
    grafanaURL: env.GRAFANA_URL?.trim() ?? "",
    issuesURL: env.GITHUB_ISSUES_URL?.trim() ?? "",
  };
}
