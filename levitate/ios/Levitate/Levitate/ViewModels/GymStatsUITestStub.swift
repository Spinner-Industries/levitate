import Foundation

/// My Gyms and a gym's stats under `--ui-testing-gym-stats`: one gym from the
/// public catalog, "Harbor Strength". Launch with `--ui-testing-social` too,
/// whose signed-in user the My Gyms notice is kept for.
///
/// Configured through the launch environment:
///   * `UI_TEST_GYM_STATS` — `full` (default; every figure), `partial`
///     (members and sessions only), `none` (every figure insufficient), or
///     `failure` (the first load fails, then `full`)
///   * `UI_TEST_KEEP_GYM_STATS_NOTICE=1` — keep whether the notice was seen
///     as an earlier launch left it, for a test that relaunches
@MainActor
final class GymStatsUITestStub {
    static let launchArgument = "--ui-testing-gym-stats"

    static var isEnabled: Bool {
        ProcessInfo.processInfo.arguments.contains(launchArgument)
    }

    static let shared = GymStatsUITestStub()

    private let mode: String
    private var hasFailed = false

    init(environment: [String: String] = ProcessInfo.processInfo.environment, defaults: UserDefaults = .standard) {
        mode = environment["UI_TEST_GYM_STATS"] ?? "full"
        if environment["UI_TEST_KEEP_GYM_STATS_NOTICE"] != "1" {
            defaults.removeObject(forKey: GymStatsNotice.key(for: SocialUITestStub.shared.signedInProfile.id))
        }
    }

    func fetchGyms() -> [Gym] {
        [Gym(
            id: "gym-stats-gym", name: "Harbor Strength", address: "1 Harbor Road", notes: nil,
            city: nil, region: nil, country: nil, catalogStatus: "approved", catalogNote: nil, userID: nil,
            createdAt: "2026-01-01T00:00:00Z", updatedAt: "2026-01-01T00:00:00Z"
        )]
    }

    func fetchStats() throws -> GymStats {
        var stats = GymStats()
        if mode == "none" { return stats }
        if mode == "failure", !hasFailed {
            hasFailed = true
            throw URLError(.notConnectedToInternet)
        }
        stats.members = 23
        stats.sessionsPerWeek = 41.5
        if mode == "partial" { return stats }
        stats.busiestTimes = [.evening, .morning]
        stats.topExercises = ["Back Squat", "Bench Press", "Deadlift"]
        stats.topMachines = ["Hammer Strength Leg Press", "Life Fitness Cable Crossover"]
        return stats
    }
}
