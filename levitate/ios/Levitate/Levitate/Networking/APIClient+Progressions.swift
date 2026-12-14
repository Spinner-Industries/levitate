import AuthKit
import Foundation

extension APIClient {
    func fetchMarketplaceProgressions(search: String? = nil, category: String? = nil) async throws -> [Progression] {
        var items: [(String, String)] = []
        if let search, !search.isEmpty { items.append(("search", search)) }
        if let category, !category.isEmpty { items.append(("category", category)) }
        // .urlQueryAllowed leaves "&", "=" and "+" alone, which would split or
        // change a search like "push & pull"; encode all but unreserved.
        let encoded = items
            .map { "\($0.0)=\($0.1.addingPercentEncoding(withAllowedCharacters: Self.progressionQueryAllowed) ?? "")" }
            .joined(separator: "&")
        return try await get(encoded.isEmpty ? "/progressions" : "/progressions?\(encoded)")
    }

    nonisolated private static let progressionQueryAllowed = CharacterSet(
        charactersIn: "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-._~"
    )

    func fetchMyProgressions() async throws -> [Progression] {
        try await get("/my-progressions")
    }

    func fetchMyProgression(id: String) async throws -> Progression {
        try await get("/my-progressions/\(id)")
    }

    func fetchProgression(id: String) async throws -> Progression {
        try await get("/progressions/\(id)")
    }

    func createProgression(
        name: String,
        description: String?,
        goal: String?,
        category: String,
        difficulty: String,
        totalWeeks: Int,
        workoutsPerWeek: Int,
        structure: String,
        icon: String?,
        source: String = "custom"
    ) async throws -> Progression {
        struct Body: Encodable {
            let name: String
            let description: String?
            let goal: String?
            let category: String
            let difficulty: String
            let total_weeks: Int
            let workouts_per_week: Int
            let structure: String
            let icon: String?
            let source: String
        }
        return try await post("/my-progressions", body: Body(
            name: name,
            description: description,
            goal: goal,
            category: category,
            difficulty: difficulty,
            total_weeks: totalWeeks,
            workouts_per_week: workoutsPerWeek,
            structure: structure,
            icon: icon,
            source: source
        ))
    }

    func updateProgression(
        id: String,
        name: String,
        description: String?,
        goal: String?,
        category: String,
        difficulty: String,
        totalWeeks: Int,
        workoutsPerWeek: Int,
        structure: String,
        icon: String?
    ) async throws -> Progression {
        struct Body: Encodable {
            let name: String
            let description: String?
            let goal: String?
            let category: String
            let difficulty: String
            let total_weeks: Int
            let workouts_per_week: Int
            let structure: String
            let icon: String?
        }
        return try await put("/my-progressions/\(id)", body: Body(
            name: name,
            description: description,
            goal: goal,
            category: category,
            difficulty: difficulty,
            total_weeks: totalWeeks,
            workouts_per_week: workoutsPerWeek,
            structure: structure,
            icon: icon
        ))
    }

    func deleteProgression(id: String) async throws {
        try await delete("/my-progressions/\(id)")
    }
}
