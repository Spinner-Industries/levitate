// Each entity type's suggestion queue lives under its own admin heading.
export const SUGGESTIONS_HREF = {
  movement: "/admin/review/suggestions",
  exercise: "/admin/exercises/suggestions",
  workout: "/admin/workouts/suggestions",
  // Family relinks onto movement patterns (ADR 041), under Exercises.
  family: "/admin/exercises/family-suggestions",
};

/** Pending suggestion counts per entity type, for the admin sidebar. */
export function pendingCounts(rows) {
  const counts = { movement: 0, exercise: 0, workout: 0, family: 0 };
  for (const row of rows) if (row.status === "pending" && row.entity_type in counts) counts[row.entity_type]++;
  return counts;
}

/**
 * The status the review queue opens on. Approved and rejected suggestions stay
 * a filter choice away: rejected ones are kept in the database because the
 * catalog cleaner reads them (?status=rejected) to avoid proposing the same
 * change again, so deleting them would re-post them.
 */
export const DEFAULT_SUGGESTION_STATUS = "pending";

/** The queue's one-line description; older suggestions have no summary. */
export function suggestionTitle(row) {
  return row.summary || `${row.operation} ${row.entity_id?.slice(0, 8) ?? "new"}`;
}

export function suggestionSearchText(row) {
  return [row.operation, row.summary, row.rationale, adviceText(row)].filter(Boolean).join(" ");
}

/** Shown beside an advise suggestion: approving it changes nothing. */
export const ADVISORY_HELP = "Advisory: make this change in the editor. Acknowledging it records that you have.";

/** An advise suggestion is acknowledged rather than approved; nothing is applied. */
export function approveLabel(operation) {
  return operation === "advise" ? "Acknowledge" : "Approve suggestion";
}

/** One-line "field: current → proposed" for an advise suggestion, "" otherwise. */
export function adviceText(row) {
  if (row.operation !== "advise" || !row.payload) return "";
  const { field, current, proposed } = row.payload;
  return `${field}: ${current ?? "(none)"} → ${proposed}`;
}

/**
 * The suggestion the detail page opens after one is approved or rejected, or
 * null when the queue is empty. `queue` is the pending list as it stood when
 * the page loaded (it still holds the reviewed suggestion, which fixes our
 * place in it); `pendingNow` is the list re-read after the action, so nothing
 * reviewed meanwhile is offered. The reviewer carries on down the queue from
 * where they were and wraps to the top for anything they skipped.
 */
export function nextPendingSuggestion(queue, currentId, pendingNow) {
  const pending = new Set(pendingNow.filter((row) => row.status === "pending" && row.id !== currentId).map((row) => row.id));
  const position = queue.findIndex((row) => row.id === currentId);
  const ordered = [...queue.slice(position + 1), ...queue.slice(0, Math.max(position, 0)), ...pendingNow];
  return ordered.find((row) => pending.has(row.id))?.id ?? null;
}

/** What the next suggestion's page says about the one just reviewed. */
export function reviewedMessage(outcome) {
  return ["approved", "acknowledged", "rejected"].includes(outcome) ? `Previous suggestion ${outcome}. This is the next pending one.` : "";
}

/** Suggestions a bulk approve applies: every pending one, whatever its confidence. */
export function approvableSuggestions(rows) {
  return rows.filter((row) => row.status === "pending");
}

/** The judgment calls among them, which the bulk approve asks to confirm. */
export function judgmentSuggestions(rows) {
  return approvableSuggestions(rows).filter((row) => row.confidence !== "mechanical");
}

/**
 * What the bulk bar asks before it acts, or "" when no confirmation is needed.
 * Approve only asks when a judgment call is selected; reject always asks.
 * Shown inline: a native window.confirm is silently cancelled wherever dialogs
 * are suppressed, which made the buttons look dead.
 */
export function bulkConfirmMessage(action, rows) {
  const plural = (count) => `${count} suggestion${count === 1 ? "" : "s"}`;
  if (action === "reject") return `Reject ${plural(rows.length)}?`;
  const judgment = judgmentSuggestions(rows).length;
  if (!judgment) return "";
  return `Approve ${plural(approvableSuggestions(rows).length)}? ${judgment} ${judgment === 1 ? "is a judgment call" : "are judgment calls"} and will be applied as proposed (merges keep the suggested winner).`;
}

/** The bulk-approve result line, naming each suggestion that failed and why. */
export function bulkApproveMessage(approvedCount, failures) {
  return bulkMessage("Approved", approvedCount, failures);
}

/** A bulk action's summary; each failure is listed on its own by bulkFailures. */
export function bulkMessage(verb, doneCount, failures) {
  const summary = `${verb} ${doneCount} suggestion${doneCount === 1 ? "" : "s"}.`;
  return failures.length ? `${summary} ${failures.length} failed and stay in the list:` : summary;
}

/** One line per suggestion a bulk action could not apply, with the API's reason (#3260). */
export function bulkFailures(failures) {
  return failures.map(({ row, reason }) => ({ id: row.id, title: suggestionTitle(row), reason }));
}

export function diffFields(operation, current, payload) {
  return Object.entries(payload)
    .filter(([field, proposed]) => operation === "merge" || JSON.stringify(current?.[field]) !== JSON.stringify(proposed))
    .map(([field, proposed]) => operation === "merge" ? { field, proposed } : { field, current: current?.[field], proposed });
}

// Fields the diff view never shows: identity and bookkeeping columns that no
// suggestion changes and that would only bury the real edits.
const HIDDEN_FIELDS = new Set(["id", "created_at", "updated_at", "deleted_at", "created_by", "updated_by"]);

