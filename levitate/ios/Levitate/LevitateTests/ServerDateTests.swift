import XCTest
@testable import Levitate

final class ServerDateTests: XCTestCase {
    func testParsesFractionalAndWholeSecondTimestamps() {
        let whole = ServerDate.parse("2026-09-26T03:00:00Z")
        let fractional = ServerDate.parse("2026-09-26T03:00:00.123Z")
        XCTAssertNotNil(whole)
        XCTAssertNotNil(fractional)
        XCTAssertEqual(fractional!.timeIntervalSince(whole!), 0.123, accuracy: 0.001)
        XCTAssertNotNil(ServerDate.parse("2026-09-26T03:00:00+02:00"))
        XCTAssertNil(ServerDate.parse("2026-09-26"))
    }

    func testWorkoutLogSummaryShowsWholeSecondDate() throws {
        let json = """
        [{"id":"l1","workout_id":"w1","workout_name":"Foundation A","date":"2026-09-26T03:00:00Z",
          "duration_seconds":2700,"session_mode":"youLead","set_count":9,
          "created_at":"2026-09-26T03:00:00Z"}]
        """
        let logs = try JSONDecoder().decode([WorkoutLogSummary].self, from: Data(json.utf8))
        XCTAssertNotNil(logs.first?.parsedDate)
    }
}
