/**
 * Who runs this deployment, for the legal and support pages (#3374). Read at
 * request time because one image runs in both staging and production. Unset,
 * the pages name no one: a placeholder name and no support address.
 * @param {Record<string, string | undefined>} env
 */
export function operatorDetails(env = process.env) {
  return {
    name: env.OPERATOR_NAME?.trim() || "[operator name not configured]",
    supportEmail: env.SUPPORT_EMAIL?.trim() || null,
  };
}
