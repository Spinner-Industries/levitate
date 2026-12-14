import Foundation

/// A badge tier the user earned (ADR 052): from `createWorkoutLog`'s
/// `badges_earned`, and `GET /badges`. `subject` is the history key for
/// movement badges and empty otherwise.
struct EarnedBadge: Codable, Hashable, Identifiable {
    let badgeKey: String
    var subject: String = ""
    var subjectName: String = ""
    let tier: Int
    var earnedAt: String? = nil

    enum CodingKeys: String, CodingKey {
        case badgeKey = "badge_key"
        case subject
        case subjectName = "subject_name"
        case tier
        case earnedAt = "earned_at"
    }

    /// A tier is earned once per family and subject.
    var id: String { "\(badgeKey)|\(subject)|\(tier)" }

    var family: BadgeFamily? { BadgeFamily(rawValue: badgeKey) }

    /// The badges a session's logs earned, once each, in catalogue order. A
    /// You Lead session can save one log per workout it combined; a log from
    /// an older server carries no badges.
    static func union(_ logs: [WorkoutLog]) -> [EarnedBadge] {
        var seen = Set<String>()
        let badges = logs.flatMap { $0.badgesEarned ?? [] }
            .filter { seen.insert($0.id).inserted }
        return badges.sorted {
            let lhs = $0.family.map { BadgeFamily.allCases.firstIndex(of: $0)! } ?? Int.max
            let rhs = $1.family.map { BadgeFamily.allCases.firstIndex(of: $0)! } ?? Int.max
            if lhs != rhs { return lhs < rhs }
            if $0.subjectName != $1.subjectName { return $0.subjectName < $1.subjectName }
            return $0.tier < $1.tier
        }
    }
}

/// The badge families, in the order they're shown.
enum BadgeFamily: String, CaseIterable {
    case workouts
    case streakWeeks = "streak_weeks"
    case tonnageKg = "tonnage_kg"
    case movementSessions = "movement_sessions"

    var title: String {
        switch self {
        case .workouts: return "Workouts"
        case .streakWeeks: return "Week streak"
        case .tonnageKg: return "Lifted"
        case .movementSessions: return "Movement"
        }
    }

    var systemImage: String {
        switch self {
        case .workouts: return "calendar.badge.checkmark"
        case .streakWeeks: return "flame.fill"
        case .tonnageKg: return "scalemass.fill"
        case .movementSessions: return "dumbbell.fill"
        }
    }
}

extension EarnedBadge {
    /// "Workouts", "Week streak", "Lifted", or the movement's name.
    var title: String {
        switch family {
        case .movementSessions: return subjectName.isEmpty ? "Movement" : subjectName
        case let family?: return family.title
        case nil: return "Badge"
        }
    }

    /// The tier as a threshold: "10", "4 weeks", "10k kg" / "≈22k lb",
    /// "25 sessions". Tonnage tiers are kilograms, shown in `weightUnit`.
    func tierText(weightUnit: String) -> String {
        switch family {
        case .streakWeeks: return "\(tier) weeks"
        case .tonnageKg: return Self.kilogramsText(Double(tier), weightUnit: weightUnit)
        case .movementSessions: return "\(tier) sessions"
        default: return "\(tier)"
        }
    }

    /// The tile as VoiceOver should hear it.
    func accessibilityLabel(weightUnit: String) -> String {
        switch family {
        case .workouts: return "\(tier) workouts badge"
        case .streakWeeks: return "\(tier) week streak badge"
        case .tonnageKg:
            let unit = weightUnit.lowercased() == "lb" ? "pounds" : "kilograms"
            let converted = weightUnit.lowercased() == "lb" ? Double(tier) / 0.45359237 : Double(tier)
            return "Lifted \(weightUnit.lowercased() == "lb" ? "about " : "")\(Self.compactSpoken(converted)) \(unit) badge"
        case .movementSessions: return "\(title), \(tier) sessions badge"
        case nil: return "\(title) \(tier)"
        }
    }

    /// A kilogram amount, compact, in the user's unit: "10k kg", "≈22k lb".
    /// Converted amounts are marked approximate, since tiers are set in kg.
    static func kilogramsText(_ kilograms: Double, weightUnit: String) -> String {
        let converted = weightUnit.lowercased() == "lb"
        let value = converted ? kilograms / 0.45359237 : kilograms
        return "\(converted ? "≈" : "")\(compact(value)) \(converted ? "lb" : "kg")"
    }

    /// 950, 4.5k, 22k, 2.2M: whole thousands from 10k up, one decimal below.
    static func compact(_ value: Double) -> String {
        func trimmed(_ v: Double) -> String {
            let text = String(format: "%.1f", v)
            return text.hasSuffix(".0") ? String(text.dropLast(2)) : text
        }
        switch value {
        case 1_000_000...: return "\(trimmed(value / 1_000_000))M"
        case 10_000...: return "\(Int((value / 1000).rounded()))k"
        case 1000...: return "\(trimmed(value / 1000))k"
        default: return "\(Int(value.rounded()))"
        }
    }

    private static func compactSpoken(_ value: Double) -> String {
        compact(value).replacingOccurrences(of: "k", with: " thousand").replacingOccurrences(of: "M", with: " million")
    }
}

/// Where the user stands in one family, or one movement for movement badges,
/// from `GET /badges` (ADR 052). Tonnage figures are kilograms. `nextTier` is
/// nil once every tier is earned.
struct BadgeProgress: Decodable, Equatable {
    let badgeKey: String
    var subject: String? = nil
    var subjectName: String? = nil
    let current: Double
    var nextTier: Int? = nil
    let tiers: [Int]

    enum CodingKeys: String, CodingKey {
        case badgeKey = "badge_key"
        case subject
        case subjectName = "subject_name"
        case current
        case nextTier = "next_tier"
        case tiers
    }
}

/// `GET /badges`: every earned tier and progress toward each next one.
struct BadgesSummary: Decodable, Equatable {
    let earned: [EarnedBadge]
    let progress: [BadgeProgress]
}
