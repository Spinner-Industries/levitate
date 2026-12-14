import XCTest
@testable import Levitate

final class CombinedWorkoutPickerTests: XCTestCase {
    func testAvailableWorkoutsIncludesOwnedAndAssignedAndExcludesAnchor() {
        let anchor = workout(id: "anchor", name: "Anchor")
        let owned = workout(id: "owned", name: "Owned")
        let assigned = workout(id: "assigned", name: "Assigned")

        let available = CombinedWorkoutPickerModel.availableWorkouts(
            owned: [anchor, owned],
            assigned: [assigned],
            excludedWorkoutIDs: [anchor.id],
            searchText: ""
        )

        XCTAssertEqual(available.map(\.id), [owned.id, assigned.id])
    }

    func testAvailableWorkoutsDeduplicatesAndFiltersByName() {
        let strength = workout(id: "strength", name: "Upper Strength")
        let cardio = workout(id: "cardio", name: "Cardio")

        let available = CombinedWorkoutPickerModel.availableWorkouts(
            owned: [strength, cardio],
            assigned: [strength],
            excludedWorkoutIDs: [],
            searchText: "strength"
        )

        XCTAssertEqual(available.map(\.id), [strength.id])
    }

    private func workout(id: String, name: String) -> Workout {
        Workout(
            id: id, name: name, workoutType: "personalized", defaultSessionMode: "youLead",
            defaultRestDuration: 60, setupDuration: 0, editPermission: "full", notes: nil,
            sportId: nil, sportName: nil, exerciseCount: 1, rootId: id, version: 1,
            createdAt: "", updatedAt: ""
        )
    }
}
