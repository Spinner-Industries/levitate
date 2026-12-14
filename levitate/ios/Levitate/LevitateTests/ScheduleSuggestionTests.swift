import XCTest
@testable import Levitate

/// ADR 031 Task 20: decoding the schedule suggestion and passing the previous dismissal.
final class ScheduleSuggestionTests: XCTestCase {
    private func decode(_ json: String) throws -> ScheduleSuggestion {
        try JSONDecoder().decode(ScheduleSuggestion.self, from: Data(json.utf8))
    }

    func testShownMessageOnlyWhenSuggested() throws {
        let suggested = try decode("""
        {"window_start":"2026-09-06T00:00:00Z","window_end":"2026-10-04T00:00:00Z","scheduled":8,"completed":5,
         "completion_rate":0.625,"enough_history":true,"suppressed":false,"next_eligible_at":null,"suggest":true,
         "suggested_times_per_week":2,"message":"To protect your consistency, consider planning 2 sessions a week."}
        """)
        XCTAssertEqual(suggested.suggestedTimesPerWeek, 2)
        XCTAssertEqual(suggested.shownMessage, "To protect your consistency, consider planning 2 sessions a week.")

        let quiet = try decode("""
        {"window_start":"2026-09-06T00:00:00Z","window_end":"2026-10-04T00:00:00Z","scheduled":0,"completed":0,
         "completion_rate":null,"enough_history":false,"suppressed":false,"next_eligible_at":null,"suggest":false,
         "suggested_times_per_week":null,"message":null}
        """)
        XCTAssertNil(quiet.shownMessage)
    }

    func testPathCarriesThePreviousDismissal() {
        XCTAssertEqual(ScheduleSuggestion.path(previousDismissal: nil), "/schedule-suggestion")
        let date = Date(timeIntervalSince1970: 1_790_000_000) // 2026-09-21T14:13:20Z
        XCTAssertEqual(ScheduleSuggestion.path(previousDismissal: date),
                       "/schedule-suggestion?previous_at=2026%2D09%2D21T14%3A13%3A20Z")
    }
}
