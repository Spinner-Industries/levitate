import { EVIDENCE_LEVELS, evidenceLevel, markdownBlocks } from "@/lib/science-library.mjs";
import { studyTypeLabel } from "@/lib/science.mjs";

const LEVEL_STYLE: Record<number, string> = {
  1: "bg-green-100 text-green-800",
  2: "bg-blue-100 text-blue-800",
  3: "bg-amber-100 text-amber-800",
  4: "bg-gray-100 text-gray-700",
};

export function Disclaimer() {
  return <p className="text-xs text-gray-500">Educational summaries of published research, not medical advice.</p>;
}

export function StudyTypeBadge({ type }: { type: string | null }) {
  const level = evidenceLevel(type);
  if (!type || !level) return null;
  return <span title={`${level.label} evidence. ${level.text}`} className={`inline-flex shrink-0 rounded-full px-2 py-0.5 text-xs font-medium ${LEVEL_STYLE[level.rank]}`}>
    {studyTypeLabel(type)}
  </span>;
}

export function EvidenceLegend() {
  return <details className="rounded-lg border border-gray-200 p-3 text-sm">
    <summary className="cursor-pointer font-medium text-gray-700">How strong is each kind of study?</summary>
    <ol className="mt-3 space-y-2">
      {EVIDENCE_LEVELS.map((level) => <li key={level.rank} className="flex flex-col gap-1 sm:flex-row sm:items-start sm:gap-3">
        <span className={`w-fit shrink-0 rounded-full px-2 py-0.5 text-xs font-medium ${LEVEL_STYLE[level.rank]}`}>{level.label}</span>
        <span className="text-gray-600">{level.text}</span>
      </li>)}
    </ol>
    <p className="mt-3 text-gray-500">A single study is one piece of evidence. Look for findings that hold up across several.</p>
  </details>;
}

type Span = { text: string; bold?: boolean; italic?: boolean };

function Spans({ spans }: { spans: Span[] }) {
  return <>{spans.map((span, index) => span.bold ? <strong key={index}>{span.text}</strong> : span.italic ? <em key={index}>{span.text}</em> : <span key={index}>{span.text}</span>)}</>;
}

/** Study details, from the Markdown subset in markdownBlocks. */
export function Markdown({ text }: { text: string }) {
  return <div className="space-y-3">
    {markdownBlocks(text).map((block, index) => block.type === "ul"
      ? <ul key={index} className="list-disc space-y-1 pl-5">{block.items.map((item, i) => <li key={i}><Spans spans={item} /></li>)}</ul>
      : <p key={index}><Spans spans={block.spans} /></p>)}
  </div>;
}
