import XCTest
@testable import Levitate

// #2894: the empty state says why the list is empty — no exercises yet, or a
// type filter or search hiding the ones the user has.
final class MyExercisesEmptyStateTests: XCTestCase {
    func testNoExercisesInvitesCreatingTheFirst() {
        let copy = MyExercisesEmptyCopy(hasExercises: false, selectedType: "All", searchText: "")
        XCTAssertEqual(copy.title, "No Exercises")
        XCTAssertEqual(copy.description, "Tap + to create your first custom exercise.")
    }

    func testTypeFilterHidingExercisesSaysSo() {
        let copy = MyExercisesEmptyCopy(hasExercises: true, selectedType: "Distance", searchText: "")
        XCTAssertEqual(copy.title, "No Matching Exercises")
        XCTAssertEqual(copy.description, "No exercises match the Distance filter.")
        XCTAssertFalse(copy.description.contains("first custom exercise"))
    }

    func testSearchWithoutTypeFilter() {
        let copy = MyExercisesEmptyCopy(hasExercises: true, selectedType: "All", searchText: "squat")
        XCTAssertEqual(copy.title, "No Matching Exercises")
        XCTAssertEqual(copy.description, "No results for \"squat\".")
    }

    // #2915: the title stays "No Matching Exercises" while a search hides
    // the user's exercises — "No Exercises" would say they have none.
    func testZeroHitSearchTitleIsNoMatchingExercises() {
        let copy = MyExercisesEmptyCopy(hasExercises: true, selectedType: "All", searchText: "zzqx")
        XCTAssertEqual(copy.title, "No Matching Exercises")
        XCTAssertEqual(copy.description, "No results for \"zzqx\".")
    }

    func testSearchWithTypeFilterNamesBoth() {
        let copy = MyExercisesEmptyCopy(hasExercises: true, selectedType: "Timer", searchText: "plank")
        XCTAssertEqual(copy.description, "No results for \"plank\" with the Timer filter.")
    }

    func testFilterOnAnEmptyListStillInvitesCreating() {
        let copy = MyExercisesEmptyCopy(hasExercises: false, selectedType: "Distance", searchText: "")
        XCTAssertEqual(copy.description, "Tap + to create your first custom exercise.")
    }
}
