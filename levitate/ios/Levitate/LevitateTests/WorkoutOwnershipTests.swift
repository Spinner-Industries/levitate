import XCTest
@testable import Levitate

final class WorkoutOwnershipTests: XCTestCase {
    private func detail(createdBy: String?) throws -> WorkoutDetail {
        let author = createdBy.map { "\"created_by\":\"\($0)\"," } ?? ""
        let json = """
        {"id":"w1","name":"Catalog","workout_type":"professional","default_session_mode":"appLeads",
         "default_rest_duration":60,"setup_duration":0,"edit_permission":"full","exercise_count":0,
         "root_id":"r1","version":1,\(author)"sections":[],"exercises":[],"supersets":[]}
        """
        return try JSONDecoder().decode(WorkoutDetail.self, from: Data(json.utf8))
    }

    func testAuthorOwnsWorkoutCaseInsensitively() throws {
        let me = UUID()
        XCTAssertTrue(try detail(createdBy: me.uuidString.lowercased()).isOwned(by: me))
    }

    func testAnotherUsersWorkoutIsNotOwned() throws {
        XCTAssertFalse(try detail(createdBy: UUID().uuidString.lowercased()).isOwned(by: UUID()))
    }

    func testCatalogWorkoutWithoutAuthorIsNotOwned() throws {
        XCTAssertFalse(try detail(createdBy: nil).isOwned(by: UUID()))
    }
}
