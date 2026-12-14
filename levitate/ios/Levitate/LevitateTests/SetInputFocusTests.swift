import XCTest
@testable import Levitate

/// Which card a focused logging field scrolls to (#2345).
final class SetInputFocusTests: XCTestCase {

    func testLoggingFieldsScrollToTheirCardsLogSet() {
        let fields: [SetInputFocus.Field] = [
            .reps, .repsRight, .weight, .weightRight, .duration, .durationRight, .distance, .distanceRight,
        ]
        for field in fields {
            XCTAssertTrue(SetInputFocus(exerciseID: "ex1", field: field).keepsLogSetInView, "\(field)")
        }
    }

    func testLoggedSetEditorFieldsDoNotScroll() {
        XCTAssertFalse(SetInputFocus(exerciseID: "ex1", field: .reps, setID: UUID()).keepsLogSetInView)
    }

    func testEditorFieldIsNotTheLoggingRowsField() {
        XCTAssertNotEqual(SetInputFocus(exerciseID: "ex1", field: .reps, setID: UUID()),
                          SetInputFocus(exerciseID: "ex1", field: .reps))
    }

    func testNoteDoesNotScroll() {
        XCTAssertFalse(SetInputFocus(exerciseID: "ex1", field: .note).keepsLogSetInView)
    }

    // MARK: - Which list row to scroll

    func testAStandaloneCardScrollsItsOwnRow() {
        XCTAssertEqual(SetInputFocus(exerciseID: "ex1", field: .reps)
                        .listRowToScroll(supersetID: nil, shownMemberIDs: []), "card-ex1")
    }

    func testTheLastMemberOfAGroupScrollsTheGroupRow() {
        XCTAssertEqual(SetInputFocus(exerciseID: "c", field: .weight)
                        .listRowToScroll(supersetID: "ss1", shownMemberIDs: ["a", "b", "c"]), "ss-ss1")
    }

    /// The group is one list row: lining its bottom up with the keyboard would push an
    /// earlier member's field off the top, so the system's own scroll is left alone.
    func testAGroupMemberThatIsNotLastDoesNotScroll() {
        XCTAssertNil(SetInputFocus(exerciseID: "a", field: .reps)
                        .listRowToScroll(supersetID: "ss1", shownMemberIDs: ["a", "b", "c"]))
        XCTAssertNil(SetInputFocus(exerciseID: "b", field: .reps)
                        .listRowToScroll(supersetID: "ss1", shownMemberIDs: ["a", "b", "c"]))
    }

    func testAChoiceGroupsShownOptionScrollsTheGroupRow() {
        // A choice group shows only the picked option's card.
        XCTAssertEqual(SetInputFocus(exerciseID: "b", field: .reps)
                        .listRowToScroll(supersetID: "choice1", shownMemberIDs: ["b"]), "ss-choice1")
    }

    func testFieldsThatDoNotKeepLogSetInViewNeverScroll() {
        XCTAssertNil(SetInputFocus(exerciseID: "ex1", field: .note).listRowToScroll(supersetID: nil, shownMemberIDs: []))
        XCTAssertNil(SetInputFocus(exerciseID: "c", field: .reps, setID: UUID())
                        .listRowToScroll(supersetID: "ss1", shownMemberIDs: ["a", "b", "c"]))
    }

    func testSameFieldOnDifferentExercisesIsADifferentFocus() {
        XCTAssertNotEqual(SetInputFocus(exerciseID: "a", field: .reps), SetInputFocus(exerciseID: "b", field: .reps))
    }
}
