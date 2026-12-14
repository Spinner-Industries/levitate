// The public Science library (epic #1630): /science and /science/[id].
import { studyTypeLabel } from "./science.mjs";

/**
 * Roughly how much weight each study design can bear, strongest first, so a
 * beginner can weigh a finding. Rank 1 is strongest.
 */
export const EVIDENCE_LEVELS = [
  { rank: 1, label: "Strongest", types: ["meta_analysis", "systematic_review"], text: "Meta-analyses and systematic reviews pool many studies, so one odd result carries less weight." },
  { rank: 2, label: "Strong", types: ["rct"], text: "Randomised controlled trials assign people to groups at random, which is the best way to test cause and effect." },
  { rank: 3, label: "Moderate", types: ["cohort", "cross_sectional", "case_series"], text: "Observational studies watch people without changing what they do. They show links, not proof of cause." },
  { rank: 4, label: "Weakest", types: ["narrative_review", "other"], text: "Narrative reviews are expert overviews without a systematic search, so they can reflect the authors' picks." },
];

export function evidenceLevel(type) {
  return EVIDENCE_LEVELS.find((level) => level.types.includes(type)) ?? null;
}

export function tagLabel(tag) {
  const words = tag.replaceAll("_", " ");
  return words.charAt(0).toUpperCase() + words.slice(1);
}

/** The study at a glance, leaving out what the paper did not report. */
export function studyGlance(study) {
  const facts = [{ label: "Design", value: studyTypeLabel(study.study_type) }];
  if (study.population) facts.push({ label: "Who was studied", value: study.population });
  if (study.sample_size != null) facts.push({ label: "Participants", value: study.sample_size.toLocaleString("en-US") });
  if (study.duration_weeks != null) facts.push({ label: "Duration", value: `${study.duration_weeks} week${study.duration_weeks === 1 ? "" : "s"}` });
  return facts.filter((fact) => fact.value);
}

/** @typedef {{ text: string, bold?: boolean, italic?: boolean }} Span */
/** @typedef {{ type: "p", spans: Span[] } | { type: "ul", items: Span[][] }} Block */

/**
 * **bold** and *italic* spans; everything else stays literal text.
 * @param {string} text
 * @returns {Span[]}
 */
function spans(text) {
  /** @type {Span[]} */
  const out = [];
  const pattern = /\*\*(.+?)\*\*|\*(.+?)\*/g;
  let last = 0;
  for (const match of text.matchAll(pattern)) {
    if (match.index > last) out.push({ text: text.slice(last, match.index) });
    out.push(match[1] !== undefined ? { text: match[1], bold: true } : { text: match[2], italic: true });
    last = match.index + match[0].length;
  }
  if (last < text.length) out.push({ text: text.slice(last) });
  return out;
}

/**
 * The small Markdown subset study details use, as data for React to render:
 * paragraphs, "-" / "*" lists, headings (shown as bold paragraphs), bold and
 * italic. Nothing is ever turned into HTML.
 * @param {string} markdown
 * @returns {Block[]}
 */
export function markdownBlocks(markdown) {
  /** @type {Block[]} */
  const blocks = [];
  for (const chunk of markdown.split(/\n\s*\n/)) {
    const lines = chunk.split("\n").map((line) => line.trim()).filter(Boolean);
    /** @type {string[]} */
    let paragraph = [];
    /** @type {Span[][] | null} */
    let list = null;
    const flush = () => {
      if (paragraph.length) blocks.push({ type: "p", spans: spans(paragraph.join(" ")) });
      paragraph = [];
      if (list) blocks.push({ type: "ul", items: list });
      list = null;
    };
    for (const line of lines) {
      const item = line.match(/^[-*]\s+(.*)$/);
      const heading = line.match(/^#{1,6}\s+(.*)$/);
      if (item) {
        if (paragraph.length) { blocks.push({ type: "p", spans: spans(paragraph.join(" ")) }); paragraph = []; }
        (list ??= []).push(spans(item[1]));
      } else if (heading) {
        flush();
        blocks.push({ type: "p", spans: [{ text: heading[1], bold: true }] });
      } else {
        if (list) { blocks.push({ type: "ul", items: list }); list = null; }
        paragraph.push(line);
      }
    }
    flush();
  }
  return blocks;
}
