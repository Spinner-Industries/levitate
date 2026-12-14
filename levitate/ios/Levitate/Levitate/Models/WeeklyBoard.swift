import Foundation

/// `GET /board/weekly` (ADR 060, #2573): the user and the friends (mutual
/// follows) who have joined the board, this week from Monday 00:00 in `tz`,
/// ranked by sessions, then volume, then streak. Entries are empty until the
/// user joins.
struct WeeklyBoard: Codable, Sendable, Equatable {
    var weekStart: String
    var tz: String
    var optedIn: Bool
    var entries: [BoardEntry]

    enum CodingKeys: String, CodingKey {
        case tz, entries
        case weekStart = "week_start"
        case optedIn = "opted_in"
    }
}

struct BoardEntry: Codable, Sendable, Hashable, Identifiable {
    var userID: UUID
    var handle: String?
    var displayName: String?
    var avatarUpdatedAt: String?
    var sessions: Int
    var volumeLb: Double
    var volumeKg: Double
    var streakWeeks: Int

    var id: UUID { userID }

    enum CodingKeys: String, CodingKey {
        case handle, sessions
        case userID = "user_id"
        case displayName = "display_name"
        case avatarUpdatedAt = "avatar_updated_at"
        case volumeLb = "volume_lb"
        case volumeKg = "volume_kg"
        case streakWeeks = "streak_weeks"
    }

    /// The display name, else the handle, as `PostAuthor` names people.
    var name: String { displayName ?? handle.map { "@\($0)" } ?? "Someone" }

    var sessionsText: String { sessions == 1 ? "1 session" : "\(sessions) sessions" }

    /// This week's volume in the display unit, whole and grouped.
    func volumeText(weightUnit: String) -> String {
        let kg = weightUnit.lowercased() == "kg"
        let value = kg ? volumeKg : volumeLb
        return "\(value.formatted(.number.precision(.fractionLength(0)))) \(kg ? "kg" : "lb")"
    }

    var streakText: String { "\(streakWeeks)-week streak" }
}
