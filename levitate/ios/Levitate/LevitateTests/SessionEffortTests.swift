import XCTest
import Foundation
@testable import Levitate

/// ADR 031 Task 7: one whole-session effort rating; the API derives the load.
final class SessionEffortTests: XCTestCase {

    // MARK: - Scale

    func testScaleIsZeroThroughTenWithThreeAnchors() {
        XCTAssertEqual(SessionEffort.values, Array(0...10))
        XCTAssertEqual(SessionEffort.anchor(for: 0), "Rest")
        XCTAssertEqual(SessionEffort.anchor(for: 5), "Hard")
        XCTAssertEqual(SessionEffort.anchor(for: 10), "Maximal")
        XCTAssertNil(SessionEffort.anchor(for: 7))
    }

    func testCopyNeverSaysRPE() {
        let copy = [SessionEffort.prompt] + SessionEffort.values.compactMap(SessionEffort.anchor(for:))
        for text in copy {
            XCTAssertFalse(text.uppercased().contains("RPE"), text)
        }
    }

    func testTappingTheSelectedRatingClearsIt() {
        XCTAssertEqual(SessionEffort.toggled(nil, tapped: 7), 7)
        XCTAssertEqual(SessionEffort.toggled(3, tapped: 7), 7)
        XCTAssertNil(SessionEffort.toggled(7, tapped: 7))
        XCTAssertEqual(SessionEffort.toggled(nil, tapped: 0), 0)
    }

    // MARK: - Display

    func testSummaryLabels() {
        XCTAssertEqual(SessionEffort.ratingLabel(7), "7 / 10")
        XCTAssertEqual(SessionEffort.ratingLabel(0), "0 / 10")
        XCTAssertEqual(SessionEffort.loadLabel(318.5), "319")
        XCTAssertEqual(SessionEffort.loadLabel(420), "420")
        XCTAssertEqual(SessionEffort.loadLabel(0), "0")
    }

    // MARK: - Decoding

    func testDetailDecodesServerDerivedLoad() throws {
        let detail = try decodeDetail(extra: #","session_rpe":7,"session_load":318.5"#)
        XCTAssertEqual(detail.sessionRPE, 7)
        XCTAssertEqual(detail.sessionLoad, 318.5)
    }

    func testUnratedSessionDecodesNilLoadNotZero() throws {
        let explicitNull = try decodeDetail(extra: #","session_rpe":null,"session_load":null"#)
        XCTAssertNil(explicitNull.sessionRPE)
        XCTAssertNil(explicitNull.sessionLoad)
        // Older API builds send neither key.
        let absent = try decodeDetail(extra: "")
        XCTAssertNil(absent.sessionRPE)
        XCTAssertNil(absent.sessionLoad)
    }

    func testCreateResponseDecodesLoad() throws {
        let json = #"""
        {"id":"l1","workout_id":null,"scheduled_workout_id":null,"gym_id":null,"date":"2026-10-09T10:00:00Z",
         "duration_seconds":3600,"session_mode":"youLead","notes":null,"session_rpe":5,"session_load":300,
         "created_at":"2026-10-09T10:00:00Z"}
        """#
        let log = try JSONDecoder().decode(WorkoutLog.self, from: Data(json.utf8))
        XCTAssertEqual(log.sessionRPE, 5)
        XCTAssertEqual(log.sessionLoad, 300)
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
