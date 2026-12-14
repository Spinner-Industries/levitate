import Foundation

/// Stands in for the studies API when UI tests drive the Science library.
///
/// `--ui-testing` opens `MainTabView` with no backend, so Home's Science
/// section would stay hidden. Launching with `--ui-testing-science` as well
/// serves these fixtures instead, filtered the way the API filters them.
struct ScienceUITestStub: StudySource {
    static let launchArgument = "--ui-testing-science"

    static var isEnabled: Bool {
        ProcessInfo.processInfo.arguments.contains(launchArgument)
    }

    static let tags = ["hypertrophy", "strength", "protein", "older_adults"]

    static let studies: [Study] = [
        Study(
            id: "ui-failure", doi: "10.1519/jsc.1", pmid: "39400002",
            title: "Proximity to failure and hypertrophy in trained men",
            authors: ["Robinson ZP", "Pelland JC", "Zourdos MC", "Helms ER"],
            journal: "J Strength Cond Res", publishedOn: "2024-09-01",
            articleURL: "https://doi.org/10.1519/jsc.1", openAccessURL: "https://example.com/free",
            studyType: "rct", population: "24 resistance-trained men, 18–30", sampleSize: 24, durationWeeks: 8,
            takeaway: "Training closer to failure built slightly more muscle.",
            details: "Two groups trained **four days** a week.\n\n- Group A stopped at 0–1 reps in reserve\n- Group B stopped at 4–5",
            limitations: "Small sample of trained men; eight weeks.", tags: ["hypertrophy", "strength"]
        ),
        Study(
            id: "ui-protein", doi: "10.3390/nu2", pmid: nil,
            title: "Protein distribution in older adults",
            authors: ["Smith A"], journal: "Nutrients", publishedOn: "2024-06-01",
            articleURL: "https://doi.org/10.3390/nu2", openAccessURL: nil,
            studyType: "cohort", population: "1,200 adults over 65", sampleSize: 1200, durationWeeks: nil,
            takeaway: "Older adults who spread protein across meals tended to keep more muscle.",
            details: "An observational study.", limitations: "Associations only.", tags: ["protein", "older_adults"]
        ),
    ]

    func listStudies(query: String, tag: String, cursor: String?, limit: Int?) async throws -> StudyPage {
        let matches = Self.studies.filter { study in
            (tag.isEmpty || study.tags.contains(tag))
                && (query.isEmpty || "\(study.title) \(study.takeaway) \(study.details)".localizedCaseInsensitiveContains(query))
        }
        return StudyPage(studies: Array(matches.prefix(limit ?? matches.count)), nextCursor: nil)
    }

    func fetchStudy(id: String) async throws -> Study {
        guard let study = Self.studies.first(where: { $0.id == id }) else { throw URLError(.fileDoesNotExist) }
        return study
    }

    func fetchStudyTags() async throws -> [String] { Self.tags }
}
