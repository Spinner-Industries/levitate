/**
 * The apple-app-site-association file (ADR 060), or null when the deployment
 * names no app. APPLE_APP_IDS is a comma-separated list of `<team>.<bundle ID>`,
 * read at request time because one image runs in both staging and production.
 * @param {Record<string, string | undefined>} env
 */
export function appSiteAssociation(env = process.env) {
  const appIDs = (env.APPLE_APP_IDS ?? "")
    .split(",")
    .map((id) => id.trim())
    .filter(Boolean);
  if (appIDs.length === 0) return null;
  return {
    applinks: {
      details: [
        {
          appIDs,
          components: [
            { "/": "/i/*", comment: "Invite links (ADR 060)" },
            { "/": "/w/*", comment: "Shared sessions (ADR 060)" },
            { "/": "/t/*", comment: "Together session join codes (ADR 063)" },
          ],
        },
      ],
    },
  };
}
