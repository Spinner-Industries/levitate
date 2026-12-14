import Foundation
import AuthKit

extension APIClient {
    /// One page of published studies, newest first, or best match with `query`.
    func listStudies(query: String = "", tag: String = "", cursor: String? = nil, limit: Int? = nil) async throws -> StudyPage {
        var items: [(String, String)] = []
        if !query.isEmpty { items.append(("q", query)) }
        if !tag.isEmpty { items.append(("tag", tag)) }
        if let cursor { items.append(("cursor", cursor)) }
        if let limit { items.append(("limit", String(limit))) }
        // URLComponents leaves "&", "=" and "+" alone, which would split or
        // change a search like "rest & sleep"; encode all but unreserved.
        let encoded = items
            .map { "\($0.0)=\($0.1.addingPercentEncoding(withAllowedCharacters: Self.queryValueAllowed) ?? "")" }
            .joined(separator: "&")
        return try await get(encoded.isEmpty ? "/studies" : "/studies?\(encoded)")
    }

    nonisolated private static let queryValueAllowed = CharacterSet(
        charactersIn: "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-._~"
    )

    /// A published study; drafts and archived studies are a 404.
    func fetchStudy(id: String) async throws -> Study {
        try await get("/studies/\(id)")
    }

    /// The tag taxonomy, for filter chips.
    func fetchStudyTags() async throws -> [String] {
        try await get("/studies/tags")
    }
}

/// Where the Science views get studies: the API, or a stub under UI tests.
protocol StudySource {
    func listStudies(query: String, tag: String, cursor: String?, limit: Int?) async throws -> StudyPage
    func fetchStudy(id: String) async throws -> Study
    func fetchStudyTags() async throws -> [String]
}

struct APIStudySource: StudySource {
    func listStudies(query: String, tag: String, cursor: String?, limit: Int?) async throws -> StudyPage {
        try await APIClient.shared.listStudies(query: query, tag: tag, cursor: cursor, limit: limit)
    }

    func fetchStudy(id: String) async throws -> Study {
        try await APIClient.shared.fetchStudy(id: id)
    }

    func fetchStudyTags() async throws -> [String] {
        try await APIClient.shared.fetchStudyTags()
    }
}

enum StudySources {
    /// The API, unless a UI test launched with `--ui-testing-science`.
    static var current: StudySource {
        ScienceUITestStub.isEnabled ? ScienceUITestStub() : APIStudySource()
    }
}
