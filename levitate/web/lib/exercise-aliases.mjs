// Exercise aliases (ADR 068): other names a catalog exercise family is known
// by. The admin edits them on the exercise page, finds exercises by them, and
// reviews the catalog cleaner's family `modify` suggestions with
// {add_aliases}.

export const MAX_ALIAS_LENGTH = 40;

/** The API's key: lowercase, letters and digits only, so "RDL" and "R.D.L." are one. */
export function aliasKey(text) {
  return String(text ?? "").toLowerCase().replace(/[^a-z0-9]/g, "");
}

/**
 * Adds a typed alias to the editor's list, trimmed and single-spaced. One the
 * list already has under another spelling is no change; one that is empty,
 * too long or the exercise's own name is an error.
 */
export function addAlias(aliases, input, familyName) {
  const alias = String(input ?? "").trim().replace(/\s+/g, " ");
  if (!alias) return { aliases, error: "" };
  const key = aliasKey(alias);
  if (!key) return { aliases, error: "An alias needs a letter or a digit." };
  if (alias.length > MAX_ALIAS_LENGTH) return { aliases, error: `An alias is at most ${MAX_ALIAS_LENGTH} characters.` };
  if (key === aliasKey(familyName)) return { aliases, error: "That is the exercise's own name." };
  if (aliases.some((existing) => aliasKey(existing) === key)) return { aliases, error: "" };
  return { aliases: [...aliases, alias], error: "" };
}

export function removeAlias(aliases, alias) {
  return aliases.filter((existing) => existing !== alias);
}

/** The 409 body of a family PATCH: {family_id, name} when another exercise has the name. */
export function aliasConflict(body) {
  try {
    const parsed = JSON.parse(body);
    return parsed?.error === "alias_conflict" && parsed.family_id ? { familyId: parsed.family_id, name: parsed.name ?? "" } : null;
  } catch {
    return null;
  }
}

/**
 * The exercise that already has a conflicting name, for the editor's message
 * and link: the family's name and a catalog version to open. A family the
 * admin can't list (soft-deleted) has neither.
 */
export function aliasConflictTarget(conflict, families) {
  const family = families.find((f) => f.id === conflict.familyId);
  const version = family?.versions?.find((v) => !v.is_custom) ?? family?.versions?.[0];
  return { familyName: family?.name ?? null, exerciseId: version?.exercise_id ?? null };
}

/** The editor's message for a conflict. */
export function aliasConflictMessage(conflict, target) {
  const owner = target.familyName ? target.familyName : "an exercise that is no longer listed";
  return `“${conflict.name}” is already the name or an alias of ${owner}.`;
}

/** Whether any alias contains the lowercased search query. */
export function aliasesMatch(aliases, query) {
  return !!query && (aliases ?? []).some((alias) => alias.toLowerCase().includes(query));
}

/** A family `modify` that adds aliases. */
export function isAliasSuggestion(row) {
  return row?.entity_type === "family" && row.operation === "modify" &&
    Array.isArray(row.payload?.add_aliases) && row.payload.add_aliases.length > 0;
}

/** The suggestion's exercise name and proposed aliases; null for any other suggestion. */
export function aliasSuggestion(row, families) {
  if (!isAliasSuggestion(row)) return null;
  const family = families.find((f) => f.id === row.entity_id);
  return {
    familyName: family?.name ?? row.entity_id?.slice(0, 8) ?? "",
    aliases: row.payload.add_aliases.map(String),
    existing: family?.aliases ?? [],
  };
}
