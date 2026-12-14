import XCTest
@testable import Levitate

final class QueuedWorkoutMissedTests: XCTestCase {
    private let pacific = TimeZone(identifier: "America/Los_Angeles")!
    private let tokyo = TimeZone(identifier: "Asia/Tokyo")!

    private func item(weekStart: String, completed: Int = 0, times: Int = 1) throws -> QueuedWorkout {
        let json = """
        {"id":"q1","user_id":"u1","workout_id":"w1","workout_name":"Test",
         "times_per_week":\(times),"completed_count":\(completed),"week_start":"\(weekStart)"}
        """
        return try JSONDecoder().decode(QueuedWorkout.self, from: Data(json.utf8))
    }

    /// Friday 2026-10-02 11:27 in the given zone.
    private func friday(in tz: TimeZone) -> Date {
        var cal = Calendar(identifier: .gregorian)
        cal.timeZone = tz
        return cal.date(from: DateComponents(year: 2026, month: 10, day: 2, hour: 11, minute: 27))!
    }

    func testCurrentWeekIsNotMissedWestOfUTC() throws {
        let queued = try item(weekStart: "2026-09-27")
        XCTAssertFalse(queued.isMissed(asOf: friday(in: pacific), timeZone: pacific))
    }

    func testCurrentWeekIsNotMissedEastOfUTC() throws {
        let queued = try item(weekStart: "2026-09-27")
        XCTAssertFalse(queued.isMissed(asOf: friday(in: tokyo), timeZone: tokyo))
    }

    func testPreviousWeekIsMissed() throws {
        let queued = try item(weekStart: "2026-09-20")
        XCTAssertTrue(queued.isMissed(asOf: friday(in: pacific), timeZone: pacific))
        XCTAssertTrue(queued.isMissed(asOf: friday(in: tokyo), timeZone: tokyo))
    }

    func testCompletedPreviousWeekIsNotMissed() throws {
        let queued = try item(weekStart: "2026-09-20", completed: 1)
        XCTAssertFalse(queued.isMissed(asOf: friday(in: pacific), timeZone: pacific))
    }
}
