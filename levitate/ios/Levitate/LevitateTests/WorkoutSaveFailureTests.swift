import XCTest
import Foundation
import AuthKit
@testable import Levitate

/// #3104: only a network failure tells the user to check their connection.
final class WorkoutSaveFailureTests: XCTestCase {

    func testOfflineSaysCheckYourConnection() {
        XCTAssertEqual(WorkoutSaveFailure.message(for: URLError(.notConnectedToInternet)),
                       WorkoutSaveFailure.offlineMessage)
        XCTAssertEqual(WorkoutSaveFailure.message(for: URLError(.timedOut)),
                       WorkoutSaveFailure.offlineMessage)
    }

    func testExpiredSessionAsksToSignIn() {
        XCTAssertEqual(WorkoutSaveFailure.message(for: APIError.httpError(401, "unauthorized")),
                       WorkoutSaveFailure.signedOutMessage)
    }

    func testValidationRejectionSaysRetryWillNotHelp() {
        XCTAssertEqual(WorkoutSaveFailure.message(for: APIError.httpError(422, "session_rpe must be between 1 and 10")),
                       WorkoutSaveFailure.rejectedMessage)
        XCTAssertEqual(WorkoutSaveFailure.message(for: APIError.httpError(400, "gym_id is not accessible")),
                       WorkoutSaveFailure.rejectedMessage)
        XCTAssertEqual(WorkoutSaveFailure.message(for: APIError.httpError(403, "not a participant")),
                       WorkoutSaveFailure.rejectedMessage)
    }

    func testServerErrorSaysTryAgainLater() {
        XCTAssertEqual(WorkoutSaveFailure.message(for: APIError.httpError(500, "")),
                       WorkoutSaveFailure.serverMessage)
    }

    func testUnreadableReplyWarnsTheLogMayHaveSaved() {
        let error = DecodingError.dataCorrupted(.init(codingPath: [], debugDescription: "bad"))
        XCTAssertEqual(WorkoutSaveFailure.message(for: error),
                       WorkoutSaveFailure.unreadableReplyMessage)
    }

    func testOnlyNetworkFailuresMentionTheConnection() {
        let errors: [Error] = [
            APIError.httpError(401, ""),
            APIError.httpError(422, ""),
            APIError.httpError(500, ""),
            APIError.conflict("dup"),
            URLError(.badServerResponse),
            DecodingError.dataCorrupted(.init(codingPath: [], debugDescription: "bad")),
        ]
        for error in errors {
            XCTAssertFalse(WorkoutSaveFailure.message(for: error).contains("connection"), "\(error)")
        }
    }
}
