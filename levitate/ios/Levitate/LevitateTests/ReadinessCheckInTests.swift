import XCTest
import Foundation
@testable import Levitate

/// ADR 031 Task 9: an optional, skippable pre-session readiness check-in.
final class ReadinessCheckInTests: XCTestCase {

    func testScaleIsOneThroughFive() {
        XCTAssertEqual(ReadinessCheckIn.values, [1, 2, 3, 4, 5])
        XCTAssertEqual(ReadinessCheckIn.ratingLabel(4), "4 / 5")
    }

    func testThreeQuestionsEachWithAnchors() {
        XCTAssertEqual(ReadinessCheckIn.Question.allCases, [.sleep, .soreness, .energy])
        for question in ReadinessCheckIn.Question.allCases {
            XCTAssertFalse(question.prompt.isEmpty)
            XCTAssertFalse(question.anchors.low.isEmpty)
            XCTAssertFalse(question.anchors.high.isEmpty)
        }
    }

    func testAskedOnlyWhenEnabledAndNotUnderUITests() {
        XCTAssertTrue(ReadinessCheckIn.shouldAsk(enabled: true, arguments: ["Levitate"]))
        XCTAssertFalse(ReadinessCheckIn.shouldAsk(enabled: false, arguments: ["Levitate"]))
        XCTAssertFalse(ReadinessCheckIn.shouldAsk(enabled: true, arguments: ["Levitate", "--ui-testing-you-lead"]))
        XCTAssertFalse(ReadinessCheckIn.shouldAsk(enabled: true, arguments: ["Levitate", "--ui-testing-app-leads"]))
    }

    func testStartsUnansweredAndTogglesPerQuestion() {
        var checkIn = ReadinessCheckIn()
        XCTAssertEqual(checkIn, ReadinessCheckIn(sleep: nil, soreness: nil, energy: nil))

        checkIn.toggle(.sleep, tapped: 4)
        checkIn.toggle(.energy, tapped: 2)
        XCTAssertEqual(checkIn, ReadinessCheckIn(sleep: 4, soreness: nil, energy: 2))

        checkIn.toggle(.energy, tapped: 5)
        XCTAssertEqual(checkIn.energy, 5)
        checkIn.toggle(.energy, tapped: 5)
        XCTAssertNil(checkIn.energy, "tapping the selected answer clears it")
        XCTAssertEqual(checkIn[.sleep], 4)
    }

    // MARK: - Decoding

    func testDetailDecodesReadiness() throws {
        let detail = try decodeDetail(extra: #","readiness_sleep":4,"readiness_soreness":2,"readiness_energy":5"#)
        XCTAssertEqual(detail.readiness, ReadinessCheckIn(sleep: 4, soreness: 2, energy: 5))
    }

    func testSkippedOrAbsentReadinessDecodesNil() throws {
        let explicitNull = try decodeDetail(extra: #","readiness_sleep":null,"readiness_soreness":null,"readiness_energy":3"#)
        XCTAssertEqual(explicitNull.readiness, ReadinessCheckIn(sleep: nil, soreness: nil, energy: 3))
        // Older API builds send none of the keys.
        let absent = try decodeDetail(extra: "")
        XCTAssertEqual(absent.readiness, ReadinessCheckIn())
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
