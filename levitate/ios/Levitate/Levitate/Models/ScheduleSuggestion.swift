import Foundation

/// The adherence-driven schedule suggestion (ADR 031 Task 20). The server
/// stores nothing: the device keeps when the user last dismissed one and sends
/// it as `previous_at`, and the server suppresses repeats for 30 days after it.
struct ScheduleSuggestion: Decodable, Equatable {
    let scheduled: Int
    let completed: Int
    let suggest: Bool
    let suggestedTimesPerWeek: Int?
    let message: String?

    enum CodingKeys: String, CodingKey {
        case scheduled, completed, suggest, message
        case suggestedTimesPerWeek = "suggested_times_per_week"
    }

    /// The message to show, only when the server made a suggestion.
    var shownMessage: String? {
        guard suggest, let message, !message.isEmpty else { return nil }
        return message
    }

    /// @AppStorage key holding the last dismissal as seconds since 1970 (0 = never).
    static let dismissedAtKey = "scheduleSuggestionDismissedAt"

    private static let formatter: ISO8601DateFormatter = {
        let f = ISO8601DateFormatter()
        f.formatOptions = [.withInternetDateTime]
        return f
    }()

    /// The request path, carrying the previous dismissal when there is one.
    static func path(previousDismissal: Date?) -> String {
        guard let previousDismissal else { return "/schedule-suggestion" }
        let stamp = formatter.string(from: previousDismissal)
        let encoded = stamp.addingPercentEncoding(withAllowedCharacters: .alphanumerics) ?? stamp
        return "/schedule-suggestion?previous_at=\(encoded)"
    }
}
