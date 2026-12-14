import Foundation

/// Which kinds of push the user wants (#2570, #2571), by the API's groups.
/// Every group is on until turned off.
struct NotificationPrefs: Codable, Equatable {
    var follows: Bool
    var fistBumps: Bool
    var comments: Bool
    var shares: Bool
    var coachMessages: Bool

    enum CodingKeys: String, CodingKey {
        case follows, comments, shares
        case fistBumps = "fist_bumps"
        case coachMessages = "coach_messages"
    }

    static let allOn = NotificationPrefs(follows: true, fistBumps: true, comments: true, shares: true, coachMessages: true)

    enum Group: String, CaseIterable, Identifiable {
        case follows
        case fistBumps = "fist_bumps"
        case comments
        case shares
        case coachMessages = "coach_messages"

        var id: String { rawValue }

        var title: String {
            switch self {
            case .follows: "Followers"
            case .fistBumps: "Fist Bumps"
            case .comments: "Comments"
            case .shares: "Shared Workouts"
            case .coachMessages: "Coach Messages"
            }
        }

        /// The body of a `PATCH /me/notification-prefs` that sets this group.
        func change(_ on: Bool) -> [String: Bool] { [rawValue: on] }
    }

    subscript(group: Group) -> Bool {
        get {
            switch group {
            case .follows: follows
            case .fistBumps: fistBumps
            case .comments: comments
            case .shares: shares
            case .coachMessages: coachMessages
            }
        }
        set {
            switch group {
            case .follows: follows = newValue
            case .fistBumps: fistBumps = newValue
            case .comments: comments = newValue
            case .shares: shares = newValue
            case .coachMessages: coachMessages = newValue
            }
        }
    }
}