/**
 * The fields to render for a suggestion, each as a before/after pair.
 *
 * - add: nothing before, the payload after.
 * - modify / merge: the base row's value before, the payload's after. Merge
 *   keeps every payload field (the resolved row) even when unchanged, so the
 *   reviewer sees the whole surviving row; modify drops unchanged fields.
 * - delete / approve: the row as it stands, with nothing (delete) or the same
 *   value (approve) after — the payload is dispatch parameters, not fields.
 * - advise: the one free-text field it names, with the current and proposed
 *   text the reviewer wrote — the field need not be a column of the row.
 */
export function suggestionFields(operation, base, payload) {
  if (operation === "advise") {
    return [{ field: payload?.field ?? "", before: payload?.current ?? null, after: payload?.proposed }];
  }
  if (operation === "delete" || operation === "approve") {
    return Object.entries(base ?? {})
      .filter(([field]) => !HIDDEN_FIELDS.has(field))
      .map(([field, value]) => ({ field, before: value, after: operation === "delete" ? undefined : value }));
  }
  const before = operation === "add" ? null : base;
  return diffFields(operation === "merge" ? "merge" : "modify", before, payload ?? {})
    .map(({ field, proposed }) => ({ field, before: before?.[field], after: proposed }));
}

/**
 * Renders a field value as the lines a diff compares; empty values have none.
 * A list of plain values (instructions, equipment) is one item per line, so
 * appending an item is one added line rather than a JSON comma change.
 */
export function valueLines(value) {
  if (value == null || value === "") return [];
  if (Array.isArray(value) && value.every((item) => item == null || typeof item !== "object")) {
    return value.flatMap((item) => String(item ?? "").split("\n"));
  }
  const text = typeof value === "object" ? JSON.stringify(value, null, 2) : String(value);
  return text.split("\n");
}

// Longest-common-subsequence edit script over two token arrays, as a list of
// ["equal" | "remove" | "add", token] steps. Fields are small, so O(n·m) is fine.
function editScript(a, b) {
  const rows = a.length + 1;
  const cols = b.length + 1;
  const lcs = Array.from({ length: rows }, () => new Array(cols).fill(0));
  for (let i = a.length - 1; i >= 0; i--) {
    for (let j = b.length - 1; j >= 0; j--) {
      lcs[i][j] = a[i] === b[j] ? lcs[i + 1][j + 1] + 1 : Math.max(lcs[i + 1][j], lcs[i][j + 1]);
    }
  }
  const steps = [];
  let i = 0;
  let j = 0;
  while (i < a.length && j < b.length) {
    if (a[i] === b[j]) { steps.push(["equal", a[i]]); i++; j++; }
    else if (lcs[i + 1][j] >= lcs[i][j + 1]) steps.push(["remove", a[i++]]);
    else steps.push(["add", b[j++]]);
  }
  while (i < a.length) steps.push(["remove", a[i++]]);
  while (j < b.length) steps.push(["add", b[j++]]);
  return steps;
}

/**
 * Word-level highlight for a changed line pair: segments for each side,
 * marked `changed` where the text differs.
 */
export function diffWords(before, after) {
  const tokenize = (text) => text.match(/\s+|\w+|[^\s\w]/g) ?? [];
  const left = [];
  const right = [];
  const push = (side, text, changed) => {
    const last = side[side.length - 1];
    if (last && last.changed === changed) last.text += text;
    else side.push({ text, changed });
  };
  for (const [op, token] of editScript(tokenize(before), tokenize(after))) {
    if (op !== "add") push(left, token, op === "remove");
    if (op !== "remove") push(right, token, op === "add");
  }
  return { left, right };
}

/**
 * GitHub-style split diff of two values. Each row has a `left` and `right`
 * cell ({ num, text, type, segments? }) or null where that side has no line.
 * Removed and added runs between unchanged lines are paired row by row, and a
 * paired line carries word-level `segments`.
 */
export function splitDiff(before, after) {
  const rows = [];
  let leftNum = 0;
  let rightNum = 0;
  let removed = [];
  let added = [];
  const flush = () => {
    for (let k = 0; k < Math.max(removed.length, added.length); k++) {
      const left = removed[k] ?? null;
      const right = added[k] ?? null;
      if (left && right) {
        const words = diffWords(left.text, right.text);
        left.segments = words.left;
        right.segments = words.right;
      }
      rows.push({ left, right });
    }
    removed = [];
    added = [];
  };
  for (const [op, text] of editScript(valueLines(before), valueLines(after))) {
    if (op === "equal") {
      flush();
      rows.push({ left: { num: ++leftNum, text, type: "equal" }, right: { num: ++rightNum, text, type: "equal" } });
    } else if (op === "remove") removed.push({ num: ++leftNum, text, type: "remove" });
    else added.push({ num: ++rightNum, text, type: "add" });
  }
  flush();
  return rows;
}

/**
 * The same diff as a unified list, GitHub-style: each changed run lists all of
 * its removed lines before its added lines, and unchanged lines appear once.
 */
export function unifiedDiff(before, after) {
  const result = [];
  let pendingAdds = [];
  for (const { left, right } of splitDiff(before, after)) {
    if (left?.type === "equal") {
      result.push(...pendingAdds);
      pendingAdds = [];
      result.push({ ...left, oldNum: left.num, newNum: right.num });
      continue;
    }
    if (left) result.push({ ...left, oldNum: left.num, newNum: null });
    if (right) pendingAdds.push({ ...right, oldNum: null, newNum: right.num });
  }
  result.push(...pendingAdds);
  return result;
}

/** Added and removed line counts for a field, for its header. */
export function diffStats(before, after) {
  let additions = 0;
  let deletions = 0;
  for (const { left, right } of splitDiff(before, after)) {
    if (left?.type === "remove") deletions++;
    if (right?.type === "add") additions++;
  }
  return { additions, deletions };
}
