import XCTest
@testable import Levitate

// #2938: target_date is a calendar day. Decoded as UTC midnight, a goal dated
// yesterday read "2 days ago" west of UTC.
final class FitnessGoalTargetDateTests: XCTestCase {
    private let pst = TimeZone(identifier: "America/Los_Angeles")!

    private var cal: Calendar {
        var c = Calendar(identifier: .gregorian)
        c.timeZone = pst
        return c
    }

    private var now: Date { cal.date(from: DateComponents(year: 2026, month: 11, day: 27, hour: 16))! }

    func testYesterdayDecodedInLocalZoneReadsOneDayAgo() {
        let target = FitnessGoal.ymdFormatter(timeZone: pst).date(from: "2026-11-26")!
        XCTAssertEqual(GoalRow.daysUntilText(target, now: now, calendar: cal), "1 day ago")
    }

    func testTodayDecodedInLocalZoneReadsToday() {
        let target = FitnessGoal.ymdFormatter(timeZone: pst).date(from: "2026-11-27")!
        XCTAssertEqual(GoalRow.daysUntilText(target, now: now, calendar: cal), "Today!")
    }

    func testPickedDayLateInTheEveningEncodesAsThatDay() {
        let picked = cal.date(from: DateComponents(year: 2026, month: 11, day: 26, hour: 22))!
        XCTAssertEqual(FitnessGoal.ymdFormatter(timeZone: pst).string(from: picked), "2026-11-26")
    }

    func testDecodingUsesTheCurrentTimeZone() throws {
        let json = #"{"id":"g1","title":"QA Past Goal","category":"custom","target_date":"2026-11-26","status":"active"}"#
        let goal = try JSONDecoder().decode(FitnessGoal.self, from: Data(json.utf8))
        let parts = Calendar.current.dateComponents([.year, .month, .day, .hour], from: goal.targetDate)
        XCTAssertEqual(parts, DateComponents(year: 2026, month: 11, day: 26, hour: 0))
    }
}
