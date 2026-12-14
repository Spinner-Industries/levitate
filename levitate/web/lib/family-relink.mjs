// Family relink suggestions (ADR 041): the catalog cleaner proposes moving an
// exercise family from an exercise-like movement onto a movement pattern, as a
// family `modify` with payload {movement_id}. The queue names the family and
// both movements so the admin needn't look ids up.

/** A family `modify` that moves the family to another movement. */
export function isFamilyRelink(row) {
  return row?.entity_type === "family" && row.operation === "modify" && !!row.payload?.movement_id;
}

/**
 * The relink's family and its from and to movement names, falling back to a
 * short id for what isn't loaded; null for any other suggestion. The from
 * movement is the family's current one, so it is the destination once the
 * relink is approved.
 */
export function familyRelink(row, families, movements) {
  if (!isFamilyRelink(row)) return null;
  const family = families.find((f) => f.id === row.entity_id);
  const fromId = family?.movement_id ?? null;
  const toId = row.payload.movement_id;
  const movementName = (id) => movements.find((m) => m.id === id)?.name ?? null;
  return {
    familyName: family?.name ?? row.entity_id?.slice(0, 8) ?? "",
    fromMovement: family?.movement_name ?? movementName(fromId) ?? fromId?.slice(0, 8) ?? "",
    toMovement: movementName(toId) ?? toId.slice(0, 8),
  };
}

/** "Romanian Deadlift → Hip Hinge". */
export function familyRelinkText(relink) {
  return relink ? `${relink.fromMovement} → ${relink.toMovement}` : "";
}
