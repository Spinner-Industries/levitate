import Foundation

/// One version of a workout (ADR 031 Task 15). The adaptive engine writes a new
/// version for every auto-adjustment, with its one-sentence reason; reverting
/// appends a copy of an earlier version rather than rewriting history.
struct WorkoutVersion: Identifiable, Decodable, Hashable {
    let id: String
    let version: Int
    let name: String
    let createdAt: String
    let author: String          // "user" | "engine"
    let reason: String?
    let isCurrent: Bool
    let changes: [WorkoutVersionChange]

    enum CodingKeys: String, CodingKey {
        case id, version, name, author, reason, changes
        case createdAt = "created_at"
        case isCurrent = "is_current"
    }

    var isEngineChange: Bool { author == "engine" }

    var authorLabel: String {
        if isEngineChange { return "Adjusted by the app" }
        return version == 1 ? "Created" : "Changed by you"
    }

    var parsedDate: Date? { ServerDate.parse(createdAt) }
}

struct WorkoutVersionChange: Decodable, Hashable {
    let exerciseName: String
    let kind: String            // "added" | "removed" | "changed"
    let before: String?
    let after: String?

    enum CodingKeys: String, CodingKey {
        case kind, before, after
        case exerciseName = "exercise_name"
    }

    /// One readable line, e.g. "Bench Press: 3 × 6–8 reps → 3 × 6–8 reps @ 140 lb".
    var summary: String {
        switch kind {
        case "added":   return "Added \(exerciseName)" + (after.map { ": \($0)" } ?? "")
        case "removed": return "Removed \(exerciseName)"
        default:        return "\(exerciseName): \(before ?? "—") → \(after ?? "—")"
        }
    }
}
