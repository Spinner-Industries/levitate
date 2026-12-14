import XCTest
@testable import Levitate

// #2921: a goal one day past its target date reads "1 day ago", not "1 days ago".
final class GoalRowDaysTextTests: XCTestCase {
    private let cal: Calendar = {
        var c = Calendar(identifier: .gregorian)
        c.timeZone = TimeZone(identifier: "UTC")!
        return c
    }()
    private var now: Date { cal.date(from: DateComponents(year: 2026, month: 11, day: 27, hour: 14))! }

    private func text(daysFromNow offset: Int) -> String {
        let date = cal.date(byAdding: .day, value: offset, to: now)!
        return GoalRow.daysUntilText(date, now: now, calendar: cal)
    }

    func testYesterdayIsSingular() {
        XCTAssertEqual(text(daysFromNow: -1), "1 day ago")
    }

    func testSeveralDaysAgoIsPlural() {
        XCTAssertEqual(text(daysFromNow: -23), "23 days ago")
    }

    func testToday() {
        XCTAssertEqual(text(daysFromNow: 0), "Today!")
    }

    func testTomorrowIsSingular() {
        XCTAssertEqual(text(daysFromNow: 1), "1 day away")
    }

    func testSeveralDaysAwayIsPlural() {
        XCTAssertEqual(text(daysFromNow: 5), "5 days away")
    }
}
