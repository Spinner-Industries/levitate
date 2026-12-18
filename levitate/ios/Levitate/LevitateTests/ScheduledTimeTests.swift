import XCTest
@testable import Levitate

/// A scheduled workout's optional start time: read from the API, shown in the
/// user's clock, set from a time picker, and sent so that an update can leave
/// it, clear it or change it.
final class ScheduledTimeTests: XCTestCase {
    private var utc: Calendar {
        var calendar = Calendar(identifier: .gregorian)
        calendar.timeZone = TimeZone(identifier: "UTC")!
        return calendar
    }

    private func scheduled(startTime: String) throws -> ScheduledWorkout {
        let json = """
        {"id":"s1","workout_id":"w1","workout_name":"Legs","enrollment_id":null,"week_number":null,"day_in_week":null,
         "date":"2026-12-18T00:00:00Z","start_time":\(startTime),"notes":null,"flag_reason":null,"flag_note":null,
         "created_at":"2026-12-17T08:00:00Z","updated_at":"2026-12-17T08:00:00Z"}
        """
        return try JSONDecoder().decode(ScheduledWorkout.self, from: Data(json.utf8))
    }

    func testDecodesTheStartTime() throws {
        XCTAssertEqual(try scheduled(startTime: "\"07:30\"").startTime, "07:30")
        XCTAssertNil(try scheduled(startTime: "null").startTime)
        XCTAssertNil(try scheduled(startTime: "null").startTimeText)
    }

    func testDisplaysInTheUsersClock() {
        // The formatter puts a narrow no-break space (U+202F) before "AM".
        let morning = ScheduledTime.display("07:30", locale: Locale(identifier: "en_US"))
        XCTAssertEqual(morning?.replacingOccurrences(of: "\u{202F}", with: " "), "7:30 AM")
        XCTAssertEqual(ScheduledTime.display("18:05", locale: Locale(identifier: "en_GB")), "18:05")
        XCTAssertNil(ScheduledTime.display("25:00"))
        XCTAssertNil(ScheduledTime.display("noon"))
    }

    func testReadsAndWritesATimePicker() throws {
        let day = try XCTUnwrap(utc.date(from: DateComponents(year: 2026, month: 12, day: 18)))
        let at = try XCTUnwrap(ScheduledTime.date("07:30", on: day, calendar: utc))
        XCTAssertEqual(utc.dateComponents([.year, .month, .day, .hour, .minute], from: at),
                       DateComponents(year: 2026, month: 12, day: 18, hour: 7, minute: 30))
        XCTAssertEqual(ScheduledTime.string(from: at, calendar: utc), "07:30")
        XCTAssertEqual(ScheduledTime.string(from: try XCTUnwrap(ScheduledTime.date("23:05", on: day, calendar: utc)), calendar: utc), "23:05")
        XCTAssertNil(ScheduledTime.date("24:00", on: day, calendar: utc))
        XCTAssertNil(ScheduledTime.date("7", on: day, calendar: utc))
    }

    func testSuggestsTheNextFullHour() throws {
        let now = try XCTUnwrap(utc.date(from: DateComponents(year: 2026, month: 12, day: 18, hour: 9, minute: 41)))
        XCTAssertEqual(ScheduledTime.string(from: ScheduledTime.suggested(now: now, calendar: utc), calendar: utc), "10:00")
    }

    private func body(_ update: ScheduledWorkoutUpdate) throws -> [String: Any] {
        let data = try JSONEncoder().encode(update)
        return try XCTUnwrap(JSONSerialization.jsonObject(with: data, options: .fragmentsAllowed) as? [String: Any])
    }

    func testAnUpdateLeavesClearsOrSetsTheStartTime() throws {
        let leave = try body(ScheduledWorkoutUpdate(date: "2026-12-19", notes: "gym"))
        XCTAssertEqual(leave["date"] as? String, "2026-12-19")
        XCTAssertEqual(leave["notes"] as? String, "gym")
        XCTAssertNil(leave["start_time"], "left out, the server keeps the time")

        let clear = try body(ScheduledWorkoutUpdate(date: "2026-12-19", notes: nil, startTime: .some(nil)))
        XCTAssertTrue(clear["start_time"] is NSNull, "null clears it")

        let set = try body(ScheduledWorkoutUpdate(date: "2026-12-19", notes: nil, startTime: "18:00"))
        XCTAssertEqual(set["start_time"] as? String, "18:00")
    }
}
