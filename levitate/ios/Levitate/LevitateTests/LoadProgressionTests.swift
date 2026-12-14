import XCTest
@testable import Levitate

/// ADR 031 Task 16: the training start date and the engine's adjustment reason.
final class LoadProgressionTests: XCTestCase {
    func testTrainingStartRoundTripsTheCalendarDay() throws {
        let picked = try XCTUnwrap(Calendar.current.date(from: DateComponents(year: 2023, month: 4, day: 15, hour: 23, minute: 30)))
        XCTAssertEqual(TrainingStartDate.string(from: picked), "2023-04-15")

        let parsed = try XCTUnwrap(TrainingStartDate.date(from: "2023-04-15"))
        let parts = Calendar.current.dateComponents([.year, .month, .day], from: parsed)
        XCTAssertEqual(parts.year, 2023)
        XCTAssertEqual(parts.month, 4)
        XCTAssertEqual(parts.day, 15)
        XCTAssertEqual(TrainingStartDate.string(from: parsed), "2023-04-15")
    }

    func testTrainingStartRejectsMalformedDates() {
        XCTAssertNil(TrainingStartDate.date(from: "15/04/2023"))
        XCTAssertNil(TrainingStartDate.date(from: ""))
    }

    func testProfileDecodesTrainingStart() throws {
        let json = """
        {"id":"\(UUID().uuidString)","name":"A","email":"a@b.c","role":"user","created_at":"2026-01-01T00:00:00Z",
         "resistance_training_started_on":"2021-09-01"}
        """
        let profile = try JSONDecoder().decode(UserProfile.self, from: Data(json.utf8))
        XCTAssertEqual(profile.resistanceTrainingStartedOn, "2021-09-01")

        let without = """
        {"id":"\(UUID().uuidString)","name":"A","email":"a@b.c","role":"user","created_at":"2026-01-01T00:00:00Z"}
        """
        XCTAssertNil(try JSONDecoder().decode(UserProfile.self, from: Data(without.utf8)).resistanceTrainingStartedOn)
    }

    private func detail(author: String?, reason: String?) throws -> WorkoutDetail {
        var extra = ""
        if let author { extra += "\"version_author\":\"\(author)\"," }
        if let reason { extra += "\"version_reason\":\"\(reason)\"," }
        let json = """
        {"id":"w1","name":"Push","workout_type":"personalized","default_session_mode":"youLead",
         "default_rest_duration":90,"setup_duration":0,"edit_permission":"full","exercise_count":0,
         "root_id":"r1","version":2,\(extra)"sections":[],"exercises":[],"supersets":[]}
        """
        return try JSONDecoder().decode(WorkoutDetail.self, from: Data(json.utf8))
    }

    func testEngineReasonShownOnlyForEngineVersions() throws {
        let reason = "Raised Bench Press from 135 to 140 lb because your last 2 sessions ended with more reps in reserve than the 1–3 target."
        XCTAssertEqual(try detail(author: "engine", reason: reason).engineReason, reason)
        XCTAssertNil(try detail(author: "user", reason: "Reverted to version 1.").engineReason)
        XCTAssertNil(try detail(author: nil, reason: nil).engineReason)
        XCTAssertNil(try detail(author: "engine", reason: "").engineReason)
    }
}
