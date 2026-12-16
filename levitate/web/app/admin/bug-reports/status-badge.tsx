import { BugReportKind, BugReportStatus } from "@/lib/api";

const STATUS_CLASSES: Record<BugReportStatus, string> = {
  new: "bg-blue-100 text-blue-800",
  triaged: "bg-green-100 text-green-800",
  duplicate: "bg-amber-100 text-amber-800",
  dismissed: "bg-gray-100 text-gray-700",
};

const KIND_CLASSES: Record<BugReportKind, string> = {
  bug: "bg-red-100 text-red-800",
  idea: "bg-purple-100 text-purple-800",
};

export function BugReportKindBadge({ kind }: { kind: BugReportKind }) {
  return <span className={`rounded px-2 py-0.5 text-xs font-medium ${KIND_CLASSES[kind] ?? KIND_CLASSES.bug}`}>{kind}</span>;
}

export function BugReportStatusBadge({ status }: { status: BugReportStatus }) {
  return <span className={`rounded px-2 py-0.5 text-xs font-medium ${STATUS_CLASSES[status] ?? STATUS_CLASSES.dismissed}`}>{status}</span>;
}
