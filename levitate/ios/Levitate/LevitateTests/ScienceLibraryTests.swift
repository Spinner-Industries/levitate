import XCTest
import Foundation
import SwiftUI
import AuthKit
@testable import Levitate

@MainActor
final class ScienceLibraryTests: XCTestCase {
    // MARK: - Decoding

    private static let studyJSON = #"""
    {"id":"s1","doi":"10.1519/jsc.1","pmid":null,"title":"Proximity to failure and hypertrophy",
     "authors":["Robinson ZP","Pelland JC","Zourdos MC","Helms ER"],"journal":"J Strength Cond Res",
     "published_on":"2024-09-01","article_url":"https://doi.org/10.1519/jsc.1","open_access_url":null,
     "study_type":"rct","population":"24 resistance-trained men, 18–30","sample_size":24,"duration_weeks":8.5,
     "takeaway":"Training closer to failure built slightly more muscle.","details":"Two groups…",
     "limitations":"Small sample.","status":"published","ai_drafted":true,"reviewed_by":"u1",
     "published_at":"2026-10-01T00:00:00Z","created_at":"2026-10-01T00:00:00Z","updated_at":"2026-10-01T00:00:00Z",
     "tags":["hypertrophy","proximity_to_failure"]}
    """#

    func testStudyDecodesTheAPIPayload() throws {
        let study = try JSONDecoder().decode(Study.self, from: Data(Self.studyJSON.utf8))
        XCTAssertEqual(study.id, "s1")
        XCTAssertNil(study.pmid)
        XCTAssertNil(study.openAccessURL)
        XCTAssertEqual(study.publishedOn, "2024-09-01")
        XCTAssertEqual(study.studyType, "rct")
        XCTAssertEqual(study.sampleSize, 24)
        XCTAssertEqual(study.durationWeeks, 8.5)
        XCTAssertEqual(study.tags, ["hypertrophy", "proximity_to_failure"])
    }

    func testStudyPageDecodesWithAndWithoutACursor() throws {
        let more = try JSONDecoder().decode(StudyPage.self, from: Data(#"{"studies":[\#(Self.studyJSON)],"next_cursor":"abc"}"#.utf8))
        XCTAssertEqual(more.studies.count, 1)
        XCTAssertEqual(more.nextCursor, "abc")
        let last = try JSONDecoder().decode(StudyPage.self, from: Data(#"{"studies":[],"next_cursor":null}"#.utf8))
        XCTAssertNil(last.nextCursor)
    }

    func testDraftOnlyFieldsMayBeNull() throws {
        let json = Self.studyJSON
            .replacingOccurrences(of: #""study_type":"rct""#, with: #""study_type":null"#)
            .replacingOccurrences(of: #""sample_size":24"#, with: #""sample_size":null"#)
            .replacingOccurrences(of: #""duration_weeks":8.5"#, with: #""duration_weeks":null"#)
        let study = try JSONDecoder().decode(Study.self, from: Data(json.utf8))
        XCTAssertNil(study.typeLabel)
        XCTAssertNil(study.evidence)
        XCTAssertEqual(study.glance.map(\.label), ["Who was studied"])
    }

    // MARK: - Presentation

    func testGlanceListsReportedFactsInOrder() {
        let study = Self.study(durationWeeks: 8.5)
        XCTAssertEqual(study.glance, [
            GlanceFact(label: "Design", value: "Randomised controlled trial"),
            GlanceFact(label: "Who was studied", value: "24 trained men"),
            GlanceFact(label: "Participants", value: 24.formatted()),
            GlanceFact(label: "Duration", value: "\(8.5.formatted(.number.precision(.fractionLength(0...1)))) weeks"),
        ])
        XCTAssertEqual(Self.study(durationWeeks: 1).glance.last?.value, "1 week")
    }

    func testEvidenceLevelsRankDesignsStrongestFirst() {
        XCTAssertEqual(EvidenceLevel(studyType: "meta_analysis"), .strongest)
        XCTAssertEqual(EvidenceLevel(studyType: "systematic_review"), .strongest)
        XCTAssertEqual(EvidenceLevel(studyType: "rct"), .strong)
        XCTAssertEqual(EvidenceLevel(studyType: "cohort"), .moderate)
        XCTAssertEqual(EvidenceLevel(studyType: "narrative_review"), .weakest)
        XCTAssertNil(EvidenceLevel(studyType: "anecdote"))
        XCTAssertLessThan(EvidenceLevel.strong, EvidenceLevel.moderate)
        for type in ["meta_analysis", "systematic_review", "rct", "cohort", "cross_sectional", "case_series", "narrative_review", "other"] {
            XCTAssertNotNil(Study.typeLabels(type), type)
            XCTAssertNotNil(EvidenceLevel(studyType: type), type)
        }
    }

    func testTagsAuthorsAndSourceRead() {
        XCTAssertEqual(Study.tagLabel("proximity_to_failure"), "Proximity to failure")
        let study = Self.study()
        XCTAssertEqual(study.displayAuthors, "A, B, C et al.")
        XCTAssertEqual(study.source, "J Strength Cond Res · 2024")
    }

    func testOnlyWebLinksOpenInSafari() {
        XCTAssertEqual(Self.study().paperURL?.absoluteString, "https://doi.org/10.1/x")
        XCTAssertNil(Self.study(articleURL: "javascript:alert(1)").paperURL)
        XCTAssertNil(Self.study().freeVersionURL)
        XCTAssertEqual(Self.study(openAccessURL: "http://free.example/x").freeVersionURL?.host, "free.example")
    }

    func testDetailsMarkdownBecomesParagraphsWithBulletsAndEmphasis() throws {
        let paragraphs = Study.paragraphs("Groups trained **four days** a week.\n\n- 3 sets\n* to *failure*\n\n## Results\n\n")
        XCTAssertEqual(paragraphs.map { String($0.characters) }, [
            "Groups trained four days a week.",
            "• 3 sets\n• to failure",
            "Results",
        ])
        let bold = try XCTUnwrap(paragraphs[0].runs.first { String(paragraphs[0][$0.range].characters) == "four days" })
        XCTAssertTrue(bold.inlinePresentationIntent?.contains(.stronglyEmphasized) ?? false)
        XCTAssertTrue(paragraphs[2].runs.contains { $0.inlinePresentationIntent?.contains(.stronglyEmphasized) ?? false })
    }

    // MARK: - Requests

    func testListStudiesEncodesFiltersAndCursor() async throws {
        defer { StudiesURLProtocolMock.requestHandler = nil }
        StudiesURLProtocolMock.requestHandler = { request in
            XCTAssertEqual(request.httpMethod, "GET")
            XCTAssertEqual(request.url?.path, "/studies")
            XCTAssertEqual(request.url?.query, "q=rest%20%26%20sleep%2B&tag=recovery&cursor=c%3D1&limit=3")
            let items = URLComponents(url: try XCTUnwrap(request.url), resolvingAgainstBaseURL: false)?.queryItems ?? []
            XCTAssertEqual(Dictionary(uniqueKeysWithValues: items.map { ($0.name, $0.value ?? "") }),
                           ["q": "rest & sleep+", "tag": "recovery", "cursor": "c=1", "limit": "3"])
            return Self.response(for: request, body: #"{"studies":[],"next_cursor":null}"#)
        }
        let page = try await Self.client().listStudies(query: "rest & sleep+", tag: "recovery", cursor: "c=1", limit: 3)
        XCTAssertTrue(page.studies.isEmpty)
    }

    func testListStudiesWithoutFiltersHasNoQuery() async throws {
        defer { StudiesURLProtocolMock.requestHandler = nil }
        StudiesURLProtocolMock.requestHandler = { request in
            XCTAssertNil(request.url?.query)
            return Self.response(for: request, body: #"{"studies":[\#(Self.studyJSON)],"next_cursor":null}"#)
        }
        let page = try await Self.client().listStudies()
        XCTAssertEqual(page.studies.first?.id, "s1")
    }

    func testFetchStudyAndTagsPaths() async throws {
        defer { StudiesURLProtocolMock.requestHandler = nil }
        StudiesURLProtocolMock.requestHandler = { request in
            switch request.url?.path {
            case "/studies/s1": return Self.response(for: request, body: Self.studyJSON)
            case "/studies/tags": return Self.response(for: request, body: #"["hypertrophy","strength"]"#)
            default: return Self.response(for: request, status: 404, body: "not found")
            }
        }
        let client = Self.client()
        let study = try await client.fetchStudy(id: "s1")
        XCTAssertEqual(study.title, "Proximity to failure and hypertrophy")
        let tags = try await client.fetchStudyTags()
        XCTAssertEqual(tags, ["hypertrophy", "strength"])
        do {
            _ = try await client.fetchStudy(id: "draft")
            XCTFail("expected a 404")
        } catch APIError.httpError(let status, _) {
            XCTAssertEqual(status, 404)
        }
    }

    // MARK: - Library model

    func testFirstLoadShowsStudies() async {
        let source = FakeStudySource(pages: [[Self.study(id: "a"), Self.study(id: "b")]])
        let model = ScienceLibraryModel(source: source)
        XCTAssertEqual(model.phase, .loading)
        await model.reload(query: "")
        XCTAssertEqual(model.phase, .loaded)
        XCTAssertEqual(model.studies.map(\.id), ["a", "b"])
        XCTAssertFalse(model.canLoadMore)
    }

    func testNothingPublishedIsEmptyButNothingMatchingIsNoMatches() async {
        let source = FakeStudySource(pages: [[]])
        let model = ScienceLibraryModel(source: source)
        await model.reload(query: "")
        XCTAssertEqual(model.phase, .empty)
        await model.reload(query: "  deadlift ")
        XCTAssertEqual(model.phase, .noMatches)
        XCTAssertEqual(source.calls.last?.query, "deadlift")
        model.tag = "protein"
        await model.reload(query: "")
        XCTAssertEqual(model.phase, .noMatches)
        XCTAssertEqual(source.calls.last?.tag, "protein")
    }

    func testFailureShowsAnErrorAndClearsStaleStudies() async {
        let source = FakeStudySource(pages: [[Self.study(id: "a")]])
        let model = ScienceLibraryModel(source: source)
        await model.reload(query: "")
        source.error = URLError(.notConnectedToInternet)
        await model.reload(query: "x")
        guard case .failed = model.phase else { return XCTFail("phase \(model.phase)") }
        XCTAssertTrue(model.studies.isEmpty)
    }

    func testLoadMoreFollowsTheCursorUntilTheLastPage() async {
        let source = FakeStudySource(pages: [[Self.study(id: "a")], [Self.study(id: "b"), Self.study(id: "a")], [Self.study(id: "c")]])
        let model = ScienceLibraryModel(source: source)
        await model.reload(query: "squat")
        XCTAssertTrue(model.canLoadMore)
        await model.loadMore()
        await model.loadMore()
        XCTAssertEqual(model.studies.map(\.id), ["a", "b", "c"], "pages append in order without duplicates")
        XCTAssertFalse(model.canLoadMore)
        XCTAssertEqual(source.calls.map(\.cursor), [nil, "1", "2"])
        XCTAssertEqual(Set(source.calls.map(\.query)), ["squat"])
        await model.loadMore()
        XCTAssertEqual(source.calls.count, 3, "no request past the last page")
    }

    func testASupersededSearchDoesNotOverwriteTheNewerOne() async {
        let source = FakeStudySource(pages: [[Self.study(id: "new")]])
        source.slowQuery = "old"
        source.slowResult = [Self.study(id: "old")]
        let model = ScienceLibraryModel(source: source)
        async let slow: Void = model.reload(query: "old")
        try? await Task.sleep(for: .milliseconds(20))
        await model.reload(query: "new")
        await slow
        XCTAssertEqual(model.studies.map(\.id), ["new"])
    }

    func testTagsLoadAndFailQuietly() async {
        let source = FakeStudySource(pages: [[]])
        let model = ScienceLibraryModel(source: source)
        await model.loadTags()
        XCTAssertEqual(model.tags, ["hypertrophy", "strength"])
        source.error = URLError(.timedOut)
        await model.loadTags()
        XCTAssertEqual(model.tags, [])
    }

    // MARK: - Home section

    func testHomeShowsAtMostThreeAndNothingOnFailure() async {
        let source = FakeStudySource(pages: [(1...5).map { Self.study(id: "\($0)") }])
        let shown = await HomeScienceSection.load(from: source)
        XCTAssertEqual(shown.map(\.id), ["1", "2", "3"])
        XCTAssertEqual(source.calls.first?.limit, 3)
        source.error = URLError(.notConnectedToInternet)
        let failed = await HomeScienceSection.load(from: source)
        XCTAssertTrue(failed.isEmpty)
    }

    /// A study row keeps its badge and source on one line up to the largest
    /// standard size; accessibility sizes put the source below the badge so it
    /// wraps instead of truncating to "Journal…" (#2148).
    func testStudyRowSourceStacksOnlyAtAccessibilitySizes() {
        for size in [DynamicTypeSize.xSmall, .large, .xxxLarge] {
            XCTAssertFalse(StudyRow.sourceStacksBelowBadge(at: size), "\(size)")
        }
        for size in [DynamicTypeSize.accessibility1, .accessibility3, .accessibility5] {
            XCTAssertTrue(StudyRow.sourceStacksBelowBadge(at: size), "\(size)")
        }
    }

    // MARK: - Helpers

    static func study(
        id: String = "s",
        articleURL: String = "https://doi.org/10.1/x",
        openAccessURL: String? = nil,
        durationWeeks: Double? = 8
    ) -> Study {
        Study(
            id: id, doi: "10.1/x", pmid: nil, title: "Title \(id)", authors: ["A", "B", "C", "D"],
            journal: "J Strength Cond Res", publishedOn: "2024-09-01", articleURL: articleURL, openAccessURL: openAccessURL,
            studyType: "rct", population: "24 trained men", sampleSize: 24, durationWeeks: durationWeeks,
            takeaway: "Takeaway \(id)", details: "Details", limitations: "", tags: ["strength"]
        )
    }

    private static func client() -> APIClient {
        let configuration = URLSessionConfiguration.ephemeral
        configuration.protocolClasses = [StudiesURLProtocolMock.self]
        return APIClient(baseURL: "https://example.test", session: URLSession(configuration: configuration))
    }

    private static func response(for request: URLRequest, status: Int = 200, body: String) -> (HTTPURLResponse, Data) {
        let response = HTTPURLResponse(url: request.url!, statusCode: status, httpVersion: nil, headerFields: ["Content-Type": "application/json"])!
        return (response, Data(body.utf8))
    }
}

/// Serves `pages` in order, chaining them with cursors "1", "2", …
@MainActor
private final class FakeStudySource: StudySource {
    struct Call { let query: String; let tag: String; let cursor: String?; let limit: Int? }

    var pages: [[Study]]
    var error: Error?
    var slowQuery: String?
    var slowResult: [Study] = []
    private(set) var calls: [Call] = []

    init(pages: [[Study]]) { self.pages = pages }

    func listStudies(query: String, tag: String, cursor: String?, limit: Int?) async throws -> StudyPage {
        calls.append(Call(query: query, tag: tag, cursor: cursor, limit: limit))
        if let error { throw error }
        if query == slowQuery {
            try await Task.sleep(for: .milliseconds(200))
            return StudyPage(studies: slowResult, nextCursor: nil)
        }
        let index = Int(cursor ?? "0") ?? 0
        let next = index + 1 < pages.count ? String(index + 1) : nil
        return StudyPage(studies: pages[index], nextCursor: next)
    }

    func fetchStudy(id: String) async throws -> Study {
        if let error { throw error }
        return ScienceLibraryTests.study(id: id)
    }

    func fetchStudyTags() async throws -> [String] {
        if let error { throw error }
        return ["hypertrophy", "strength"]
    }
}

private final class StudiesURLProtocolMock: URLProtocol {
    static var requestHandler: ((URLRequest) throws -> (HTTPURLResponse, Data))?

    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }

    override func startLoading() {
        do {
            let (response, data) = try XCTUnwrap(Self.requestHandler)(request)
            client?.urlProtocol(self, didReceive: response, cacheStoragePolicy: .notAllowed)
            client?.urlProtocol(self, didLoad: data)
            client?.urlProtocolDidFinishLoading(self)
        } catch {
            client?.urlProtocol(self, didFailWithError: error)
        }
    }

    override func stopLoading() {}
}
