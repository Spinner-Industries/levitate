import Foundation
import Combine

/// The Science library list: search, a tag filter, and cursor pagination over
/// `GET /studies`. Online-only; nothing is cached.
@MainActor
final class ScienceLibraryModel: ObservableObject {
    enum Phase: Equatable {
        case loading
        case loaded
        /// Nothing published at all, as opposed to nothing matching.
        case empty
        case noMatches
        case failed(String)
    }

    @Published private(set) var studies: [Study] = []
    @Published private(set) var tags: [String] = []
    @Published private(set) var phase: Phase = .loading
    @Published private(set) var isLoadingMore = false
    @Published var tag = ""

    private(set) var query = ""
    private var nextCursor: String?
    /// Bumped by every reload so a slow, superseded response is dropped.
    private var generation = 0
    private let source: StudySource

    init(source: StudySource = StudySources.current) {
        self.source = source
    }

    var canLoadMore: Bool { nextCursor != nil && !isLoadingMore }

    func loadTags() async {
        tags = (try? await source.fetchStudyTags()) ?? []
    }

    /// Reloads the first page for `query` and the current tag.
    func reload(query: String) async {
        self.query = query.trimmingCharacters(in: .whitespacesAndNewlines)
        generation += 1
        let current = generation
        if studies.isEmpty { phase = .loading }
        do {
            let page = try await source.listStudies(query: self.query, tag: tag, cursor: nil, limit: nil)
            guard current == generation else { return }
            studies = page.studies
            nextCursor = page.nextCursor
            phase = page.studies.isEmpty ? (self.query.isEmpty && tag.isEmpty ? .empty : .noMatches) : .loaded
        } catch {
            guard current == generation else { return }
            studies = []
            nextCursor = nil
            phase = .failed("Couldn't load studies. Check your connection and try again.")
        }
    }

    func loadMore() async {
        guard let cursor = nextCursor, !isLoadingMore else { return }
        let current = generation
        isLoadingMore = true
        defer { isLoadingMore = false }
        guard let page = try? await source.listStudies(query: query, tag: tag, cursor: cursor, limit: nil),
              current == generation else { return }
        studies += page.studies.filter { new in !studies.contains { $0.id == new.id } }
        nextCursor = page.nextCursor
    }
}
