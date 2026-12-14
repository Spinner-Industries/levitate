import Foundation

/// Which sides an exercise works. An exercise definition is bilateral or
/// unilateral; a workout exercise may also pin one side.
enum Laterality: String, Codable, CaseIterable, Hashable {
    case bilateral, unilateral, left, right

    /// The value an older payload's `is_bilateral` stands for.
    init(isBilateral: Bool) {
        self = isBilateral ? .bilateral : .unilateral
    }

    var iconName: String {
        switch self {
        case .bilateral:  return "barbell"
        case .unilateral: return "dumbbell"
        case .left:       return "dumbbell-left"
        case .right:      return "dumbbell-right"
        }
    }

    var accessibilityLabel: String {
        switch self {
        case .bilateral:  return "Both sides"
        case .unilateral: return "Each side separately"
        case .left:       return "Left side only"
        case .right:      return "Right side only"
        }
    }

    /// The value a tap moves to: bilateral → unilateral → left → right →
    /// bilateral where a side can be pinned, else bilateral ↔ unilateral.
    func next(allowingSides: Bool) -> Laterality {
        switch self {
        case .bilateral:  return .unilateral
        case .unilateral: return allowingSides ? .left : .bilateral
        case .left:       return allowingSides ? .right : .bilateral
        case .right:      return .bilateral
        }
    }

    var isBilateral: Bool { self == .bilateral }

    var isSingleSide: Bool { self == .left || self == .right }

    /// Each side gets its own entry per set, left then right. Bilateral and a
    /// pinned side log one entry, in the primary fields.
    var logsEachSide: Bool { self == .unilateral }

    /// The side a pinned exercise works, as a prompt: "Left side".
    var sideName: String? {
        switch self {
        case .left:  return "Left side"
        case .right: return "Right side"
        default:     return nil
        }
    }

    /// The tag on a pinned side's logged sets: "(L)" or "(R)".
    var sideTag: String? {
        switch self {
        case .left:  return "(L)"
        case .right: return "(R)"
        default:     return nil
        }
    }

    /// This value after an `is_bilateral` write: true is bilateral; false keeps
    /// a one-sided value, as the API does for older clients.
    func settingIsBilateral(_ isBilateral: Bool) -> Laterality {
        if isBilateral { return .bilateral }
        return self == .bilateral ? .unilateral : self
    }
}

extension Laterality {
    private enum Keys: String, CodingKey {
        case laterality
        case isBilateral = "is_bilateral"
    }

    /// The `laterality` of the object `decoder` holds, derived from
    /// `is_bilateral` when the key is missing or holds a value this build
    /// doesn't know (an older or newer API, or JSON cached before the key).
    static func decode(from decoder: Decoder) throws -> Laterality {
        let container = try decoder.container(keyedBy: Keys.self)
        if let raw = try container.decodeIfPresent(String.self, forKey: .laterality),
           let laterality = Laterality(rawValue: raw) {
            return laterality
        }
        return Laterality(isBilateral: try container.decode(Bool.self, forKey: .isBilateral))
    }
}
