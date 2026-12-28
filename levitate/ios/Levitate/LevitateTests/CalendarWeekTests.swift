import XCTest
@testable import Levitate

/// The calendar's week strip runs Sunday to Saturday, like its month grid,
/// whatever day the region's week starts on.
@MainActor
final class CalendarWeekTests: XCTestCase {
    func testTheWeekStartsOnSundayWhereWeeksStartOnMonday() {
        // Sunday 6 to Saturday 12 December 2026.
        for day in 6...12 {
            XCTAssertEqual(week(ofDecember: day, firstWeekday: 2), Array(6...12), "December \(day)")
        }
    }

    func testTheWeekStartsOnSundayWhereWeeksStartOnSunday() {
        for day in 6...12 {
            XCTAssertEqual(week(ofDecember: day, firstWeekday: 1), Array(6...12), "December \(day)")
        }
    }

    private func week(ofDecember day: Int, firstWeekday: Int) -> [Int] {
        var calendar = Calendar(identifier: .gregorian)
        calendar.timeZone = TimeZone(identifier: "UTC")!
        calendar.firstWeekday = firstWeekday
        // As in the ISO regions that start the week on Monday.
        calendar.minimumDaysInFirstWeek = firstWeekday == 2 ? 4 : 1
        let date = calendar.date(from: DateComponents(year: 2026, month: 12, day: day, hour: 12))!
        return ScheduleWeek.days(containing: date, calendar: calendar).map { calendar.component(.day, from: $0) }
    }
}
