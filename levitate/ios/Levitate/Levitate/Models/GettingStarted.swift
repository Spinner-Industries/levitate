import Foundation

/// The getting started checklist on Home, as `GET /user-profile/getting-started`
/// works it out from the account's data. Nothing about it is kept on the
/// device, so the card is the same on every device the account uses.
struct GettingStarted: Decodable, Equatable {
    enum StepKey: String, CaseIterable {
        case scheduleWorkout = "schedule_workout"
        case finishSession = "finish_session"
        case addActivity = "add_activity"
        case connectIntegration = "connect_integration"

        var title: String {
            switch self {
            case .scheduleWorkout: return "Schedule a workout"
            case .finishSession: return "Finish a session"
            case .addActivity: return "Add an activity"
            case .connectIntegration: return "Connect a service"
            }
        }

        var hint: String? {
            switch self {
            case .addActivity: return "A ride, a run, a day of climbing"
            case .connectIntegration: return "Import activities from Apple Health and others"
            case .scheduleWorkout, .finishSession: return nil
            }
        }
    }

    struct Step: Equatable, Identifiable {
        let key: StepKey
        var done: Bool
        /// On the integrations step: the services that tick it.
        var providers: [String] = []

        var id: String { key.rawValue }
    }

    /// In the API's order; a key this build does not know is left out.
    var steps: [Step]
    var complete: Bool
    var dismissedAt: String?

    enum CodingKeys: String, CodingKey {
        case steps, complete
        case dismissedAt = "dismissed_at"
    }

    private struct RawStep: Decodable {
        let key: String
        let done: Bool
        let providers: [String]?
    }

    init(steps: [Step], complete: Bool, dismissedAt: String? = nil) {
        self.steps = steps
        self.complete = complete
        self.dismissedAt = dismissedAt
    }

    init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        steps = try container.decode([RawStep].self, forKey: .steps).compactMap { raw in
            StepKey(rawValue: raw.key).map { Step(key: $0, done: raw.done, providers: raw.providers ?? []) }
        }
        complete = try container.decode(Bool.self, forKey: .complete)
        dismissedAt = try container.decodeIfPresent(String.self, forKey: .dismissedAt)
    }

    /// The rows this device shows: the integrations step is left out when
    /// Apple Health is the only service that ticks it and Health is not on
    /// this device.
    func shownSteps(healthAvailable: Bool) -> [Step] {
        steps.filter { step in
            !(step.key == .connectIntegration && step.providers == ["apple_health"] && !healthAvailable)
        }
    }

    func doneCount(healthAvailable: Bool) -> Int {
        shownSteps(healthAvailable: healthAvailable).filter(\.done).count
    }

    func isComplete(healthAvailable: Bool) -> Bool {
        complete || shownSteps(healthAvailable: healthAvailable).allSatisfy(\.done)
    }

    /// The card shows once the checklist has loaded, while the first workout
    /// tour is not showing, until it is dismissed or complete.
    static func isVisible(_ checklist: GettingStarted?, tourActive: Bool, healthAvailable: Bool) -> Bool {
        guard let checklist, !tourActive else { return false }
        return checklist.dismissedAt == nil && !checklist.isComplete(healthAvailable: healthAvailable)
    }
}
