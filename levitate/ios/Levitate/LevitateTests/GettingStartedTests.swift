import XCTest
@testable import Levitate

/// The getting started checklist: decoding the API's answer, the done count,
/// when Home shows the card, and the integrations step on a device without
/// Apple Health.
final class GettingStartedTests: XCTestCase {
    private func decode(_ json: String) throws -> GettingStarted {
        try JSONDecoder().decode(GettingStarted.self, from: Data(json.utf8))
    }

    private let fourSteps = """
    {"steps": [
      {"key": "schedule_workout", "done": true},
      {"key": "finish_session", "done": false},
      {"key": "add_activity", "done": false},
      {"key": "connect_integration", "done": false, "providers": ["strava", "apple_health"]}
    ], "complete": false, "dismissed_at": null}
    """

    // MARK: - Decoding

    func testDecodesTheFourStepsInOrder() throws {
        let checklist = try decode(fourSteps)
        XCTAssertEqual(checklist.steps.map(\.key), [.scheduleWorkout, .finishSession, .addActivity, .connectIntegration])
        XCTAssertEqual(checklist.steps.map(\.done), [true, false, false, false])
        XCTAssertEqual(checklist.steps.last?.providers, ["strava", "apple_health"])
        XCTAssertFalse(checklist.complete)
        XCTAssertNil(checklist.dismissedAt)
    }

    func testDecodesWithoutTheIntegrationsStep() throws {
        let checklist = try decode("""
        {"steps": [
          {"key": "schedule_workout", "done": true},
          {"key": "finish_session", "done": true},
          {"key": "add_activity", "done": false}
        ], "complete": false, "dismissed_at": "2026-12-25T10:00:00Z"}
        """)
        XCTAssertEqual(checklist.steps.map(\.key), [.scheduleWorkout, .finishSession, .addActivity])
        XCTAssertEqual(checklist.steps.first?.providers, [])
        XCTAssertEqual(checklist.dismissedAt, "2026-12-25T10:00:00Z")
    }

    func testIgnoresAnUnknownStepKey() throws {
        let checklist = try decode("""
        {"steps": [
          {"key": "schedule_workout", "done": true},
          {"key": "invite_a_friend", "done": false},
          {"key": "finish_session", "done": false}
        ], "complete": false, "dismissed_at": null}
        """)
        XCTAssertEqual(checklist.steps.map(\.key), [.scheduleWorkout, .finishSession])
    }

    // MARK: - Done count

    func testDoneCount() throws {
        var checklist = try decode(fourSteps)
        XCTAssertEqual(checklist.doneCount(healthAvailable: true), 1)
        XCTAssertEqual(checklist.shownSteps(healthAvailable: true).count, 4)
        checklist.steps[2].done = true
        XCTAssertEqual(checklist.doneCount(healthAvailable: true), 2)
    }

    // MARK: - Visibility

    func testHiddenBeforeTheFirstLoad() {
        XCTAssertFalse(GettingStarted.isVisible(nil, tourActive: false, healthAvailable: true))
    }

    func testShownWhenOpenAndNotDismissed() throws {
        XCTAssertTrue(GettingStarted.isVisible(try decode(fourSteps), tourActive: false, healthAvailable: true))
    }

    func testHiddenWhileTheTourIsActive() throws {
        XCTAssertFalse(GettingStarted.isVisible(try decode(fourSteps), tourActive: true, healthAvailable: true))
    }

    func testHiddenWhenDismissed() throws {
        var checklist = try decode(fourSteps)
        checklist.dismissedAt = "2026-12-25T10:00:00Z"
        XCTAssertFalse(GettingStarted.isVisible(checklist, tourActive: false, healthAvailable: true))
    }

    func testHiddenWhenComplete() throws {
        var checklist = try decode(fourSteps)
        checklist.complete = true
        XCTAssertFalse(GettingStarted.isVisible(checklist, tourActive: false, healthAvailable: true))
    }

    // MARK: - A device without Apple Health

    private func threeDone(providers: [String]) -> GettingStarted {
        GettingStarted(steps: [
            .init(key: .scheduleWorkout, done: true),
            .init(key: .finishSession, done: true),
            .init(key: .addActivity, done: true),
            .init(key: .connectIntegration, done: false, providers: providers),
        ], complete: false)
    }

    func testOnlyAppleHealthWithoutHealthDropsTheRowAndCountsComplete() {
        let checklist = threeDone(providers: ["apple_health"])
        XCTAssertEqual(checklist.shownSteps(healthAvailable: false).map(\.key), [.scheduleWorkout, .finishSession, .addActivity])
        XCTAssertEqual(checklist.doneCount(healthAvailable: false), 3)
        XCTAssertTrue(checklist.isComplete(healthAvailable: false))
        XCTAssertFalse(GettingStarted.isVisible(checklist, tourActive: false, healthAvailable: false))

        // With Health on the device the row stays.
        XCTAssertEqual(checklist.shownSteps(healthAvailable: true).count, 4)
        XCTAssertTrue(GettingStarted.isVisible(checklist, tourActive: false, healthAvailable: true))
    }

    func testAnotherProviderKeepsTheRowWithoutHealth() {
        let checklist = threeDone(providers: ["strava", "apple_health"])
        XCTAssertEqual(checklist.shownSteps(healthAvailable: false).count, 4)
        XCTAssertFalse(checklist.isComplete(healthAvailable: false))
        XCTAssertTrue(GettingStarted.isVisible(checklist, tourActive: false, healthAvailable: false))
    }

    // MARK: - Rows

    func testRowTitlesAndHints() {
        XCTAssertEqual(GettingStarted.StepKey.allCases.map(\.title),
                       ["Schedule a workout", "Finish a session", "Add an activity", "Connect a service"])
        XCTAssertEqual(GettingStarted.StepKey.addActivity.hint, "A ride, a run, a day of climbing")
        XCTAssertEqual(GettingStarted.StepKey.connectIntegration.hint, "Import activities from Apple Health and others")
        XCTAssertNil(GettingStarted.StepKey.scheduleWorkout.hint)
    }
}
