import Foundation

/// An adaptive-engine decision on a workout the engine may not change (ADR 031
/// Task 21): shown as a pre-filled value with its reason, accepted in one tap,
/// rejected in one tap, or overridden by editing the value.
struct EngineSuggestion: Identifiable, Decodable, Equatable {
    let id: String
    /// "load_progression" | "volume_escalation"
    let rule: String
    let workoutExerciseId: String
    let exerciseName: String
    let reason: String
    /// "target_weight" | "working_sets"
    let field: String
    let currentValue: Double
    let suggestedValue: Double
    let unit: String?

    enum CodingKeys: String, CodingKey {
        case id, rule, reason, field, unit
        case workoutExerciseId = "workout_exercise_id"
        case exerciseName = "exercise_name"
        case currentValue = "current_value"
        case suggestedValue = "suggested_value"
    }

    /// No suggestion is shown without a human-readable reason.
    var isShowable: Bool { !reason.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty }

    static func showable(_ suggestions: [EngineSuggestion]) -> [EngineSuggestion] {
        suggestions.filter(\.isShowable)
    }

    var isWorkingSets: Bool { field == "working_sets" }

    /// "55 lb" or "4 working sets".
    func label(_ value: Double) -> String {
        if isWorkingSets {
            let n = Int(value)
            return n == 1 ? "1 working set" : "\(n) working sets"
        }
        return [Bodyweight.formatted(value), unit].compactMap { $0 }.joined(separator: " ")
    }

    /// The value pre-filled in the editable field.
    var prefilled: String { isWorkingSets ? String(Int(suggestedValue)) : Bodyweight.formatted(suggestedValue) }

    /// What the user's entry means: the suggested value is an accept, any
    /// other valid value an override, and anything else nothing.
    func decision(for entry: String) -> SuggestionDecision? {
        guard let value = Double(entry.trimmingCharacters(in: .whitespaces).replacingOccurrences(of: ",", with: ".")),
              value > 0 else { return nil }
        if isWorkingSets && value.rounded() != value { return nil }
        if abs(value - suggestedValue) < 0.0001 { return .accept }
        return .override(value)
    }
}

enum SuggestionDecision: Equatable {
    case accept
    case reject
    case override(Double)

    var name: String {
        switch self {
        case .accept: return "accept"
        case .reject: return "reject"
        case .override: return "override"
        }
    }

    var chosenValue: Double? {
        if case .override(let v) = self { return v }
        return nil
    }
}
