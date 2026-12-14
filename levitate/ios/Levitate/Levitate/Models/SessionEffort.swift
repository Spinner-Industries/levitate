import Foundation

/// A whole-session effort rating (ADR 031 Task 7), asked once on the finish
/// screen. It is a 0–10 scale, not reps in reserve, because it describes the
/// whole session rather than closeness to failure on a set. The API stores it
/// as session_rpe, but the app never says "RPE" (#1584). Always skippable.
enum SessionEffort {
    static let values = Array(0...10)

    static let prompt = "How hard was this session?"

    /// The words shown under the scale's ends and midpoint.
    static func anchor(for value: Int) -> String? {
        switch value {
        case 0: return "Rest"
        case 5: return "Hard"
        case 10: return "Maximal"
        default: return nil
        }
    }

    /// Tapping the selected rating again clears it.
    static func toggled(_ current: Int?, tapped: Int) -> Int? {
        current == tapped ? nil : tapped
    }

    static func ratingLabel(_ rating: Int) -> String {
        "\(rating) / 10"
    }

    /// Session load is derived by the API (rating × minutes); shown whole.
    static func loadLabel(_ load: Double) -> String {
        "\(Int(load.rounded()))"
    }
}
