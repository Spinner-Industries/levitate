import AuthKit
import Foundation

/// One plan that still holds a workout the API would not archive: a
/// schedule from today on, a This Week entry, or a recurrence.
struct ArchiveBlocker: Decodable, Equatable, Identifiable {
    let kind: String       // "scheduled" | "queued" | "recurring"
    let id: String
    let date: String?      // a schedule's day, "yyyy-MM-dd"
    let weekStart: String? // a This Week entry's week

    enum CodingKeys: String, CodingKey {
        case kind, id, date
        case weekStart = "week_start"
    }

    /// "Scheduled on Tue 22 Dec", "In This Week for the week of 20 Dec", "Repeats every week".
    var label: String {
        switch kind {
        case "scheduled": return "Scheduled on \(Self.format(date, "EEE d MMM"))"
        case "queued": return "In This Week for the week of \(Self.format(weekStart, "d MMM"))"
        default: return "Repeats every week"
        }
    }

    private static func format(_ day: String?, _ pattern: String) -> String {
        let parser = DateFormatter()
        parser.locale = Locale(identifier: "en_US_POSIX")
        parser.timeZone = TimeZone(identifier: "UTC")
        parser.dateFormat = "yyyy-MM-dd"
        guard let day, let date = parser.date(from: day) else { return day ?? "" }
        parser.dateFormat = pattern
        return parser.string(from: date)
    }
}

/// What a 409 from POST /my-workouts/{id}/archive says still holds the workout.
struct ArchiveBlocked: Decodable, Equatable {
    let message: String
    let blockers: [ArchiveBlocker]

    enum CodingKeys: String, CodingKey {
        case message = "error"
        case blockers
    }

    /// The blockers an archive's error carries; nil for any other error,
    /// including a 409 without them (the workout changed elsewhere).
    static func from(_ error: Error) -> ArchiveBlocked? {
        guard let apiError = error as? APIError, case .conflict(let body) = apiError,
              let blocked = try? JSONDecoder().decode(ArchiveBlocked.self, from: Data(body.utf8)),
              !blocked.blockers.isEmpty else { return nil }
        return blocked
    }
}
