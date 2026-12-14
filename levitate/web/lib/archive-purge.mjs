// A purge is refused with 409 when the original delete left a copy of the name
// behind, because purging then would claim a trademark removal that did not
// happen. Turning those raw counts into something an admin can act on is the
// only real logic in the archive page, so it lives here and is tested directly.

/**
 * Build the message for a 409 archive-purge response.
 *
 * `catalog_deletions` is inverted relative to the other keys: the API sets it
 * to 1 when the deletion's audit row is *missing*, not when rows remain. It
 * therefore describes a bookkeeping failure rather than a leftover snapshot,
 * and is reported separately.
 *
 * @param {Record<string, number> | undefined} offendingCounts
 * @returns {string}
 */
export function purgeBlockedMessage(offendingCounts) {
  const counts = offendingCounts ?? {};
  if ((counts.catalog_deletions ?? 0) > 0) {
    return "Blocked: this deletion has no audit row, so the purge cannot be recorded.";
  }
  const offenders = Object.entries(counts)
    .filter(([, count]) => count > 0)
    .map(([table, count]) => `${table.replaceAll("_", " ")}: ${count}`)
    .join(", ");
  return offenders
    ? `Blocked: the name still appears in ${offenders}. Purging now would not remove it.`
    : "Blocked: this delete did not fully resolve its snapshots.";
}
