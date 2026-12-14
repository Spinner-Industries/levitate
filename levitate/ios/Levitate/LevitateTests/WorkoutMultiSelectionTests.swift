import XCTest
@testable import Levitate

final class WorkoutMultiSelectionTests: XCTestCase {
    func testStartIsEnabledOnlyForTwoThroughFourSelections() {
        var selection = WorkoutMultiSelection()
        selection.begin()

        XCTAssertFalse(selection.canStart)
        selection.toggle(sourceID: "one", workoutID: "workout-one")
        XCTAssertFalse(selection.canStart)
        selection.toggle(sourceID: "two", workoutID: "workout-two")
        XCTAssertTrue(selection.canStart)
        selection.toggle(sourceID: "three", workoutID: "workout-three")
        selection.toggle(sourceID: "four", workoutID: "workout-four")
        XCTAssertTrue(selection.canStart)

        selection.toggle(sourceID: "five", workoutID: "workout-five")
        XCTAssertEqual(selection.selectedSourceIDs.count, 4)
        XCTAssertFalse(selection.isSelected(sourceID: "five"))
    }

    func testSameWorkoutCannotBeSelectedFromTwoRows() {
        var selection = WorkoutMultiSelection()
        selection.begin()
        selection.toggle(sourceID: "scheduled", workoutID: "workout")
        selection.toggle(sourceID: "queued", workoutID: "workout")

        XCTAssertTrue(selection.isSelected(sourceID: "scheduled"))
        XCTAssertFalse(selection.isSelected(sourceID: "queued"))
        XCTAssertFalse(selection.canSelect(sourceID: "queued", workoutID: "workout"))
    }

    func testSelectedRowCanBeDeselected() {
        var selection = WorkoutMultiSelection()
        selection.begin()
        selection.toggle(sourceID: "source", workoutID: "workout")
        selection.toggle(sourceID: "source", workoutID: "workout")

        XCTAssertTrue(selection.selectedSourceIDs.isEmpty)
    }

    func testCancelExitsSelectionAndClearsWithoutLaunching() {
        var selection = WorkoutMultiSelection()
        selection.begin()
        selection.toggle(sourceID: "one", workoutID: "workout-one")
        selection.toggle(sourceID: "two", workoutID: "workout-two")
        selection.cancel()

        XCTAssertFalse(selection.isSelecting)
        XCTAssertTrue(selection.selectedSourceIDs.isEmpty)
        XCTAssertFalse(selection.canStart)
    }
}
