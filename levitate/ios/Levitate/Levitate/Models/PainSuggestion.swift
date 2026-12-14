import Foundation

/// A substitution suggestion after repeated pain on one exercise (ADR 031
/// Task 19). Only ever a suggestion: nothing changes a workout. `message` is
/// the server's copy, shown verbatim so no client adds interpretation.
struct PainSuggestion: Identifiable, Decodable, Equatable {
    let id: String
    let exerciseName: String
    let substituteName: String?
    let message: String

    enum CodingKeys: String, CodingKey {
        case id, message
        case exerciseName = "exercise_name"
        case substituteName = "substitute_name"
    }

    /// The card title, e.g. "Consider swapping Back Squat".
    var title: String { "Consider swapping \(exerciseName)" }

    /// The suggestions Home shows, minus any dismissed this session.
    static func visible(_ suggestions: [PainSuggestion], dismissed: Set<String>) -> [PainSuggestion] {
        suggestions.filter { !dismissed.contains($0.id) }
    }
}
