// The stat cards on /contributors/[userId] (#2891). The API sends camelCase
// keys (db.ContributorReputation); reading snake_case left both edit counts blank.

/** Display values for a contributor's reputation body. */
export function reputationStats(reputation) {
  const score = reputation.score ?? 0;
  return {
    score: `${score > 0 ? "+" : ""}${score}`,
    scoreColor: score > 0 ? "text-green-600" : score < 0 ? "text-red-600" : "text-gray-700",
    acceptedEdits: reputation.acceptedEdits ?? 0,
    rejectedEdits: reputation.rejectedEdits ?? 0,
  };
}
