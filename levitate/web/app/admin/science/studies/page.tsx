"use client";

import { useEffect, useState } from "react";
import CatalogTable, { CatalogColumn, CatalogFilter } from "@/app/admin/catalog-table";
import ScienceTabs from "@/app/admin/science/science-tabs";
import { api, Study } from "@/lib/api";
import { draftBadge, publishProblems, studyForm, studyTypeLabel } from "@/lib/science.mjs";

const STATUS_BADGE: Record<Study["status"], string> = {
  draft: "bg-amber-100 text-amber-800",
  published: "bg-green-100 text-green-800",
  archived: "bg-gray-100 text-gray-700",
};

const COLUMNS: CatalogColumn<Study>[] = [
  { key: "name", label: "Title", group: "Paper", value: (row) => row.title, required: true },
  { key: "status", label: "Status", group: "Review", value: (row) => row.status, render: (row) => {
    const draft = draftBadge(row);
    return <span className="inline-flex flex-wrap gap-1">
      <span className={`rounded px-2 py-0.5 text-xs font-medium ${STATUS_BADGE[row.status]}`}>{row.status}</span>
      {draft && <span title={row.draft_state === "failed" ? row.draft_error ?? undefined : undefined} className={`rounded px-2 py-0.5 text-xs font-medium ${draft.className}`}>{draft.label}</span>}
    </span>;
  } },
  { key: "ai_drafted", label: "AI drafted", group: "Review", value: (row) => row.ai_drafted },
  { key: "study_type", label: "Design", group: "Paper", value: (row) => studyTypeLabel(row.study_type) || null },
  { key: "journal", label: "Journal", group: "Paper", value: (row) => row.journal },
  { key: "published_on", label: "Paper date", group: "Paper", value: (row) => row.published_on },
  { key: "tags", label: "Tags", group: "Review", value: (row) => row.tags.join(", ") },
  { key: "identifier", label: "DOI / PMID", group: "Paper", value: (row) => row.doi ?? row.pmid },
  { key: "updated_at", label: "Updated", group: "Review", value: (row) => new Date(row.updated_at).getTime(), render: (row) => new Date(row.updated_at).toLocaleDateString() },
];

const FILTERS: CatalogFilter<Study>[] = [
  { key: "status", label: "Statuses", value: (row) => row.status },
  { key: "draft_state", label: "Draft queue", value: (row) => draftBadge(row)?.label ?? "" },
  { key: "study_type", label: "Designs", value: (row) => row.study_type ?? "" },
];

// A draft can only be published once it meets the publish requirements.
const gaps = (row: Study) => (row.status === "published" ? [] : publishProblems(studyForm(row)));

export default function AdminStudiesPage() {
  const [rows, setRows] = useState<Study[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  useEffect(() => {
    api.listAdminStudies()
      .then(setRows)
      .catch((reason) => setError(reason instanceof Error ? reason.message : "Failed to load studies."))
      .finally(() => setLoading(false));
  }, []);

  return <div className="space-y-5">
    <ScienceTabs />
    {loading ? <div className="h-40 animate-pulse rounded-lg bg-gray-100" /> : error ? <p className="text-red-600">{error}</p> : <CatalogTable
      rows={rows}
      columns={COLUMNS}
      defaultColumns={["name", "status", "study_type", "published_on", "tags", "updated_at"]}
      filters={FILTERS}
      gaps={gaps}
      searchText={(row) => `${row.title} ${row.journal} ${row.takeaway} ${row.doi ?? ""} ${row.pmid ?? ""}`}
      storageKey="levitate_admin_study_columns"
      editHref={(row) => `/admin/science/${row.id}`}
      emptyText="No studies yet. Draft one from Recent papers."
    />}
  </div>;
}
