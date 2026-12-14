import XCTest
@testable import Levitate

/// ADR 031 Task 14: workout origin and the adaptive opt-in flag.
final class WorkoutAdaptiveOptInTests: XCTestCase {
    private let me = UUID()

    private func detail(type: String = "personalized", createdBy: String? = nil, extra: String = "") throws -> WorkoutDetail {
        let author = createdBy.map { "\"created_by\":\"\($0)\"," } ?? ""
        let json = """
        {"id":"w1","name":"Program","workout_type":"\(type)","default_session_mode":"youLead",
         "default_rest_duration":60,"setup_duration":0,"edit_permission":"full","exercise_count":0,
         "root_id":"r1","version":1,\(author)\(extra)"sections":[],"exercises":[],"supersets":[]}
        """
        return try JSONDecoder().decode(WorkoutDetail.self, from: Data(json.utf8))
    }

    private var mine: String { me.uuidString.lowercased() }

    func testDecodesOriginAndAdaptiveFields() throws {
        let d = try detail(createdBy: mine, extra: #""origin":"coach","adaptive_enabled":true,"source_root_id":"src","#)
        XCTAssertEqual(d.origin, "coach")
        XCTAssertTrue(d.adaptiveEnabled)
        XCTAssertEqual(d.sourceRootId, "src")
    }

    func testMissingAdaptiveFieldsDecodeAsSuggestionOnly() throws {
        let d = try detail(createdBy: mine)
        XCTAssertNil(d.origin)
        XCTAssertFalse(d.adaptiveEnabled)
        XCTAssertNil(d.sourceRootId)
    }

    func testOwnWorkoutTogglesWithoutConfirmation() throws {
        let d = try detail(createdBy: mine, extra: #""origin":"user","#)
        XCTAssertTrue(AdaptiveOptIn.canToggle(d, userID: me))
        XCTAssertFalse(AdaptiveOptIn.requiresConfirmation(d, enabling: true))
    }

    func testTrainerWorkoutOptInRequiresConfirmation() throws {
        let listing = try detail(type: "professional", createdBy: UUID().uuidString, extra: #""origin":"marketplace","#)
        XCTAssertTrue(AdaptiveOptIn.canToggle(listing, userID: me))
        XCTAssertTrue(AdaptiveOptIn.requiresConfirmation(listing, enabling: true))

        let coachCopy = try detail(createdBy: mine, extra: #""origin":"coach","#)
        XCTAssertTrue(AdaptiveOptIn.requiresConfirmation(coachCopy, enabling: true))
        XCTAssertFalse(AdaptiveOptIn.requiresConfirmation(coachCopy, enabling: false), "opting out never needs confirmation")
    }

    func testConfirmationExplainsDivergence() throws {
        let listing = try detail(type: "professional", createdBy: UUID().uuidString, extra: #""origin":"marketplace","#)
        XCTAssertTrue(AdaptiveOptIn.confirmationMessage(listing).contains("diverge from the trainer's program"))
        let coachCopy = try detail(createdBy: mine, extra: #""origin":"coach","#)
        XCTAssertTrue(AdaptiveOptIn.confirmationMessage(coachCopy).contains("diverge from your coach's program"))
    }

    func testTrainerCannotOptInTheirOwnListing() throws {
        let ownListing = try detail(type: "professional", createdBy: mine, extra: #""origin":"marketplace","#)
        XCTAssertFalse(AdaptiveOptIn.canToggle(ownListing, userID: me))
    }

    func testAnotherUsersPersonalWorkoutCannotBeToggled() throws {
        let theirs = try detail(createdBy: UUID().uuidString, extra: #""origin":"user","#)
        XCTAssertFalse(AdaptiveOptIn.canToggle(theirs, userID: me))
    }
}
