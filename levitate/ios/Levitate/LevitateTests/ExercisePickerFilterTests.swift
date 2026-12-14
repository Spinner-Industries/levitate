import XCTest
@testable import Levitate

final class ExercisePickerFilterTests: XCTestCase {
    private let exercises = [
        Exercise.uiTestFixtures[0].withPickerCategory("Push"),
        Exercise.uiTestFixtures[3].withPickerCategory("Push"),
        Exercise.uiTestFixtures[5].withPickerCategory("Pull"),
        Exercise.uiTestFixtures[6].withPickerCategory("Pull")
    ]

    func testCategoriesAreUniqueAndSorted() {
        XCTAssertEqual(ExercisePickerFilter.categories(in: exercises), ["Pull", "Push"])
    }

    func testMovementsAreLimitedToSelectedCategory() {
        XCTAssertEqual(
            ExercisePickerFilter.movements(in: exercises, category: "Pull"),
            ["Dumbbell Row", "Pull-Up"]
        )
    }

    func testFiltersByCategoryThenMovement() {
        let filtered = ExercisePickerFilter.filter(
            exercises,
            searchText: "",
            category: "Pull",
            movement: "Dumbbell Row"
        )

        XCTAssertEqual(filtered.map(\.name), ["Dumbbell Row"])
    }

    func testSearchCombinesWithTypeAndMovementFilters() {
        let filtered = ExercisePickerFilter.filter(
            exercises,
            searchText: "bench",
            category: "Push",
            movement: "Bench Press"
        )

        XCTAssertEqual(filtered.map(\.name), ["Bench Press"])
    }
}

private extension Exercise {
    func withPickerCategory(_ category: String) -> Exercise {
        var copy = self
        copy.movementCategory = category
        return copy
    }
}
