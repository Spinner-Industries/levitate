import XCTest
@testable import Levitate

/// App Leads' timed exercise and setup countdowns follow the clock, so time
/// spent in the background counts, and time spent paused does not.
@MainActor
final class SessionCountdownTests: XCTestCase {
    private let start = Date(timeIntervalSince1970: 1_800_000_000)

    // MARK: - Following the clock

    func testStartsAtTheFullTime() {
        let countdown = running(60)
        XCTAssertEqual(countdown.secondsRemaining, 60)
        XCTAssertEqual(countdown.endDate, at(60))
    }

    func testRemainingFollowsTheClockHoweverFewTicksRan() {
        var countdown = running(60)
        countdown.tick(now: at(1))
        XCTAssertEqual(countdown.secondsRemaining, 59)
        countdown.tick(now: at(41))
        XCTAssertEqual(countdown.secondsRemaining, 19, "40 seconds away count")
    }

    func testATickThatRunsALittleLateDoesNotSkipASecond() {
        var countdown = running(60)
        countdown.tick(now: at(1.02))
        XCTAssertEqual(countdown.secondsRemaining, 59)
        countdown.tick(now: at(60.02))
        XCTAssertEqual(countdown.secondsRemaining, 0)
    }

    func testNeverBelowZero() {
        var countdown = running(30)
        countdown.tick(now: at(30))
        XCTAssertEqual(countdown.secondsRemaining, 0)
        countdown.tick(now: at(500))
        XCTAssertEqual(countdown.secondsRemaining, 0, "an end date in the past reports zero")
    }

    func testStartingAgainReplacesTheEndDate() {
        var countdown = running(60)
        countdown.start(seconds: 25, now: at(10), isPaused: false)
        countdown.tick(now: at(15))
        XCTAssertEqual(countdown.secondsRemaining, 20)
    }

    // MARK: - Pause

    func testAPauseKeepsTheRemainingTimeHoweverLongItLasts() {
        var countdown = running(60)
        countdown.pause(now: at(20))
        XCTAssertNil(countdown.endDate)
        XCTAssertEqual(countdown.secondsRemaining, 40)
        countdown.tick(now: at(10_000))
        XCTAssertEqual(countdown.secondsRemaining, 40)
    }

    func testAResumeContinuesFromTheKeptTime() {
        var countdown = running(60)
        countdown.pause(now: at(20))
        countdown.resume(now: at(500))
        XCTAssertEqual(countdown.secondsRemaining, 40)
        countdown.tick(now: at(510))
        XCTAssertEqual(countdown.secondsRemaining, 30)
    }

    func testStartedWhilePausedWaitsForResume() {
        var countdown = SessionCountdown()
        countdown.start(seconds: 45, now: start, isPaused: true)
        countdown.tick(now: at(30))
        XCTAssertEqual(countdown.secondsRemaining, 45)
        countdown.resume(now: at(30))
        countdown.tick(now: at(35))
        XCTAssertEqual(countdown.secondsRemaining, 40)
    }

    func testResumingARunningCountdownChangesNothing() {
        var countdown = running(60)
        countdown.resume(now: at(10))
        XCTAssertEqual(countdown.endDate, at(60))
    }

    func testPausingTwiceKeepsTheFirstPausesTime() {
        var countdown = running(60)
        countdown.pause(now: at(20))
        countdown.pause(now: at(50))
        XCTAssertEqual(countdown.secondsRemaining, 40)
    }

    func testResumingACountdownThatNeverStartedDoesNotStartIt() {
        var countdown = SessionCountdown()
        countdown.resume(now: start)
        XCTAssertNil(countdown.endDate)
    }

    // MARK: - Running out while away

    func testRanOutAwayOnlyWellAfterTheEnd() {
        let countdown = running(10)
        XCTAssertFalse(countdown.ranOutAway(now: at(5)))
        XCTAssertFalse(countdown.ranOutAway(now: at(10.05)), "the tick that ends it on screen")
        XCTAssertFalse(countdown.ranOutAway(now: at(11)), "ticks after a pause can land up to a second late")
        XCTAssertTrue(countdown.ranOutAway(now: at(40)))
    }

    func testAPausedCountdownDoesNotRunOutAway() {
        var countdown = running(10)
        countdown.pause(now: at(5))
        XCTAssertFalse(countdown.ranOutAway(now: at(500)))
    }

    /// Away for longer than the time left, the set logs its whole target,
    /// not the time run when the app left.
    func testACountdownThatEndedWhileAwayLogsTheFullTarget() throws {
        let ex = try exercise(duration: 60)
        let target = try XCTUnwrap(ex.timedTarget)
        var countdown = running(target)
        countdown.tick(now: at(20))
        XCTAssertEqual(countdown.secondsRemaining, 40, "on screen when the app left")

        countdown.tick(now: at(300))
        let elapsed = GuidedTimedSet.elapsed(target: target, remaining: countdown.secondsRemaining, counted: 0)
        guard case .log(let logged) = GuidedTimedSet.outcome(
            for: ex, isTimingLeftSide: true, elapsed: elapsed, leftSideElapsed: 0
        ) else {
            return XCTFail("a bilateral timed set has one side")
        }
        XCTAssertEqual(logged.durationSeconds, 60)
    }

    // MARK: - Session time after setup

    func testTimeAwayDuringSetupIsNotSessionTime() {
        XCTAssertEqual(running(30).secondsAfterEnd(from: at(5), to: at(20)), 0)
    }

    func testTimeAwayAfterSetupRanOutIsSessionTime() {
        XCTAssertEqual(running(30).secondsAfterEnd(from: at(5), to: at(50)), 20)
        XCTAssertEqual(running(30).secondsAfterEnd(from: at(100), to: at(140)), 40, "setup was long over")
    }

    func testAllTimeAwayIsSessionTimeWithoutASetup() {
        XCTAssertEqual(SessionCountdown().secondsAfterEnd(from: at(5), to: at(50)), 45)
    }

    // MARK: - Fixtures

    private func at(_ seconds: TimeInterval) -> Date { start.addingTimeInterval(seconds) }

    private func running(_ seconds: Int) -> SessionCountdown {
        var countdown = SessionCountdown()
        countdown.start(seconds: seconds, now: start, isPaused: false)
        return countdown
    }

    private func exercise(duration: Int) throws -> WorkoutExercise {
        let json = #"""
        {"id": "we-1", "workout_id": "workout-1", "movement_id": null, "movement_name": "Plank",
         "exercise_name": "Plank", "exercise_type": "timer", "section": "main", "section_id": null,
         "sort_order": 0, "suggested_sets": 3, "suggested_duration": \#(duration),
         "rest_duration": null, "has_photo": false, "laterality": "bilateral", "is_bilateral": true}
        """#
        return try JSONDecoder().decode(WorkoutExercise.self, from: Data(json.utf8))
    }
}
