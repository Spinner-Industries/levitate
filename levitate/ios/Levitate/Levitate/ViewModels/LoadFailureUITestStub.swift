import Foundation

/// Fails a screen's first load and lets the retry succeed, so UI tests can see
/// the failed state and recover from it.
///
/// Launch with `--ui-testing-load-failure` and `UI_TEST_LOAD_FAILURE_SCREEN`
/// set to a `Screen` raw value; `RootView` then hosts only that screen.
enum LoadFailureUITestStub {
    static let launchArgument = "--ui-testing-load-failure"

    enum Screen: String {
        case history, home, calendar, logDetail, scheduleSheet
        case myWorkouts, myProgressions, myExercises, myMovements, sessionHistory
        case myExercisesList, myMovementsList, sessionHistoryList
        case marketplaceWorkouts, marketplaceDetail, exercisePicker, movementPicker, gymPicker
        case goals, gyms, bandTypes, machineTypes, documents, injuries, injuryDetail
        case addMarketExercise
    }

    static var screen: Screen? {
        guard ProcessInfo.processInfo.arguments.contains(launchArgument) else { return nil }
        return ProcessInfo.processInfo.environment["UI_TEST_LOAD_FAILURE_SCREEN"].flatMap(Screen.init(rawValue:))
    }

    // Static so a re-render of the host doesn't reset it.
    private static var attempts = 0

    static func failOnce<T>(then value: T) async throws -> T {
        attempts += 1
        if attempts == 1 { throw URLError(.notConnectedToInternet) }
        return value
    }

    /// For an action (a delete) that must fail every time.
    static func alwaysFail() async throws {
        throw URLError(.notConnectedToInternet)
    }
}
