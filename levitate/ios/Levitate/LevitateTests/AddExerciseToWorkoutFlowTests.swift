import XCTest
@testable import Levitate

final class AddExerciseToWorkoutFlowTests: XCTestCase {
    func testFlowStartsBySelectingAnExercise() {
        let flow = AddExerciseToWorkoutFlow()

        XCTAssertEqual(flow.step, .selectExercise)
        XCTAssertNil(flow.selectedExercise)
    }

    func testSelectingExerciseAdvancesToDetails() {
        var flow = AddExerciseToWorkoutFlow()
        let exercise = Exercise.uiTestFixtures[0]

        flow.select(exercise)

        XCTAssertEqual(flow.step, .details)
        XCTAssertEqual(flow.selectedExercise, exercise)
    }

    func testChooseEquipmentLaterDefaultsOn() {
        var flow = AddExerciseToWorkoutFlow()
        flow.select(Exercise.uiTestFixtures[0])

        XCTAssertTrue(flow.chooseEquipmentLater)
    }

    func testExactPickKeepsChooseEquipmentLaterOffAcrossRepicks() {
        var flow = AddExerciseToWorkoutFlow(chooseEquipmentLaterByDefault: false)
        flow.select(Exercise.uiTestFixtures[0])
        XCTAssertFalse(flow.chooseEquipmentLater)

        flow.chooseEquipmentLater = true
        flow.select(Exercise.uiTestFixtures[1])

        XCTAssertFalse(flow.chooseEquipmentLater, "re-picking on the details screen resets to the exact default")
    }
}
