import XCTest
@testable import Levitate

final class WorkoutOptionalSkipTests: XCTestCase {
    func testOptionalStandaloneExerciseShowsSkipControls() {
        XCTAssertTrue(
            showsExerciseOptionalControls(isOptional: true, groupKind: nil)
        )
    }

    func testOptionalSupersetMemberShowsSkipControls() {
        XCTAssertTrue(
            showsExerciseOptionalControls(isOptional: true, groupKind: .superset)
        )
    }

    func testChoiceMemberNeverShowsExerciseSkipControls() {
        XCTAssertFalse(
            showsExerciseOptionalControls(isOptional: true, groupKind: .choice)
        )
    }

    func testRequiredExerciseDoesNotShowSkipControls() {
        XCTAssertFalse(
            showsExerciseOptionalControls(isOptional: false, groupKind: nil)
        )
    }
}
