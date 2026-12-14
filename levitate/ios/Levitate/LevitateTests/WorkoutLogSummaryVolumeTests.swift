import XCTest
import AuthKit
@testable import Levitate

/// The workout-log list's root filter and total volume (#2355).
final class WorkoutLogSummaryVolumeTests: XCTestCase {
    func testDecodesTotalVolume() throws {
        let json = """
        [{"id":"l1","workout_id":"w1","workout_name":"Push Day","date":"2026-10-01T12:00:00Z",
          "duration_seconds":2700,"session_mode":"youLead","set_count":9,
          "total_volume_lb":1276,"total_volume_kg":578.8,"created_at":"2026-10-01T12:00:00Z"}]
        """
        let log = try XCTUnwrap(JSONDecoder().decode([WorkoutLogSummary].self, from: Data(json.utf8)).first)
        XCTAssertEqual(log.totalVolumeLb, 1276)
        XCTAssertEqual(log.totalVolumeKg, 578.8)
    }

    func testOlderPayloadWithoutVolumeStillDecodes() throws {
        let json = """
        [{"id":"l1","workout_id":null,"workout_name":"Free Form","date":"2026-10-01T12:00:00Z",
          "duration_seconds":600,"session_mode":"youLead","set_count":0,"created_at":"2026-10-01T12:00:00Z"}]
        """
        let log = try XCTUnwrap(JSONDecoder().decode([WorkoutLogSummary].self, from: Data(json.utf8)).first)
        XCTAssertNil(log.totalVolumeLb)
        XCTAssertNil(log.totalVolumeKg)
    }

    func testFilteredPathCarriesTheRootAndLimit() {
        XCTAssertEqual(APIClient.workoutLogsPath(workoutRootID: "root-1", limit: 5),
                       "/workout-logs?workout_root_id=root-1&limit=5")
    }
}
