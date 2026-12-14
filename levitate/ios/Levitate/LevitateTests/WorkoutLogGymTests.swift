import XCTest
import Foundation
@testable import Levitate

/// #2644: the gym picked during a session shows on the saved log's detail.
final class WorkoutLogGymTests: XCTestCase {

    func testDetailDecodesTheGym() throws {
        let detail = try decodeDetail(extra: #","gym_id":"g1","gym_name":"Ironworks""#)
        XCTAssertEqual(detail.gymID, "g1")
        XCTAssertEqual(detail.gymName, "Ironworks")
    }

    func testNoGymOrOlderServerDecodesNil() throws {
        let explicitNull = try decodeDetail(extra: #","gym_id":null,"gym_name":null"#)
        XCTAssertNil(explicitNull.gymName)
        // Older API builds send neither key.
        let absent = try decodeDetail(extra: "")
        XCTAssertNil(absent.gymID)
        XCTAssertNil(absent.gymName)
    }

    private func decodeDetail(extra: String) throws -> WorkoutLogDetail {
        let json = """
        {"id":"l1","workout_id":null,"workout_name":"Free Form","date":"2026-10-09T10:00:00Z",
         "duration_seconds":2730,"session_mode":"youLead","notes":null,"sets":[],"exercise_notes":[],
         "created_at":"2026-10-09T10:00:00Z"\(extra)}
        """
        return try JSONDecoder().decode(WorkoutLogDetail.self, from: Data(json.utf8))
    }
}
