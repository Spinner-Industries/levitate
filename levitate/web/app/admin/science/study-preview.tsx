import { Markdown } from "@/app/science/science-parts";
import { studyTypeLabel } from "@/lib/science.mjs";

type PreviewStudy = {
  title: string;
  journal: string;
  published_on: string;
  study_type: string;
  population: string;
  takeaway: string;
  details: string;
  limitations: string;
  tags: string[];
};

const year = (date: string) => date.slice(0, 4);

// What users will see once the study is published: the card in a list, then
// the detail screen. Beginners read the takeaway first; details follow.
export default function StudyPreview({ study }: { study: PreviewStudy }) {
  const meta = [studyTypeLabel(study.study_type), study.journal, year(study.published_on)].filter(Boolean).join(" · ");
  return <section aria-label="Preview" className="space-y-4">
    <h2 className="text-sm font-semibold uppercase tracking-wide text-gray-400">Preview</h2>
    <div data-testid="preview-card" className="rounded-lg border bg-white p-4 shadow-sm">
      <p className="text-xs text-gray-500">{meta}</p>
      <p className="mt-1 font-semibold text-gray-900">{study.takeaway || <span className="text-gray-400">No takeaway yet</span>}</p>
      <p className="mt-1 line-clamp-2 text-sm text-gray-600">{study.title}</p>
      {study.tags.length > 0 && <p className="mt-2 flex flex-wrap gap-1">{study.tags.map((tag) => <span key={tag} className="rounded-full bg-gray-100 px-2 py-0.5 text-xs text-gray-700">{tag.replaceAll("_", " ")}</span>)}</p>}
    </div>
    <article data-testid="preview-detail" className="space-y-3 rounded-lg border bg-white p-4 text-sm shadow-sm">
      <h3 className="text-base font-semibold text-gray-900">{study.title}</h3>
      <p className="text-xs text-gray-500">{meta}</p>
      <p className="text-base font-medium text-gray-900">{study.takeaway}</p>
      {study.population && <p className="text-gray-600"><span className="font-medium text-gray-700">Who was studied:</span> {study.population}</p>}
      <div className="text-gray-800"><Markdown text={study.details} /></div>
      {study.limitations && <div className="rounded bg-amber-50 p-3 text-amber-900"><p className="font-medium">Limitations</p><p className="mt-1 whitespace-pre-line">{study.limitations}</p></div>}
    </article>
  </section>;
}
