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

    // Group Settings removes a member only while the group keeps enough
    // members for its kind: a superset keeps one, a Choose one group two.
    func testSupersetMemberCanBeRemovedWhileOneRemains() {
        XCTAssertTrue(WorkoutGroupAuthoring.canRemoveMember(kind: .superset, memberCount: 3))
        XCTAssertTrue(WorkoutGroupAuthoring.canRemoveMember(kind: .superset, memberCount: 2))
        XCTAssertFalse(WorkoutGroupAuthoring.canRemoveMember(kind: .superset, memberCount: 1))
    }

    func testChoiceMemberCanBeRemovedOnlyWhileTwoOptionsRemain() {
        XCTAssertTrue(WorkoutGroupAuthoring.canRemoveMember(kind: .choice, memberCount: 3))
        XCTAssertFalse(WorkoutGroupAuthoring.canRemoveMember(kind: .choice, memberCount: 2))
    }

    // A removal saves at once but a Kind change waits for Save, so a saved
    // Choose one group switched to Superset in the sheet keeps two options.
    func testRemovalChecksTheSavedKindAsWellAsTheEditedOne() {
        XCTAssertFalse(WorkoutGroupAuthoring.canRemoveMember(savedKind: .choice, editedKind: .superset, memberCount: 2))
        XCTAssertFalse(WorkoutGroupAuthoring.canRemoveMember(savedKind: .superset, editedKind: .choice, memberCount: 2))
        XCTAssertTrue(WorkoutGroupAuthoring.canRemoveMember(savedKind: .superset, editedKind: .superset, memberCount: 2))
        XCTAssertTrue(WorkoutGroupAuthoring.canRemoveMember(savedKind: .choice, editedKind: .superset, memberCount: 3))
    }

    func testGroupSettingsFooterMentionsRemovingForEachKind() {
        XCTAssertTrue(WorkoutGroupAuthoring.membersFooter(savedKind: .superset, editedKind: .superset, memberCount: 2)
            .contains("Swipe to remove"))
        XCTAssertTrue(WorkoutGroupAuthoring.membersFooter(savedKind: .choice, editedKind: .choice, memberCount: 3)
            .contains("Swipe to remove"))
        XCTAssertFalse(WorkoutGroupAuthoring.membersFooter(savedKind: .choice, editedKind: .choice, memberCount: 2)
            .contains("Swipe to remove"))
        XCTAssertFalse(WorkoutGroupAuthoring.membersFooter(savedKind: .choice, editedKind: .superset, memberCount: 2)
            .contains("Swipe to remove"))
    }

    // Cancel closes the sheet without saving, but a removal is already saved.
    func testGroupSettingsFooterSaysCancelDoesNotUndoARemoval() {
        XCTAssertTrue(WorkoutGroupAuthoring.membersFooter(savedKind: .superset, editedKind: .superset, memberCount: 3)
            .contains("Cancel does not undo it"))
    }
}
