import XCTest
@testable import Levitate

final class WorkoutGroupAuthoringTests: XCTestCase {
    func testChoiceRequiresAtLeastTwoExercises() {
        XCTAssertFalse(WorkoutGroupAuthoring.canCreate(kind: .choice, selectedCount: 1, containsOptionalExercise: false))
        XCTAssertTrue(WorkoutGroupAuthoring.canCreate(kind: .choice, selectedCount: 2, containsOptionalExercise: false))
    }

    func testChoiceRejectsOptionalExercises() {
        XCTAssertFalse(WorkoutGroupAuthoring.canCreate(kind: .choice, selectedCount: 2, containsOptionalExercise: true))
        XCTAssertTrue(WorkoutGroupAuthoring.canCreate(kind: .superset, selectedCount: 2, containsOptionalExercise: true))
    }

    func testChoiceMemberCannotBeMarkedOptional() {
        XCTAssertFalse(WorkoutGroupAuthoring.canEditExerciseOptional(groupKind: .choice))
        XCTAssertTrue(WorkoutGroupAuthoring.canEditExerciseOptional(groupKind: .superset))
        XCTAssertTrue(WorkoutGroupAuthoring.canEditExerciseOptional(groupKind: nil))
    }

    // A group member's edit sheet offers "Remove from Group"; a standalone
    // exercise's, or a new slot's, does not.
    func testRemoveFromGroupIsOfferedOnlyToGroupMembers() {
        XCTAssertTrue(WorkoutGroupAuthoring.offersRemoveFromGroup(supersetId: "group-1"))
        XCTAssertFalse(WorkoutGroupAuthoring.offersRemoveFromGroup(supersetId: nil))
    }
}
