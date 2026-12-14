import XCTest
@testable import Levitate

final class GoalRowTests: XCTestCase {
    private var calendar: Calendar {
        var cal = Calendar(identifier: .gregorian)
        cal.timeZone = TimeZone(identifier: "UTC")!
        return cal
    }

    private func text(daysFromNow days: Int) -> String {
        let now = calendar.date(from: DateComponents(year: 2026, month: 11, day: 27, hour: 15))!
        let target = calendar.date(byAdding: .day, value: days, to: now)!
        return GoalRow.daysUntilText(target, now: now, calendar: calendar)
    }

    /// The row read "1 days ago" to QA (#2922); one day either side is singular.
    func testDaysUntilTextIsSingularForOneDay() {
        XCTAssertEqual(text(daysFromNow: -1), "1 day ago")
        XCTAssertEqual(text(daysFromNow: 1), "1 day away")
    }

    func testDaysUntilTextOtherwise() {
        XCTAssertEqual(text(daysFromNow: -3), "3 days ago")
        XCTAssertEqual(text(daysFromNow: 0), "Today!")
        XCTAssertEqual(text(daysFromNow: 40), "40 days away")
    }
}
