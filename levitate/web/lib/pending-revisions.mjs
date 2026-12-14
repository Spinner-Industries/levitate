// The pending movement edits queue on /admin/review (#2816): member-submitted
// revisions waiting for an admin, each linking to its diff view.

const FIELDS = [
  { label: "Notes", proposed: "description", current: "current_notes" },
  { label: "Instructions", proposed: "instructions", current: "current_instructions" },
  { label: "Common mistakes", proposed: "common_mistakes", current: "current_common_mistakes" },
  { label: "Cues", proposed: "cues", current: "current_cues" },
];

function normal(value) {
  if (Array.isArray(value)) return value.map((step) => String(step).trim()).filter(Boolean).join("\n");
  return (value ?? "").trim();
}

/** Labels of the fields a revision changes, in the editor's order. */
export function changedFields(revision) {
  return FIELDS.filter((field) => normal(revision[field.proposed]) !== normal(revision[field.current])).map((field) => field.label);
}

/** Rows for the queue, oldest first so the longest-waiting edit is on top. */
export function pendingEditRows(revisions) {
  return [...(revisions ?? [])]
    .sort((a, b) => a.created_at.localeCompare(b.created_at))
    .map((revision) => ({
      id: revision.id,
      href: `/admin/review/${revision.id}`,
      movement: revision.movement_name,
      submitter: revision.submitter_name || "Unknown",
      summary: revision.change_summary?.trim() || "—",
      changed: changedFields(revision),
      createdAt: revision.created_at,
    }));
}
