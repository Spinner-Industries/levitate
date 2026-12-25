import Foundation

/// The getting started checklist under `--ui-testing-getting-started`: two
/// steps done and two not, and a dismissal kept in memory for the launch.
/// `UI_TEST_GETTING_STARTED_DONE` lists the done step keys, comma-separated
/// (by default `schedule_workout,finish_session`), so a test can reach every
/// row open.
@MainActor
final class GettingStartedUITestStub {
    static let launchArgument = "--ui-testing-getting-started"

    static var isEnabled: Bool {
        ProcessInfo.processInfo.arguments.contains(launchArgument)
    }

    static let shared = GettingStartedUITestStub()

    private var checklist: GettingStarted

    init(environment: [String: String] = ProcessInfo.processInfo.environment) {
        let done = Set((environment["UI_TEST_GETTING_STARTED_DONE"] ?? "schedule_workout,finish_session").split(separator: ",").map(String.init))
        checklist = GettingStarted(steps: GettingStarted.StepKey.allCases.map { key in
            GettingStarted.Step(key: key, done: done.contains(key.rawValue),
                                providers: key == .connectIntegration ? ["strava", "apple_health"] : [])
        }, complete: false)
    }

    func fetch() -> GettingStarted {
        checklist
    }

    func dismiss() -> GettingStarted {
        if checklist.dismissedAt == nil {
            checklist.dismissedAt = ISO8601DateFormatter().string(from: Date())
        }
        return checklist
    }
}
