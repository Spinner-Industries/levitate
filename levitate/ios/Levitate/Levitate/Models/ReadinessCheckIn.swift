import Foundation

/// The optional pre-session readiness check-in (ADR 031 Task 9): three taps on
/// a 1–5 scale when a session starts. Every question is skippable, the whole
/// check-in can be turned off in Settings, and a skipped answer is sent as nil.
struct ReadinessCheckIn: Equatable, Codable {
    var sleep: Int?
    var soreness: Int?
    var energy: Int?

    /// @AppStorage key for the Settings toggle; on unless the user turns it off.
    static let enabledKey = "readinessCheckInEnabled"

    /// Whether to raise the check-in as a session starts. Never under UI tests:
    /// they launch straight into a session, and the sheet would cover it.
    static func shouldAsk(enabled: Bool, arguments: [String] = ProcessInfo.processInfo.arguments) -> Bool {
        enabled && !arguments.contains(where: { $0.hasPrefix("--ui-testing") })
    }

    static let values = Array(1...5)

    enum Question: CaseIterable {
        case sleep, soreness, energy

        var prompt: String {
            switch self {
            case .sleep: return "How did you sleep?"
            case .soreness: return "How sore are the muscles you're training today?"
            case .energy: return "How is your energy?"
            }
        }

        /// The words under the scale's ends (1 and 5).
        var anchors: (low: String, high: String) {
            switch self {
            case .sleep: return ("Poorly", "Great")
            case .soreness: return ("Not sore", "Very sore")
            case .energy: return ("Drained", "Great")
            }
        }

        /// Shown on the session's log detail.
        var title: String {
            switch self {
            case .sleep: return "Sleep"
            case .soreness: return "Soreness"
            case .energy: return "Energy"
            }
        }
    }

    subscript(question: Question) -> Int? {
        get {
            switch question {
            case .sleep: return sleep
            case .soreness: return soreness
            case .energy: return energy
            }
        }
        set {
            switch question {
            case .sleep: sleep = newValue
            case .soreness: soreness = newValue
            case .energy: energy = newValue
            }
        }
    }

    /// Tapping the selected answer again clears it.
    mutating func toggle(_ question: Question, tapped: Int) {
        self[question] = self[question] == tapped ? nil : tapped
    }

    static func ratingLabel(_ rating: Int) -> String {
        "\(rating) / 5"
    }
}
