import Foundation

enum UserRole: String, Codable {
    case user, admin
}

struct UserProfile: Codable, Sendable {
    var id: UUID
    var name: String
    var email: String
    var role: UserRole
    var createdAt: String
    var termsAcceptedAt: String?
    var suspendedAt: String?
    var suspensionReason: String?
    /// "yyyy-MM-dd": when the user started resistance training.
    var resistanceTrainingStartedOn: String?
    /// Set once the onboarding flow finishes.
    var onboardingCompletedAt: String?
    /// A `TrainingFocus` raw value, kept as a string so an unknown value
    /// never fails decoding of the whole profile.
    var trainingFocus: String?
    /// Public identity. Nil until the user picks a handle;
    /// the rest default on the API, but stay optional so a profile cached by an
    /// older build still decodes.
    var handle: String? = nil
    var displayName: String? = nil
    var bio: String? = nil
    var followApproval: Bool? = nil
    /// An `ActivityVisibility` raw value.
    var activityVisibility: String? = nil
    var avatarUpdatedAt: String? = nil
    /// Where the finish screen's 'Share to Followers' toggle starts.
    var shareWorkoutsByDefault: Bool? = nil
    /// Whether anyone with a session's link sees it on the web.
    var publicCards: Bool? = nil
    /// Whether the user is on their friends' weekly board.
    var boardOptIn: Bool? = nil
    /// Whether the user's sessions count in their gyms' stats; on when absent.
    var includeInGymStats: Bool? = nil

    enum CodingKeys: String, CodingKey {
        case id, name, email, role, handle, bio
        case createdAt = "created_at"
        case termsAcceptedAt = "terms_accepted_at"
        case suspendedAt = "suspended_at"
        case suspensionReason = "suspension_reason"
        case resistanceTrainingStartedOn = "resistance_training_started_on"
        case onboardingCompletedAt = "onboarding_completed_at"
        case trainingFocus = "training_focus"
        case displayName = "display_name"
        case followApproval = "follow_approval"
        case activityVisibility = "activity_visibility"
        case avatarUpdatedAt = "avatar_updated_at"
        case shareWorkoutsByDefault = "share_workouts_by_default"
        case publicCards = "public_cards"
        case boardOptIn = "board_opt_in"
        case includeInGymStats = "include_in_gym_stats"
    }
}

/// The training focus chosen during onboarding; the API accepts only these.
enum TrainingFocus: String, Codable, CaseIterable, Sendable {
    case strength, hypertrophy, general, sport

    var title: String {
        switch self {
        case .strength: return "Strength"
        case .hypertrophy: return "Muscle Size"
        case .general: return "General Fitness"
        case .sport: return "Sport"
        }
    }

    var detail: String {
        switch self {
        case .strength: return "Lift heavier on the big lifts."
        case .hypertrophy: return "Build muscle."
        case .general: return "Stay strong, fit and healthy."
        case .sport: return "Train for the sport you play."
        }
    }
}

/// The training start date travels as a calendar date with no time zone, so it
/// is formatted and parsed in UTC to keep the day the user picked.
enum TrainingStartDate {
    private static let formatter: DateFormatter = {
        let f = DateFormatter()
        f.calendar = Calendar(identifier: .gregorian)
        f.locale = Locale(identifier: "en_US_POSIX")
        f.timeZone = TimeZone(identifier: "UTC")
        f.dateFormat = "yyyy-MM-dd"
        return f
    }()

    static func string(from date: Date) -> String {
        var local = Calendar.current
        local.timeZone = .current
        let parts = local.dateComponents([.year, .month, .day], from: date)
        var utc = Calendar(identifier: .gregorian)
        utc.timeZone = TimeZone(identifier: "UTC")!
        return formatter.string(from: utc.date(from: parts) ?? date)
    }

    /// The stored day as a local-midnight Date for a DatePicker.
    static func date(from string: String) -> Date? {
        guard let utcDate = formatter.date(from: string) else { return nil }
        var utc = Calendar(identifier: .gregorian)
        utc.timeZone = TimeZone(identifier: "UTC")!
        let parts = utc.dateComponents([.year, .month, .day], from: utcDate)
        return Calendar.current.date(from: parts)
    }
}
