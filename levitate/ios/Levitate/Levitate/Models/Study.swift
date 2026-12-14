import Foundation

/// A published Science library study (epic #1630): a reviewed, plain-language
/// summary of one paper. There is no abstract; abstracts are never shown.
struct Study: Identifiable, Decodable, Hashable {
    let id: String
    let doi: String?
    let pmid: String?
    let title: String
    let authors: [String]
    let journal: String
    /// "YYYY-MM-DD"
    let publishedOn: String
    let articleURL: String
    let openAccessURL: String?
    /// "meta_analysis" | "systematic_review" | "rct" | "cohort" |
    /// "cross_sectional" | "case_series" | "narrative_review" | "other"
    let studyType: String?
    let population: String
    let sampleSize: Int?
    let durationWeeks: Double?
    let takeaway: String
    /// Markdown, for an experienced lifter.
    let details: String
    let limitations: String
    let tags: [String]

    enum CodingKeys: String, CodingKey {
        case id, doi, pmid, title, authors, journal, population, takeaway, details, limitations, tags
        case publishedOn = "published_on"
        case articleURL = "article_url"
        case openAccessURL = "open_access_url"
        case studyType = "study_type"
        case sampleSize = "sample_size"
        case durationWeeks = "duration_weeks"
    }

    static let disclaimer = "Educational summaries of published research, not medical advice."

    var typeLabel: String? { studyType.flatMap(Self.typeLabels) }

    static func typeLabels(_ type: String) -> String? {
        switch type {
        case "meta_analysis": return "Meta-analysis"
        case "systematic_review": return "Systematic review"
        case "rct": return "Randomised controlled trial"
        case "cohort": return "Cohort study"
        case "cross_sectional": return "Cross-sectional study"
        case "case_series": return "Case series"
        case "narrative_review": return "Narrative review"
        case "other": return "Other"
        default: return nil
        }
    }

    var evidence: EvidenceLevel? { studyType.flatMap(EvidenceLevel.init(studyType:)) }

    var year: String { String(publishedOn.prefix(4)) }

    /// Journal and year, e.g. "Sports Med · 2024".
    var source: String { [journal, year].filter { !$0.isEmpty }.joined(separator: " · ") }

    var displayAuthors: String {
        authors.count > 3 ? authors.prefix(3).joined(separator: ", ") + " et al." : authors.joined(separator: ", ")
    }

    var paperURL: URL? { Self.webURL(articleURL) }
    var freeVersionURL: URL? { openAccessURL.flatMap(Self.webURL) }

    /// Only http(s) links open in Safari; anything else is dropped.
    private static func webURL(_ string: String) -> URL? {
        guard let url = URL(string: string), ["http", "https"].contains(url.scheme?.lowercased()) else { return nil }
        return url
    }

    /// The study at a glance, leaving out what the paper did not report.
    var glance: [GlanceFact] {
        var facts: [GlanceFact] = []
        if let typeLabel { facts.append(GlanceFact(label: "Design", value: typeLabel)) }
        if !population.isEmpty { facts.append(GlanceFact(label: "Who was studied", value: population)) }
        if let sampleSize { facts.append(GlanceFact(label: "Participants", value: sampleSize.formatted())) }
        if let durationWeeks {
            let weeks = durationWeeks.formatted(.number.precision(.fractionLength(0...1)))
            facts.append(GlanceFact(label: "Duration", value: durationWeeks == 1 ? "1 week" : "\(weeks) weeks"))
        }
        return facts
    }

    static func tagLabel(_ tag: String) -> String {
        let words = tag.replacingOccurrences(of: "_", with: " ")
        return words.prefix(1).uppercased() + words.dropFirst()
    }

    /// `details` as paragraphs for `Text`, which shows inline Markdown but
    /// not blocks: list items become "•" lines and headings bold lines.
    var detailParagraphs: [AttributedString] { Self.paragraphs(details) }

    static func paragraphs(_ markdown: String) -> [AttributedString] {
        markdown
            .components(separatedBy: "\n\n")
            .map { block in
                block.split(separator: "\n", omittingEmptySubsequences: true)
                    .map { line -> String in
                        let trimmed = line.trimmingCharacters(in: .whitespaces)
                        if trimmed.hasPrefix("- ") || trimmed.hasPrefix("* ") {
                            return "• " + trimmed.dropFirst(2).trimmingCharacters(in: .whitespaces)
                        }
                        let hashes = trimmed.prefix { $0 == "#" }.count
                        if (1...6).contains(hashes), trimmed.dropFirst(hashes).first == " " {
                            return "**\(trimmed.dropFirst(hashes).trimmingCharacters(in: .whitespaces))**"
                        }
                        return trimmed
                    }
                    .joined(separator: "\n")
            }
            .filter { !$0.isEmpty }
            .map { text in
                (try? AttributedString(markdown: text, options: .init(interpretedSyntax: .inlineOnlyPreservingWhitespace)))
                    ?? AttributedString(text)
            }
    }
}

struct GlanceFact: Hashable {
    let label: String
    let value: String
}

/// Roughly how much weight a study design can bear, so a beginner can weigh
/// a finding. Matches the web library's legend.
enum EvidenceLevel: Int, CaseIterable, Comparable {
    case strongest = 1, strong, moderate, weakest

    init?(studyType: String) {
        switch studyType {
        case "meta_analysis", "systematic_review": self = .strongest
        case "rct": self = .strong
        case "cohort", "cross_sectional", "case_series": self = .moderate
        case "narrative_review", "other": self = .weakest
        default: return nil
        }
    }

    static func < (lhs: EvidenceLevel, rhs: EvidenceLevel) -> Bool { lhs.rawValue < rhs.rawValue }

    var label: String {
        switch self {
        case .strongest: return "Strongest"
        case .strong: return "Strong"
        case .moderate: return "Moderate"
        case .weakest: return "Weakest"
        }
    }

    var explanation: String {
        switch self {
        case .strongest: return "Meta-analyses and systematic reviews pool many studies, so one odd result carries less weight."
        case .strong: return "Randomised controlled trials assign people to groups at random, the best way to test cause and effect."
        case .moderate: return "Observational studies watch people without changing what they do. They show links, not proof of cause."
        case .weakest: return "Narrative reviews are expert overviews without a systematic search, so they can reflect the authors' picks."
        }
    }
}

/// One page of `GET /studies`.
struct StudyPage: Decodable {
    let studies: [Study]
    let nextCursor: String?

    enum CodingKeys: String, CodingKey {
        case studies
        case nextCursor = "next_cursor"
    }
}
