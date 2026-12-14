import XCTest
@testable import Levitate

/// ADR 031 Task 15: workout version history.
final class WorkoutVersionTests: XCTestCase {
    private let json = """
    [{"id":"v2","version":2,"name":"Upper A","created_at":"2026-10-09T15:30:00Z","author":"engine",
      "reason":"Last set had 4 reps in reserve.","is_current":true,
      "changes":[{"exercise_name":"Bench Press","kind":"changed","before":"3 × 6–8 reps","after":"3 × 6–8 reps @ 140 lb"},
                 {"exercise_name":"Dip","kind":"added","before":null,"after":"3 × 8 reps"},
                 {"exercise_name":"Curl","kind":"removed","before":"2 × 12 reps","after":null}]},
     {"id":"v1","version":1,"name":"Upper A","created_at":"2026-10-01T09:00:00Z","author":"engine",
      "reason":"Created from your AI fitness plan.","is_current":false,"changes":[]}]
    """

    private func versions() throws -> [WorkoutVersion] {
        try JSONDecoder().decode([WorkoutVersion].self, from: Data(json.utf8))
    }

    func testDecodesVersionsWithReasonAndChanges() throws {
        let v = try versions()
        XCTAssertEqual(v.count, 2)
        XCTAssertEqual(v[0].version, 2)
        XCTAssertTrue(v[0].isCurrent)
        XCTAssertTrue(v[0].isEngineChange)
        XCTAssertEqual(v[0].reason, "Last set had 4 reps in reserve.")
        XCTAssertEqual(v[0].changes.count, 3)
        XCTAssertNotNil(v[0].parsedDate)
        XCTAssertTrue(v[1].changes.isEmpty)
    }

    func testChangeSummaries() throws {
        let changes = try versions()[0].changes
        XCTAssertEqual(changes[0].summary, "Bench Press: 3 × 6–8 reps → 3 × 6–8 reps @ 140 lb")
        XCTAssertEqual(changes[1].summary, "Added Dip: 3 × 8 reps")
        XCTAssertEqual(changes[2].summary, "Removed Curl")
    }

    func testAuthorLabels() throws {
        let v = try versions()
        XCTAssertEqual(v[0].authorLabel, "Adjusted by the app")
        let userJSON = """
        [{"id":"v3","version":3,"name":"Upper A","created_at":"2026-10-09T16:00:00Z","author":"user",
          "reason":"Reverted to version 1.","is_current":true,"changes":[]},
         {"id":"v1","version":1,"name":"Upper A","created_at":"2026-10-01T09:00:00Z","author":"user",
          "reason":null,"is_current":false,"changes":[]}]
        """
        let user = try JSONDecoder().decode([WorkoutVersion].self, from: Data(userJSON.utf8))
        XCTAssertEqual(user[0].authorLabel, "Changed by you")
        XCTAssertEqual(user[1].authorLabel, "Created")
        XCTAssertNil(user[1].reason)
    }
}
